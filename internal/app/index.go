package app

import (
	"cmp"
	"context"
	"crypto/md5"
	crand "crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The index holds the hits of a site in memory, as numbers, so that a dashboard
// view is one pass over arrays instead of twenty queries. scan.go counts with it.
//
// The database stays the truth: the index is made from it, can be thrown away at
// any time, and everything it answers stats.go can answer too, only slower.
//
//	none      nobody asked yet, or too many hits wait to be added
//	building  read from the database; until then, a large site is answered by SQL
//	ready     answers; new hits are added as they are committed
//	renewing  answers, while a new one is built: this one has grown too large, or
//	          a hit arrived that does not fit in (stale), and then SQL answers
//	gone      hits were changed or deleted; the site starts again at none
//
// siteSlot holds the state; its methods are the only ones that change it.
//
// Deleting or merging a page starts to build a new one of its site at once.
//
// Each visitor's hits lie side by side, in order. So a visitor is counted once
// without remembering who was counted before.

const (
	// About 50 bytes each. Of sites with more, the index has the newest hits, and
	// SQL answers views of earlier ones.
	maxIndexed = 5_000_000
	// Hits of today and yesterday take three times that, and as much again while
	// they are sorted, so there may be fewer of them.
	maxLive = maxIndexed / 4
	// Reading this many takes no longer than answering by SQL, so wait for it.
	buildAtOnce = 200_000
	segmentRows = 500_000 // Read at a time, to keep the memory for building small.
	blockSize   = 2048    // Visitors that are skipped or counted together.
	maxSegments = 60
	maxEarly    = 100_000 // Measurements of views not seen yet.

	// Texts come from strangers, who can send new ones with every hit. So they
	// are limited by their bytes, in all indexes together: those in use, and
	// those of hits not yet added. A blog with 5 million hits has less than 1 MB.
	maxTexts  = 128 << 20
	minTexts  = 32 << 20 // Of a site, whatever the others have.
	maxQueued = 128 << 20
	// Of a site's texts, an eighth at most may be titles from before the index.
	olderShare = 8
	olderSize  = 40 // Of an olderPage, besides its letters.
	// Any site's newest hits, this many, have fewer bytes than minTexts.
	minIndexed = 500
)

var (
	errHeavy     = errors.New("too much text for the index")
	errCollision = errors.New("two texts with one hash")
)

const absent = -1 // Of seconds, scroll and speed: not measured.

// words numbers texts. The empty one is always 0.
type words struct {
	text  []string
	id    map[string]int32
	bytes int // About what they take.
}

func newWords() *words { return &words{text: []string{""}, id: map[string]int32{"": 0}} }

const wordSize = 80 // In text and id, besides its letters.

func (w *words) add(s string) int32 {
	if id, ok := w.id[s]; ok {
		return id
	}
	w.bytes += len(s)
	return w.addPart(strings.Clone(s))
}

// addPart adds a part of a text that is kept anyway, without copying it.
func (w *words) addPart(s string) int32 {
	id, ok := w.id[s]
	if !ok {
		id = int32(len(w.text))
		w.text, w.id[s] = append(w.text, s), id
		w.bytes += wordSize
	}
	return id
}

// tuples numbers combinations of words that occur together.
type tuples[K comparable] struct {
	list []K
	id   map[K]int32
}

func (t *tuples[K]) add(k K) int32 {
	id, ok := t.id[k]
	if !ok {
		if t.id == nil {
			t.id = map[K]int32{}
		}
		id = int32(len(t.list))
		t.list, t.id[k] = append(t.list, k), id
	}
	return id
}

type (
	pageKey   struct{ path, title, fields int32 }
	originKey struct{ ref, source, campaign, channel int32 }
	eventKey  struct{ name, detail int32 } // Both 0 for a view.
	// country, lang, browser, os, device, region, browserVersion, osVersion
	profileKey [8]int32
)

var profileNames = [8]string{"country", "lang", "browser", "os", "device", "region", "browserVersion", "osVersion"}

type speeds [5]int32 // lcp, inp, cls, ttfb, load

func (a *speeds) merge(b speeds) {
	for i := range a {
		a[i] = max(a[i], b[i])
	}
}

// indexHit is a hit on its way into a segment.
type indexHit struct {
	ts, seq                      int64 // Microseconds; seq orders hits of the same time.
	visitor                      int64
	view                         uint64 // Of view_id; 0 without one.
	page, origin, event, profile int32
	seconds, scroll              int32
	speed                        *speeds
}

// segment holds all hits of some visitors, sorted by their first hit.
type segment struct {
	ts                           []int64
	view                         []uint64
	page, origin, event, profile []int32
	seconds                      []int32
	scroll                       []int8
	speed                        []int32 // Into speeds.
	speeds                       []speeds
	start                        []int32 // Where each visitor's hits begin; one more at the end.
	blocks                       []block
}

type block struct{ first, last int64 } // Times of its hits.

// newSegment leaves hits as they are.
func newSegment(hits []indexHit) *segment {
	type person struct {
		visitor, first int64
		id, hits       int32
	}
	n := len(hits)
	ids, who, people := make(map[int64]int32, n/2), make([]int32, n), make([]person, 0, n/2)
	for i := range hits {
		h := &hits[i]
		id, ok := ids[h.visitor]
		if !ok {
			id = int32(len(people))
			ids[h.visitor] = id
			people = append(people, person{h.visitor, h.ts, id, 0})
		}
		who[i] = id
		people[id].hits++
		people[id].first = min(people[id].first, h.ts)
	}
	// Sort visitors by their first hit, so that blocks cover short times.
	slices.SortFunc(people, func(a, b person) int {
		return cmp.Or(cmp.Compare(a.first, b.first), cmp.Compare(a.visitor, b.visitor))
	})
	g := &segment{ts: make([]int64, n), view: make([]uint64, n), page: make([]int32, n), origin: make([]int32, n), event: make([]int32, n),
		profile: make([]int32, n), seconds: make([]int32, n), scroll: make([]int8, n), speed: make([]int32, n), start: make([]int32, 0, len(people)+1)}
	next, at := make([]int32, len(people)), int32(0) // Where the next hit of each visitor goes.
	for _, p := range people {
		g.start = append(g.start, at)
		next[p.id] = at
		at += p.hits
	}
	g.start = append(g.start, at)
	order := make([]int32, n)
	for i, id := range who {
		order[next[id]] = int32(i)
		next[id]++
	}

	inTime := func(a, b int32) int {
		return cmp.Or(cmp.Compare(hits[a].ts, hits[b].ts), cmp.Compare(hits[a].seq, hits[b].seq))
	}
	for v := range people {
		from, to := g.start[v], g.start[v+1]
		if to-from > 1 {
			slices.SortFunc(order[from:to], inTime)
		}
		if v%blockSize == 0 {
			g.blocks = append(g.blocks, block{math.MaxInt64, math.MinInt64})
		}
		b := &g.blocks[len(g.blocks)-1]
		b.first, b.last = min(b.first, hits[order[from]].ts), max(b.last, hits[order[to-1]].ts)
	}
	for i, from := range order {
		h := &hits[from]
		g.ts[i], g.view[i], g.page[i], g.origin[i], g.event[i], g.profile[i] = h.ts, h.view, h.page, h.origin, h.event, h.profile
		g.seconds[i], g.scroll[i], g.speed[i] = max(h.seconds, absent), int8(min(max(h.scroll, absent), 100)), absent
		if h.speed != nil {
			g.speed[i] = int32(len(g.speeds))
			g.speeds = append(g.speeds, *h.speed)
		}
	}
	return g
}

type measurement struct {
	seconds, scroll int32
	speed           *speeds
}

type siteIndex struct {
	site string
	from int64 // Hits before this are only in the database.

	queueMu sync.Mutex
	queue   []queued // Committed, not yet added.
	queued  int      // Bytes in queue.
	stale   bool

	mu       sync.RWMutex // Held to add what is queued; shared to count.
	segments []*segment   // Finished: their visitors do not come back.
	live     []indexHit   // Since liveFrom.
	liveFrom int64
	liveView map[uint64]int         // Position in live.
	liveSeg  *segment               // Made from live.
	early    map[uint64]measurement // Of views not seen yet.
	rows     int

	maxRows, maxTexts int  // How large it may get.
	maxLive           int  // Of those rows.
	exact             bool // Tell texts apart by a slower hash, as two have the same quick one.

	dictionary
}

// dictionary has the texts of the hits, numbered.
type dictionary struct {
	paths, titles, refs, sources, campaigns, channels, names, details *words
	pairs, fields                                                     *words    // One field with its value, and all of a hit.
	pairsOf                                                           [][]int32 // Those in fields.
	inPairsOf                                                         int       // How many.
	pairNames                                                         *words    // Of fields, as pairs have them.
	nameOf                                                            []int32   // Each pair's.
	facets                                                            [8]*words // As profileNames.
	pages                                                             tuples[pageKey]
	origins                                                           tuples[originKey]
	events                                                            tuples[eventKey]
	profiles                                                          tuples[profileKey]

	// What a search needs of the hits that are only in the database.
	older      []olderPage // If nil, SQL answers searches.
	olderBytes int
}

// olderPage is an address with a title that it last had before the index begins.
type olderPage struct {
	text string // The address, a space and the title.
	path int32  // Bytes of the address.
}

type queued struct {
	table string
	row   []driver.Value
}

func newSiteIndex(site string) *siteIndex {
	return &siteIndex{site: site, early: map[uint64]measurement{}, maxRows: maxIndexed, maxTexts: maxTexts, maxLive: maxLive, dictionary: newDictionary()}
}

func newDictionary() dictionary {
	var x dictionary
	for _, w := range x.all() {
		*w = newWords()
	}
	x.events.add(eventKey{})
	x.pairsOf, x.nameOf = [][]int32{nil}, []int32{0}
	return x
}

func (x *dictionary) all() []**words {
	list := []**words{&x.paths, &x.titles, &x.refs, &x.sources, &x.campaigns, &x.channels, &x.names, &x.details, &x.pairs, &x.fields, &x.pairNames}
	for i := range x.facets {
		list = append(list, &x.facets[i])
	}
	return list
}

// weight is about how many bytes the texts take.
func (x *dictionary) weight() int {
	n := 48*len(x.pages.list) + 64*len(x.origins.list) + 32*len(x.events.list) + 112*len(x.profiles.list) + 32*len(x.pairsOf) + 4*x.inPairsOf + 4*len(x.nameOf) + x.olderBytes
	for _, w := range x.all() {
		n += (*w).bytes
	}
	return n
}

func viewKey(id string) uint64 {
	if id == "" {
		return 0
	}
	sum := md5.Sum([]byte(id))
	return binary.LittleEndian.Uint64(sum[8:]) // As md5_number_lower has it.
}

func (x *dictionary) pageOf(path, title, fields string) int32 {
	all := x.fields.add(fields)
	if int(all) == len(x.pairsOf) {
		ids := make([]int32, 0, strings.Count(fields, "&")+1)
		for pair := range strings.SplitSeq(x.fields.text[all], "&") {
			id := x.pairs.addPart(pair)
			if int(id) == len(x.nameOf) {
				name, _, _ := strings.Cut(pair, "=")
				x.nameOf = append(x.nameOf, x.pairNames.addPart(name))
			}
			ids = append(ids, id)
		}
		x.pairsOf = append(x.pairsOf, ids)
		x.inPairsOf += len(ids)
	}
	return x.pages.add(pageKey{x.paths.add(path), x.titles.add(title), all})
}

func (x *dictionary) originOf(ref, source, campaign string) int32 {
	return x.origins.add(originKey{x.refs.add(ref), x.sources.add(source), x.campaigns.add(campaign), x.channels.add(channelOf(source))})
}

func (x *dictionary) eventOf(name, detail string) int32 {
	if name == "" {
		detail = ""
	}
	return x.events.add(eventKey{x.names.add(name), x.details.add(detail)})
}

func (x *dictionary) profileOf(values [8]string) int32 {
	var k profileKey
	for i, v := range values {
		k[i] = x.facets[i].add(v)
	}
	return x.profiles.add(k)
}

// indexes are those of all sites.
type indexes struct {
	// Held from before a commit until its hits are queued, and while a build
	// begins to read. So a hit is either in what a build reads or in its queue.
	feed  sync.Mutex
	sites map[string]*siteSlot
	jobs  sync.WaitGroup // Builds; the database closes after them.

	maxRows, maxLive, maxTexts, minTexts, maxQueued int // Hits, then bytes; other values are for tests.
}

func newIndexes() indexes {
	return indexes{sites: map[string]*siteSlot{}, maxRows: maxIndexed, maxLive: maxLive, maxTexts: maxTexts, minTexts: minTexts, maxQueued: maxQueued}
}

type slotState string

const (
	slotNone     slotState = "none"
	slotBuilding slotState = "building"
	slotReady    slotState = "ready"
	slotRenewing slotState = "renewing"
	slotGone     slotState = "gone" // For good: whoever still holds the slot gets nothing from it.
)

// siteSlot is where the index of one site stands. Whoever reads or changes it
// holds feed.
type siteSlot struct {
	state slotState
	index *siteIndex  // Answers. Only in ready and renewing.
	build *indexBuild // Only in building and renewing.
}

type indexBuild struct {
	index *siteIndex
	done  chan struct{} // Closed at the end.
	stop  func()        // Ends it early.
}

// begin starts a build, if there is none and the slot is not gone.
func (slot *siteSlot) begin(b *indexBuild) {
	switch slot.state {
	case slotNone:
		slot.state, slot.build = slotBuilding, b
	case slotReady:
		slot.state, slot.build = slotRenewing, b
	case slotBuilding, slotRenewing, slotGone:
	}
}

// finish ends the build. With ok, its index answers from now on; if not, all is
// as before it. It returns false if hits were changed meanwhile, so that nobody
// can use what the build read.
func (slot *siteSlot) finish(ok bool) bool {
	if slot.build == nil {
		return false
	}
	if ok {
		slot.index = slot.build.index
	}
	slot.build, slot.state = nil, slotReady
	if slot.index == nil {
		slot.state = slotNone
	}
	return true
}

// overflow lets go of an index for which too many hits wait. The next view or
// keepReady builds a new one.
func (slot *siteSlot) overflow() {
	switch slot.state {
	case slotReady:
		slot.state, slot.index = slotNone, nil
	case slotRenewing:
		slot.state, slot.index = slotBuilding, nil
	case slotNone, slotBuilding, slotGone:
	}
}

// drop is for changed hits. It also stops the build, which nobody can use any
// more.
func (slot *siteSlot) drop() {
	if slot.build != nil {
		slot.build.stop()
	}
	*slot = siteSlot{state: slotGone}
}

// fed tells the indexes about committed hits. The caller holds feed.
func (xs *indexes) fed(table string, rows [][]driver.Value) {
	for _, row := range rows {
		slot := xs.sites[row[1].(string)]
		if slot == nil {
			continue
		}
		limit := xs.maxQueued / len(xs.sites)
		if slot.build != nil {
			slot.build.index.wait(table, row, limit)
		}
		if slot.index != nil && !slot.index.wait(table, row, limit) {
			slot.overflow()
		}
	}
}

// wait puts a hit into the queue. If that has no room, the index is stale, and
// wait returns false.
func (x *siteIndex) wait(table string, row []driver.Value, limit int) bool {
	x.queueMu.Lock()
	defer x.queueMu.Unlock()
	if x.queued += rowSize(row); x.queued > limit {
		x.queue, x.stale = nil, true
	}
	if !x.stale {
		x.queue = append(x.queue, queued{table, row})
	}
	return !x.stale
}

// rowSize is about how many bytes a row takes.
func rowSize(row []driver.Value) int {
	n := 64
	for _, v := range row {
		n += 32
		if s, ok := v.(string); ok {
			n += len(s)
		}
	}
	return n
}

// forget drops all indexes, because hits changed. The caller holds feed.
func (xs *indexes) forget() {
	for _, slot := range xs.sites {
		slot.drop()
	}
	clear(xs.sites)
}

// forgetSite is forget for one site.
func (xs *indexes) forgetSite(site string) {
	if slot := xs.sites[site]; slot != nil {
		slot.drop()
		delete(xs.sites, site)
	}
}

// indexOf returns the index of a site with all hits committed so far, or nil if
// SQL has to answer.
func (s *Store) indexOf(ctx context.Context, site string) *siteIndex {
	xs := &s.index
	slot := xs.slotOf(site)
	if slot == nil {
		return nil
	}
	if x := xs.caughtUp(slot); x != nil {
		if xs.worn(x) {
			s.build(site, slot) // It takes over when it is ready.
		}
		return x
	}
	done := s.build(site, slot)
	if done == nil {
		return nil
	}
	var n int
	err := s.db.QueryRowContext(ctx, `select count(*) from events where site = ?`, site).Scan(&n)
	if err != nil || n > buildAtOnce {
		return nil
	}
	select {
	case <-done:
	case <-ctx.Done():
		return nil
	}
	return xs.caughtUp(slot)
}

// caughtUp returns the index of a slot with all hits committed so far, or nil if
// it has none, or a stale one.
func (xs *indexes) caughtUp(slot *siteSlot) *siteIndex {
	xs.feed.Lock()
	x := slot.index
	xs.feed.Unlock()
	if x == nil || !x.catchUp() {
		return nil
	}
	return x
}

// slotOf returns nil once the store is closing.
func (xs *indexes) slotOf(site string) *siteSlot {
	xs.feed.Lock()
	defer xs.feed.Unlock()
	if xs.sites == nil {
		return nil
	}
	if xs.sites[site] == nil {
		xs.sites[site] = &siteSlot{state: slotNone}
	}
	return xs.sites[site]
}

// worn tells whether so much was added that a new index is better.
func (x *siteIndex) worn() bool {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.segments) > maxSegments || x.rows > x.maxRows+x.maxRows/10 || len(x.live) > x.maxLive+x.maxLive/4 || x.weight() > x.maxTexts+x.maxTexts/4
}

