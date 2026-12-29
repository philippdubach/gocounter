package app

import (
	"cmp"
	"context"
	"errors"
	"math"
	"math/bits"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Counting a dashboard view in the index. Every number means the same as in
// stats.go; TestIndexAgrees compares them.

const (
	cur = iota
	prev
	won // In the current period, of visitors who reached the open goal.
)

// group counts the values of one breakdown. A value keeps its last visitor
// beside its three counts, so counting one value touches one cache line.
type group struct {
	values []groupValue
	reads  []groupRead // Of measured views in the current period; nil if not asked.
}

type groupValue struct {
	seen     int32
	visitors [3]int32 // By cur, prev and won.
}

type groupRead struct {
	seconds  spread
	finished int32
}

func newGroup(n int, reading bool) *group {
	g := &group{values: make([]groupValue, n)}
	if reading {
		g.reads = make([]groupRead, n)
	}
	return g
}

func (g *group) count(v int32, visitor int32, period int, hasWon bool) {
	c := &g.values[v]
	if c.seen == visitor {
		return
	}
	c.seen = visitor
	c.visitors[period]++
	if hasWon {
		c.visitors[won]++
	}
}

// countOnce counts a value that a visitor has only once, such as where they came from.
func (g *group) countOnce(v int32, period int, hasWon bool) {
	c := &g.values[v]
	c.visitors[period]++
	if hasWon {
		c.visitors[won]++
	}
}

// readHit is inlined by hand at the hot call sites: the slow path makes the
// compiler refuse to inline it on its own.
func (t *tally) readHitSlow(g *group, v, seconds, finished int32) {
	r := &g.reads[v]
	r.seconds.addSlow(seconds, &t.grown)
	r.finished += finished
}

func addTo(to, from []int32) {
	for i, n := range from {
		to[i] += n
	}
}

func (g *group) add(o *group) {
	for i := range g.values {
		a, b := &g.values[i], &o.values[i]
		a.visitors[0] += b.visitors[0]
		a.visitors[1] += b.visitors[1]
		a.visitors[2] += b.visitors[2]
	}
	for i := range o.reads {
		a, b := &g.reads[i], &o.reads[i]
		a.finished += b.finished
		a.seconds.merge(&b.seconds)
	}
}

// sums are what Totals is made from.
type sums struct {
	visitors, views, left, could int // could: visitors who could have left after one page.
	seconds                      spread
	finished                     int
}

func (a *sums) add(b *sums) {
	a.visitors, a.views, a.left, a.could, a.finished = a.visitors+b.visitors, a.views+b.views, a.left+b.left, a.could+b.could, a.finished+b.finished
	a.seconds.merge(&b.seconds)
}

func (a *sums) totals() Totals {
	return Totals{Visitors: a.visitors, Views: a.views, Bounce: ratio(a.left, a.could),
		Seconds: a.seconds.quantile(0.5), Finished: ratio(a.finished, a.seconds.n)}
}

func ratio(a, b int) *float64 {
	if b == 0 {
		return nil
	}
	return new(float64(a) / float64(b))
}

// scan is one query, prepared: what each number in the index means for it.
type scan struct {
	x          *siteIndex
	from, to   [2]int64 // Of the periods cur and prev.
	starts     []int64  // Of the chart's points.
	quarter    int64    // Where the first quarter hour begins.
	quarters   int
	byPage     bool
	byDetail   bool
	facets     []int // Positions in profileNames.
	goals      []Goal
	open       int      // Position in goals, or -1.
	goalBit    uint32   // Of the open goal in the masks below; zero without one.
	goalPaths  []uint32 // Goal bits per path.
	goalEvents []uint32 // Goal bits per event name.

	// Which values pass the filters; nil if all do.
	paths, pages, origins, events, profiles []bool // Of a hit.
	visits                                  []bool // Origins a visit may begin with.
	entry                                   int32  // Path, or any if negative.
	unfiltered                              bool
}

// The goal masks have one bit per goal, so there can be at most 32.
var _ [32 - maxGoals]struct{}

// tally is what one worker counted.
type tally struct {
	visitor   int32
	grown     int // Bytes that the numbers for medians took.
	totals    [2]sums
	points    []sums
	converted []int32 // By point.
	hours     []int32 // Views by quarter hour.
	depth     [21]int

	page, ref, event, detail, entry, channel, source, campaign *group
	pair                                                       *group // Of fields.
	pageViews                                                  []int32
	pageLCP                                                    []samples
	title                                                      []int32 // By path, with its time.
	titleAt                                                    []int64
	// Nearly all visitors have one profile. They are counted by it, and only the
	// others in facets.
	profile *group
	facets  []*group

	pace  [2][len(speeds{})]spread
	paced [2]int
	goals [][2]int
}

func (c *scan) newTally() *tally {
	x := c.x
	n := len(x.paths.text)
	t := &tally{points: make([]sums, len(c.starts)), converted: make([]int32, len(c.starts)), hours: make([]int32, c.quarters),
		page: newGroup(n, true), ref: newGroup(len(x.refs.text), false), event: newGroup(len(x.names.text), false),
		entry: newGroup(n, false), channel: newGroup(len(x.channels.text), true), source: newGroup(len(x.sources.text), true),
		campaign: newGroup(len(x.campaigns.text), true), pair: newGroup(len(x.pairs.text), true), profile: newGroup(len(x.profiles.list), false),
		pageViews: make([]int32, n), pageLCP: make([]samples, n), title: make([]int32, n), titleAt: make([]int64, n), goals: make([][2]int, len(c.goals))}
	if c.byDetail {
		t.detail = newGroup(len(x.details.text), false)
	}
	for _, f := range c.facets {
		t.facets = append(t.facets, newGroup(len(x.facets[f].text), false))
	}
	for i := range t.titleAt {
		t.titleAt[i] = math.MinInt64
	}
	return t
}

// What the workers of one view may use together, in bytes.
const maxTallies = 256 << 20

// Views that need more than this for one tally are counted one after another.
const largeTally = 32 << 20

// What the numbers for the medians of one view may take, in bytes. How much that
// is shows only while counting. A view that needs more than the first starts again
// when no other such view is counted; one that needs more than the second is left
// to SQL, whose memory DuckDB limits. Of five million ordinary hits, they take about 20 MB.
var midNumbers, maxNumbers = 64 << 20, 256 << 20

var errNumbers = errors.New("too many numbers for medians")

var countLarge = make(chan struct{}, 1)

// tallySize is about how many bytes a tally takes. It has a place for every
// text of the site, which strangers can make many.
func (x *siteIndex) tallySize() int {
	const value, read = 16, 104 // Bytes of groupValue and groupRead.
	n := (3*value + read + 48) * len(x.paths.text)
	for _, w := range []*words{x.sources, x.campaigns, x.channels, x.pairs} {
		n += (value + read) * len(w.text)
	}
	n += value * (len(x.refs.text) + len(x.names.text) + len(x.details.text) + len(x.profiles.list))
	for _, w := range x.facets {
		n += value * len(w.text)
	}
	return n
}

func (t *tally) groups() []*group {
	list := append([]*group{t.page, t.ref, t.event, t.entry, t.channel, t.source, t.campaign, t.pair, t.profile}, t.facets...)
	if t.detail != nil {
		list = append(list, t.detail)
	}
	return list
}

func (t *tally) add(o *tally) {
	for p := range t.totals {
		t.totals[p].add(&o.totals[p])
		t.paced[p] += o.paced[p]
		for i := range t.pace[p] {
			t.pace[p][i].merge(&o.pace[p][i])
		}
	}
	for i := range t.points {
		t.points[i].add(&o.points[i])
	}
	addTo(t.converted, o.converted)
	addTo(t.hours, o.hours)
	addTo(t.pageViews, o.pageViews)
	for i := range t.depth {
		t.depth[i] += o.depth[i]
	}
	other := o.groups()
	for i, g := range t.groups() {
		g.add(other[i])
	}
	for i := range t.pageLCP {
		t.pageLCP[i].merge(&o.pageLCP[i])
		if o.titleAt[i] > t.titleAt[i] {
			t.title[i], t.titleAt[i] = o.title[i], o.titleAt[i]
		}
	}
	for i := range t.goals {
		t.goals[i][cur] += o.goals[i][cur]
		t.goals[i][prev] += o.goals[i][prev]
	}
}

// visit counts the hits from i to j, all of one visitor in one period.
func (c *scan) visit(t *tally, g *segment, i, j int32, period int) {
	x := c.x
	entry := int32(0)
	gotEntry := false
	var goalsFound uint32
	var openAt int64
	openFirst := false
	for k := i; k < j; k++ {
		if event := g.event[k]; event != 0 {
			if c.goalEvents != nil {
				missing := c.goalEvents[x.events.list[event].name] &^ goalsFound
				if missing != 0 {
					goalsFound |= missing
					if period == cur && !openFirst && missing&c.goalBit != 0 {
						openFirst, openAt = true, g.ts[k]
					}
				}
			}
			continue
		}
		page := x.pages.list[g.page[k]]
		if !gotEntry && g.view[k] != 0 {
			entry, gotEntry = page.path, true
		}
		if page.title != 0 && g.ts[k] > t.titleAt[page.path] {
			t.title[page.path], t.titleAt[page.path] = page.title, g.ts[k]
		}
		if c.goalPaths != nil {
			missing := c.goalPaths[page.path] &^ goalsFound
			if missing != 0 {
				goalsFound |= missing
				if period == cur && !openFirst && missing&c.goalBit != 0 {
					openFirst, openAt = true, g.ts[k]
				}
			}
		}
	}
	origin := g.origin[i]
	if c.visits != nil && !c.visits[origin] || c.entry >= 0 && entry != c.entry {
		return
	}
	hasWon := period == cur && goalsFound&c.goalBit != 0
	unfiltered := c.unfiltered
	began := x.origins.list[origin]
	total := &t.totals[period]
	only := j-i == 1
	me := int32(t.visitor) + 1
	profile := int32(0)
	mixed, passed := false, false
	point, pointCould, could := -1, false, false
	for k := i; k < j; k++ {
		pageIdx := g.page[k]
		if !unfiltered {
			if c.paths != nil && !c.paths[x.pages.list[pageIdx].path] ||
				c.pages != nil && !c.pages[pageIdx] ||
				c.origins != nil && !c.origins[g.origin[k]] ||
				c.events != nil && !c.events[g.event[k]] ||
				c.profiles != nil && !c.profiles[g.profile[k]] {
				continue
			}
		}
		if !passed {
			passed = true
			t.visitor++
			if goalsFound != 0 {
				for m := goalsFound; m != 0; m &= m - 1 {
					t.goals[bits.TrailingZeros32(m)][period]++
				}
				if hasWon {
					t.converted[c.pointOf(openAt)]++
				}
			}
			t.entry.countOnce(entry, period, hasWon)
			t.channel.countOnce(began.channel, period, hasWon)
			t.source.countOnce(began.source, period, hasWon)
			t.campaign.countOnce(began.campaign, period, hasWon)
			total.visitors++
			profile = g.profile[k]
		} else if !mixed && g.profile[k] != profile {
			mixed = true
		}
		where, event := x.origins.list[g.origin[k]], g.event[k]
		isView := event == 0
		t.ref.count(where.ref, me, period, hasWon)
		var at *sums
		if period == cur {
			if point < 0 || point+1 < len(c.starts) && g.ts[k] >= c.starts[point+1] {
				point, pointCould = c.pointOf(g.ts[k]), false
				t.points[point].visitors++
			}
			at = &t.points[point]
		}
		if g.view[k] != 0 {
			if !could {
				could = true
				total.could++
				if only {
					total.left++
				}
			}
			if at != nil && !pointCould {
				pointCould = true
				at.could++
				if only {
					at.left++
				}
			}
		}
		page := &x.pages.list[pageIdx]
		pairs := x.pairsOf[page.fields]
		switch len(pairs) {
		case 0:
		case 1:
			t.pair.count(pairs[0], me, period, hasWon)
		case 2:
			t.pair.count(pairs[0], me, period, hasWon)
			t.pair.count(pairs[1], me, period, hasWon)
		default:
			for _, pair := range pairs {
				t.pair.count(pair, me, period, hasWon)
			}
		}
		if !isView {
			e := x.events.list[event]
			t.event.count(e.name, me, period, hasWon)
			if t.detail != nil {
				t.detail.count(e.detail, me, period, hasWon)
			}
			continue
		}
		path := page.path
		t.page.count(path, me, period, hasWon)
		total.views++
		seconds, scroll := g.seconds[k], g.scroll[k]
		// As finishedSQL, without a branch that a random finished flag would mispredict.
		finished := int32(1) &^ ((int32(scroll)-90)>>31 | (seconds-10)>>31)
		if seconds != absent {
			total.seconds.add(seconds, &t.grown)
			total.finished += int(finished)
		}
		speed := g.speed[k]
		if speed != absent {
			t.paced[period]++
			pace := &t.pace[period]
			speedValues := &g.speeds[speed]
			if v := speedValues[0]; v != absent {
				pace[0].add(v, &t.grown)
			}
			if v := speedValues[1]; v != absent {
				pace[1].add(v, &t.grown)
			}
			if v := speedValues[2]; v != absent {
				pace[2].add(v, &t.grown)
			}
			if v := speedValues[3]; v != absent {
				pace[3].add(v, &t.grown)
			}
			if v := speedValues[4]; v != absent {
				pace[4].add(v, &t.grown)
			}
		}
		if at == nil {
			continue
		}
		at.views++
		t.pageViews[path]++
		if c.quarters > 0 {
			t.hours[(g.ts[k]-c.quarter)/quarterHour]++
		}
		if speed != absent {
			if lcp := g.speeds[speed][0]; lcp != absent {
				t.pageLCP[path].add(lcp, &t.grown)
			}
		}
		if seconds != absent {
			at.seconds.add(seconds, &t.grown)
			at.finished += int(finished)
			{
				r := &t.page.reads[path]
				r.seconds.n++
				if uint32(seconds) < uint32(len(r.seconds.counts)) {
					r.seconds.counts[seconds]++
					r.finished += finished
				} else {
					t.readHitSlow(t.page, path, seconds, finished)
				}
			}
			{
				r := &t.channel.reads[began.channel]
				r.seconds.n++
				if uint32(seconds) < uint32(len(r.seconds.counts)) {
					r.seconds.counts[seconds]++
					r.finished += finished
				} else {
					t.readHitSlow(t.channel, began.channel, seconds, finished)
				}
			}
			{
				r := &t.source.reads[began.source]
				r.seconds.n++
				if uint32(seconds) < uint32(len(r.seconds.counts)) {
					r.seconds.counts[seconds]++
					r.finished += finished
				} else {
					t.readHitSlow(t.source, began.source, seconds, finished)
				}
			}
			{
				r := &t.campaign.reads[began.campaign]
				r.seconds.n++
				if uint32(seconds) < uint32(len(r.seconds.counts)) {
					r.seconds.counts[seconds]++
					r.finished += finished
				} else {
					t.readHitSlow(t.campaign, began.campaign, seconds, finished)
				}
			}
			switch len(pairs) {
			case 0:
			case 1:
				pair := pairs[0]
				r := &t.pair.reads[pair]
				r.seconds.n++
				if uint32(seconds) < uint32(len(r.seconds.counts)) {
					r.seconds.counts[seconds]++
					r.finished += finished
				} else {
					t.readHitSlow(t.pair, pair, seconds, finished)
				}
			case 2:
				pair := pairs[0]
				r := &t.pair.reads[pair]
				r.seconds.n++
				if uint32(seconds) < uint32(len(r.seconds.counts)) {
					r.seconds.counts[seconds]++
					r.finished += finished
				} else {
					t.readHitSlow(t.pair, pair, seconds, finished)
				}
				pair = pairs[1]
				r = &t.pair.reads[pair]
				r.seconds.n++
				if uint32(seconds) < uint32(len(r.seconds.counts)) {
					r.seconds.counts[seconds]++
					r.finished += finished
				} else {
					t.readHitSlow(t.pair, pair, seconds, finished)
				}
			default:
				for _, pair := range pairs {
					r := &t.pair.reads[pair]
					r.seconds.n++
					if uint32(seconds) < uint32(len(r.seconds.counts)) {
						r.seconds.counts[seconds]++
						r.finished += finished
					} else {
						t.readHitSlow(t.pair, pair, seconds, finished)
					}
				}
			}
			if c.byPage {
				t.depth[scroll/5]++
			}
		}
	}
	if !passed {
		return
	}
	if !mixed {
		t.profile.countOnce(profile, period, hasWon)
		return
	}
	for k := i; k < j; k++ {
		if !unfiltered {
			if c.paths != nil && !c.paths[x.pages.list[g.page[k]].path] ||
				c.pages != nil && !c.pages[g.page[k]] ||
				c.origins != nil && !c.origins[g.origin[k]] ||
				c.events != nil && !c.events[g.event[k]] ||
				c.profiles != nil && !c.profiles[g.profile[k]] {
				continue
			}
		}
		values := x.profiles.list[g.profile[k]]
		for n, f := range c.facets {
			t.facets[n].count(values[f], me, period, hasWon)
		}
	}
}

const quarterHour = 900_000_000

func (c *scan) pointOf(ts int64) int {
	return sort.Search(len(c.starts), func(i int) bool { return c.starts[i] > ts }) - 1
}

// prepare turns the filters into tables of which numbers pass. The caller holds
// x.mu until the end.
func (x *siteIndex) prepare(q Query, goals []Goal, open string) *scan {
	c := &scan{x: x, goals: goals, open: -1, entry: -1,
		from: [2]int64{q.Start.UnixMicro(), q.PrevStart.UnixMicro()}, to: [2]int64{q.End.UnixMicro(), q.PrevEnd.UnixMicro()}}
	_, starts := q.Buckets()
	for _, t := range starts {
		c.starts = append(c.starts, t.UnixMicro())
	}
	c.quarter = c.from[cur] / quarterHour * quarterHour
	if q.hasHours() {
		c.quarters = int((c.to[cur]-c.quarter)/quarterHour) + 1
	}
	_, c.byPage = q.Filters["page"]
	_, c.byDetail = q.Filters["event"]

	pass := func(table *[]bool, n int, ok func(i int) bool) {
		if *table == nil {
			*table = make([]bool, n)
			for i := range *table {
				(*table)[i] = true
			}
		}
		for i := range *table {
			(*table)[i] = (*table)[i] && ok(i)
		}
	}
	id := func(w *words, value string) int32 {
		if id, ok := w.id[value]; ok {
			return id
		}
		return math.MaxInt32 // No hit has it.
	}
	for name, value := range q.Filters {
		if pair, ok := filteredPair(name, value); ok {
			v := id(x.pairs, pair)
			pass(&c.pages, len(x.pages.list), func(i int) bool { return slices.Contains(x.pairsOf[x.pages.list[i].fields], v) })
			continue
		}
		switch name {
		case "page":
			v := id(x.paths, value)
			pass(&c.paths, len(x.paths.text), func(i int) bool { return int32(i) == v })
		case "ref":
			v := id(x.refs, value)
			pass(&c.origins, len(x.origins.list), func(i int) bool { return x.origins.list[i].ref == v })
		case "event":
			v := id(x.names, value)
			pass(&c.events, len(x.events.list), func(i int) bool { return x.events.list[i].name == v })
		case "detail":
			v := id(x.details, value)
			pass(&c.events, len(x.events.list), func(i int) bool { return x.events.list[i].detail == v })
		case "channel":
			v := id(x.channels, value)
			pass(&c.visits, len(x.origins.list), func(i int) bool { return x.origins.list[i].channel == v })
		case "source":
			v := id(x.sources, value)
			pass(&c.visits, len(x.origins.list), func(i int) bool { return x.origins.list[i].source == v })
		case "campaign":
			v := id(x.campaigns, value)
			pass(&c.visits, len(x.origins.list), func(i int) bool { return x.origins.list[i].campaign == v })
		case "entry":
			c.entry = id(x.paths, value)
		default:
			f := slices.Index(profileNames[:], name)
			v := id(x.facets[f], value)
			pass(&c.profiles, len(x.profiles.list), func(i int) bool { return x.profiles.list[i][f] == v })
		}
	}
	if q.Search != "" {
		c.searchPages(searchWords(q.Search))
	}
	c.unfiltered = c.paths == nil && c.pages == nil && c.origins == nil && c.events == nil && c.profiles == nil
	for f, name := range profileNames {
		if of, ok := details[name]; ok {
			if _, ok := q.Filters[of]; !ok {
				continue
			}
		}
		c.facets = append(c.facets, f)
	}
	if len(goals) > 0 {
		c.goalPaths = make([]uint32, len(x.paths.text))
		c.goalEvents = make([]uint32, len(x.names.text))
		for n, g := range goals {
			if g.ID == open {
				c.open = n
				c.goalBit = 1 << n
			}
			bit := uint32(1) << n
			if g.Kind == goalEvent {
				for i, text := range x.names.text {
					if g.matches(text) {
						c.goalEvents[i] |= bit
					}
				}
			} else {
				for i, text := range x.paths.text {
					if g.matches(text) {
						c.goalPaths[i] |= bit
					}
				}
			}
		}
	}
	return c
}

// searchPages lets pages pass whose address and one of its titles together
// have every word.
func (c *scan) searchPages(words []string) {
	x := c.x
	hasAll := func(text string) bool {
		text = fold(text)
		return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) })
	}
	match := make([]bool, len(x.pages.list))
	for i, p := range x.pages.list {
		match[i] = hasAll(x.paths.text[p.path] + " " + x.titles.text[p.title])
	}
	found := make([]bool, len(x.paths.text))
	for _, g := range append(slices.Clone(x.segments), x.liveSeg) {
		for i, p := range g.page {
			if match[p] && g.event[i] == 0 { // An event may have a title that no view had.
				found[x.pages.list[p].path] = true
			}
		}
	}
	for _, p := range x.older {
		if id, ok := x.paths.id[p.text[:p.path]]; ok && !found[id] {
			found[id] = hasAll(p.text)
		}
	}
	if c.paths == nil {
		c.paths = found
		return
	}
	for i := range c.paths {
		c.paths[i] = c.paths[i] && found[i]
	}
}

