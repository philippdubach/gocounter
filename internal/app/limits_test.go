package app

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"
)

// What strangers send must not fill the memory: these tests make the limits
// small and send more than they allow.

func lastDays(n int) Query {
	now := time.Now().UTC().Truncate(time.Hour).Add(time.Hour)
	start := now.AddDate(0, 0, -n)
	return Query{Site: "example.com", Loc: time.UTC, Start: start, End: now, FullEnd: now, PrevStart: start.AddDate(0, 0, -n), PrevEnd: start, Filters: map[string]string{}}
}

// wordy returns hits with much text that no other has, one an hour, the last
// one now.
func wordy(from, to int) (rows [][]driver.Value) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	for i := from; i < to; i++ {
		var fields []field
		for f := range 10 {
			fields = append(fields, field{fmt.Sprint("name", f), fmt.Sprintf("%d %d %s", i, f, strings.Repeat("x", 150))})
		}
		rows = append(rows, Event{TS: now.Add(time.Duration(i+1-to) * time.Hour), Site: "example.com", Visitor: int64(i + 1), ViewID: fmt.Sprintf("%024x", i+1),
			Path: fmt.Sprintf("/%d/%s", i, strings.Repeat("p", 500)), Title: fmt.Sprint(i), Fields: packFields(fields)}.row())
	}
	return rows
}

func TestIndexOfMuchText(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	s.index.maxTexts, s.index.minTexts = 4<<20, 4<<20
	if err := s.Append("events", wordy(0, 4000)); err != nil { // About 12 MB, in 166 days.
		t.Fatal(err)
	}
	x := s.indexOf(t.Context(), "example.com")
	if x == nil || x.weight() > 4<<20 {
		t.Fatal("no index within the limit")
	}
	if x.rows != 1000 {
		t.Errorf("%d hits, want the newest 1000", x.rows)
	}
	agree(t, s, lastDays(5))
	if q := lastDays(60); x.covers(q) {
		t.Error("the index says that it has all hits")
	} else if st, err := s.Stats(t.Context(), q); err != nil || st.Totals.Visitors < 1430 || st.Totals.Visitors > 1441 {
		t.Errorf("%+v %v", st.Totals, err)
	}
	if x.worn() {
		t.Error("worn when new")
	}
	// What comes later must not make it grow for ever.
	for i := range 3 {
		if err := s.Append("events", moved(wordy(5000+500*i, 5500+500*i))); err != nil {
			t.Fatal(err)
		}
		if st, err := s.Stats(t.Context(), lastDays(1)); err != nil || st.Totals.Visitors != 500*(i+1)+24 {
			t.Errorf("%+v %v", st.Totals, err)
		}
	}
	s.index.jobs.Wait()
	now := s.indexOf(t.Context(), "example.com")
	if now == x || now.weight() > 7<<20 { // The limit, a quarter more, and the last 500 hits.
		t.Errorf("same index: %t, weight %d", now == x, now.weight())
	}
}