// room returns how many hits, live hits and bytes of texts the index of a site
// may keep beside those of the others. The caller holds feed.
func (xs *indexes) room(site string) (rows, live, texts int) {
	rows, live, texts = xs.maxRows, xs.maxLive, xs.maxTexts
	for name, o := range xs.sites {
		if name != site && o.index != nil {
			o.index.mu.RLock()
			rows -= o.index.rows
			live -= len(o.index.live)
			texts -= o.index.weight()
			o.index.mu.RUnlock()
		}
	}
	return max(rows, min(xs.maxRows, buildAtOnce)), max(live, min(xs.maxLive, buildAtOnce)), max(texts, xs.minTexts)
}

// worn is that of the index, or that all indexes together have grown too large
// and this one is over its share. What was left for it when it was built may have
// gone to others since. The largest goes first, or a small one would lose its
// hits to it.
func (xs *indexes) worn(x *siteIndex) bool {
	if x.worn() {
		return true
	}
	xs.feed.Lock()
	defer xs.feed.Unlock()
	rows, live, texts := xs.room(x.site)
	mostRows, mostLive, mostTexts := 0, 0, 0
	for _, o := range xs.sites {
		if o.index != nil && o.index != x {
			o.index.mu.RLock()
			mostRows, mostLive, mostTexts = max(mostRows, o.index.rows), max(mostLive, len(o.index.live)), max(mostTexts, o.index.weight())
			o.index.mu.RUnlock()
		}
	}
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.rows >= mostRows && x.rows > rows+rows/10 || len(x.live) >= mostLive && len(x.live) > live+live/4 || x.weight() >= mostTexts && x.weight() > texts+texts/4
}

