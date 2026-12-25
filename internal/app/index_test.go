package app

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// agree compares what the index and SQL answer.
func agree(t *testing.T, s *Store, q Query) {
	t.Helper()
	x := s.indexOf(t.Context(), q.Site)
	if x == nil || !x.covers(q) {
		t.Fatal("the index does not answer")
	}
	fast, err := s.Stats(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	slow, err := s.statsSQL(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	plain := func(st *Stats) (out any) {
		b, _ := json.Marshal(st)
		json.Unmarshal(b, &out)
		return out
	}
	if path, a, b := differ("", plain(fast), plain(slow)); path != "" {
		t.Fatalf("%s: index %v, SQL %v\nquery %+v", path, a, b, q)
	}
}

// differ finds the first difference. Fractions may differ in the last digits.
func differ(path string, a, b any) (string, any, any) {
	switch x := a.(type) {
	case float64:
		if y, ok := b.(float64); ok && math.Abs(x-y) < 1e-9*max(1, math.Abs(x)) {
			return "", nil, nil
		}
	case []any:
		if y, ok := b.([]any); ok && len(x) == len(y) {
			for i := range x {
				if p, v, w := differ(fmt.Sprintf("%s[%d]", path, i), x[i], y[i]); p != "" {
					return p, v, w
				}
			}
			return "", nil, nil
		}
	case map[string]any:
		if y, ok := b.(map[string]any); ok && len(x) == len(y) {
			for k := range x {
				if p, v, w := differ(path+"."+k, x[k], y[k]); p != "" {
					return p, v, w
				}
			}
			return "", nil, nil
		}
	default:
		if reflect.DeepEqual(a, b) {
			return "", nil, nil
		}
	}
	return path + " ", a, b
}

// Random hits and random questions: the index must answer as SQL does.
func TestIndexAgrees(t *testing.T) {
	t.Parallel()
	seed := uint64(time.Now().UnixNano())
	t.Log("seed", seed)
	r := rand.New(rand.NewPCG(seed, 1))
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	const days = 40
	pick := func(list ...string) string { return list[r.IntN(len(list))] }
	used := map[time.Time]bool{}
	// One visitor with some hits and what was measured on them.
	visitor := func(at time.Time) (events, reading, speed [][]driver.Value) {
		id, where := r.Int64(), pick("CH", "DE", "US", "")
		browser := pick("Firefox", "Chrome", "Safari")
		onPage := ""
		source := pick("", "Google", "Hacker News", "news.example.net", "spring sale", "ChatGPT")
		for range 1 + r.IntN(4) {
			at = at.Add(time.Duration(1 + r.Int64N(int64(40*time.Minute)))).Truncate(time.Microsecond)
			for used[at] || at.After(now) { // Two hits at the same time have no order in SQL.
				at = at.Add(-time.Duration(1+r.IntN(1e6)) * time.Microsecond)
			}
			used[at] = true
			e := Event{TS: at, Site: "example.com", Visitor: id, ViewID: fmt.Sprintf("%024x", r.Uint64()), Path: pick("/", "/a", "/b", "/shop/x", "/shop/y"),
				Ref: pick("", "example.org/x", "example.org/y"), Source: source, Campaign: pick("", "", "c1", "c2"), Browser: browser, OS: pick("macOS", "Linux"),
				Device: pick("phone", "desktop"), Country: where, Lang: pick("de", "en"), BrowserVersion: pick("1", "2", ""), OSVersion: pick("", "10")}
			e.Title = pick("", "Title of "+e.Path, "Old title of "+e.Path, "Café near "+e.Path)
			e.Fields = packFields([]field{{"author", pick("", "Ann", "Bo & Co")}, {"topic", pick("", "Go")}, {"topic", pick("SQL", "")}})
			if where == "CH" {
				e.Region = pick("CH-ZH", "CH-BE", "")
			}
			switch r.IntN(12) {
			case 0, 1:
				e.Name, e.Detail = pick("signup", "sign-out", "Download"), pick("", "footer", "/x.pdf")
				if onPage != "" && r.IntN(4) > 0 { // The script sends the id of the page it happened on.
					e.ViewID = onPage
				}
			case 2:
				e.ViewID = "" // From totals.
			}
			if e.Name == "" {
				onPage = e.ViewID
			}
			events = append(events, e.row())
			if e.ViewID == "" {
				continue // Nothing can be measured on it.
			}
			for range r.IntN(3) {
				seconds, scroll := r.Int32N(60), r.Int32N(101)
				if r.IntN(3) == 0 { // Left at once. This is not the same as nothing measured.
					seconds, scroll = 0, 0
				}
				reading = append(reading, Engagement{at.Add(time.Minute), e.Site, e.ViewID, seconds, scroll}.row())
			}
			if r.IntN(2) == 0 {
				speed = append(speed, Speed{at.Add(time.Second), e.Site, e.ViewID, r.Int32N(5000) - 1, r.Int32N(300) - 1, r.Int32N(300) - 1, r.Int32N(900) - 1, r.Int32N(9000) - 1}.row())
			}
			if r.IntN(5) == 0 {
				browser = pick("Firefox", "Chrome") // Another profile.
			}
		}
		return events, reading, speed
	}
	save := func(table string, rows [][]driver.Value) {
		t.Helper()
		if len(rows) > 0 {
			if err := s.Append(table, rows); err != nil {
				t.Fatal(err)
			}
		}
	}
	query := func() Query {
		loc, _ := time.LoadLocation(pick("UTC", "Europe/Zurich", "Asia/Kolkata", "America/New_York"))
		n := []int{1, 2, 7, 14, 30}[r.IntN(5)]
		today := time.Date(now.Year(), now.Month(), now.Day()-r.IntN(8), 0, 0, 0, 0, loc)
		q := Query{Site: "example.com", Loc: loc, Start: today.AddDate(0, 0, 1-n), FullEnd: today.AddDate(0, 0, 1), Filters: map[string]string{},
			Unit: pick("", "hour", "day", "week"), Goal: pick("", "g1", "g2", "g3")}
		q.End = q.FullEnd
		if q.End.After(now) {
			q.End = now
		}
		if q.End.Before(q.Start) {
			q.End = q.Start
		}
		q.PrevStart = q.Start.AddDate(0, 0, -n)
		if r.IntN(6) == 0 {
			q.Start, q.FullEnd = lastDay(now.In(loc))
			q.End, q.PrevStart, q.Unit = now, q.Start.Add(-24*time.Hour), "hour"
		} else if r.IntN(5) == 0 {
			// One hour, by the minute; one of today's may not have begun.
			q.Start = time.Date(today.Year(), today.Month(), today.Day(), r.IntN(24), 0, 0, 0, loc)
			q.FullEnd, q.PrevStart = q.Start.Add(time.Hour), q.Start.Add(-time.Hour)
			q.End = q.FullEnd
			if q.End.After(now) {
				q.End = now
			}
			if q.End.Before(q.Start) {
				q.End = q.Start
			}
		}
		q.PrevEnd = q.PrevStart.Add(q.End.Sub(q.Start))
		values := map[string][]string{"page": {"/a", "/shop/x", "/none"}, "event": {"signup", "Download"}, "ref": {"", "example.org/x"},
			"channel": {"", "Search", "Other sites", "Campaigns", "AI assistants"}, "source": {"Google", ""}, "campaign": {"c1"}, "entry": {"/", "/b", ""},
			"country": {"CH", "US"}, "lang": {"de"}, "browser": {"Firefox"}, "os": {"macOS"}, "device": {"phone"},
			"field.author": {"Ann", "Bo & Co", "nobody"}, "field.topic": {"Go", "SQL"}, "field.none": {"x"}}
		for name, list := range values {
			if r.IntN(9) == 0 {
				q.Filters[name] = pick(list...)
			}
		}
		if q.Filters["event"] != "" && r.IntN(2) == 0 {
			q.Filters["detail"] = "footer"
		}
		if q.Filters["country"] == "CH" && r.IntN(2) == 0 {
			q.Filters["region"] = "CH-ZH"
		}
		if r.IntN(8) == 0 {
			q.Search = pick("SHOP", "old", "nothing", "/a", "title shop", "OF old", "cafe", "CAFÉ /b", "near title")
		}
		return q
	}
	// ask compares n answers, several at a time. The hits stay the same meanwhile.
	ask := func(n int) {
		t.Helper()
		ok := t.Run("ask", func(t *testing.T) {
			for range n {
				q := query()
				t.Run("", func(t *testing.T) {
					t.Parallel()
					agree(t, s, q)
				})
			}
		})
		if !ok {
			t.FailNow()
		}
	}
	for i, g := range []Goal{{Kind: goalEvent, Pattern: "sign*"}, {Kind: goalPage, Pattern: "/shop/*"}, {Kind: goalEvent, Pattern: "Download"}} {
		_, err := s.db.Exec(`insert into goals values (?, 'example.com', ?, ?, ?, ?)`, fmt.Sprint("g", i+1), fmt.Sprint("Goal ", i), string(g.Kind), g.Pattern, now.Add(time.Duration(i)*time.Second))
		if err != nil {
			t.Fatal(err)
		}
	}

	var events, reading, speed [][]driver.Value
	for range 3000 {
		e, g, p := visitor(now.Add(-time.Duration(r.Int64N(int64(days * 24 * time.Hour)))))
		events, reading, speed = append(events, e...), append(reading, g...), append(speed, p...)
	}
	// The last third of the measurements comes while the index is in use.
	save("events", events)
	save("engagement", reading[:len(reading)*2/3])
	save("speed", speed[:len(speed)*2/3])
	ask(60)
	save("engagement", reading[len(reading)*2/3:])
	save("speed", speed[len(speed)*2/3:])
	ask(30)
	built := s.index.sites["example.com"].ready
	for range 20 {
		e, g, p := visitor(now.Add(-time.Duration(r.Int64N(int64(2 * time.Hour)))))
		if r.IntN(2) == 0 { // A measurement can be saved before its view.
			save("engagement", g)
			save("speed", p)
			agree(t, s, query())
			save("events", e)
		} else {
			save("events", e)
			agree(t, s, query())
			save("engagement", g)
			save("speed", p)
		}
		agree(t, s, query())
	}
	if s.index.sites["example.com"].ready != built {
		t.Error("new hits made a new index")
	}

	// The next day: what was live becomes a finished segment.
	built.mu.Lock()
	built.liveFrom -= int64(24 * time.Hour / time.Microsecond)
	built.mu.Unlock()
	agree(t, s, query())
	if built.liveFrom != startOfLive(time.Now()) {
		t.Error("the day did not pass")
	}

	// Old hits and edits make a new one.
	e, _, _ := visitor(now.AddDate(0, 0, -9))
	save("events", e)
	agree(t, s, query())
	if _, err := s.MergePage(t.Context(), "example.com", "/a", "/b"); err != nil {
		t.Fatal(err)
	}
	ask(10)
	if _, _, err := s.DeleteBefore(t.Context(), now.AddDate(0, 0, -15)); err != nil {
		t.Fatal(err)
	}
	ask(10)
}

// cleanUpStore has two sites with a view a day, each measured, and no goals.
func cleanUpStore(t *testing.T, days int) (*Store, time.Time) {
	t.Helper()
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	for i, site := range []string{"example.com", "open.org"} {
		var views, reading [][]driver.Value
		for d := range days {
			at, id := now.AddDate(0, 0, -d).Add(-time.Minute), fmt.Sprintf("%012x%012x", i, d)
			views = append(views, Event{TS: at, Site: site, Visitor: int64(d + 1), ViewID: id, Path: "/a"}.row())
			reading = append(reading, Engagement{at.Add(time.Second), site, id, 20, 50}.row())
		}
		for table, rows := range map[string][][]driver.Value{"events": views, "engagement": reading} {
			if err := s.Append(table, rows); err != nil {
				t.Fatal(err)
			}
		}
	}
	return s, now
}

// daysToNow is the dashboard over so many days, today included.
func daysToNow(site string, days int) Query {
	now := time.Now().UTC()
	tomorrow := now.Truncate(24*time.Hour).AddDate(0, 0, 1)
	q := Query{Site: site, Loc: time.UTC, Start: tomorrow.AddDate(0, 0, -days), End: now, FullEnd: tomorrow}
	q.PrevStart = q.Start.AddDate(0, 0, -days)
	q.PrevEnd = q.PrevStart.Add(q.End.Sub(q.Start))
	return q
}

func readyIndex(s *Store, site string) *siteIndex {
	s.index.feed.Lock()
	defer s.index.feed.Unlock()
	if slot := s.index.sites[site]; slot != nil {
		return slot.ready
	}
	return nil
}

// A clean-up runs every hour, and nearly always finds nothing.
func TestCleanUpKeepsIndex(t *testing.T) {
	s, now := cleanUpStore(t, 20)
	s.Warm(t.Context(), []string{"example.com", "open.org"})
	first, second := readyIndex(s, "example.com"), readyIndex(s, "open.org")
	clean := func(before time.Time, wantHits int64, wantChanged bool) {
		t.Helper()
		hits, changed, err := s.DeleteBefore(t.Context(), before)
		if hits != wantHits || changed != wantChanged || err != nil {
			t.Errorf("deleted %d hits, changed %t, %v; want %d, %t", hits, changed, err, wantHits, wantChanged)
		}
	}
	clean(now.AddDate(0, 0, -30), 0, false)
	if first == nil || readyIndex(s, "example.com") != first || readyIndex(s, "open.org") != second {
		t.Error("a clean-up without old hits dropped an index")
	}
	// The index still takes new hits, and what is measured on them.
	id := fmt.Sprintf("%024x", 1<<40)
	if err := s.Append("events", [][]driver.Value{Event{TS: now, Site: "example.com", Visitor: 99, ViewID: id, Path: "/new"}.row()}); err != nil {
		t.Fatal(err)
	}
	clean(now.AddDate(0, 0, -30), 0, false)
	if err := s.Append("engagement", [][]driver.Value{Engagement{now, "example.com", id, 7, 70}.row()}); err != nil {
		t.Fatal(err)
	}
	agree(t, s, daysToNow("example.com", 1))
	agree(t, s, daysToNow("example.com", 30))
	if readyIndex(s, "example.com") != first {
		t.Error("the index was built again")
	}

	// Measured just before its view, on the other side of the cut-off: the view
	// stays, but not what the index knows of it.
	cut, id := now.AddDate(0, 0, -25), fmt.Sprintf("%024x", 1<<42)
	if err := s.Append("events", [][]driver.Value{Event{TS: cut, Site: "example.com", Visitor: 100, ViewID: id, Path: "/b"}.row()}); err != nil {
		t.Fatal(err)
	}
	if err := s.Append("speed", [][]driver.Value{Speed{cut.Add(-time.Millisecond), "example.com", id, 900, 9, 9, 9, 9}.row()}); err != nil {
		t.Fatal(err)
	}
	agree(t, s, daysToNow("example.com", 30))
	clean(cut, 0, true)
	if readyIndex(s, "example.com") != nil {
		t.Error("the index still has what was deleted")
	}
	agree(t, s, daysToNow("example.com", 30))
}

// After a real deletion, the indexes come back before anyone asks.
func TestCleanUpBuildsIndex(t *testing.T) {
	s, now := cleanUpStore(t, 20)
	sites := []string{"example.com", "open.org"}
	s.Warm(t.Context(), sites)
	old := map[string]*siteIndex{}
	for _, site := range sites {
		old[site] = readyIndex(s, site)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var jobs sync.WaitGroup
	jobs.Go(func() { s.keepOnly(ctx, 10, sites) })
	jobs.Go(func() { // Hits go on arriving.
		for i := range 50 {
			id := fmt.Sprintf("%024x", 1<<41+i)
			at := now.Add(time.Duration(i) * time.Microsecond)
			if err := s.Save("events", Event{TS: at, Site: "example.com", Visitor: int64(1000 + i), ViewID: id, Path: "/new"}.row()); err != nil {
				t.Error(err)
			}
			if err := s.Save("engagement", Engagement{at, "example.com", id, 5, 5}.row()); err != nil {
				t.Error(err)
			}
		}
	})
	for _, site := range sites {
		end := time.Now().Add(20 * time.Second)
		for x := readyIndex(s, site); x == nil || x == old[site]; x = readyIndex(s, site) {
			if time.Now().After(end) {
				t.Fatal("no new index of ", site)
			}
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	jobs.Wait()
	built := readyIndex(s, "example.com")
	for _, days := range []int{1, 7, 30} {
		for _, site := range sites {
			agree(t, s, daysToNow(site, days))
		}
	}
	var left int
	if err := s.db.QueryRow(`select count(*) from events where site = 'example.com'`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	st, err := s.Stats(t.Context(), daysToNow("example.com", 30))
	if err != nil || st.Totals.Views != left || left >= 20+50 {
		t.Errorf("the index has %d views and the database %d, %v", st.Totals.Views, left, err)
	}
	if readyIndex(s, "example.com") != built {
		t.Error("a viewer built the index again")
	}
}

// A clean-up that fails deletes nothing, and the indexes are built all the same.
func TestCleanUpFails(t *testing.T) {
	s, now := cleanUpStore(t, 20)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// Someone else is deleting one of the old hits. DuckDB refuses the second.
	if _, err := tx.Exec(`delete from events where ts < ? and site = 'open.org'`, now.AddDate(0, 0, -15)); err != nil {
		t.Fatal(err)
	}
	count := func() (n int) {
		if err := s.db.QueryRow(`select (select count(*) from events) + (select count(*) from engagement)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	if hits, changed, err := s.DeleteBefore(t.Context(), now.AddDate(0, 0, -10)); hits != 0 || changed || err == nil || count() != before {
		t.Errorf("deleted %d hits, changed %t, %v; %d rows left of %d", hits, changed, err, count(), before)
	}
	ctx, cancel := context.WithCancel(t.Context())
	var jobs sync.WaitGroup
	jobs.Go(func() { s.keepOnly(ctx, 10, []string{"example.com"}) })
	for end := time.Now().Add(20 * time.Second); readyIndex(s, "example.com") == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no index after a clean-up that failed")
		}
	}
	cancel()
	jobs.Wait()
	agree(t, s, daysToNow("example.com", 30))
}

func TestIndexLimit(t *testing.T) {
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Hour)
	for d := range 20 {
		add(t, s, Event{TS: now.AddDate(0, 0, -d), Visitor: int64(d), Path: "/a"})
	}
	x := newSiteIndex("example.com")
	conn, _ := s.db.Conn(t.Context())
	defer conn.Close()
	tx, _ := conn.BeginTx(t.Context(), nil)
	defer tx.Rollback()
	x.rows = 20
	if err := x.read(t.Context(), conn, tx, 10); err != nil {
		t.Fatal(err)
	}
	if q := benchQuery(3, nil); !x.covers(q) || x.rows != 10 {
		t.Error("the newest are missing")
	}
	if q := benchQuery(9, nil); x.covers(q) {
		t.Error("says it has hits it left out")
	}
}

// A search finds a page by any title it had, also by one that only hits before
// the index have.
func TestSearchCutIndex(t *testing.T) {
	seed := uint64(time.Now().UnixNano())
	t.Log("seed", seed)
	r := rand.New(rand.NewPCG(seed, 1))
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	pick := func(list ...string) string { return list[r.IntN(len(list))] }
	const days = 40
	used := map[time.Time]bool{}
	// Titles change every eight days; some pages end, begin or come back.
	visitor := func(at time.Time) (rows [][]driver.Value) {
		id, where := r.Int64(), pick("CH", "DE")
		for range 1 + r.IntN(3) {
			at = at.Add(time.Duration(1+r.IntN(1800)) * time.Second)
			for used[at] || at.After(now) {
				at = at.Add(-time.Duration(1+r.IntN(1e6)) * time.Microsecond)
			}
			used[at] = true
			age := int(now.Sub(at) / (8 * 24 * time.Hour))
			e := Event{TS: at, Site: "example.com", Visitor: id, ViewID: fmt.Sprintf("%024x", r.Uint64()), Country: where,
				Path: pick("/", "/a", "/Zürich", "/shop/x", fmt.Sprint("/only", age))}
			e.Title = pick("", fmt.Sprintf("Era%d of %s", age, e.Path), fmt.Sprintf("Café era%d", age))
			if r.IntN(6) == 0 { // Its title is not one of the page.
				e.Name, e.Title = "signup", fmt.Sprintf("Event%d", age)
			}
			rows = append(rows, e.row())
		}
		return rows
	}
	var rows [][]driver.Value
	for range 2500 {
		rows = append(rows, visitor(now.Add(-time.Duration(r.Int64N(int64(days*24*time.Hour)))))...)
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	s.index.maxRows = len(rows) / 2
	cut := func() *siteIndex {
		t.Helper()
		x := s.indexOf(t.Context(), "example.com")
		if x == nil || x.from == math.MinInt64 || x.older == nil {
			t.Fatal("the index has all hits, or no older titles")
		}
		return x
	}
	x := cut()
	ask := func(search string) Query {
		q := lastDays(1 + r.IntN(8))
		q.Search = search
		return q
	}
	random := func() {
		t.Helper()
		words := []string{pick("era", "EVENT", "cafe", "of", "/", "only", "shop", "zurich") + pick("", fmt.Sprint(r.IntN(6))), pick("", "", "a", "/shop", "zürich era")}
		q := ask(strings.Join(words, " "))
		if r.IntN(4) == 0 {
			q.Filters["country"] = "CH"
		}
		if r.IntN(4) == 0 {
			q.Filters[pick("page", "entry")] = pick("/a", "/shop/x")
		}
		agree(t, s, q)
	}
	for range 30 {
		random()
	}
	views := func(search string) int {
		t.Helper()
		q := ask(search)
		agree(t, s, q)
		st, err := s.Stats(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		return st.Totals.Views
	}
	if views("era4 /shop/x") == 0 || views("era0 /shop/x") == 0 {
		t.Error("a page is not found by an earlier or its newest title")
	}
	if views("event4") != 0 {
		t.Error("an earlier event's title finds a page")
	}
	if views("only4") != 0 {
		t.Error("a page without hits is found")
	}
	// An address that the index did not know when it was built.
	add(t, s, Event{TS: now, Visitor: 1, Path: "/only4", Title: "New"})
	if n := views("era4 only4"); n != 1 {
		t.Errorf("%d views of an address that came back, want 1", n)
	}
	for range 10 {
		if err := s.Append("events", visitor(now.Add(-time.Duration(r.Int64N(int64(2*time.Hour)))))); err != nil {
			t.Fatal(err)
		}
		random()
	}
	if cut() != x {
		t.Error("a new index was built")
	}

	// Titles of hits that are gone find nothing, also if their page comes back.
	for _, c := range []struct {
		change func() (int64, error)
		search string
	}{
		{func() (int64, error) { return s.DeletePage(t.Context(), "example.com", "/Zürich") }, "era4 zurich"},
		{func() (int64, error) { return s.MergePage(t.Context(), "example.com", "/a", "/shop/x") }, "era4 of /a"},
		{func() (int64, error) {
			n, _, err := s.DeleteBefore(t.Context(), now.AddDate(0, 0, -30))
			return n, err
		}, "era4 /shop/x"},
	} {
		if views(c.search) == 0 {
			t.Errorf("%q finds nothing before the change", c.search)
		}
		if n, err := c.change(); err != nil || n == 0 {
			t.Fatal(n, err)
		}
		add(t, s, Event{TS: now, Visitor: 1, Path: "/Zürich", Title: "New"}, Event{TS: now, Visitor: 1, Path: "/a", Title: "New"})
		cut()
		if n := views(c.search); n != 0 {
			t.Errorf("%q finds %d views of titles that are gone", c.search, n)
		}
		for range 5 {
			random()
		}
	}
	if views("era3 /shop/x") == 0 {
		t.Error("an earlier title that is left finds nothing")
	}
}

func TestIndexRules(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	sources := []string{"", "Google", "GOOGLE", "x", "a.b", "spring", "My Newsletter", "foo.substack.com", "mastodon.art", "O'Reilly"}
	for _, c := range channels {
		sources = append(append(sources, c.sources...), c.parts...)
	}
	for _, source := range sources {
		var want string
		if err := s.db.QueryRow(`select `+channelSQL+` from (select ? as source)`, source).Scan(&want); err != nil || channelOf(source) != want {
			t.Errorf("channel of %q: %q, SQL %q %v", source, channelOf(source), want, err)
		}
		var key uint64
		if err := s.db.QueryRow(`select case when ? = '' then 0 else md5_number_lower(?) end`, source, source).Scan(&key); err != nil || key != viewKey(source) {
			t.Errorf("key of %q: %d, SQL %d %v", source, viewKey(source), key, err)
		}
	}
	for _, pattern := range []string{"a", "a*", "*a", "*a*", "a*b*c", "*", "a%_", `a\*`, "aa*aa", "a**b"} {
		for _, text := range []string{"", "a", "b", "ab", "ba", "abc", "aXbXc", "acb", "a%_", "axx", `a\b`, "aaa", "aaaa", "a\nb"} {
			g := Goal{Kind: goalPage, Pattern: pattern}
			cond, arg := g.match()
			var want bool
			err := s.db.QueryRow(`select `+cond+` from (select '' as name, ? as path) e`, arg, text).Scan(&want)
			if err != nil || g.matches(text) != want {
				t.Errorf("%q matches %q: %t, SQL %t %v", pattern, text, g.matches(text), want, err)
			}
		}
	}
}

// Several goals are counted in one question, in which DuckDB took the times of
// all but the first for local ones.
func TestGoalTimes(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	var zone string
	if err := s.db.QueryRow(`select current_setting('TimeZone')`).Scan(&zone); err != nil || zone != "UTC" {
		t.Errorf("time zone %q, %v", zone, err)
	}
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	var rows [][]driver.Value
	for i := range 48 { // One visitor every hour of this day and the day before.
		at := day.Add(time.Duration(i-24)*time.Hour + time.Minute)
		rows = append(rows, Event{TS: at, Site: "example.com", Visitor: int64(i + 1), ViewID: fmt.Sprintf("%024x", i), Path: "/"}.row())
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		_, err := s.db.Exec(`insert into goals values (?, 'example.com', 'Home', 'page', '/', ?)`, fmt.Sprint("g", i), day)
		if err != nil {
			t.Fatal(err)
		}
	}
	q := Query{Site: "example.com", Loc: time.UTC, PrevStart: day.AddDate(0, 0, -1), PrevEnd: day.Add(-12 * time.Hour),
		Start: day, End: day.Add(12 * time.Hour), FullEnd: day.AddDate(0, 0, 1)}
	st, err := s.statsSQL(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range st.Goals {
		if g.Visitors != 12 || g.Previous != 12 {
			t.Errorf("goal %s: %d and %d visitors before, want 12 and 12", g.ID, g.Visitors, g.Previous)
		}
	}
	agree(t, s, q)
}

// What was measured may be saved before its view, and not all of it is known.
func TestIndexEarly(t *testing.T) {
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	id := fmt.Sprintf("%024x", 1)
	if err := s.Append("speed", [][]driver.Value{Speed{now, "example.com", id, 1200, -1, -1, -1, -1}.row()}); err != nil {
		t.Fatal(err)
	}
	if s.indexOf(t.Context(), "example.com") == nil {
		t.Fatal("no index")
	}
	if err := s.Append("events", [][]driver.Value{Event{TS: now, Site: "example.com", Visitor: 1, ViewID: id, Path: "/"}.row()}); err != nil {
		t.Fatal(err)
	}
	q := Query{Site: "example.com", Loc: time.UTC, PrevStart: now.Add(-3 * time.Hour), PrevEnd: now.Add(-2 * time.Hour),
		Start: now.Add(-time.Hour), End: now.Add(time.Hour), FullEnd: now.Add(time.Hour)}
	agree(t, s, q)
	st, err := s.Stats(t.Context(), q)
	if err != nil || st.Pace.LCP == nil || *st.Pace.LCP != 1200 {
		t.Fatalf("pace %+v, %v", st.Pace, err)
	}
}

// The list of pages also holds those with the most views, beyond the 100 with
// the most visitors, so that the dashboard can sort by either.
func TestPagesByViews(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Hour)
	var rows [][]driver.Value
	hit := func(path string, visitor int64) {
		at := now.Add(-time.Duration(len(rows)+1) * time.Second)
		rows = append(rows, Event{TS: at, Site: "example.com", Visitor: visitor, ViewID: fmt.Sprintf("%024x", len(rows)), Path: path}.row())
	}
	for p := range rowLimit("page") + 5 {
		hit(fmt.Sprintf("/p%03d", p), int64(2*p+1))
		hit(fmt.Sprintf("/p%03d", p), int64(2*p+2))
	}
	for range 50 { // One visitor who read it again and again.
		hit("/many", 9999)
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	q := Query{Site: "example.com", Loc: time.UTC, Start: now.AddDate(0, 0, -7), End: now.Add(time.Hour), Filters: map[string]string{}}
	q.FullEnd, q.PrevStart, q.PrevEnd = q.End, q.Start.AddDate(0, 0, -7), q.Start.Add(time.Hour)
	agree(t, s, q)
	st, err := s.Stats(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	pages := st.Breakdowns["page"]
	if len(pages) != rowLimit("page")+1 || pages[len(pages)-1].Value != "/many" || pages[len(pages)-1].Views != 50 {
		t.Errorf("%d pages, the last %+v", len(pages), pages[len(pages)-1])
	}
}

// A search finds pages that have every word in their address and title, in
// any order, whatever the case and accents.
func TestSearchWords(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Hour)
	pages := [][2]string{
		{"/posts/nikes-crisis", "Nike's Crisis and Downfall"},
		{"/posts/kelly", "Kelly Criterion Limits: When Bet Sizing Fails"},
		{"/zurich", "Zürich Café"},
	}
	var rows [][]driver.Value
	for i, p := range pages {
		rows = append(rows, Event{TS: now.Add(-time.Duration(i+1) * time.Minute), Site: "example.com", Visitor: int64(i + 1),
			ViewID: fmt.Sprintf("%024x", i), Path: p[0], Title: p[1]}.row())
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	for search, want := range map[string]string{
		"nike": "/posts/nikes-crisis", "crisis NIKE": "/posts/nikes-crisis", "posts downfall": "/posts/nikes-crisis",
		"zurich cafe": "/zurich", "ZÜRICH": "/zurich", "kelly nike": "", "nike kelly crisis": "",
	} {
		q := Query{Site: "example.com", Loc: time.UTC, Start: now.AddDate(0, 0, -7), End: now.Add(time.Hour), Filters: map[string]string{}, Search: search}
		q.FullEnd, q.PrevStart, q.PrevEnd = q.End, q.Start.AddDate(0, 0, -7), q.Start.Add(time.Hour)
		agree(t, s, q)
		st, err := s.Stats(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range st.Breakdowns["page"] {
			got = append(got, r.Value)
		}
		if want == "" && len(got) > 0 || want != "" && !slices.Equal(got, []string{want}) {
			t.Errorf("%q found %v, want %q", search, got, want)
		}
	}
	if got := fold("Zürich ÉCOLE Ångström"); got != "zurich ecole angstrom" {
		t.Errorf("fold: %q", got)
	}
}
