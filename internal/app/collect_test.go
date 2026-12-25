package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
)

const iphone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1"

// collector is a server whose Ingest the test can change.
func collector(t *testing.T) (*Store, *Ingest, *httptest.Server) {
	t.Helper()
	store, _ := testServer(t)
	auth, err := NewAuth(store, "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	geo, err := maxminddb.Open("testdata/GeoIP2-City-Test.mmdb")
	if err != nil {
		t.Fatal(err)
	}
	in := &Ingest{store: store, sites: map[string]bool{"example.com": true}, ipHeader: "X-Test-IP", geo: geo, auth: auth,
		apiKey: "0123456789abcdef", limit: &limiter{max: 1000, window: time.Minute}, omit: map[string]bool{}}
	srv := httptest.NewServer((&App{store: store, auth: auth, sites: []string{"example.com"}, guests: newGuestLimits()}).routes(in))
	t.Cleanup(func() { srv.Close(); geo.Close() })
	return store, in, srv
}

func events(t *testing.T, s *Store) []Event {
	t.Helper()
	rows, err := s.db.Query(`select * from events order by ts`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.TS, &e.Site, &e.Name, &e.Visitor, &e.ViewID, &e.Path, &e.Title, &e.Ref, &e.Source, &e.Campaign, &e.Browser,
			&e.OS, &e.Device, &e.Country, &e.Lang, &e.Imported, &e.Region, &e.BrowserVersion, &e.OSVersion, &e.Detail, &e.Fields); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func view(i int) string {
	return fmt.Sprintf(`{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaa%02d","p":"/a","t":"A","r":"https://lobste.rs/x","w":1400}`, i)
}

func TestRegionsAndVersions(t *testing.T) {
	s, _, srv := collector(t)
	post(t, srv, "81.2.69.142", "", view(1)) // London, in MaxMind's test data.
	post(t, srv, "216.160.83.56", "", view(2))
	e := events(t, s)
	if e[0].Country != "GB" || e[0].Region != "GB-ENG" || e[1].Region != "US-WA" || e[0].BrowserVersion != "140" || e[0].OSVersion != "" {
		t.Errorf("%+v", e)
	}
	st := stats(t, s, nil)
	if st.Breakdowns["region"] != nil || st.Breakdowns["browserVersion"] != nil {
		t.Error("details without their filter")
	}
	st = stats(t, s, map[string]string{"country": "GB", "browser": "Firefox"})
	if r := st.Breakdowns["region"]; len(r) != 1 || r[0].Value != "GB-ENG" || r[0].Title != "England" || r[0].Visitors != 1 {
		t.Errorf("regions: %+v", r)
	}
	if r := st.Breakdowns["browserVersion"]; len(r) != 1 || r[0].Value != "140" {
		t.Errorf("versions: %+v", r)
	}
	if st = stats(t, s, map[string]string{"region": "US-WA"}); st.Totals.Visitors != 1 {
		t.Errorf("filter by region: %+v", st.Totals)
	}
	for _, v := range []struct {
		in    string
		parts int
		want  string
	}{{"143.0.0.0", 1, "143"}, {"18.1.1", 2, "18.1"}, {"10.0", 2, "10"}, {"10_15_7", 2, "10.15"}, {"x86_64", 2, ""}, {"", 1, ""}, {"10", 2, "10"}} {
		if got := version(v.in, v.parts); got != v.want {
			t.Errorf("version(%q) = %q, want %q", v.in, got, v.want)
		}
	}
}

func TestIgnoreAndOmit(t *testing.T) {
	s, in, srv := collector(t)
	var err error
	if in.ignoreIPs, err = parsePrefixes("81.2.69.142, 10.0.0.0/8,2001:db8::/64"); err != nil {
		t.Fatal(err)
	}
	for _, ip := range []string{"81.2.69.142", "10.9.8.7", "2001:db8::1", "::ffff:10.1.1.1"} {
		if c := post(t, srv, ip, "", view(1)); c != 202 {
			t.Error(ip, c)
		}
	}
	if e := events(t, s); len(e) != 0 {
		t.Fatalf("counted ignored addresses: %+v", e)
	}
	if _, err := parsePrefixes("example.com"); err == nil {
		t.Error("a name is not an address")
	}

	for _, o := range omittable {
		in.omit[o] = true
	}
	for i := range 2 {
		post(t, srv, "216.160.83.56", "", view(i))
	}
	post(t, srv, "216.160.83.56", "", `{"k":"event","s":"example.com","v":"aaaaaaaaaaaaaa01","p":"/a","n":"signup"}`)
	post(t, srv, "216.160.83.56", "", `{"k":"engage","s":"example.com","v":"aaaaaaaaaaaaaa01","d":60,"y":95}`)
	e := events(t, s)
	if len(e) != 3 || e[0].Visitor == e[1].Visitor || e[1].Visitor != e[2].Visitor {
		t.Fatalf("without visitors, each view stands alone, with its events: %+v", e)
	}
	bare := Event{TS: e[0].TS, Site: "example.com", Visitor: e[0].Visitor, ViewID: e[0].ViewID, Path: "/a", Title: "A"}
	if e[0] != bare {
		t.Errorf("got  %+v\nwant %+v", e[0], bare)
	}
	if st := stats(t, s, nil); st.Totals.Seconds != nil {
		t.Error("stored reading time")
	}
	// Each one alone, so that none takes another along.
	for _, o := range omittable {
		in.omit = map[string]bool{o: true}
		h := hit{Kind: kindView, Site: "example.com", ViewID: "x", Path: "/", Ref: "https://lobste.rs/x", Width: 1400}
		e, err := in.event(time.Now().UTC(), h, sender{ip: "81.2.69.142", ua: iphone, lang: "de"})
		empty := ""
		for name, v := range map[string]string{"referrer": e.Ref + e.Source, "country": e.Country, "region": e.Region, "language": e.Lang,
			"browser": e.Browser + e.BrowserVersion, "system": e.OS + e.OSVersion, "device": e.Device} {
			if v == "" && !(o == "country" && name == "region") {
				empty += name
			}
		}
		if want := strings.NewReplacer("visitor", "", "reading", "", "speed", "").Replace(o); err != nil || empty != want {
			t.Errorf("omit %s left out %q %v", o, empty, err)
		}
	}
}

func TestPixel(t *testing.T) {
	s, _, srv := collector(t)
	get := func(query, referer, ua string) int {
		r, _ := http.NewRequest("GET", srv.URL+"/pixel.gif?"+query, nil)
		r.Header.Set("User-Agent", ua)
		r.Header.Set("Referer", referer)
		r.Header.Set("X-Test-IP", "1.1.1.1")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.Header.Get("Content-Type") != "image/gif" || resp.Header.Get("Cache-Control") != "no-store" {
			t.Error("headers:", resp.Header)
		}
		return resp.StatusCode
	}
	for _, c := range []struct {
		query, referer, ua string
		want               int
	}{
		{"site=example.com&path=/a%3Fid%3D1&title=Hello&source=letter", "https://www.example.com/", iphone, 200},
		{"site=example.com&path=/bot", "", "Googlebot/2.1 (+http://www.google.com/bot.html)", 200},
		{"site=example.com", "", iphone, 400},
		{"site=nobody.com&path=/", "", iphone, 403},
		{"site=example.com&path=/", "https://evil.com/", iphone, 403},
	} {
		if code := get(c.query, c.referer, c.ua); code != c.want {
			t.Errorf("%s: %d, want %d", c.query, code, c.want)
		}
	}
	e := events(t, s)
	if len(e) != 1 || e[0].Path != "/a?id=1" || e[0].Title != "Hello" || e[0].Source != "letter" || e[0].Device != "Phone" || e[0].Browser != "Safari" {
		t.Errorf("%+v", e)
	}
}

func TestAPI(t *testing.T) {
	s, in, srv := collector(t)
	in.ignoreIPs, _ = parsePrefixes("9.9.9.9")
	send := func(key, body string) (int, string) {
		t.Helper()
		r, _ := http.NewRequest("POST", srv.URL+"/api/hits", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b bytes.Buffer
		b.ReadFrom(resp.Body)
		return resp.StatusCode, strings.TrimSpace(b.String())
	}
	const ok = `{"path":"/ok"}`
	for name, c := range map[string]struct {
		key, body string
		want      int
	}{
		"no key":        {"", `{"site":"example.com","hits":[` + ok + `]}`, 401},
		"wrong key":     {"0123456789abcdeF", `{"site":"example.com","hits":[` + ok + `]}`, 401},
		"other site":    {in.apiKey, `{"site":"nobody.com","hits":[` + ok + `]}`, 403},
		"no hits":       {in.apiKey, `{"site":"example.com","hits":[]}`, 400},
		"too many":      {in.apiKey, `{"site":"example.com","hits":[` + strings.Repeat(ok+",", 1000) + ok + `]}`, 400},
		"one is wrong":  {in.apiKey, `{"site":"example.com","hits":[` + ok + `,{"path":"nope"}]}`, 400},
		"in the future": {in.apiKey, `{"site":"example.com","hits":[{"path":"/","time":"2999-01-01T00:00:00Z"}]}`, 400},
		"misspelled":    {in.apiKey, `{"site":"example.com","hits":[{"path":"/","titel":"x"}]}`, 400},
	} {
		if code, body := send(c.key, c.body); code != c.want {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	if e := events(t, s); len(e) != 0 {
		t.Fatalf("refused requests were counted: %+v", e)
	}

	// The browser's own visit and the server's event belong to one visitor.
	post(t, srv, "81.2.69.142", "", view(1))
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.RFC3339)
	code, body := send(in.apiKey, `{"site":"www.example.com","hits":[
		{"path":"/a","event":"paid","ip":"81.2.69.142","userAgent":"`+firefox+`","language":"de"},
		{"path":"/old","ip":"81.2.69.142","userAgent":"`+firefox+`","time":"`+yesterday+`"},
		{"path":"/x","visitor":"user 7"},{"path":"/y","visitor":"user 7"},{"path":"/z"},{"path":"/z"},
		{"path":"/mine","ip":"9.9.9.9"},{"path":"/bot","userAgent":"Googlebot/2.1"},{"path":"/spam","ref":"https://semalt.com/"}]}`)
	if code != 200 || body != `{"counted":6,"ignored":3}` {
		t.Fatal(code, body)
	}
	who := map[string][]int64{}
	for _, e := range events(t, s) {
		who[e.Path+e.Name] = append(who[e.Path+e.Name], e.Visitor)
	}
	if who["/a"][0] != who["/apaid"][0] || who["/a"][0] == who["/old"][0] || who["/x"][0] != who["/y"][0] || who["/z"][0] == who["/z"][1] {
		t.Errorf("visitors: %v", who)
	}
	// A hit from yesterday must not replace today's salt.
	post(t, srv, "81.2.69.142", "", view(2))
	if e := events(t, s); e[len(e)-1].Visitor != who["/a"][0] {
		t.Error("the visitor changed")
	}
	in.apiKey = ""
	if code, _ := send("", `{"site":"example.com","hits":[`+ok+`]}`); code != 404 {
		t.Error("the API works without a key:", code)
	}
}

func TestImportLog(t *testing.T) {
	s, in, _ := collector(t)
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	stamp := at.In(time.FixedZone("", 7200)).Format("02/Jan/2006:15:04:05 -0700")
	line := func(host, ip, request, status, ref, ua string) string {
		return fmt.Sprintf(`%s%s - - [%s] "%s" %s 1234 "%s" "%s"`, host, ip, stamp, request, status, ref, ua)
	}
	good := []string{
		line("", "81.2.69.142", "GET /a?id=7&utm_source=hn&token=x HTTP/1.1", "200", "https://lobste.rs/x", iphone),
		line("", "81.2.69.142", "GET /release-1.2 HTTP/1.1", "304", "https://example.com/a", iphone),
		line("www.example.com:443 ", "1.2.3.4", `GET /index.html HTTP/2.0`, "200", "-", `Mozilla/5.0 (X11; Linux x86_64; \"quoted\") Gecko/20100101 Firefox/140.0`),
		line("", "1.2.3.4", "GET /same HTTP/1.1", "200", "-", firefox),
		line("", "1.2.3.4", "GET /same HTTP/1.1", "200", "-", firefox),
		fmt.Sprintf(`1.2.3.4 - bob [%s] "GET /common HTTP/1.0" 200 -`, stamp),
	}
	bad := []string{
		line("", "1.2.3.4", "GET /style.css HTTP/1.1", "200", "-", firefox),
		line("", "1.2.3.4", "GET /app.webmanifest HTTP/1.1", "200", "-", firefox),
		line("", "1.2.3.4", "POST /a HTTP/1.1", "200", "-", firefox),
		line("", "1.2.3.4", "GET /wp-login.php HTTP/1.1", "404", "-", firefox),
		line("", "1.2.3.4", "GET /a HTTP/1.1", "301", "-", firefox),
		line("", "1.2.3.4", "GET /a HTTP/1.1", "200", "-", "Googlebot/2.1"),
		line("", "1.2.3.4", "GET /a HTTP/1.1", "200", "https://semalt.com/", firefox),
		line("other.org ", "1.2.3.4", "GET /a HTTP/1.1", "200", "-", firefox),
		line("", "3.5.140.2", "GET /a HTTP/1.1", "200", "-", firefox), // From a server at AWS.
	}
	file := strings.Join(append(good, bad...), "\n") + "\nnot a log line\n"
	run := func(file string) logResult {
		t.Helper()
		r, err := importFile(in, "example.com", strings.NewReader(file), importOptions{params: []string{"id"}})
		if err != nil {
			t.Fatal(err)
		}
		return r.(logResult)
	}
	if r := run(file); r != (logResult{Added: 6, Ignored: 9, Unreadable: 1}) {
		t.Fatalf("%+v", r)
	}
	e := events(t, s)
	if e[0].Path != "/a?id=7" || e[0].Source != "Hacker News" || e[0].Region != "GB-ENG" || e[0].Device != "Phone" || e[0].TS != at ||
		e[1].Path != "/release-1.2" || e[1].Source != "" || e[1].Visitor != e[0].Visitor {
		t.Errorf("%+v\n%+v", e[0], e[1])
	}
	// A stranger's request with a very long address does not stop the import.
	long := line("", "1.2.3.4", "GET /"+strings.Repeat("a", maxLogLine)+" HTTP/1.1", "200", "-", firefox)
	if r := run(good[3] + "\n" + long + "\n" + good[4] + "\n" + long); r.Added != 0 || r.Known != 2 || r.Unreadable != 2 {
		t.Errorf("with long lines: %+v", r)
	}
	// Again, gzipped, with one line more: only that one is new.
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	fmt.Fprintln(w, file+good[3])
	w.Close()
	if r := run(z.String()); r.Added != 1 || r.Known != 6 {
		t.Errorf("second run: %+v", r)
	}

	caddy := func(uri, host, typ string) string {
		return fmt.Sprintf(`{"level":"info","ts":%d.25,"logger":"http.log.access","msg":"handled request","request":{"remote_ip":"10.0.0.1","client_ip":"81.2.69.142","method":"GET","host":"%s","uri":"%s","headers":{"User-Agent":["%s"],"Accept-Language":["de-CH"]}},"status":200,"size":99,"resp_headers":{"Content-Type":["%s"]}}`,
			at.Unix(), host, uri, iphone, typ)
	}
	r := run(caddy("/feed", "example.com", "application/rss+xml") + "\n" + caddy("/caddy", "example.com", "text/html; charset=utf-8") + "\n" + caddy("/x", "other.org", "text/html"))
	if r != (logResult{Added: 1, Ignored: 2}) {
		t.Errorf("caddy: %+v", r)
	}
	for _, e := range events(t, s) {
		if e.Path == "/caddy" && (e.Lang != "de" || e.Country != "GB" || e.TS != at.Add(250*time.Millisecond)) {
			t.Errorf("caddy: %+v", e)
		}
	}
}

func TestDeleteBefore(t *testing.T) {
	s, _ := testServer(t)
	now := time.Now().UTC()
	for i, age := range []int{0, 5, 29, 31, 400} {
		e := Event{TS: now.AddDate(0, 0, -age), Site: "example.com", ViewID: fmt.Sprint(i), Path: "/"}
		g := Engagement{e.TS, e.Site, e.ViewID, 5, 5}
		if err := s.Append("events", [][]driver.Value{e.row()}); err != nil {
			t.Fatal(err)
		}
		if err := s.Append("engagement", [][]driver.Value{g.row()}); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.keepOnly(ctx, 30, nil); close(done) }()
	var views, reading int
	for range 100 {
		s.db.QueryRow(`select (select count(*) from events), (select count(*) from engagement)`).Scan(&views, &reading)
		if views < 5 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if views != 3 || reading != 3 {
		t.Errorf("%d views and %d reading times left, want 3", views, reading)
	}
}

func TestSearchAndUnits(t *testing.T) {
	s, _ := testServer(t)
	now := time.Now().UTC().Add(-time.Second)
	for i, e := range []Event{
		{Visitor: 1, Path: "/posts/1", Title: "Zürich by tram"},
		{Visitor: 2, Path: "/posts/1", Title: "Old title"}, // Same page, so it matches too.
		{Visitor: 3, Path: "/ZÜRICH", Title: ""},
		{Visitor: 4, Path: "/100%", Title: "Other"},
	} {
		e.TS, e.Site, e.ViewID = now.Add(time.Duration(i)*time.Microsecond), "example.com", fmt.Sprint(i)
		if err := s.Append("events", [][]driver.Value{e.row()}); err != nil {
			t.Fatal(err)
		}
	}
	query := func(extra string) *Stats {
		t.Helper()
		day := now.Format(time.DateOnly)
		r := httptest.NewRequest("GET", "/?site=example.com&tz=UTC&from="+day+"&to="+day+extra, nil)
		q, err := ParseQuery(r, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		st, err := s.Stats(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	for text, want := range map[string]int{"zürich": 3, "%": 1, "nothing": 0, "": 4, "'": 0} {
		if st := query("&f.search=" + url.QueryEscape(text)); st.Totals.Visitors != want {
			t.Errorf("search %q: %d visitors, want %d", text, st.Totals.Visitors, want)
		}
	}

	for _, c := range []struct{ from, to, ask, want string }{
		{"2026-01-01", "2026-01-31", "hour", "hour"}, {"2026-01-01", "2026-12-31", "hour", "week"}, // Too many hours.
		{"2026-01-01", "2026-12-31", "day", "day"}, {"2026-01-01", "2026-01-31", "month", "month"},
		{"2026-01-01", "2026-01-31", "week", "week"}, {"2026-01-01", "2026-01-31", "", "day"},
	} {
		r := httptest.NewRequest("GET", "/?site=x&tz=Europe/Zurich&from="+c.from+"&to="+c.to+"&unit="+c.ask, nil)
		q, err := ParseQuery(r, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if unit, starts := q.Buckets(); unit != c.want || len(starts) > maxPoints {
			t.Errorf("%+v: %s, %d points", c, unit, len(starts))
		}
	}
	if _, err := ParseQuery(httptest.NewRequest("GET", "/?site=x&tz=UTC&from=2026-01-01&to=2026-01-02&unit=year", nil), now); err == nil {
		t.Error("unknown unit accepted")
	}
}

// A database and an export from before some columns were there.
func TestOlderFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.duckdb")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	old := Event{TS: time.Now().UTC().Add(-time.Second).Truncate(time.Microsecond), Site: "example.com", ViewID: "1", Path: "/old", Browser: "Firefox"}
	if err := s.Append("events", [][]driver.Value{old.row()}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"events drop region", "events drop browser_version", "events drop os_version", "events drop detail", "events drop fields", "speed drop load"} {
		if _, err := s.db.Exec(`alter table ` + c); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if s, err = OpenStore(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	added := old
	added.Path, added.Region, added.BrowserVersion, added.TS = "/new", "CH-ZH", "140", old.TS.Add(time.Millisecond)
	if err := s.Append("events", [][]driver.Value{added.row()}); err != nil {
		t.Fatal(err)
	}
	if e := events(t, s); len(e) != 2 || e[0] != old || e[1] != added {
		t.Errorf("%+v", e)
	}
	if st := stats(t, s, map[string]string{"browser": "Firefox"}); len(st.Breakdowns["browserVersion"]) != 2 {
		t.Errorf("%+v", st.Breakdowns["browserVersion"])
	}

	var file strings.Builder
	for line := range strings.Lines(export(t, s, "example.com")) {
		f := strings.Split(strings.TrimSpace(line), ",")
		fmt.Fprintln(&file, strings.Join(f[:exportWidths[0]], ","))
	}
	if n, err := s.Restore("example.com", strings.NewReader(file.String()), true); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if e := events(t, s); len(e) != 2 || e[0] != old || e[1].Region != "" {
		t.Errorf("%+v", e)
	}
}

// GoatCounter's history has no slash at the end, but many sites' links do.
func TestOnePagePath(t *testing.T) {
	for in, want := range map[string]string{"/": "/", "//": "/", "/a/": "/a", "/a": "/a", "/a/b//": "/a/b", "/a/?id=1/": "/a?id=1/", "/?x=1": "/?x=1"} {
		if got := pagePath(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
	s, _, srv := collector(t)
	post(t, srv, "1.1.1.1", "", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaa01","p":"/posts/x/"}`)
	post(t, srv, "1.1.1.1", "", `{"k":"event","n":"signup","s":"example.com","v":"aaaaaaaaaaaaaa01","p":"/posts/x/"}`)
	post(t, srv, "1.1.1.2", "", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaa02","p":"/posts/x"}`)
	for _, e := range events(t, s) {
		if e.Path != "/posts/x" {
			t.Errorf("stored %s", e.Path)
		}
	}
	if err := s.SaveGoal(t.Context(), "example.com", Goal{Name: "Read x", Kind: goalPage, Pattern: "/posts/x/"}); err != nil {
		t.Fatal(err)
	}
	if st := stats(t, s, nil); st.Goals[0].Visitors != 2 || st.Goals[0].Pattern != "/posts/x" {
		t.Errorf("%+v", st.Goals)
	}
	if err := s.SaveGoal(t.Context(), "example.com", Goal{Name: "All", Kind: goalPage, Pattern: "*/"}); err == nil {
		t.Error("a goal for every page accepted")
	}
}

// Addresses left out in Settings count at once and after a restart, beside
// those of -ignore-ip.
func TestIgnoreSettings(t *testing.T) {
	s, in, _ := collector(t)
	in.ignoreIPs, _ = parsePrefixes("9.9.9.9")
	ask := func(method, body, ip string) (int, ignoreState) {
		t.Helper()
		r := httptest.NewRequest(method, "/api/ignore", strings.NewReader(body))
		r.Header.Set("X-Test-IP", ip)
		r = r.WithContext(context.WithValue(r.Context(), sessionGenKey{}, uint64(0)))
		w := httptest.NewRecorder()
		if method == "GET" {
			in.handleIgnore(w, r)
		} else {
			in.handleIgnoreSave(w, r)
		}
		var st ignoreState
		json.Unmarshal(w.Body.Bytes(), &st)
		return w.Code, st
	}
	if _, st := ask("GET", "", "2001:db8:1:2:3:4:5:6"); st.Here != "2001:db8:1:2::/64" || st.Ignored || len(st.Fixed) != 1 || len(st.Saved) != 0 {
		t.Errorf("%+v", st)
	}
	code, st := ask("POST", `["192.0.2.7", "2001:db8:1:2::/64", "192.0.2.7"]`, "192.0.2.7")
	if code != 200 || !st.Ignored || st.Here != "192.0.2.7" || !slices.Equal(st.Saved, []string{"192.0.2.7", "2001:db8:1:2::/64"}) {
		t.Errorf("%d %+v", code, st)
	}
	if !in.ignored("2001:db8:1:2:aaaa::1") || in.ignored("2001:db8:1:3::1") || !in.ignored("9.9.9.9") {
		t.Error("left out the wrong addresses")
	}
	if code, _ := ask("POST", `["example.com"]`, "192.0.2.7"); code != 400 || !in.ignored("192.0.2.7") {
		t.Error("took a name, or forgot the list:", code)
	}
	again := &Ingest{store: s}
	if err := again.loadIgnored(); err != nil || !again.ignored("192.0.2.7") {
		t.Error("forgot the list after a restart:", err)
	}
	if code, st := ask("POST", `[]`, "192.0.2.7"); code != 200 || st.Ignored || len(st.Saved) != 0 {
		t.Errorf("%d %+v", code, st)
	}
}

// A hit that comes while the database opens must wait and not be refused, so
// serve takes the address first: if it cannot, there is no database yet.
func TestAddressBeforeDatabase(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	t.Setenv("GOCOUNTER_PASSWORD", "secret")
	path := filepath.Join(t.TempDir(), "test.duckdb")
	if err := serve([]string{"-sites", "example.com", "-db", path, "-listen", taken.Addr().String()}); err == nil {
		t.Error("serve ran with an address that is taken")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the database was opened before the address was taken: %v", err)
	}
}