// build starts to read a site's hits, unless that is under way, and returns a
// channel that is closed at the end, or nil if the slot is gone.
func (s *Store) build(site string, slot *siteSlot) <-chan struct{} {
	xs := &s.index
	xs.feed.Lock()
	defer xs.feed.Unlock()
	switch slot.state {
	case slotGone:
		return nil
	case slotBuilding, slotRenewing:
		return slot.build.done
	case slotNone, slotReady:
	}
	x, done := newSiteIndex(site), make(chan struct{})
	// Only for reading: a transaction that begins as its context ends stays open.
	ctx, stop := context.WithCancel(s.ctx)
	slot.begin(&indexBuild{x, done, stop})
	x.maxRows, x.maxLive, x.maxTexts = xs.room(site)
	conn, err := s.db.Conn(s.ctx)
	var tx *sql.Tx
	if err == nil {
		if tx, err = conn.BeginTx(s.ctx, nil); err == nil {
			// The first query fixes what the transaction sees.
			err = tx.QueryRow(`select count(*) from events where site = ?`, site).Scan(&x.rows)
		}
	}
	xs.jobs.Go(func() {
		defer stop()
		large := false
		defer func() {
			close(done)
			if large {
				debug.FreeOSMemory() // Reading takes several times what the index keeps.
			}
		}()
		begun := time.Now()
		if err == nil {
			err = x.fill(ctx, conn, tx)
		}
		if tx != nil {
			tx.Rollback()
		}
		if err == nil && x.from != math.MinInt64 { // After tx, whose tables take memory.
			if err := x.readOlder(ctx, conn); err != nil && ctx.Err() == nil {
				slog.Error("titles from before the index", "site", site, "err", err)
			}
		}
		if conn != nil {
			conn.Close()
		}
		xs.feed.Lock()
		defer xs.feed.Unlock()
		if !slot.finish(err == nil) {
			return
		}
		if err != nil {
			if s.ctx.Err() == nil {
				slog.Error("index", "site", site, "err", err)
			}
			// The old index goes on answering, but not when it grows without end.
			if old := slot.index; old != nil {
				old.mu.RLock()
				weight := old.weight()
				old.mu.RUnlock()
				if weight > 2*old.maxTexts {
					slot.overflow()
				}
			}
			return
		}
		if large = x.rows > buildAtOnce; large {
			slog.Info("index ready", "site", site, "hits", x.rows, "after", time.Since(begun).Round(time.Millisecond))
		}
	})
	return done
}