// run counts all visitors, on several processors if there are many. It returns
// errNumbers if the numbers for medians take more bytes than limit.
func (c *scan) run(ctx context.Context, limit int) (*tally, error) {
	type job struct {
		g *segment
		n int
	}
	var jobs []job
	for _, g := range append(slices.Clone(c.x.segments), c.x.liveSeg) {
		for n, b := range g.blocks {
			if b.last >= c.from[prev] && b.first < c.to[cur] {
				jobs = append(jobs, job{g, n})
			}
		}
	}
	tallies := make([]*tally, max(1, min(runtime.GOMAXPROCS(0), len(jobs)/4, maxTallies/c.x.tallySize())))
	var next, grown atomic.Int64
	var wg sync.WaitGroup
	for w := range tallies {
		wg.Go(func() {
			t := c.newTally()
			tallies[w] = t
			told, step := 0, limit/64
			for {
				i := int(next.Add(1)) - 1
				if i >= len(jobs) || ctx.Err() != nil {
					return
				}
				g := jobs[i].g
				first := jobs[i].n * blockSize
				for v := first; v < min(first+blockSize, len(g.start)-1); v++ {
					c.visitor(t, g, g.start[v], g.start[v+1])
					if more := t.grown - told; more > step {
						told += more
						if grown.Add(int64(more)) > int64(limit) {
							next.Store(int64(len(jobs))) // For the others too.
							return
						}
					}
				}
			}
		})
	}
	wg.Wait()
	if grown.Load() > int64(limit) {
		return nil, errNumbers
	}
	for _, t := range tallies[1:] {
		tallies[0].add(t)
	}
	return tallies[0], ctx.Err()
}