// Titles from before the index are kept for searches, but not any number of them.
func TestOlderTitlesAreBounded(t *testing.T) {
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	const old, recent = 4000, 1000
	var rows [][]driver.Value
	for i := range old + recent {
		at, path, title := now.AddDate(0, 0, -30).Add(time.Duration(i)*time.Second), "/a", fmt.Sprintf("Old %d", i)
		if i >= old {
			at, title = now.Add(time.Duration(i-old-recent)*4*time.Minute), "New" // In 67 hours.
		}
		rows = append(rows, Event{TS: at, Site: "example.com", Visitor: int64(i + 1), ViewID: fmt.Sprintf("%024x", i+1), Path: path, Title: title}.row())
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	found := lastDays(1)
	found.Search = "old 77"
	size := 0
	for _, row := range rows[:old] {
		size += len(row[5].(string)) + 1 + len(row[6].(string)) + olderSize
	}
	s.index.maxRows = recent
	check := func(texts, kept int) *siteIndex {
		t.Helper()
		s.index.maxTexts, s.index.minTexts = texts, texts
		s.index.feed.Lock()
		s.index.forget()
		s.index.feed.Unlock()
		x := s.indexOf(t.Context(), "example.com")
		if x == nil || x.rows != recent || x.weight() > texts {
			t.Fatal("no index of the newest hits within the limit")
		}
		if len(x.older) != kept || x.covers(found) != (kept > 0) {
			t.Errorf("%d older titles, searches %t, want %d", len(x.older), x.covers(found), kept)
		}
		agree(t, s, lastDays(1)) // Other views do not need them.
		if st, err := s.Stats(t.Context(), found); err != nil || st.Totals.Views < 340 {
			t.Errorf("%+v %v", st, err)
		}
		return x
	}
	x := check(olderShare*size, old)
	if x.olderBytes != size || x.weight() < size {
		t.Errorf("%d bytes of %d weigh %d", size, x.olderBytes, x.weight())
	}
	agree(t, s, found)
	check(olderShare*(size-1), 0)

	check(size/20, 0) // Far too many, which a share of them tells.

	// Room for this share is not enough if the index itself has filled the rest.
	conn, err := s.db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	x = newSiteIndex("example.com")
	x.from, x.maxTexts = now.AddDate(0, 0, -20).UnixMicro(), olderShare*size
	x.titles.add(strings.Repeat("x", x.maxTexts-size))
	if err := x.readOlder(t.Context(), conn); err != nil || x.older != nil {
		t.Errorf("%d older titles without room, %v", len(x.older), err)
	}
}

// If the database fails to read them, the index is as good for all other views.
func TestOlderTitlesFail(t *testing.T) {
	defer func(was string) { olderViews = was }(olderViews)
	olderViews = " from nothing where ? = ? or ? = ?"
	s, _ := testServer(t)
	now := time.Now().UTC()
	add(t, s, Event{TS: now.AddDate(0, 0, -30), Visitor: 1, Path: "/a", Title: "Old"},
		Event{TS: now.AddDate(0, 0, -3), Visitor: 2, Path: "/a", Title: "New"}, Event{TS: now, Visitor: 3, Path: "/a", Title: "New"})
	s.index.maxRows = 2
	agree(t, s, lastDays(1))
	q := lastDays(1)
	q.Search = "old"
	if s.indexOf(t.Context(), "example.com").covers(q) {
		t.Error("the index answers a search without all titles")
	}
	if st, err := s.Stats(t.Context(), q); err != nil || st.Totals.Views != 1 {
		t.Errorf("%+v %v", st, err)
	}
}

// With half the hits, more titles are older.
func TestOlderTitlesOfHalf(t *testing.T) {
	s, _ := testServer(t)
	s.index.maxRows, s.index.maxTexts, s.index.minTexts = 1500, 4<<20, 4<<20
	rows := wordy(0, 1500)
	for i, row := range rows { // Each address also has a hit a year ago, with another title.
		at, visitor := row[0].(time.Time).AddDate(-1, 0, 0), int64(10000+i)
		rows = append(rows, Event{TS: at, Site: "example.com", Visitor: visitor, ViewID: fmt.Sprintf("%024x", visitor), Path: fmt.Sprint("/", i%50), Title: fmt.Sprint("Year ", i%50)}.row())
	}
	for i := range 50 {
		rows = append(rows, Event{TS: time.Now().UTC().Add(-time.Duration(i+1) * time.Minute), Site: "example.com", Visitor: int64(20000 + i), ViewID: fmt.Sprintf("%024x", 20000+i), Path: fmt.Sprint("/", i), Title: "Now"}.row())
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	if x := s.indexOf(t.Context(), "example.com"); x == nil || x.rows != 750 || x.older == nil {
		t.Fatalf("%+v, want half of 1500 hits and their titles", x)
	}
	q := lastDays(5)
	q.Search = "year 7"
	agree(t, s, q)
	if st, err := s.Stats(t.Context(), q); err != nil || st.Totals.Views != 5 { // /7, /17 and so on.
		t.Errorf("%+v %v", st, err)
	}
}

// moved lets all hits happen now.
func moved(rows [][]driver.Value) [][]driver.Value {
	now := time.Now().UTC().Truncate(time.Microsecond)
	for i, row := range rows {
		row[0] = now.Add(time.Duration(i-len(rows)) * time.Microsecond)
	}
	return rows
}

func TestIndexQueueIsBounded(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	s.index.maxQueued = 1 << 20
	if s.indexOf(t.Context(), "example.com") == nil {
		t.Fatal("no index")
	}
	slot := s.index.sites["example.com"]
	if err := s.Append("events", moved(wordy(0, 200))); err != nil {
		t.Fatal(err)
	}
	if slot.ready == nil || len(slot.ready.queue) != 200 {
		t.Fatal("a few hits do not wait")
	}
	if err := s.Append("events", moved(wordy(200, 1000))); err != nil {
		t.Fatal(err)
	}
	if slot.ready != nil {
		t.Errorf("%d hits wait, in %d bytes", len(slot.ready.queue), slot.ready.queued)
	}
	agree(t, s, lastDays(1))
	if slot.ready == nil || slot.ready.rows != 1000 {
		t.Error("no new index")
	}
}

// Without a viewer, new hits do not wait until they are too old or too many. The
// days pass at once: in the bubble, time runs only while everybody waits.
func TestIndexWithoutViewers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, err := OpenStore(filepath.Join(t.TempDir(), "test.duckdb"))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		ctx, cancel := context.WithCancel(t.Context())
		var jobs sync.WaitGroup
		defer func() { cancel(); jobs.Wait() }() // Before the store closes, as in serve.
		s.index.maxQueued = 32 << 10             // For two sites. Less than comes in a day.
		visitor := int64(0)
		hit := func(ago time.Duration) {
			t.Helper()
			visitor++
			at, id := time.Now().UTC().Add(-ago), fmt.Sprintf("%024x", visitor)
			if err := s.Save("events", Event{TS: at, Site: "example.com", Visitor: visitor, ViewID: id, Path: "/a"}.row()); err != nil {
				t.Fatal(err)
			}
			if err := s.Save("engagement", Engagement{at, "example.com", id, 20, 50}.row()); err != nil {
				t.Fatal(err)
			}
		}
		ready := func() *siteIndex {
			slot := s.index.slotOf("example.com")
			s.index.feed.Lock()
			defer s.index.feed.Unlock()
			return slot.ready
		}
		hit(0)
		sites := []string{"example.com", "open.org"}
		s.Warm(ctx, sites)
		first := ready()
		jobs.Go(func() { s.keepReady(ctx, sites) })
		for range 5 * 24 {
			time.Sleep(time.Hour)
			hit(0)
		}
		if first == nil || ready() != first {
			t.Fatal("the index did not last")
		}
		agree(t, s, lastDays(3))
		if ready() != first {
			t.Error("a viewer had to build a new index")
		}

		// A server may send a hit late.
		hit(100 * time.Hour)
		time.Sleep(catchUpEvery + time.Second)
		second := ready()
		if second == nil || second == first {
			t.Fatal("a stale index was not built again")
		}
		s.index.feed.Lock()
		s.index.forget()
		s.index.feed.Unlock()
		time.Sleep(catchUpEvery + time.Second)
		third := ready()
		if third == nil || third == second {
			t.Fatal("a dropped index was not built again")
		}
		agree(t, s, lastDays(3))

		// Each day adds a segment.
		for range maxSegments + 10 {
			time.Sleep(24 * time.Hour)
			hit(0)
		}
		time.Sleep(catchUpEvery + time.Second)
		if x := ready(); x == nil || x == third || x.worn() {
			t.Error("a worn index was not built again")
		}
		agree(t, s, lastDays(3))
	})
}