func startOfLive(now time.Time) int64 {
	return now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -1).UnixMicro()
}

// fill reads as many of the newest hits as the index has room for.
func (x *siteIndex) fill(ctx context.Context, conn *sql.Conn, tx *sql.Tx) error {
	limit, all := x.maxRows, x.rows
	for {
		x.rows = all // A read before this one may have cut it, and then this one would take every hit.
		err := x.read(ctx, conn, tx, limit)
		switch {
		case errors.Is(err, errCollision) && !x.exact:
			x.exact = true
		case errors.Is(err, errHeavy) && x.rows > minIndexed:
			limit = x.rows / 2
			slog.Warn("the texts of a site need much memory; fewer hits are kept in it", "site", x.site, "hits", limit)
		default:
			return err
		}
		x.dictionary = newDictionary()
	}
}

// roughHash is quick, but someone could make two texts for which it is the same.
var roughHash = func(cols string) string { return "hash(" + cols + ")" }

// exactHash begins each text with a secret of this one build, so that nobody can
// look for two such texts beforehand. Without it, anyone could take two of the
// known texts with the same MD5, and no index could be built.
func exactHash() func(cols string) string {
	begin := "md5('" + crand.Text() + "' || "
	return func(cols string) string {
		return "md5_number_lower(" + begin + strings.ReplaceAll(cols, ", ", ") || "+begin) + "))"
	}
}