// visitor finds the hits of both periods, the earlier one first.
func (c *scan) visitor(t *tally, g *segment, i, end int32) {
	// Most visitors lie wholly in one period; their hits are in time order.
	if g.ts[i] >= c.from[cur] {
		j := i
		for j < end && g.ts[j] < c.to[cur] {
			j++
		}
		if j > i {
			c.visit(t, g, i, j, cur)
		}
		return
	}
	if g.ts[end-1] < c.to[prev] {
		for i < end && g.ts[i] < c.from[prev] {
			i++
		}
		if i < end {
			c.visit(t, g, i, end, prev)
		}
		return
	}
	for i < end && g.ts[i] < c.from[prev] {
		i++
	}
	j := i
	for j < end && g.ts[j] < c.to[prev] {
		j++
	}
	if j > i {
		c.visit(t, g, i, j, prev)
	}
	i = j
	for i < end && g.ts[i] < c.from[cur] {
		i++
	}
	j = i
	for j < end && g.ts[j] < c.to[cur] {
		j++
	}
	if j > i {
		c.visit(t, g, i, j, cur)
	}
}

// stats answers a query. Goals and notes are filled in already.
func (x *siteIndex) stats(ctx context.Context, q Query, st *Stats) error {
	x.mu.RLock()
	size := x.tallySize()
	x.mu.RUnlock()
	if size <= largeTally {
		if err := x.statsWithin(ctx, q, st, midNumbers); !errors.Is(err, errNumbers) {
			return err
		}
	}
	select { // Not while holding x.mu, which new hits wait for.
	case countLarge <- struct{}{}:
		defer func() { <-countLarge }()
	case <-ctx.Done():
		return ctx.Err()
	}
	return x.statsWithin(ctx, q, st, maxNumbers)
}

