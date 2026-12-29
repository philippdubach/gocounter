package app

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const firefox = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

func testServer(t *testing.T) (*Store, *httptest.Server) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	auth, err := NewAuth(store, "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	in := &Ingest{store: store, sites: map[string]bool{"example.com": true}, ipHeader: "X-Test-IP", auth: auth, limit: &limiter{max: 1000, window: time.Minute}}
	srv := httptest.NewServer((&App{store: store, auth: auth, sites: []string{"example.com", "open.org"}, public: []string{"open.org"}, guests: newGuestLimits()}).routes(in))
	t.Cleanup(func() { srv.Close(); store.Close() })
	return store, srv
}

func post(t *testing.T, srv *httptest.Server, ip, origin, body string) int {
	t.Helper()
	r, _ := http.NewRequest("POST", srv.URL+"/api/event", strings.NewReader(body))
	r.Header.Set("User-Agent", firefox)
	r.Header.Set("Accept-Language", "de-CH,de;q=0.9")
	r.Header.Set("X-Test-IP", ip)
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Error(err)
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}

func stats(t *testing.T, s *Store, filters map[string]string) *Stats {
	t.Helper()
	now := time.Now().UTC()
	start := now.Truncate(24 * time.Hour)
	st, err := s.Stats(context.Background(), Query{Site: "example.com", Loc: time.UTC, Filters: filters,
		PrevStart: start.AddDate(0, 0, -1), PrevEnd: now.AddDate(0, 0, -1), Start: start, End: now.Add(time.Second), FullEnd: start.AddDate(0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestVisit(t *testing.T) {
	s, srv := testServer(t)
	if stats(t, s, nil).HasData {
		t.Error("a new site has data")
	}
	for _, h := range []struct{ ip, body string }{
		{"1.1.1.1", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"/a","t":"A","r":"https://news.ycombinator.com/item?id=1","w":1400}`},
		{"1.1.1.1", `{"k":"engage","s":"example.com","v":"aaaaaaaaaaaaaaa1","d":5,"y":40}`},
		{"1.1.1.1", `{"k":"engage","s":"example.com","v":"aaaaaaaaaaaaaaa1","d":60,"y":95}`},
		{"1.1.1.1", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa2","p":"/b","r":"https://example.com/a","w":1400}`},
		{"1.1.1.1", `{"k":"event","s":"example.com","v":"aaaaaaaaaaaaaaa2","p":"/b","n":"signup"}`},
		{"2.2.2.2", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa3","p":"/a","w":400}`},
	} {
		if c := post(t, srv, h.ip, "https://www.example.com", h.body); c != 202 {
			t.Fatalf("status %d for %s", c, h.body)
		}
	}

	st := stats(t, s, nil)
	if st.Totals.Visitors != 2 || st.Totals.Views != 3 || *st.Totals.Bounce != 0.5 || *st.Totals.Seconds != 60 || *st.Totals.Finished != 1 {
		t.Errorf("totals: %+v", st.Totals)
	}
	// The point of one event table: the second page of a Hacker News visitor counts too.
	st = stats(t, s, map[string]string{"source": "Hacker News", "device": "Desktop", "lang": "de"})
	if p := st.Breakdowns["page"]; len(p) != 2 || st.Totals.Visitors != 1 {
		t.Errorf("pages read by Hacker News visitors: %+v", p)
	}
	st = stats(t, s, map[string]string{"event": "signup"})
	if e := st.Breakdowns["source"]; len(e) != 1 || e[0].Value != "Hacker News" {
		t.Errorf("sources of signups: %+v", e)
	}
	sum, measured := 0, 0
	for _, p := range stats(t, s, nil).Series {
		sum += p.Views
		if p.Seconds != nil {
			measured++
		}
	}
	if sum != 3 || measured != 1 {
		t.Errorf("series has %d views and reading time in %d hours", sum, measured)
	}
}

func TestRejects(t *testing.T) {
	_, srv := testServer(t)
	for name, tt := range map[string]struct {
		origin, body string
		want         int
	}{
		"other site":   {"", `{"k":"view","s":"evil.com","v":"aaaaaaaaaaaaaaa1","p":"/"}`, 403},
		"other origin": {"https://evil.com", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"/"}`, 403},
		"lookalike":    {"https://notexample.com", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"/"}`, 403},
		"bad view id":  {"", `{"k":"view","s":"example.com","v":"x","p":"/"}`, 400},
		"bad path":     {"", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"javascript:1"}`, 400},
		"not json":     {"", `hello`, 400},
	} {
		if c := post(t, srv, "1.1.1.1", tt.origin, tt.body); c != tt.want {
			t.Errorf("%s: got %d, want %d", name, c, tt.want)
		}
	}
}

func TestAuth(t *testing.T) {
	_, srv := testServer(t)
	for _, p := range []string{"/api/stats?site=example.com", "/api/stats", "/api/export.csv?site=example.com"} {
		r, err := http.Get(srv.URL + p)
		if err != nil || r.StatusCode != 401 {
			t.Errorf("%s without a cookie: %v %v", p, r.StatusCode, err)
		}
	}
	if r, _ := http.Post(srv.URL+"/api/login", "", strings.NewReader(`{"password":"wrong"}`)); r.StatusCode != 401 || len(r.Cookies()) != 0 {
		t.Error("wrong password accepted")
	}
	r, _ := http.Post(srv.URL+"/api/login", "", strings.NewReader(`{"password":"secret"}`))
	if sessionOf(r) == nil {
		t.Fatal("no cookie")
	}
	get := func(path string, c *http.Cookie) (int, string) {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		req.AddCookie(c)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	c := sessionOf(r)
	code, body := get("/api/stats?site=example.com&from=2026-01-01&to=2026-12-31&tz=Europe/Zurich", c)
	if code != 200 || !json.Valid([]byte(body)) {
		t.Errorf("stats: %d %s", code, body)
	}
	if code, _ := get("/api/stats?site=example.com&from=2026-01-01&to=2026-01-02&tz=UTC&f.path%3D1--=x", c); code != 400 {
		t.Errorf("unknown filter: %d", code)
	}
	post(t, srv, "1.1.1.1", "", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"/a"}`)
	if code, body := get("/api/export.csv?site=example.com", c); code != 200 || strings.Count(body, "\n") != 2 {
		t.Errorf("export: %d %s", code, body)
	}
	c.Value = "9999999999." + strings.Repeat("0", 64)
	if code, _ := get("/api/stats?site=example.com", c); code != 401 {
		t.Error("forged cookie accepted")
	}
}

func TestConcurrentAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.duckdb")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 500 {
		wg.Go(func() {
			if i%50 == 0 { // Reading while writing must work.
				stats(t, s, nil)
			}
			if err := s.Save("events", Event{TS: time.Now().UTC(), Site: "example.com", Visitor: int64(i), Path: "/"}.row()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var in salt
	before, err := in.visitor(s, time.Now().UTC(), "s", "ip", "ua")
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = OpenStore(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if st := stats(t, s, nil); st.Totals.Visitors != 500 {
		t.Errorf("after reopening: %+v", st.Totals)
	}
	var again salt
	if after, _ := again.visitor(s, time.Now().UTC(), "s", "ip", "ua"); after != before {
		t.Error("a restart changed today's visitor id")
	}
	if tomorrow, _ := again.visitor(s, time.Now().UTC().AddDate(0, 0, 1), "s", "ip", "ua"); tomorrow == before {
		t.Error("visitor id is the same the next day")
	}
}

func TestImport(t *testing.T) {
	s, _ := testServer(t)
	day := time.Now().UTC().Format(time.DateOnly)
	if time.Now().UTC().Hour() == 0 {
		t.Skip("rows would lie in the future")
	}
	csv := `2Path,Title,Event,UserAgent,Browser,System,Session,Bot,Referrer,Referrer scheme,Screen size,Location,FirstVisit,Date
/a,"A, b",0,,Firefox 140.0,Windows 10,1f,0,news.ycombinator.com/item,h,"1920,0,1",CH-ZH,1,` + day + `T00:00:01Z
/b,,0,,Firefox 140.0,Windows 10,1f,0,,o,"1920,0,1",CH-ZH,1,` + day + `T00:00:01Z
click,,1,,Safari 18,iOS 18.1,2f,0,Google,g,"390,0,1",DE,1,` + day + `T00:00:02Z
/a,,0,,Bot,,3f,7,,o,,,1,` + day + `T00:00:03Z
`
	for range 2 { // The second import replaces the first.
		if n, err := s.ImportGoatCounter("example.com", goatCSV("example.com", strings.NewReader(csv)), false); err != nil || n.hits != 3 {
			t.Fatal(n, err)
		}
	}
	st := stats(t, s, nil)
	if st.Totals.Visitors != 2 || st.Totals.Views != 2 {
		t.Errorf("totals: %+v", st.Totals)
	}
	st = stats(t, s, map[string]string{"source": "Hacker News", "country": "CH", "os": "Windows", "entry": "/a"})
	if len(st.Breakdowns["page"]) != 2 {
		t.Errorf("pages: %+v", st.Breakdowns["page"])
	}
	if _, err := s.ImportGoatCounter("example.com", goatCSV("example.com", strings.NewReader(csv+"/x,,0,,,,1,0,,,,,1,nonsense\n")), false); err == nil {
		t.Error("bad date accepted")
	}
	if st := stats(t, s, nil); st.Totals.Views != 2 {
		t.Error("a failed import changed the data")
	}
}

func TestBuckets(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Zurich")
	r := httptest.NewRequest("GET", "/?site=x&from=2026-03-29&to=2026-03-29&tz=Europe/Zurich", nil)
	q, err := ParseQuery(r, time.Date(2026, 6, 1, 0, 0, 0, 0, loc))
	if err != nil {
		t.Fatal(err)
	}
	if unit, b := q.Buckets(); unit != "hour" || len(b) != 23 {
		t.Errorf("clock-change day: %s %d", unit, len(b))
	}
}

func TestStatic(t *testing.T) {
	_, srv := testServer(t)
	for path, want := range map[string]string{"/": "text/html", "/script.js": "javascript", "/icon.svg": "image/svg"} {
		r, err := http.Get(srv.URL + path) // Sends Accept-Encoding: gzip and unpacks the answer.
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil || r.StatusCode != 200 || len(b) == 0 || !strings.Contains(r.Header.Get("Content-Type"), want) {
			t.Errorf("%s: %d %s, %d bytes, %v", path, r.StatusCode, r.Header.Get("Content-Type"), len(b), err)
		}
	}
}

func TestStoreLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.duckdb")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	// Close while others save: every call must return, and what was
	// acknowledged must be there afterwards.
	var wg sync.WaitGroup
	var saved atomic.Int64
	for i := range 200 {
		wg.Go(func() {
			err := s.Save("events", Event{TS: time.Now().UTC(), Site: "example.com", Visitor: int64(i), Path: "/"}.row())
			switch {
			case err == nil:
				saved.Add(1)
			case !errors.Is(err, errClosed):
				t.Error(err)
			}
		})
	}
	if err := s.Close(); err != nil {
		t.Error(err)
	}
	wg.Wait()
	if err := s.Close(); err != nil {
		t.Error("second close:", err)
	}
	if err := s.Save("events", Event{}.row()); !errors.Is(err, errClosed) {
		t.Error("save after close:", err)
	}
	if s, err = OpenStore(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int64
	if err := s.db.QueryRow(`select count(*) from events`).Scan(&n); err != nil || n != saved.Load() {
		t.Errorf("%d rows, %d acknowledged, %v", n, saved.Load(), err)
	}
}

func TestReplaceIsAllOrNothing(t *testing.T) {
	s, _ := testServer(t)
	old := Event{TS: time.Now().UTC(), Site: "example.com", Path: "/old", Imported: true}.row()
	if err := s.Append("events", [][]driver.Value{old}); err != nil {
		t.Fatal(err)
	}
	broken := [][]driver.Value{old, {"too short"}}
	if err := s.replace("events", broken, `delete from events where imported`); err == nil {
		t.Fatal("broken rows accepted")
	}
	var n int
	if err := s.db.QueryRow(`select count(*) from events where path = '/old'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d old rows after a failed replace, %v", n, err)
	}
}

// A visitor who turns the phone or resizes the window has two devices: they
// count once for each device, and once in total.
func TestVisitorWithTwoDevices(t *testing.T) {
	s, _ := testServer(t)
	now := time.Now().UTC()
	var rows [][]driver.Value
	for i, e := range []Event{
		{Visitor: 1, Device: "Phone", Country: "CH"},
		{Visitor: 1, Device: "Tablet", Country: "CH"},
		{Visitor: 1, Device: "Phone", Country: "CH"},
		{Visitor: 2, Device: "Phone", Country: "CH"},
	} {
		e.TS, e.Site, e.Path, e.ViewID = now.Add(time.Duration(i)*time.Microsecond-time.Millisecond), "example.com", "/", fmt.Sprint(i)
		rows = append(rows, e.row())
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		filters       map[string]string
		phone, people int
	}{{nil, 2, 2}, {map[string]string{"device": "Tablet"}, 0, 1}} {
		st, got := stats(t, s, c.filters), map[string]int{}
		for _, r := range st.Breakdowns["device"] {
			got[r.Value] = r.Visitors
		}
		if got["Phone"] != c.phone || got["Tablet"] != 1 || st.Breakdowns["country"][0].Visitors != c.people || st.Totals.Visitors != c.people {
			t.Errorf("filters %v: devices %v, totals %+v", c.filters, got, st.Totals)
		}
	}
}

// sessionOf returns the cookie of the session that an answer began.
func sessionOf(r *http.Response) *http.Cookie {
	for _, c := range r.Cookies() {
		if c.Name == "gocounter" {
			return c
		}
	}
	return nil
}

func signIn(t *testing.T, srv *httptest.Server) func(method, path, body string) (int, string) {
	t.Helper()
	r, err := http.Post(srv.URL+"/api/login", "", strings.NewReader(`{"password":"secret"}`))
	if err != nil || sessionOf(r) == nil {
		t.Fatal("could not sign in", err)
	}
	return func(method, path, body string) (int, string) {
		return call(t, srv, method, path, body, r.Cookies()...)
	}
}

func call(t *testing.T, srv *httptest.Server, method, path, body string, cookies ...*http.Cookie) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestSpamReferrer(t *testing.T) {
	s, srv := testServer(t)
	for i, ref := range []string{"https://www.semalt.com/x", "http://semalt.semalt.com", "https://notsemalt.com/", "https://tumblr.com/", ""} {
		body := fmt.Sprintf(`{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa%d","p":"/%d","r":%q}`, i, i, ref)
		if c := post(t, srv, "1.1.1.1", "", body); c != 202 {
			t.Errorf("%q: %d", ref, c)
		}
	}
	if v := stats(t, s, nil).Totals.Views; v != 3 {
		t.Errorf("%d views, want the 3 that are not spam", v)
	}
	long := strings.Repeat("a.", 30_000)
	if begun := time.Now(); !isSpam(long+"semalt.com") || isSpam(long+"example.com") || time.Since(begun) > 20*time.Millisecond {
		t.Errorf("a long name of a host took %s", time.Since(begun))
	}
	if isSpam("com") || isSpam("") || len(spammers) < 2000 {
		t.Error("bad list")
	}
}

// awkwardHits are hits whose text and times are easy to damage in a CSV file.
func awkwardHits(t *testing.T, s *Store) time.Time {
	t.Helper()
	end := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Second)
	var events, reading [][]driver.Value
	for i := range 40 {
		e := Event{TS: end.Add(time.Duration(i-39) * 1001 * time.Microsecond), Site: "example.com", Visitor: int64(i%7) * -1234567890123456789 / 7,
			ViewID: fmt.Sprintf("view%d", i), Path: fmt.Sprintf("/p,%d?q=\"x\"", i%5), Title: "Zoë, \"quoted\"\nand 日本", Ref: "a.com/b",
			Source: "", Campaign: " c ", Browser: "Firefox", OS: "Linux", Device: "Phone", Country: "CH", Lang: "de", Imported: i%9 == 0}
		if i%6 == 5 {
			e.Name, e.ViewID = "sign up", fmt.Sprintf("event%d", i)
		} else if i%4 != 0 {
			reading = append(reading, Engagement{e.TS, e.Site, e.ViewID, 5, 10}.row(), Engagement{e.TS, e.Site, e.ViewID, int32(i), 95}.row())
		}
		events = append(events, e.row())
	}
	other := Event{TS: end, Site: "open.org", ViewID: "other", Path: "/p,0"}
	events = append(events, other.row())
	reading = append(reading, Engagement{end, "open.org", "other", 7, 7}.row())
	if err := errors.Join(s.Append("events", events), s.Append("engagement", reading)); err != nil {
		t.Fatal(err)
	}
	return end
}

func export(t *testing.T, s *Store, site string) string {
	t.Helper()
	var b strings.Builder
	if err := s.Export(context.Background(), site, &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestRestore(t *testing.T) {
	t.Parallel()
	a, _ := testServer(t)
	end := awkwardHits(t, a)
	file := export(t, a, "example.com")
	if strings.Contains(file, "open.org") {
		t.Fatal("the export has another site's hits")
	}
	same := func(x, y *Store) {
		t.Helper()
		if export(t, x, "example.com") != export(t, y, "example.com") {
			t.Error("exports differ")
		}
		sx, _ := json.Marshal(stats(t, x, nil))
		sy, _ := json.Marshal(stats(t, y, nil))
		if string(sx) != string(sy) {
			t.Errorf("statistics differ:\n%s\n%s", sx, sy)
		}
	}

	b, _ := testServer(t)
	if n, err := b.Restore("example.com", strings.NewReader(file), false); n != 40 || err != nil {
		t.Fatal(n, err)
	}
	same(a, b)

	// Again: refused, then replaced on request. Nothing counts twice.
	if _, err := b.Restore("example.com", strings.NewReader(file), false); err == nil || !strings.Contains(err.Error(), "-replace") {
		t.Error("restored over existing hits:", err)
	}
	same(a, b)
	if _, err := b.DeletePage(context.Background(), "example.com", "/p,1?q=\"x\""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Restore("example.com", strings.NewReader(file), true); err != nil {
		t.Fatal(err)
	}
	same(a, b)

	// Hits from after the export stay, and so do other sites.
	later := Event{TS: end.Add(time.Millisecond), Site: "example.com", ViewID: "later", Path: "/later"}
	if err := a.Append("events", [][]driver.Value{later.row()}); err != nil {
		t.Fatal(err)
	}
	other := export(t, a, "open.org")
	if _, err := a.Restore("example.com", strings.NewReader(file), true); err != nil {
		t.Fatal(err)
	}
	if got := export(t, a, "example.com"); !strings.HasPrefix(got, file) || strings.Count(got, "/later") != 1 {
		t.Error("the later hit is gone")
	}
	if export(t, a, "open.org") != other {
		t.Error("another site changed")
	}

	// A bad file changes nothing.
	before := export(t, b, "example.com")
	for name, bad := range map[string]string{
		"cut off":    file[:len(file)-60],
		"bad number": strings.Replace(file, ",false,", ",maybe,", 1),
		"other site": other,
	} {
		if _, err := b.Restore("example.com", strings.NewReader(bad), true); err == nil {
			t.Error(name, "accepted")
		}
	}
	if export(t, b, "example.com") != before {
		t.Error("a bad file changed the data")
	}
}

func TestDeleteAndMergePages(t *testing.T) {
	s, srv := testServer(t)
	awkwardHits(t, s)
	owner := signIn(t, srv)
	before, other := stats(t, s, nil), export(t, s, "open.org")
	edit := func(action string, e pageEdit) int {
		b, _ := json.Marshal(e)
		code, _ := owner("POST", "/api/page/"+action, string(b))
		return code
	}
	page := func(i int) string { return fmt.Sprintf("/p,%d?q=\"x\"", i) }

	for _, bad := range []pageEdit{
		{"example.com", page(0), page(0)}, {"example.com", page(0), "javascript:1"}, {"example.com", page(0), ""},
		{"example.com", page(0), "/" + strings.Repeat("x", maxPath)}, {"nobody.com", page(0), "/new"},
	} {
		if c := edit("merge", bad); c != 400 {
			t.Errorf("merge %+v: %d", bad, c)
		}
	}
	if c := edit("merge", pageEdit{"example.com", "/unknown", "/new"}); c != 404 {
		t.Error("merged an unknown page:", c)
	}

	// The page that stays keeps its title, even if the other was read last.
	for i, e := range []Event{{Path: "/kept", Title: "Kept"}, {Path: "/gone", Title: "Gone"}} {
		e.TS, e.Site, e.ViewID = time.Now().UTC().AddDate(0, 0, i-10), "example.com", e.Path
		if err := s.Append("events", [][]driver.Value{e.row()}); err != nil {
			t.Fatal(err)
		}
	}
	title := func(path string) (n int, title string) {
		s.db.QueryRow(`select count(*), arg_max(title, ts) from events where path = ?`, path).Scan(&n, &title)
		return n, title
	}
	edit("merge", pageEdit{"example.com", "/gone", "/kept"})
	if n, got := title("/kept"); n != 2 || got != "Kept" {
		t.Errorf("merged: %d hits called %q", n, got)
	}
	edit("merge", pageEdit{"example.com", "/kept", "/renamed"})
	if n, got := title("/renamed"); n != 2 || got != "Kept" {
		t.Errorf("renamed: %d hits called %q", n, got)
	}

	// Merging moves visits but loses none.
	if c := edit("merge", pageEdit{"example.com", page(0), page(1)}); c != 204 {
		t.Fatal(c)
	}
	merged := stats(t, s, nil)
	if merged.Totals.Views != before.Totals.Views || *merged.Totals.Seconds != *before.Totals.Seconds || len(merged.Breakdowns["page"]) != 4 {
		t.Errorf("after merging: %+v, before: %+v", merged.Totals, before.Totals)
	}

	if _, body := owner("GET", "/api/page?site=example.com&path="+url.QueryEscape(page(1)), ""); !strings.HasPrefix(body, `{"views":13,"events":3,`) {
		t.Error("page:", body)
	}
	if c := edit("delete", pageEdit{"example.com", page(1), ""}); c != 204 {
		t.Fatal(c)
	}
	if left := stats(t, s, nil); left.Totals.Views != before.Totals.Views-13 {
		t.Errorf("after deleting: %+v", left.Totals)
	}
	var orphans int
	err := s.db.QueryRow(`select count(*) from engagement where view_id not in (select view_id from events)`).Scan(&orphans)
	if err != nil || orphans != 0 {
		t.Error("reading times left behind:", orphans, err)
	}
	if export(t, s, "open.org") != other {
		t.Error("another site changed")
	}
}

func TestSettings(t *testing.T) {
	_, srv := testServer(t)
	owner := signIn(t, srv)
	for body, want := range map[string]int{`{"period":"24h"}`: 204, `{"chart":"bars","summary":"hidden"}`: 204, `{"order":"pages,chart"}`: 204, `{"hidden":"speed,search"}`: 204, `{"hidden":"Speed"}`: 400, `{"order":"a,,b"}`: 400, `{"order":"<b>"}`: 400, `{"period":"2"}`: 400,
		`{"chart":"pie"}`: 400, `{"bars":"apart"}`: 204, `{"bars":"round"}`: 400, `{"column":"change"}`: 204, `{"column":"views"}`: 400, `{"sort":"visitors"}`: 204, `{"sort":"title"}`: 400, `{"theme":"classic"}`: 204, `{"theme":"pink"}`: 400, `{"period":"7","chart":"pie"}`: 400, `{"session_secret":"x"}`: 400, `{}`: 400, `null`: 400, `x`: 400} {
		if code, _ := owner("POST", "/api/settings", body); code != want {
			t.Errorf("%s: %d, want %d", body, code, want)
		}
	}
	// Guests open the dashboard the same way.
	if _, body := call(t, srv, "GET", "/api/viewer", ""); !strings.Contains(body, `"settings":{"bars":"apart","chart":"bars","column":"change","hidden":"speed,search","order":"pages,chart","period":"24h","sort":"visitors","summary":"hidden","theme":"classic"}`) {
		t.Error(body)
	}
	// Nothing brings the usual order back.
	owner("POST", "/api/settings", `{"order":""}`)
	if _, body := owner("GET", "/api/viewer", ""); !strings.Contains(body, `"order":"",`) {
		t.Error(body)
	}
}

// The last 24 hours are whole ones by the viewer's clock, also where it is half
// an hour off and where it changes.
func TestLastDay(t *testing.T) {
	for _, c := range []struct{ tz, now, start, end string }{
		{"UTC", "2026-06-02T10:20:30Z", "2026-06-01T11:00:00Z", "2026-06-02T11:00:00Z"},
		{"Asia/Kolkata", "2026-06-02T10:20:30Z", "2026-06-01T10:30:00Z", "2026-06-02T10:30:00Z"},
		{"Europe/Zurich", "2026-10-25T10:00:00Z", "2026-10-24T11:00:00Z", "2026-10-25T11:00:00Z"},
	} {
		now, _ := time.Parse(time.RFC3339, c.now)
		q, err := ParseQuery(httptest.NewRequest("GET", "/?site=x&hours=24&unit=day&tz="+c.tz, nil), now)
		if err != nil {
			t.Fatal(err)
		}
		at := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
		if at(q.Start) != c.start || at(q.FullEnd) != c.end || !q.End.Equal(now) {
			t.Errorf("%s: %s to %s, until %s", c.tz, at(q.Start), at(q.FullEnd), at(q.End))
		}
		if !q.PrevStart.Equal(q.Start.Add(-24*time.Hour)) || !q.PrevEnd.Equal(now.Add(-24*time.Hour)) {
			t.Errorf("%s: before, %s to %s", c.tz, q.PrevStart, q.PrevEnd)
		}
		if unit, starts := q.Buckets(); unit != "hour" || len(starts) != 24 {
			t.Errorf("%s: %d points by %s", c.tz, len(starts), unit)
		}
	}
	if _, err := ParseQuery(httptest.NewRequest("GET", "/?site=x&hours=5&tz=UTC", nil), time.Now()); err == nil {
		t.Error("5 hours are no period")
	}
}

// An hour of one day, by the viewer's clock, has its minutes and compares with
// the hour before, also across midnight and into the hour in progress.
func TestOneHour(t *testing.T) {
	now, _ := time.Parse(time.RFC3339, "2026-06-02T10:20:30Z")
	for _, c := range []struct{ tz, day, hour, start, end, until string }{
		{"UTC", "2026-06-01", "0", "2026-06-01T00:00:00Z", "2026-06-01T01:00:00Z", "2026-06-01T01:00:00Z"},
		{"Asia/Kolkata", "2026-06-02", "15", "2026-06-02T09:30:00Z", "2026-06-02T10:30:00Z", "2026-06-02T10:20:30Z"},
		{"Europe/Zurich", "2026-06-02", "23", "2026-06-02T21:00:00Z", "2026-06-02T22:00:00Z", "2026-06-02T21:00:00Z"},
	} {
		r := httptest.NewRequest("GET", "/?site=x&unit=day&tz="+c.tz+"&from="+c.day+"&to="+c.day+"&hour="+c.hour, nil)
		q, err := ParseQuery(r, now)
		if err != nil {
			t.Fatal(err)
		}
		at := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
		if at(q.Start) != c.start || at(q.FullEnd) != c.end || at(q.End) != c.until {
			t.Errorf("%s: %s to %s, until %s", c.tz, at(q.Start), at(q.FullEnd), at(q.End))
		}
		if !q.PrevStart.Equal(q.Start.Add(-time.Hour)) || !q.PrevEnd.Equal(q.PrevStart.Add(q.End.Sub(q.Start))) {
			t.Errorf("%s: before, %s to %s", c.tz, q.PrevStart, q.PrevEnd)
		}
		if unit, starts := q.Buckets(); unit != "minute" || len(starts) != 60 || !starts[59].Equal(q.Start.Add(59*time.Minute)) {
			t.Errorf("%s: %d points by %s", c.tz, len(starts), unit)
		}
	}
	for _, bad := range []string{"from=2026-06-01&to=2026-06-02&hour=3", "from=2026-06-01&to=2026-06-01&hour=24", "from=2026-06-01&to=2026-06-01&hour=x"} {
		if _, err := ParseQuery(httptest.NewRequest("GET", "/?site=x&tz=UTC&"+bad, nil), now); err == nil {
			t.Error(bad, "is no hour")
		}
	}
}

func TestPublicSite(t *testing.T) {
	_, srv := testServer(t)
	const period = "&from=2026-01-01&to=2026-01-02&tz=UTC"
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/api/viewer", 200},
		{"GET", "/api/skip?site=example.com", 403},
		{"GET", "/api/stats?site=open.org" + period, 200},
		{"GET", "/api/stats?site=example.com" + period, 401},
		{"GET", "/api/stats?site=example.com&site=open.org" + period, 401},
		{"GET", "/api/stats?site=open.org&site=example.com" + period, 200}, // The first counts, for both checks.
		{"GET", "/api/export.csv?site=open.org", 401},
		{"GET", "/api/page?site=open.org&path=/", 401},
		{"POST", "/api/page/delete", 401},
		{"POST", "/api/page/merge", 401},
		{"GET", "/api/compare?site=open.org&days=30", 200},
		{"GET", "/api/compare?site=example.com&days=30", 401},
		{"GET", "/api/search?site=open.org" + period, 401},
		{"GET", "/api/search/pages?term=x&site=open.org" + period, 401},
		{"GET", "/api/search-console", 401},
		{"POST", "/api/search-console", 401},
		{"POST", "/api/search-console/delete", 401},
		{"POST", "/api/search-console/record", 401},
		{"POST", "/api/search-console/verify", 401},
		{"POST", "/api/settings", 401},
		{"GET", "/api/ignore", 401},
		{"POST", "/api/ignore", 401},
		{"GET", "/api/security", 401},
		{"GET", "/api/codes/secret", 401},
		{"POST", "/api/codes/on", 401},
		{"POST", "/api/codes/off", 401},
		{"POST", "/api/codes/recovery", 401},
		{"POST", "/api/passkey/add", 401},
		{"POST", "/api/passkey/added", 401},
		{"POST", "/api/passkey/delete", 401},
		{"GET", "/api/signin", 200},
		{"POST", "/api/passkey/ask", 400}, // Without an address.
		{"POST", "/api/passkey/login", 401},
		{"POST", "/api/goal", 401},
		{"POST", "/api/goal/delete", 401},
		{"POST", "/api/note", 401},
		{"POST", "/api/note/delete", 401},
		{"GET", "/counter.json?site=open.org", 200},
		{"GET", "/counter.json?site=example.com", 404},
		{"GET", "/counter.svg?site=example.com", 404},
	} {
		if code, _ := call(t, srv, c.method, c.path, `{"site":"open.org","path":"/","into":"/b"}`); code != c.want {
			t.Errorf("guest: %s %s: %d, want %d", c.method, c.path, code, c.want)
		}
	}
	// The names of the other sites are not public either.
	if _, body := call(t, srv, "GET", "/api/viewer", ""); strings.TrimSpace(body) != `{"owner":false,"sites":["open.org"],"settings":{"bars":"joined","chart":"line","column":"goal","hidden":"","order":"","period":"30","sort":"views","summary":"shown","theme":"stone"}}` {
		t.Error("guest:", body)
	}
	if _, body := signIn(t, srv)("GET", "/api/viewer", ""); strings.TrimSpace(body) != `{"owner":true,"sites":["example.com","open.org"],"version":"dev","settings":{"bars":"joined","chart":"line","column":"goal","hidden":"","order":"","period":"30","sort":"views","summary":"shown","theme":"stone"}}` {
		t.Error("owner:", body)
	}
	code := 0
	for range 61 {
		code, _ = call(t, srv, "GET", "/api/stats?site=open.org", "")
	}
	if code != 429 {
		t.Error("no limit for guests:", code)
	}
}