// read fills the index from the database.
func (x *siteIndex) read(ctx context.Context, conn *sql.Conn, tx *sql.Tx, limit int) error {
	x.from, x.liveFrom = math.MinInt64, startOfLive(time.Now())
	var live int
	err := tx.QueryRowContext(ctx, `select count(*) from events where site = ? and epoch_us(ts) >= ?`, x.site, x.liveFrom).Scan(&live)
	if err != nil {
		return err
	}
	if live > x.maxLive {
		limit = min(limit, x.maxLive)
	}
	if x.rows > limit {
		err := tx.QueryRowContext(ctx, `select epoch_us(min(ts)) from (select ts from events where site = ? order by ts desc limit ?)`, x.site, limit).Scan(&x.from)
		if err != nil {
			return err
		}
		x.rows = limit
	}
	in := `site = ? and epoch_us(ts) >= ?`

	hash := roughHash
	if x.exact {
		hash = exactHash()
	}
	// Texts first, each combination once, then the hits with hashes of them.
	texts := func(cols string, n int, add func(v []string) int32) (map[uint64]int32, error) {
		// DuckDB makes the whole answer before the first row, and does not count
		// it to its own limit. A text can be in many combinations. Besides its
		// letters, each text takes 16 bytes, and the hash 8.
		bytes := `strlen(` + strings.ReplaceAll(cols, ", ", `) + strlen(`) + `) + ` + strconv.Itoa(16*n+8)
		heavy := func(from string, args ...any) error {
			var size int
			err := tx.QueryRowContext(ctx, `select coalesce(sum(size), 0)::bigint from (`+from+`)`, args...).Scan(&size)
			if err == nil && size > 2*x.maxTexts {
				return errHeavy
			}
			return err
		}
		// Looked at before the table is made too: texts that do not fit into
		// DuckDB's memory would end the transaction, and with it the build.
		err := heavy(`select any_value(`+bytes+`) as size from events where `+in+` group by hash(`+cols+`)`, x.site, x.from)
		if err != nil {
			return nil, err
		}
		_, err = tx.ExecContext(ctx, `create or replace temp table texts as select distinct `+cols+` from events where `+in, x.site, x.from)
		if err != nil {
			return nil, err
		}
		if err := heavy(`select ` + bytes + ` as size from texts`); err != nil {
			return nil, err
		}
		rows, err := tx.QueryContext(ctx, `select `+hash(cols)+`::ubigint, `+cols+` from texts`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		ids, v := map[uint64]int32{}, make([]string, n)
		var h uint64
		dest := []any{&h}
		for i := range v {
			dest = append(dest, &v[i])
		}
		for rows.Next() {
			if err := rows.Scan(dest...); err != nil {
				return nil, err
			}
			if _, taken := ids[h]; taken {
				return nil, errCollision
			}
			if ids[h] = add(v); x.weight() > x.maxTexts {
				return nil, errHeavy
			}
		}
		return ids, rows.Err()
	}
	const pageCols, originCols, eventCols = "path, title, fields", "ref, source, campaign", "name, detail"
	const profileCols = "country, lang, browser, os, device, region, browser_version, os_version"
	pages, err := texts(pageCols, 3, func(v []string) int32 { return x.pageOf(v[0], v[1], v[2]) })
	if err != nil {
		return err
	}
	origins, err := texts(originCols, 3, func(v []string) int32 { return x.originOf(v[0], v[1], v[2]) })
	if err != nil {
		return err
	}
	events, err := texts(eventCols, 2, func(v []string) int32 { return x.eventOf(v[0], v[1]) })
	if err != nil {
		return err
	}
	profiles, err := texts(profileCols, 8, func(v []string) int32 { return x.profileOf([8]string(v)) })
	if err != nil {
		return err
	}

	// Join each hit with what was measured once, for all parts. The table is gone
	// when the transaction ends.
	parts := x.rows/segmentRows + 1
	_, err = tx.ExecContext(ctx, `
		create temp table reading as
		with e as (
			select epoch_us(ts) as ts, rowid as seq, visitor, case when view_id = '' then 0 else md5_number_lower(view_id) end as view,
				`+hash(pageCols)+` as page, `+hash(originCols)+` as origin, `+hash(eventCols)+` as event, `+hash(profileCols)+` as profile
			from events where `+in+`
		), g as (
			select md5_number_lower(view_id) as view, max(seconds) as seconds, max(scroll) as scroll
			from engagement where site = ? group by 1
		), p as (
			select md5_number_lower(view_id) as view, max(lcp) as lcp, max(inp) as inp, max(cls) as cls, max(ttfb) as ttfb, max(load) as load, 1 as measured
			from speed where site = ? group by 1
		)
		select ts::bigint as ts, seq::bigint as seq, visitor::bigint as visitor, e.view::ubigint as view,
			page::ubigint as page, origin::ubigint as origin, event::ubigint as event, profile::ubigint as profile,
			coalesce(seconds, -1)::integer as seconds, coalesce(scroll, -1)::integer as scroll, coalesce(measured, 0)::integer as measured,
			coalesce(lcp, -1)::integer as lcp, coalesce(inp, -1)::integer as inp, coalesce(cls, -1)::integer as cls,
			coalesce(ttfb, -1)::integer as ttfb, coalesce(load, -1)::integer as load, abs(visitor % ?)::integer as part
		from e left join g on e.view = g.view left join p on e.view = p.view`, x.site, x.from, x.site, x.site, parts)
	if err != nil {
		return err
	}
	for part := range parts {
		// Whole visitors, so that each segment can be counted on its own.
		hits := make([]indexHit, 0, x.rows/parts+x.rows/parts/8)
		err := eachChunk(ctx, conn, `select * exclude (part) from reading where part = `+strconv.Itoa(part), func(c chunk) error {
			ts, seq, visitor, view := column[int64](c, 0), column[int64](c, 1), column[int64](c, 2), column[uint64](c, 3)
			page, origin, event, profile := column[uint64](c, 4), column[uint64](c, 5), column[uint64](c, 6), column[uint64](c, 7)
			seconds, scroll, measured := column[int32](c, 8), column[int32](c, 9), column[int32](c, 10)
			var speed [len(speeds{})][]int32
			for i := range speed {
				speed[i] = column[int32](c, 11+i)
			}
			paces := make([]speeds, 0, c.rows)
			for i := range c.rows {
				h := indexHit{ts: ts[i], seq: seq[i], visitor: visitor[i], view: view[i],
					page: pages[page[i]], origin: origins[origin[i]], event: events[event[i]], profile: profiles[profile[i]],
					seconds: seconds[i], scroll: scroll[i]}
				if measured[i] != 0 {
					paces = append(paces, speeds{speed[0][i], speed[1][i], speed[2][i], speed[3][i], speed[4][i]})
					h.speed = &paces[len(paces)-1]
				}
				hits = append(hits, h)
			}
			return nil
		})
		if err != nil {
			return err
		}
		x.seal(hits)
	}

	// Measurements can be saved just before their view.
	return x.readEarly(ctx, tx)
}

// The addresses and titles of views from before the index, or an even share of them.
var olderViews = ` from (select path, title from events
	where site = ? and name = '' and ts < ? and hash(?, path, title) % ? = 0 group by path, title)`

// readOlder reads all of them, if there is room, because a search finds a page by
// any title it had. Without them the index is as good for everything else. Hits
// saved since the index was read do not matter: they wait in its queue, and any
// other change ends the build.
func (x *siteIndex) readOlder(ctx context.Context, conn *sql.Conn) error {
	room, before := min(x.maxTexts-x.weight(), x.maxTexts/olderShare), time.UnixMicro(x.from).UTC()
	// Strangers may have sent far more titles than there is room for. A share of
	// them tells, without DuckDB copying them all; it hangs on a secret number, so
	// nobody can keep theirs out. Then all are counted, because the rows of an
	// answer are not part of DuckDB's own limit.
	secret, n, bytes := rand.Int64(), 0, 0
	for _, share := range []int{64, 1} {
		err := conn.QueryRowContext(ctx, `select count(*), coalesce(sum(strlen(path) + 1 + strlen(title) + ?), 0)::bigint`+olderViews,
			olderSize, x.site, before, secret, share).Scan(&n, &bytes)
		if err != nil {
			return err
		}
		if share > 1 {
			bytes *= share / 2 // A share is not exact, so it may promise twice the room.
		}
		if bytes > room {
			slog.Warn("a site had too many titles to keep them in memory; searches of it stay slow", "site", x.site, "titles", n*share)
			return nil
		}
	}
	rows, err := conn.QueryContext(ctx, `select path || ' ' || title, strlen(path)::integer`+olderViews, x.site, before, secret, 1)
	if err != nil {
		return err
	}
	defer rows.Close()
	older := make([]olderPage, 0, n)
	for rows.Next() {
		var p olderPage
		if err := rows.Scan(&p.text, &p.path); err != nil {
			return err
		}
		older = append(older, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	x.older, x.olderBytes = older, bytes
	return nil
}

func (x *siteIndex) readEarly(ctx context.Context, tx *sql.Tx) error {
	recent := time.Now().UTC().Add(-time.Hour)
	for _, table := range measurements {
		cols := map[string]string{"engagement": "seconds, scroll", "speed": "lcp, inp, cls, ttfb, load"}[table]
		rows, err := tx.QueryContext(ctx, `select ts, site, view_id, `+cols+` from `+table+` where site = ? and ts >= ?
			and view_id not in (select view_id from events where site = ? and ts >= ? and name = '') limit `+strconv.Itoa(maxEarly), x.site, recent, x.site, recent.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		n := 3 + strings.Count(cols, ",") + 1
		for rows.Next() {
			row, vals, dest := make([]driver.Value, n), make([]any, n), make([]any, n)
			for i := range vals {
				dest[i] = &vals[i]
			}
			if err := rows.Scan(dest...); err != nil {
				rows.Close()
				return err
			}
			for i, v := range vals { // Scan takes no null into a driver.Value.
				row[i] = v
			}
			key, m := measurementOf(table, row)
			keep(x.early, key, m)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()
	}
	return nil
}

// seal adds hits: of visitors who were here since liveFrom to live, where more
// may follow, and all others to a finished segment.
func (x *siteIndex) seal(hits []indexHit) {
	here := map[int64]bool{}
	for _, h := range hits {
		if h.ts >= x.liveFrom {
			here[h.visitor] = true
		}
	}
	var done []indexHit
	if len(here) == 0 {
		done = hits
	} else {
		done = make([]indexHit, 0, len(hits))
		for _, h := range hits {
			if here[h.visitor] {
				if h.speed != nil {
					h.speed = new(*h.speed) // Not to keep all others that read put beside it.
				}
				x.live = append(x.live, h)
			} else {
				done = append(done, h)
			}
		}
	}
	if len(done) > 0 {
		x.segments = append(x.segments, newSegment(done))
	}
	x.liveSeg = nil
}

func measurementOf(table string, row []driver.Value) (uint64, measurement) {
	m := measurement{absent, absent, nil}
	num := func(v driver.Value) int32 {
		if n, ok := v.(int32); ok {
			return n
		}
		return absent
	}
	if table == "speed" {
		m.speed = &speeds{num(row[3]), num(row[4]), num(row[5]), num(row[6]), num(row[7])}
	} else {
		m.seconds, m.scroll = num(row[3]), num(row[4])
	}
	return viewKey(row[2].(string)), m
}

// with returns the highest values of both.
func (m measurement) with(o measurement) measurement {
	m.seconds, m.scroll = max(m.seconds, o.seconds), max(m.scroll, o.scroll)
	if m.speed == nil {
		m.speed = o.speed
	} else if o.speed != nil {
		both := *m.speed
		both.merge(*o.speed)
		m.speed = &both
	}
	return m
}

// keep adds a measurement to those of its view.
func keep(all map[uint64]measurement, view uint64, m measurement) {
	if old, ok := all[view]; ok {
		m = m.with(old)
	}
	all[view] = m
}

// measurable tells views apart from events, which have the id of the page they
// happened on.
func (h *indexHit) measurable() bool { return h.view != 0 && h.event == 0 }

func (h *indexHit) measure(m measurement) {
	m = m.with(measurement{h.seconds, h.scroll, h.speed})
	h.seconds, h.scroll, h.speed = m.seconds, m.scroll, m.speed
}

// catchUp adds what is queued. It returns false if the index is stale.
func (x *siteIndex) catchUp() bool {
	x.queueMu.Lock()
	idle := len(x.queue) == 0 && !x.stale
	x.queueMu.Unlock()
	today := startOfLive(time.Now())
	x.mu.RLock()
	idle = idle && x.liveSeg != nil && x.liveFrom == today
	x.mu.RUnlock()
	if idle {
		return true
	}

	x.mu.Lock()
	defer x.mu.Unlock()
	x.queueMu.Lock()
	queue := x.queue
	x.queue, x.queued = nil, 0
	stale := x.stale
	x.queueMu.Unlock()
	if stale {
		return false
	}
	if x.liveFrom < today { // A day passed.
		live := x.live
		x.liveFrom, x.live, x.liveView = today, nil, nil
		x.seal(live)
		clear(x.early)
	}
	if x.liveView == nil {
		x.liveView = make(map[uint64]int, len(x.live))
		for i, h := range x.live {
			if h.measurable() {
				x.liveView[h.view] = i
			}
		}
	}
	// Measurements of views that are not in live are looked for in one pass.
	late := map[uint64]measurement{}
	for _, q := range queue {
		if q.table != "events" {
			key, m := measurementOf(q.table, q.row)
			if i, ok := x.liveView[key]; ok {
				x.live[i].measure(m)
			} else {
				keep(late, key, m)
			}
			continue
		}
		h := x.hitOf(q.row)
		if h.ts < x.liveFrom {
			stale = true // Its visitor may be in a finished segment.
			break
		}
		for _, from := range []map[uint64]measurement{late, x.early} {
			if m, ok := from[h.view]; ok && h.measurable() {
				h.measure(m)
				delete(from, h.view)
			}
		}
		h.seq = math.MaxInt64 - maxIndexed*100 + int64(x.rows) // After all from the database.
		if h.measurable() {
			x.liveView[h.view] = len(x.live)
		}
		x.live = append(x.live, h)
		x.rows++
	}
	x.measureLate(late)
	if len(queue) > 0 || x.liveSeg == nil { // Also if stale: another view may be about to count.
		x.liveSeg = newSegment(x.live)
	}
	if stale {
		x.queueMu.Lock()
		x.stale = true
		x.queueMu.Unlock()
	}
	return !stale
}

func (x *siteIndex) hitOf(row []driver.Value) indexHit {
	t := func(i int) string { return row[i].(string) } // The order of Event.row.
	return indexHit{ts: row[0].(time.Time).UnixMicro(), visitor: row[3].(int64), view: viewKey(t(4)),
		event: x.eventOf(t(2), t(19)), page: x.pageOf(t(5), t(6), t(20)), origin: x.originOf(t(7), t(8), t(9)),
		profile: x.profileOf([8]string{t(13), t(14), t(10), t(11), t(12), t(16), t(17), t(18)}), seconds: absent, scroll: absent}
}

// measureLate finds the views that were opened before liveFrom, or not yet.
func (x *siteIndex) measureLate(late map[uint64]measurement) {
	if len(late) == 0 {
		return
	}
	var maybe [1 << 10]uint64 // Tells nearly all other views apart, quickly.
	for k := range late {
		maybe[k>>6&1023] |= 1 << (k & 63)
	}
	for _, g := range x.segments {
		for i, k := range g.view {
			if maybe[k>>6&1023]&(1<<(k&63)) == 0 || g.event[i] != 0 {
				continue
			}
			m, ok := late[k]
			if !ok {
				continue
			}
			delete(late, k)
			g.seconds[i], g.scroll[i] = max(g.seconds[i], m.seconds), max(g.scroll[i], int8(m.scroll))
			if m.speed == nil {
				continue
			}
			if g.speed[i] == absent {
				g.speed[i] = int32(len(g.speeds))
				g.speeds = append(g.speeds, *m.speed)
			} else {
				g.speeds[g.speed[i]].merge(*m.speed)
			}
		}
	}
	for k, m := range late {
		if len(x.early) < maxEarly {
			keep(x.early, k, m)
		}
	}
}

// covers tells whether the index has all hits a query needs.
func (x *siteIndex) covers(q Query) bool {
	return x.from == math.MinInt64 || q.PrevStart.UnixMicro() >= x.from && (q.Search == "" || x.older != nil) // Titles of any time count.
}

// Warm builds the indexes before anyone asks, one after another. Someone may
// have asked for one meanwhile; it is not built again.
func (s *Store) Warm(ctx context.Context, sites []string) {
	for _, site := range sites {
		slot := s.index.slotOf(site)
		if slot == nil {
			return
		}
		s.index.feed.Lock()
		ready := slot.index != nil
		s.index.feed.Unlock()
		if ready {
			continue
		}
		if done := s.build(site, slot); done != nil {
			select {
			case <-done:
			case <-ctx.Done():
				return
			}
		}
	}
}

// Without a viewer, new hits wait no longer than this.
const catchUpEvery = 10 * time.Minute

// keepReady does what viewers do, until ctx ends: it adds the hits that wait, and
// builds what is stale, worn or gone, one after another. So the first view after
// quiet days is as fast as any other. Warm does the first builds.
func (s *Store) keepReady(ctx context.Context, sites []string) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(catchUpEvery):
		}
		for _, site := range sites {
			slot := s.index.slotOf(site)
			if slot == nil {
				return
			}
			if x := s.index.caughtUp(slot); x != nil && !s.index.worn(x) {
				continue
			}
			if done := s.build(site, slot); done != nil {
				select {
				case <-done:
				case <-ctx.Done():
					return
				}
			}
		}
	}
}

// channelOf is channelSQL for one source.
func channelOf(source string) string {
	if source == "" {
		return ""
	}
	low := strings.ToLower(source)
	for _, c := range channels {
		if slices.Contains(c.sources, low) || slices.ContainsFunc(c.parts, func(p string) bool { return strings.Contains(low, p) }) {
			return c.name
		}
	}
	if strings.Contains(source, ".") {
		return otherSites
	}
	return campaigns
}

// matches is Goal.match for one text.
func (g Goal) matches(text string) bool {
	parts := strings.Split(g.Pattern, "*")
	if len(parts) == 1 {
		return text == g.Pattern
	}
	rest, ok := strings.CutPrefix(text, parts[0])
	if !ok {
		return false
	}
	for _, p := range parts[1 : len(parts)-1] {
		if _, rest, ok = strings.Cut(rest, p); !ok {
			return false
		}
	}
	return strings.HasSuffix(rest, parts[len(parts)-1])
}