// statsWithin leaves st as it is if it returns an error.
func (x *siteIndex) statsWithin(ctx context.Context, q Query, st *Stats, limit int) error {
	x.mu.RLock()
	defer x.mu.RUnlock()
	c := x.prepare(q, st.Goals, st.Goal)
	t, err := c.run(ctx, limit)
	if err != nil {
		return err
	}
	for p, n := range c.facets { // Visitors with one profile, counted by it.
		facets := t.facets[p].values
		for i, values := range x.profiles.list {
			from, to := &t.profile.values[i], &facets[values[n]]
			to.visitors[0] += from.visitors[0]
			to.visitors[1] += from.visitors[1]
			to.visitors[2] += from.visitors[2]
		}
	}

	st.HasData = x.rows > 0
	st.Totals, st.Previous = t.totals[cur].totals(), t.totals[prev].totals()
	unit, starts := q.Buckets()
	st.Unit, st.Series = unit, make([]Point, len(starts))
	for i, at := range starts {
		st.Series[i] = Point{at.Format("2006-01-02T15:04:05"), t.points[i].totals(), int(t.converted[i])}
	}
	if c.quarters > 0 {
		st.Hours = hoursOf(q, func(yield func(int64, float64) bool) {
			for i, n := range t.hours {
				if n > 0 && !yield(c.quarter/quarterHour+int64(i), float64(n)) {
					return
				}
			}
		})
	}
	for p, to := range []*Pace{cur: &st.Pace, prev: &st.PrevPace} {
		of := &t.pace[p]
		*to = Pace{Views: t.paced[p], LCP: of[0].quantile(0.75), INP: of[1].quantile(0.75), CLS: of[2].quantile(0.75), TTFB: of[3].quantile(0.75), Load: of[4].quantile(0.75)}
		if to.CLS != nil {
			*to.CLS /= 1000
		}
	}
	if c.byPage {
		st.Depth = depthOf(t.depth)
	}
	for i := range st.Goals {
		st.Goals[i].Visitors, st.Goals[i].Previous = t.goals[i][cur], t.goals[i][prev]
	}

	put := func(name string, g *group, w *words, withEmpty bool) {
		st.Breakdowns[name] = g.rows(w, withEmpty, rowLimit(name), nil)
	}
	st.Breakdowns["page"] = t.page.rows(x.paths, true, rowLimit("page"), t.pageViews)
	var scratch []int32
	for i := range st.Breakdowns["page"] {
		r := &st.Breakdowns["page"][i]
		id := x.paths.id[r.Value]
		r.Title, r.Views = x.titles.text[t.title[id]], int(t.pageViews[id])
		r.LCP, scratch = t.pageLCP[id].quantile(0.75, scratch)
		r.LCPViews = t.pageLCP[id].n
	}
	put("ref", t.ref, x.refs, false)
	put("event", t.event, x.names, false)
	put("entry", t.entry, x.paths, false)
	put("channel", t.channel, x.channels, true)
	put("source", t.source, x.sources, true)
	put("campaign", t.campaign, x.campaigns, false)
	if c.byDetail {
		put("detail", t.detail, x.details, false)
	}
	for i, f := range c.facets {
		put(profileNames[f], t.facets[i], x.facets[f], true)
	}
	st.putFields(x.fieldRows(t.pair))
	return nil
}