// A hit from the pixel is part of the address asked for, which can be long.
func TestRowsKeepNoRequest(t *testing.T) {
	asked := "example.com&/path&" + strings.Repeat("x", 1000)
	row := Event{Site: asked[:11], Path: asked[12:17]}.row()
	for i, text := range map[int]string{1: asked[:11], 5: asked[12:17]} {
		if got := row[i].(string); got != text || unsafe.StringData(got) == unsafe.StringData(text) {
			t.Errorf("%q is a part of what was asked", got)
		}
	}
}

func TestTallySize(t *testing.T) {
	x := newSiteIndex("example.com")
	for i := range 50_000 {
		n := fmt.Sprint(i)
		x.pageOf("/"+n, n, "a="+n+"&b="+n)
		x.originOf(n, n+".com", n)
	}
	x.liveSeg = newSegment(nil)
	c := x.prepare(lastDays(1), nil, "")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	c.newTally()
	runtime.ReadMemStats(&after)
	if took, size := int(after.TotalAlloc-before.TotalAlloc), x.tallySize(); took > size*11/10 || took < size*9/10 {
		t.Errorf("a tally takes %d bytes, tallySize says %d", took, size)
	}
}

// Of very many fields and values, SQL and the index keep the same ones.
func TestManyFieldsAgree(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	odd := []string{"a b", "a+b", "a&b", "ä", "z", "Z", "%", "a=b", "é", "日本"}
	var rows [][]driver.Value
	for i := range 6000 {
		name := fmt.Sprint(odd[i%len(odd)], i%16)
		value := fmt.Sprint(odd[i/7%len(odd)], i%450)
		rows = append(rows, Event{TS: now.Add(-time.Duration(i) * time.Second), Site: "example.com", Visitor: int64(i%2500 + 1), ViewID: fmt.Sprintf("%024x", i+1),
			Path: "/", Fields: packFields([]field{{name, value}, {"country", fmt.Sprint(i % 350)}})}.row())
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`insert into goals values ('g', 'example.com', 'Home', 'page', '/', ?)`, now); err != nil {
		t.Fatal(err)
	}
	q := lastDays(1)
	agree(t, s, q)
	st, err := s.Stats(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	fields := 0
	for name, list := range st.Breakdowns {
		if strings.HasPrefix(name, fieldFilter) {
			if fields++; len(list) == 0 || len(list) > rowLimit(strings.TrimPrefix(name, fieldFilter)) || list[0].Converted != list[0].Visitors {
				t.Errorf("%s has %d values, the first %+v", name, len(list), list[0])
			}
		}
	}
	if fields != maxNames || len(st.Breakdowns["field.country"]) != mostRows {
		t.Errorf("%d fields, %d countries", fields, len(st.Breakdowns["field.country"]))
	}
}

// Someone can make two texts with the same quick hash.
func TestIndexTellsTextsApart(t *testing.T) {
	was := roughHash
	defer func() { roughHash = was }()
	roughHash = func(string) string { return "7" }
	s, _ := testServer(t)
	for i := range 20 {
		add(t, s, Event{Visitor: int64(i + 1), Path: fmt.Sprint("/", i%5), Title: fmt.Sprint(i % 5), Ref: fmt.Sprint(i % 3)})
	}
	x := s.indexOf(t.Context(), "example.com")
	if x == nil || !x.exact {
		t.Fatal("no index with an exact hash")
	}
	agree(t, s, lastDays(1))
}

// A quote that is never closed makes one record of the rest of a CSV file.
func TestLongRecords(t *testing.T) {
	t.Parallel()
	s, in, _ := collector(t)
	add(t, s, Event{})
	var export strings.Builder
	if err := s.Export(t.Context(), "example.com", &export); err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string]string{
		"GoCounter":   export.String() + `"` + strings.Repeat("a\n", maxRecord),
		"GoatCounter": goatHeader + `"` + strings.Repeat("a\n", maxRecord),
	} {
		if _, err := importFile(in, "example.com", strings.NewReader(file), importOptions{replace: true}); !errors.Is(err, errLongRecord) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// One that is only long is no problem, wherever it lies.
	text := strings.Repeat("b", maxRecord/2)
	c, err := openCSV(strings.NewReader(strings.Repeat("a,"+text+"\n", 9)))
	if err != nil {
		t.Fatal(err)
	}
	for range 9 {
		if f, err := c.Read(); err != nil || f[1] != text {
			t.Fatal(err)
		}
	}
}

func TestLogInParts(t *testing.T) {
	defer func(was int) { logPart = was }(logPart)
	logPart = 4
	s, in, _ := collector(t)
	var file strings.Builder
	at := time.Now().UTC().Add(-time.Hour)
	for i := range 10 { // The same two requests, five times each.
		fmt.Fprintf(&file, "1.2.3.4 - - [%s] \"GET /%d HTTP/1.1\" 200 1 \"-\" \"%s\"\n", at.Format("02/Jan/2006:15:04:05 -0700"), i%2, firefox)
	}
	for _, want := range []logResult{{Added: 10}, {Known: 10}} {
		if got, err := in.ImportLog("example.com", strings.NewReader(file.String()), nil); err != nil || got != want {
			t.Errorf("%+v %v, want %+v", got, err, want)
		}
	}
	seen := map[string]bool{}
	for i, e := range events(t, s) {
		if e.Path != fmt.Sprint("/", i%2) || seen[e.ViewID] {
			t.Errorf("hit %d: %+v", i, e)
		}
		seen[e.ViewID] = true
	}
}
