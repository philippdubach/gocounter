package main

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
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
	in := &Ingest{store: store, sites: map[string]bool{"example.com": true}, ipHeader: "X-Test-IP", limit: &limiter{max: 1000, window: time.Minute}}
	srv := httptest.NewServer((&App{store, []string{"example.com"}}).routes(auth, in))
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
	for _, p := range []string{"/api/sites", "/api/stats", "/api/export.csv?site=example.com"} {
		r, err := http.Get(srv.URL + p)
		if err != nil || r.StatusCode != 401 {
			t.Errorf("%s without a cookie: %v %v", p, r.StatusCode, err)
		}
	}
	if r, _ := http.Post(srv.URL+"/api/login", "", strings.NewReader(`{"password":"wrong"}`)); r.StatusCode != 401 || len(r.Cookies()) != 0 {
		t.Error("wrong password accepted")
	}
	r, _ := http.Post(srv.URL+"/api/login", "", strings.NewReader(`{"password":"secret"}`))
	if len(r.Cookies()) != 1 {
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
	c := r.Cookies()[0]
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
	if code, _ := get("/api/sites", c); code != 401 {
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
		if n, err := s.ImportGoatCounter("example.com", strings.NewReader(csv)); err != nil || n != 3 {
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
	if _, err := s.ImportGoatCounter("example.com", strings.NewReader(csv+"/x,,0,,,,1,0,,,,,1,nonsense\n")); err == nil {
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