// fieldRows returns the pairs of the fields with the most visitors, and of each
// those with the most: all that putFields keeps. A site can have millions.
func (x *siteIndex) fieldRows(g *group) []Row {
	visitors := make([]int, len(x.pairNames.text))
	for pair, v := range g.values {
		visitors[x.nameOf[pair]] += int(v.visitors[cur])
	}
	names := most{limit: maxNames, words: x.pairNames}
	for name, n := range visitors {
		if name > 0 && n > 0 {
			names.add(int32(name), n)
		}
	}
	pairs := make([]*most, len(x.pairNames.text))
	for _, name := range names.list {
		pairs[name.id] = &most{limit: rowLimit(x.pairNames.text[name.id]), words: x.pairs}
	}
	for pair, v := range g.values {
		if of := pairs[x.nameOf[pair]]; of != nil && v.visitors[cur] > 0 {
			of.add(int32(pair), int(v.visitors[cur]))
		}
	}
	var out []Row
	for _, name := range names.list {
		for _, pair := range pairs[name.id].list {
			out = append(out, g.row(x.pairs, pair.id))
		}
	}
	return out
}

// most keeps the words with the most visitors; of equally many, those that
// come first when decoded.
type most struct {
	limit int
	words *words
	list  []ranked // Sorted.
}

type ranked struct {
	id int32
	n  int
}

func (m *most) add(id int32, n int) { m.list = keepBest(m.list, ranked{id, n}, m.limit, m.compare) }

// keepBest puts v into a sorted list if it is among the best, and keeps no more
// than limit. Sorting all to show a few would take most of the time of a view on
// a site with very many pages or sources.
func keepBest[T any](list []T, v T, limit int, compare func(a, b T) int) []T {
	if len(list) == limit && compare(v, list[limit-1]) > 0 {
		return list
	}
	at, _ := slices.BinarySearchFunc(list, v, compare)
	list = slices.Insert(list, at, v)
	return list[:min(len(list), limit)]
}

func (m *most) compare(a, b ranked) int {
	if a.n != b.n {
		return cmp.Compare(b.n, a.n)
	}
	x, y := parsePair(m.words.text[a.id]), parsePair(m.words.text[b.id])
	return cmp.Or(strings.Compare(x.name, y.name), strings.Compare(x.value, y.value))
}

// rows returns the values with the most visitors, sorted by visitors. With
// views, of pages, it also returns those with the most views.
func (g *group) rows(w *words, withEmpty bool, limit int, views []int32) []Row {
	byVisitors := func(a, b int32) int {
		return cmp.Or(cmp.Compare(g.values[b].visitors[cur], g.values[a].visitors[cur]), strings.Compare(w.text[a], w.text[b]))
	}
	byViews := func(a, b int32) int {
		return cmp.Or(cmp.Compare(views[b], views[a]), strings.Compare(w.text[a], w.text[b]))
	}
	var kept, most []int32
	for id := range g.values {
		if n := g.values[id].visitors[cur]; n == 0 || id == 0 && !withEmpty {
			continue
		}
		kept = keepBest(kept, int32(id), limit, byVisitors)
		if views != nil {
			most = keepBest(most, int32(id), limit, byViews)
		}
	}
	for _, id := range most {
		if !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
	}
	slices.SortFunc(kept, byVisitors)
	out := []Row{}
	for _, id := range kept {
		out = append(out, g.row(w, id))
	}
	return out
}

func (g *group) row(w *words, id int32) Row {
	v := &g.values[id]
	r := Row{Value: w.text[id], Visitors: int(v.visitors[cur]), Previous: int(v.visitors[prev]), Converted: int(v.visitors[won])}
	if g.reads != nil {
		read := &g.reads[id]
		r.Finished = ratio(int(read.finished), read.seconds.n)
		r.Seconds = read.seconds.quantile(0.5)
	}
	return r
}
