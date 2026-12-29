package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func add(t *testing.T, s *Store, list ...Event) {
	t.Helper()
	var rows [][]driver.Value
	for i, e := range list {
		e.Site = "example.com"
		if e.ViewID == "" {
			e.ViewID = fmt.Sprintf("%s-%d-%d", t.Name(), e.TS.UnixMicro(), i)
		}
		rows = append(rows, e.row())
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
}

func row(st *Stats, name, value string) Row {
	for _, r := range st.Breakdowns[name] {
		if r.Value == value {
			return r
		}
	}
	return Row{Value: "missing"}
}

func TestGoals(t *testing.T) {
	s, srv := testServer(t)
	owner := signIn(t, srv)
	now := time.Now().UTC().Add(-time.Millisecond)
	yesterday := now.AddDate(0, 0, -1)
	at := func(n int) time.Time { return now.Add(time.Duration(n-20) * time.Microsecond) }
	add(t, s,
		Event{TS: at(0), Visitor: 1, Path: "/post", Source: "Hacker News", Country: "CH", ViewID: "v1"},
		Event{TS: at(1), Visitor: 1, Path: "/thanks_you", Country: "CH", ViewID: "v2"},
		Event{TS: at(2), Visitor: 1, Name: "subscribe/post", Path: "/thanks_you", Detail: "footer", ViewID: "v2"},
		Event{TS: at(3), Visitor: 1, Name: "subscribe/about", Path: "/thanks_you", Detail: "footer", ViewID: "v2"},
		Event{TS: at(4), Visitor: 2, Path: "/post", Source: "Hacker News", Country: "DE", ViewID: "v3"},
		Event{TS: at(5), Visitor: 3, Path: "/thanksXyou", Source: "linkedin.com", Country: "DE", ViewID: "v4"},
		Event{TS: at(6), Visitor: 3, Name: "subscribe/x", Path: "/post", Detail: "top", ViewID: "v4"},
		Event{TS: yesterday, Visitor: 4, Path: "/", Source: "Hacker News", ViewID: "v5"},
		Event{TS: yesterday, Visitor: 4, Name: "subscribe/x", Path: "/", ViewID: "v5"},
	)
	for _, bad := range []string{`{"name":"","kind":"event","pattern":"x"}`, `{"name":"a","kind":"event","pattern":"**"}`,
		`{"name":"a","kind":"page","pattern":"about"}`, `{"name":"a","kind":"click","pattern":"x"}`, `{"id":"nope","name":"a","kind":"event","pattern":"x"}`} {
		if c, _ := owner("POST", "/api/goal?site=example.com", bad); c != 400 {
			t.Errorf("%s: %d", bad, c)
		}
	}
	for _, g := range []string{`{"name":"Sign-up","kind":"event","pattern":"subscribe/*"}`, `{"name":"Thanks","kind":"page","pattern":"/*thanks_you"}`} {
		if c, body := owner("POST", "/api/goal?site=example.com", g); c != 204 {
			t.Fatal(c, body)
		}
	}

	st := stats(t, s, nil)
	if len(st.Goals) != 2 || st.Goal != st.Goals[0].ID || st.Goals[0].Visitors != 2 || st.Goals[0].Previous != 1 {
		t.Fatalf("goals: %+v", st.Goals)
	}
	if st.Goals[1].Visitors != 1 {
		t.Error("_ in a pattern stands for itself only:", st.Goals[1])
	}
	for _, c := range []struct {
		name, value         string
		visitors, converted int
	}{{"source", "Hacker News", 2, 1}, {"source", "linkedin.com", 1, 1}, {"channel", "Social", 2, 1}, {"channel", "Other sites", 1, 1},
		{"page", "/post", 2, 1}, {"country", "DE", 2, 1}, {"entry", "/post", 2, 1}, {"event", "subscribe/x", 1, 1}} {
		if r := row(st, c.name, c.value); r.Visitors != c.visitors || r.Converted != c.converted {
			t.Errorf("%s %s: %+v", c.name, c.value, r)
		}
	}
	sum := 0
	for _, p := range st.Series {
		sum += p.Converted
	}
	if sum != 2 {
		t.Error("the chart has", sum, "conversions")
	}
	if st = stats(t, s, map[string]string{"source": "Hacker News"}); st.Goals[0].Visitors != 1 || row(st, "page", "/post").Converted != 1 {
		t.Errorf("filtered: %+v", st.Goals)
	}
	st = stats(t, s, map[string]string{"event": "subscribe/post"})
	if d := st.Breakdowns["detail"]; len(d) != 1 || d[0].Value != "footer" || d[0].Visitors != 1 {
		t.Errorf("details: %+v", d)
	}

	id := st.Goals[0].ID
	if c, _ := owner("POST", "/api/goal?site=open.org", `{"id":"`+id+`","name":"x","kind":"event","pattern":"x"}`); c != 400 {
		t.Error("changed another site's goal:", c)
	}
	owner("POST", "/api/goal/delete?site=example.com", `{"id":"`+id+`"}`)
	if st = stats(t, s, nil); len(st.Goals) != 1 || st.Goals[0].Name != "Thanks" {
		t.Errorf("after deleting: %+v", st.Goals)
	}
}

func TestNotes(t *testing.T) {
	s, srv := testServer(t)
	owner := signIn(t, srv)
	today := time.Now().UTC().Format(time.DateOnly)
	for body, want := range map[string]int{
		`{"day":"` + today + `","text":"On Hacker News"}`: 204, `{"day":"2020-01-01","text":"Long ago"}`: 204,
		`{"day":"today","text":"x"}`: 400, `{"day":"` + today + `","text":" "}`: 400,
	} {
		if c, _ := owner("POST", "/api/note?site=example.com", body); c != want {
			t.Error(body, c)
		}
	}
	n := stats(t, s, nil).Notes
	if len(n) != 1 || n[0].Text != "On Hacker News" {
		t.Fatalf("%+v", n)
	}
	owner("POST", "/api/note?site=example.com", `{"id":"`+n[0].ID+`","day":"`+today+`","text":"Changed"}`)
	if n = stats(t, s, nil).Notes; len(n) != 1 || n[0].Text != "Changed" {
		t.Errorf("%+v", n)
	}
	// Guests see statistics, not the owner's words.
	owner("POST", "/api/note?site=open.org", `{"day":"2026-01-01","text":"secret plan"}`)
	const path = "/api/stats?site=open.org&from=2026-01-01&to=2026-01-02&tz=UTC"
	if _, body := call(t, srv, "GET", path, ""); strings.Contains(body, "secret plan") {
		t.Error("a guest reads notes")
	}
	if _, body := owner("GET", path, ""); !strings.Contains(body, "secret plan") {
		t.Error("the owner does not")
	}
	owner("POST", "/api/note/delete?site=example.com", `{"id":"`+n[0].ID+`"}`)
	if n = stats(t, s, nil).Notes; len(n) != 0 {
		t.Errorf("%+v", n)
	}
}

func TestChannels(t *testing.T) {
	s, _ := testServer(t)
	want := map[string]string{"": "", "Google": "Search", "fr.search.yahoo.com": "Search", "ChatGPT": "AI assistants", "copilot.microsoft.com": "AI assistants",
		"LinkedIn": "Social", "X": "Social", "infosec.mastodon.social": "Social", "newsletter-2026-09": "Newsletters", "someone.substack.com": "Newsletters",
		"tldrproduct": "Newsletters", "vuink.com": "Other sites", "x.org": "Other sites", "spring-sale": "Campaigns", "it's": "Campaigns"}
	for source, channel := range want {
		var got string
		if err := s.db.QueryRow(`select `+channelSQL+` from (select ?::varchar as source)`, source).Scan(&got); err != nil || got != channel {
			t.Errorf("%q is in %q, want %q (%v)", source, got, channel, err)
		}
	}
	// What sourceNames calls search, social or AI must not end up among other sites.
	for _, name := range sourceNames {
		var got string
		s.db.QueryRow(`select `+channelSQL+` from (select ?::varchar as source)`, name).Scan(&got)
		if got == campaigns && name != "GitHub" {
			t.Errorf("%s has no channel", name)
		}
	}
}

func TestSpeedAndDepth(t *testing.T) {
	t.Parallel()
	s, srv := testServer(t)
	view := func(i int) string { return fmt.Sprintf("aaaaaaaaaaaaaa%02d", i) }
	for i := range 4 {
		path := "/fast"
		if i == 3 {
			path = "/slow"
		}
		post(t, srv, "1.1.1.1", "", `{"k":"view","s":"example.com","v":"`+view(i)+`","p":"`+path+`"}`)
		post(t, srv, "1.1.1.1", "", fmt.Sprintf(`{"k":"speed","s":"example.com","v":%q,"lcp":%d,"cls":0.05,"ttfb":100.4,"load":%d}`, view(i), 1000*(i+1), 2000*(i+1)))
		post(t, srv, "1.1.1.1", "", fmt.Sprintf(`{"k":"engage","s":"example.com","v":%q,"d":20,"y":%d}`, view(i), []int{0, 50, 52, 100}[i]))
	}
	// Sent again later, with more known; and nonsense.
	post(t, srv, "1.1.1.1", "", `{"k":"speed","s":"example.com","v":"`+view(0)+`","lcp":1000,"inp":80,"cls":0.2,"ttfb":100.4}`)
	post(t, srv, "1.1.1.1", "", `{"k":"speed","s":"example.com","v":"`+view(9)+`","lcp":1e300,"inp":-5}`)
	st := stats(t, s, nil)
	if p := st.Pace; p.Views != 4 || *p.LCP != 3250 || *p.INP != 80 || math.Abs(*p.CLS-0.0875) > 1e-9 || *p.TTFB != 100 || *p.Load != 6500 {
		b, _ := json.Marshal(p)
		t.Errorf("pace: %s", b)
	}
	if st.PrevPace.Views != 0 || st.PrevPace.LCP != nil || st.Depth != nil {
		t.Error("there is nothing to compare with, and no page open")
	}
	if r := row(st, "page", "/slow"); r.LCP == nil || *r.LCP != 4000 || r.LCPViews != 1 {
		t.Errorf("slow page: %+v", r)
	}
	if r := row(st, "page", "/fast"); r.LCPViews != 3 {
		t.Errorf("a view measured twice counts once: %+v", r)
	}
	st = stats(t, s, map[string]string{"page": "/fast"})
	share := map[int]float64{}
	for _, d := range st.Depth {
		share[d.Percent] = d.Share
	}
	if len(st.Depth) != 21 || share[0] != 1 || math.Abs(share[50]-2./3) > 1e-9 || share[55] != 0 || st.Pace.Views != 3 {
		t.Errorf("depth: %v", st.Depth)
	}
	// An export keeps it, and deleting the page removes it.
	file := export(t, s, "example.com")
	other, _ := testServer(t)
	if n, err := other.Restore("example.com", strings.NewReader(file), false); n != 4 || err != nil {
		t.Fatal(n, err)
	}
	if a, b := stats(t, s, nil).Pace, stats(t, other, nil).Pace; *a.LCP != *b.LCP || *a.INP != *b.INP || *a.CLS != *b.CLS || *a.Load != *b.Load {
		t.Error("speed differs after restoring")
	}
	if _, err := s.DeletePage(context.Background(), "example.com", "/slow"); err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow(`select count(*) from speed where view_id = ?`, view(3)).Scan(&n)
	if n != 0 {
		t.Error("speed left behind")
	}
}

func TestSourceQuality(t *testing.T) {
	s, _ := testServer(t)
	now := time.Now().UTC().Add(-time.Millisecond)
	add(t, s,
		Event{TS: now.Add(-9), Visitor: 1, Path: "/a", Source: "Google", ViewID: "q1"},
		Event{TS: now.Add(-8), Visitor: 1, Path: "/b", ViewID: "q2"}, // Still a visit from Google.
		Event{TS: now.Add(-7), Visitor: 2, Path: "/a", Source: "X", ViewID: "q3"},
		Event{TS: now.Add(-6), Visitor: 3, Path: "/a", Source: "Bing", ViewID: "q4"})
	for id, r := range map[string][2]int32{"q1": {10, 100}, "q2": {30, 20}, "q3": {5, 100}} {
		if err := s.Append("engagement", [][]driver.Value{Engagement{now, "example.com", id, r[0], r[1]}.row()}); err != nil {
			t.Fatal(err)
		}
	}
	st := stats(t, s, nil)
	if r := row(st, "source", "Google"); *r.Seconds != 20 || *r.Finished != 0.5 {
		t.Errorf("Google: %v %v", *r.Seconds, *r.Finished)
	}
	if r := row(st, "source", "Bing"); r.Seconds != nil || r.Finished != nil {
		t.Error("made up a reading time")
	}
	if r := row(st, "channel", "Search"); r.Visitors != 2 || *r.Seconds != 20 {
		t.Errorf("Search: %+v", r)
	}
}

// Nepal is 5:45 ahead of UTC, so hours there begin in the middle of ours.
func TestHours(t *testing.T) {
	s, _ := testServer(t)
	loc, _ := time.LoadLocation("Asia/Kathmandu")
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, loc) // A Monday.
	add(t, s,
		Event{TS: start.UTC(), Visitor: 1, Path: "/"},
		Event{TS: start.Add(59 * time.Minute).UTC(), Visitor: 2, Path: "/"},
		Event{TS: start.AddDate(0, 0, 13).Add(23 * time.Hour).UTC(), Visitor: 3, Path: "/"})
	q := Query{Site: "example.com", Loc: loc, PrevStart: start.AddDate(0, 0, -14), PrevEnd: start, Start: start, End: start.AddDate(0, 0, 14), FullEnd: start.AddDate(0, 0, 14)}
	st, err := s.Stats(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if st.Hours[0][0] != 1 || st.Hours[6][23] != 0.5 || st.Hours[0][1] != 0 {
		t.Errorf("%v", st.Hours)
	}
	q.End = start.AddDate(0, 0, 3)
	if st, _ = s.Stats(context.Background(), q); st.Hours != nil {
		t.Error("three days are no week")
	}
}

func TestCompare(t *testing.T) {
	s, srv := testServer(t)
	now := time.Now().UTC()
	began := now.AddDate(0, 0, -40)
	var list []Event
	visit := func(path string, after time.Duration, visitor int64) {
		list = append(list, Event{TS: began.Add(after), Visitor: visitor, Path: path, Title: "About " + path})
	}
	const day = 24 * time.Hour
	for i := range 12 {
		visit("/old", time.Duration(i)*time.Hour, int64(i))
		visit("/new", 10*day+time.Duration(i)*day, int64(100+i))
	}
	visit("/new", 10*day+30*time.Hour, 100) // Came back within a day; counts once.
	visit("/last", 39*day, 500)
	add(t, s, list...)

	runs, err := s.Compare(context.Background(), "example.com", nil, 7, now)
	if err != nil || len(runs) != 1 || runs[0].Path != "/new" || runs[0].Older || fmt.Sprint(runs[0].Days) != "[1 2 3 4 5 6 7]" {
		t.Errorf("by itself: %+v %v", runs, err)
	}
	runs, err = s.Compare(context.Background(), "example.com", []string{"/old", "/last", "/unknown"}, 30, now)
	if err != nil || len(runs) != 2 || fmt.Sprint(runs[0].Days) != "[1 1]" || !runs[1].Older || runs[1].Days[29] != 12 || runs[1].Title != "About /old" {
		t.Errorf("chosen: %+v %v", runs, err)
	}
	// A log file from a machine with a wrong clock.
	add(t, s, Event{TS: now.AddDate(0, 0, 9), Visitor: 1, Path: "/later"})
	if runs, err = s.Compare(context.Background(), "example.com", []string{"/later"}, 30, now); err != nil || len(runs) != 1 || fmt.Sprint(runs[0].Days) != "[1]" {
		t.Errorf("in the future: %+v %v", runs, err)
	}
	for path, want := range map[string]int{"/api/compare?site=open.org&days=30": 200, "/api/compare?site=example.com&days=30": 401, "/api/compare?site=open.org&days=0": 400} {
		if c, body := call(t, srv, "GET", path, ""); c != want {
			t.Error(path, c, body)
		}
	}
}

// google is a stand-in for Google that checks what it is sent.
func google(t *testing.T) (c *SearchConsole, asked *[]string, file []byte) {
	t.Helper()
	return googleWith(t, new(bool))
}

// googleWith also answers the questions that make the account an owner of
// open.org, once dns says the record is there.
func googleWith(t *testing.T, dns *bool) (c *SearchConsole, asked *[]string, file []byte) {
	t.Helper()
	owner := false
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	asked = &[]string{}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		p := strings.Split(r.FormValue("assertion"), ".")
		sum := sha256.Sum256([]byte(p[0] + "." + p[1]))
		sig, _ := base64.RawURLEncoding.DecodeString(p[2])
		claims, _ := base64.RawURLEncoding.DecodeString(p[1])
		var got struct{ Iss, Scope, Aud string }
		json.Unmarshal(claims, &got)
		if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, sum[:], sig) != nil || got.Iss != "gc@x.iam" || got.Aud != srv.URL+"/token" {
			http.Error(w, "bad assertion", 400)
			return
		}
		switch got.Scope {
		case searchScope:
			io.WriteString(w, `{"access_token":"tok","expires_in":3600}`)
		case ownerScope:
			io.WriteString(w, `{"access_token":"owner","expires_in":3600}`)
		default:
			http.Error(w, "bad scope", 400)
		}
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*asked = append(*asked, r.URL.EscapedPath()+" "+string(b))
		switch {
		case r.Method == "PUT" && r.Header.Get("Authorization") == "Bearer owner" && r.URL.EscapedPath() == "/api/sites/sc-domain:open.org" && owner:
			w.WriteHeader(204)
		case r.Header.Get("Authorization") != "Bearer tok":
			http.Error(w, "no", 401)
		case r.Method == "GET" && owner:
			io.WriteString(w, `{"siteEntry":[{"siteUrl":"https://www.example.com/","permissionLevel":"siteRestrictedUser"},{"siteUrl":"sc-domain:open.org","permissionLevel":"siteOwner"}]}`)
		case strings.Contains(r.URL.Path, "gone.org"):
			http.Error(w, "no", 403)
		case r.Method == "GET":
			io.WriteString(w, `{"siteEntry":[{"siteUrl":"https://www.example.com/","permissionLevel":"siteRestrictedUser"},{"siteUrl":"sc-domain:open.org","permissionLevel":"siteUnverifiedUser"}]}`)
		case strings.Contains(string(b), `"dimensions":["page"]`):
			io.WriteString(w, `{"rows":[
				{"keys":["https://www.example.com/a/"],"clicks":1,"impressions":10,"position":2},
				{"keys":["https://shop.example.com/a/"],"clicks":2,"impressions":5,"position":1},
				{"keys":["https://example.com/a/#part"],"clicks":3,"impressions":30,"position":6},
				{"keys":["https://www.example.com/"],"clicks":0,"impressions":4,"position":9}]}`)
		default:
			io.WriteString(w, `{"rows":[{"keys":["pragma model"],"clicks":12,"impressions":300,"ctr":0.04,"position":3.2}]}`)
		}
	})
	mux.HandleFunc("POST /verify/token", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*asked = append(*asked, "token "+string(b))
		if r.Header.Get("Authorization") != "Bearer owner" {
			http.Error(w, "no", 401)
			return
		}
		io.WriteString(w, `{"method":"DNS_TXT","token":"google-site-verification=abc"}`)
	})
	mux.HandleFunc("POST /verify/webResource", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*asked = append(*asked, "verify "+r.URL.RawQuery+" "+string(b))
		switch {
		case r.Header.Get("Authorization") != "Bearer owner":
			http.Error(w, "no", 401)
		case !*dns:
			http.Error(w, `{"error":{"code":400,"message":"The necessary verification token could not be found on your site."}}`, 400)
		default:
			owner = true
			io.WriteString(w, `{"id":"dns%3A%2F%2Fopen.org","owners":["gc@x.iam"]}`)
		}
	})
	oldToken := searchToken
	searchToken = srv.URL + "/token"
	t.Cleanup(func() { searchToken = oldToken })
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	file, _ = json.Marshal(map[string]string{"type": "service_account", "client_email": "gc@x.iam", "private_key_id": "1", "token_uri": "https://oauth2.googleapis.com/token",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	path := filepath.Join(t.TempDir(), "key.json")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	if c, err = OpenSearchConsole(path); err != nil {
		t.Fatal(err)
	}
	c.api, c.verifyAPI = srv.URL+"/api", srv.URL+"/verify"
	return c, asked, file
}

func TestSearchConsole(t *testing.T) {
	c, asked, _ := google(t)
	q := SearchQuery{"example.com", "2026-11-01", "2026-11-30", "/a.b/", "CH"}
	for range 2 { // The second answer comes from memory.
		terms, err := c.Terms(context.Background(), q)
		if err != nil || len(terms) != 1 || terms[0] != (SearchTerm{"pragma model", 12, 300, 0.04, 3.2}) {
			t.Fatal(terms, err)
		}
	}
	if len(*asked) != 2 || !strings.HasPrefix((*asked)[1], "/api/sites/https:%2F%2Fwww.example.com%2F/searchAnalytics/query ") {
		t.Fatal(*asked)
	}
	for _, part := range []string{`"startDate":"2026-11-01"`, `"expression":"che"`, `example\\.com/a\\.b/?$`} {
		if !strings.Contains((*asked)[1], part) {
			t.Errorf("%s is not in %s", part, (*asked)[1])
		}
	}
	// Google ends the sign-in early: the next question signs in again by itself.
	c.token = "ended"
	q.Page = "/other/"
	if _, err := c.Terms(context.Background(), q); err != nil || !c.signedIn() {
		t.Error("did not sign in again:", err)
	}
	// Google no longer shows the property: the list is asked for again next time.
	c.properties = []string{"sc-domain:gone.org"}
	q.Site = "gone.org"
	if _, err := c.Terms(context.Background(), q); err == nil || c.properties != nil {
		t.Error("kept a property Google refused:", err, c.properties)
	}
	// A site Google does not let this account see.
	q.Site = "open.org"
	if _, err := c.Terms(context.Background(), q); err == nil || !strings.Contains(err.Error(), "gc@x.iam") {
		t.Error(err)
	}
	if _, err := OpenSearchConsole("testdata/GeoIP2-City-Test.mmdb"); err == nil {
		t.Error("read a key from another file")
	}

	_, srv := testServer(t)
	const path = "/api/search?site=open.org&from=2026-01-01&to=2026-01-02"
	if code, _ := call(t, srv, "GET", path, ""); code != 401 {
		t.Error("guest:", code)
	}
	if _, body := signIn(t, srv)("GET", path, ""); strings.TrimSpace(body) != `{"connected":false,"terms":[]}` {
		t.Error(body)
	}
}

// mailbox is a small mail server that keeps what it gets.
func mailbox(t *testing.T) (addr string, got func() []string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	letters := make(chan string, 10)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(conn)
			fmt.Fprint(conn, "220 hi\r\n")
			for {
				line, err := r.ReadString('\n')
				if err != nil {
					break
				}
				switch cmd := strings.ToUpper(strings.Fields(line)[0]); cmd {
				case "EHLO":
					fmt.Fprint(conn, "250-hi\r\n250 AUTH PLAIN\r\n")
				case "AUTH":
					fmt.Fprint(conn, "235 ok\r\n")
				case "DATA":
					fmt.Fprint(conn, "354 go\r\n")
					var b strings.Builder
					for {
						line, _ := r.ReadString('\n')
						if line == ".\r\n" || line == "" {
							break
						}
						b.WriteString(line)
					}
					letters <- b.String()
					fmt.Fprint(conn, "250 ok\r\n")
				case "QUIT":
					fmt.Fprint(conn, "221 bye\r\n")
				default:
					fmt.Fprint(conn, "250 ok\r\n")
				}
			}
			conn.Close()
		}
	}()
	return ln.Addr().String(), func() (out []string) {
		for len(letters) > 0 {
			out = append(out, <-letters)
		}
		return out
	}
}

func read(t *testing.T, raw string) (subject, text, html string) {
	t.Helper()
	m, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subject, _ = new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	_, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	parts := multipart.NewReader(m.Body, params["boundary"])
	for {
		p, err := parts.NextRawPart()
		if err == io.EOF {
			return subject, text, html
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(quotedprintable.NewReader(p))
		if strings.HasPrefix(p.Header.Get("Content-Type"), "text/html") {
			html = string(b)
		} else {
			text = string(b)
		}
	}
}

func testMailer(t *testing.T, addr string) *Mailer {
	t.Helper()
	fl := flag.NewFlagSet("", flag.ContinueOnError)
	from := mailFlags(fl)
	fl.Parse([]string{"-mail-to", "me@example.com, Zoë <you@example.com>", "-mail-link", "https://stats.example.com/", "-mail-tz", "Europe/Zurich"})
	m, err := from("smtp://user:pass%40word@" + addr)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestWeeklyMail(t *testing.T) {
	s, _ := testServer(t)
	addr, got := mailbox(t)
	m := testMailer(t, addr)
	ctx := context.Background()
	monday := time.Date(2026, 12, 14, 7, 30, 0, 0, time.UTC) // 8:30 in Zurich.
	for i := range 3 {
		add(t, s, Event{TS: monday.AddDate(0, 0, -3), Visitor: int64(i), Path: "/a", Title: "<b>Bold</b>\nnew", Source: "Google"})
	}
	add(t, s, Event{TS: monday.AddDate(0, 0, -10), Visitor: 9, Path: "/a"}, Event{TS: monday.Add(-time.Hour), Visitor: 10, Path: "/today"})
	if err := s.SaveGoal(ctx, "example.com", Goal{Name: "Read a", Kind: goalPage, Pattern: "/a"}); err != nil {
		t.Fatal(err)
	}

	for _, now := range []time.Time{monday.Add(-time.Hour), monday, monday.Add(time.Hour), monday.AddDate(0, 0, 3)} {
		if err := m.report(ctx, s, "example.com", now); err != nil {
			t.Fatal(err)
		}
	}
	all := got()
	if len(all) != 1 {
		t.Fatalf("%d mails, want one: not before eight, and once a week", len(all))
	}
	subject, text, html := read(t, all[0])
	if subject != "example.com: 3 visitors last week" {
		t.Error(subject)
	}
	for _, want := range []string{"from 7 December to 13 December, 200% more than the week before.", "Read a: 3 (100.0%)", "     3  <b>Bold</b> new", "     3  Google",
		"https://stats.example.com/?from=2026-12-07&site=example.com&to=2026-12-13"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is not in\n%s", want, text)
		}
	}
	if strings.Contains(html, "<b>") || !strings.Contains(html, "&lt;b&gt;Bold") || strings.Contains(text, "/today") {
		t.Error(html)
	}
	if !bytes.HasSuffix([]byte(strings.TrimSpace(all[0])), []byte("--")) {
		t.Error("the mail has no end")
	}
	// If the mail cannot be sent, the next try still has it to send.
	m.server, _ = url.Parse("smtp://127.0.0.1:1")
	if err := m.report(ctx, s, "example.com", monday.AddDate(0, 0, 7)); err == nil {
		t.Fatal("no error without a server")
	}
	m.server, _ = url.Parse("smtp://" + addr)
	if err := m.report(ctx, s, "example.com", monday.AddDate(0, 0, 7)); err != nil || len(got()) != 1 {
		t.Error("not sent again", err)
	}
}

func TestAlertMail(t *testing.T) {
	s, _ := testServer(t)
	addr, got := mailbox(t)
	m := testMailer(t, addr)
	ctx := context.Background()
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	var list []Event
	for d := 1; d <= 14; d++ {
		for i := range 6 { // Usually six at this time; more at another, which must not matter.
			list = append(list, Event{TS: now.AddDate(0, 0, -d).Add(-time.Minute), Visitor: int64(d*100 + i), Path: "/"})
		}
		for i := range 50 {
			list = append(list, Event{TS: now.AddDate(0, 0, -d).Add(-3 * time.Hour), Visitor: int64(d*1000 + i), Path: "/"})
		}
	}
	for i := range 29 {
		list = append(list, Event{TS: now.Add(-time.Duration(i+1) * time.Minute), Visitor: int64(-i - 1), Path: "/hot", Title: "Hot", Source: "Hacker News"})
	}
	add(t, s, list...)
	if err := m.alert(ctx, s, "example.com", now); err != nil || len(got()) != 0 {
		t.Fatal("29 are less than five times six", err)
	}
	add(t, s, Event{TS: now.Add(-time.Second), Visitor: -100, Path: "/hot", Title: "Hot", Source: "Hacker News"})
	for range 2 {
		if err := m.alert(ctx, s, "example.com", now); err != nil {
			t.Fatal(err)
		}
	}
	all := got()
	if len(all) != 1 {
		t.Fatalf("%d alerts, want one", len(all))
	}
	subject, text, _ := read(t, all[0])
	if subject != "example.com: 30 visitors in the last hour" || !strings.Contains(text, "usually 6") || !strings.Contains(text, "30  Hot") {
		t.Error(subject, text)
	}
}

func TestMailStates(t *testing.T) {
	monday := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		now  time.Time
		sent string
		want mailState
	}{
		{monday.Add(7 * time.Hour), "", mailWaiting},
		{monday.Add(8 * time.Hour), "", mailDue},
		{monday.AddDate(0, 0, 6), "2026-12-07", mailDue}, // The server was off until Sunday.
		{monday.Add(9 * time.Hour), "2026-12-14", mailSent},
		{monday.AddDate(0, 0, 7), "2026-12-14", mailWaiting},
	} {
		if got, of := weeklyState(c.now, c.sent); got != c.want || of.Weekday() != time.Monday {
			t.Error("weekly", c, got, of)
		}
	}
	for _, c := range []struct {
		sent        time.Time
		came, usual int
		want        mailState
	}{
		{time.Time{}, 19, 0, mailWaiting},
		{time.Time{}, 20, 0, mailDue},
		{time.Time{}, 49, 10, mailWaiting},
		{monday.Add(-time.Hour), 500, 1, mailSent},
		{monday.Add(-alertPause), 500, 1, mailDue},
	} {
		if got := alertState(monday, c.sent, c.came, c.usual); got != c.want {
			t.Error("alert", c, got)
		}
	}
}

// A mail server that never answers must not hold up the end of the program.
func TestMailStops(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	begun := time.Now()
	if err := testMailer(t, ln.Addr().String()).send(ctx, letter{Subject: "x"}); err == nil || time.Since(begun) > 5*time.Second {
		t.Error(err, time.Since(begun))
	}
}

func TestMailNeedsEncryption(t *testing.T) {
	addr, got := mailbox(t) // Without STARTTLS.
	m := testMailer(t, addr)
	if err := m.send(context.Background(), letter{Subject: "x"}); err != nil || len(got()) != 1 {
		t.Error("to this machine:", err)
	}
	for host, want := range map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true, "mail.example.com": false, "192.0.2.1": false, "localhost.example.com": false, "": false} {
		if isLocal(host) != want {
			t.Errorf("%q is local: %v", host, !want)
		}
	}
	defer func(old func(string) bool) { isLocalHost = old }(isLocalHost)
	isLocalHost = func(string) bool { return false }
	if err := m.send(context.Background(), letter{Subject: "x"}); err == nil || !strings.Contains(err.Error(), "STARTTLS") || len(got()) != 0 {
		t.Error("to another machine:", err)
	}
}

func TestMailFlags(t *testing.T) {
	for _, c := range []struct{ args, server string }{{"-mail-to=me@example.com", ""}, {"-mail-to=nobody", "smtp://x"}, {"-mail-to=me@example.com", "https://x"}} {
		fl := flag.NewFlagSet("", flag.ContinueOnError)
		from := mailFlags(fl)
		fl.Parse([]string{c.args})
		if _, err := from(c.server); err == nil {
			t.Error(c, "accepted")
		}
	}
	fl := flag.NewFlagSet("", flag.ContinueOnError)
	from := mailFlags(fl)
	fl.Parse([]string{"-mail-to=me@example.com"})
	if _, err := from("ftp://user:hunter2@x"); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Error("the error shows the password:", err)
	}
}

// keyForm is what Settings sends to add a key.
func keyForm(password string, file []byte) string {
	b, _ := json.Marshal(map[string]string{"password": password, "key": string(file)})
	return string(b)
}

func TestSearchConsoleKey(t *testing.T) {
	c, _, file := google(t)
	defer func(api string) { searchAPI = api }(searchAPI)
	searchAPI = c.api
	_, srv := testServer(t)
	owner := signIn(t, srv)
	if _, body := owner("GET", "/api/search-console", ""); strings.TrimSpace(body) != `{"state":"none","account":"","sites":[],"missing":[]}` {
		t.Error(body)
	}
	if code, _ := owner("POST", "/api/search-console", keyForm("secret", []byte(`{"type":"other"}`))); code != 400 {
		t.Error("took a file that is no key:", code)
	}
	// The key outlives the session, so an open dashboard is not enough to add one.
	for _, body := range []string{string(file), keyForm("", file), keyForm("wrong", file)} {
		if code, _ := owner("POST", "/api/search-console", body); code != 403 {
			t.Error("took a key without the password:", code)
		}
	}
	if _, body := owner("GET", "/api/search-console", ""); !strings.Contains(body, `"state":"none"`) {
		t.Error("kept a key without the password:", body)
	}
	// Google shows www.example.com to the account, and open.org only unverified.
	if code, body := owner("POST", "/api/search-console", keyForm("secret", file)); code != 200 || strings.TrimSpace(body) != `{"state":"stored","account":"gc@x.iam","sites":["example.com"],"missing":["open.org"]}` {
		t.Error(code, body)
	}
	const path = "/api/search?site=example.com&from=2026-01-01&to=2026-01-02"
	if _, body := owner("GET", path, ""); !strings.Contains(body, `"connected":true`) {
		t.Error(body)
	}
	if code, _ := owner("POST", "/api/search-console/delete", ""); code != 204 {
		t.Error(code)
	}
	if _, body := owner("GET", path, ""); !strings.Contains(body, `"connected":false`) {
		t.Error("still connected:", body)
	}
	if _, body := owner("GET", "/api/search-console", ""); !strings.Contains(body, `"state":"none"`) {
		t.Error("not none after removing:", body)
	}
}

// The key is kept across restarts, and one from -search-console cannot be changed.
func TestSearchKeySource(t *testing.T) {
	c, _, file := google(t)
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SetMeta(searchKeyMeta, string(file)); err != nil {
		t.Fatal(err)
	}
	a := &App{store: store}
	a.loadSearchKey(nil)
	if got, source := a.search.get(); got == nil || source != searchStored {
		t.Error("the saved key is not loaded:", source)
	}
	a = &App{store: store}
	a.loadSearchKey(c)
	if got, source := a.search.get(); got != c || source != searchFlag {
		t.Error("the flag does not win:", source)
	}
	saved := false
	if err := a.search.set(nil, func() error { saved = true; return nil }); err != errSearchFlag || saved {
		t.Error("removed the key of the flag:", err, saved)
	}
}

// A site Google does not show to the account is added with a DNS record.
func TestSearchConsoleDNS(t *testing.T) {
	dns := false
	c, asked, file := googleWith(t, &dns)
	defer func(api, verify string) { searchAPI, verifyAPI = api, verify }(searchAPI, verifyAPI)
	searchAPI, verifyAPI = c.api, c.verifyAPI
	_, srv := testServer(t)
	owner := signIn(t, srv)
	if code, _ := owner("POST", "/api/search-console/record?site=open.org", ""); code != 409 {
		t.Error("gave a record without a key:", code)
	}
	if code, body := owner("POST", "/api/search-console", keyForm("secret", file)); code != 200 || !strings.Contains(body, `"missing":["open.org"]`) {
		t.Fatal(code, body)
	}
	if code, _ := owner("POST", "/api/search-console/record?site=elsewhere.com", ""); code != 400 {
		t.Error("gave a record for a site it does not count:", code)
	}
	code, body := owner("POST", "/api/search-console/record?site=open.org", "")
	if code != 200 || strings.TrimSpace(body) != `{"record":"google-site-verification=abc","site":"open.org"}` {
		t.Error(code, body)
	}
	if code, body := owner("POST", "/api/search-console/verify?site=open.org", ""); code != 409 || !strings.Contains(body, "did not find the record") {
		t.Error("verified without the record:", code, body)
	}
	dns = true
	code, body = owner("POST", "/api/search-console/verify?site=open.org", "")
	if code != 200 || !strings.Contains(body, `"sites":["example.com","open.org"],"missing":[]`) {
		t.Error(code, body)
	}
	for _, want := range []string{`token {"site":{"identifier":"open.org","type":"INET_DOMAIN"},"verificationMethod":"DNS_TXT"}`, `verify verificationMethod=DNS_TXT {"site":{"identifier":"open.org","type":"INET_DOMAIN"}}`, "/api/sites/sc-domain:open.org "} {
		if !slices.Contains(*asked, want) {
			t.Errorf("never asked %s in %q", want, *asked)
		}
	}
}

func TestOwnerError(t *testing.T) {
	off := googleError{403, `www.googleapis.com answered 403 Forbidden: {"error":{"message":"Google Site Verification API has not been used in project 1 before or it is disabled."}}`}
	var bad badInput
	if !errors.As(ownerError(off), &bad) || !strings.Contains(string(bad), "turn on the Site Verification API") {
		t.Error(ownerError(off))
	}
	if other := (googleError{500, "x"}); ownerError(other) != error(other) {
		t.Error("changed another error")
	}
}

// Short periods that Google knows nothing of yet show its latest week.
func TestSearchWeek(t *testing.T) {
	now := time.Date(2026, 12, 17, 22, 40, 0, 0, time.UTC)
	for _, c := range []struct {
		name, from, to string
		week           bool
	}{
		{"today", "2026-12-17", "2026-12-17", true},
		{"tomorrow, where it is already", "2026-12-18", "2026-12-18", true},
		{"six days", "2026-12-12", "2026-12-17", true},
		{"a week", "2026-12-11", "2026-12-17", false},
		{"a month", "2026-11-18", "2026-12-17", false},
		{"the last day Google has", "2026-12-14", "2026-12-14", false},
		{"a day long ago", "2026-03-02", "2026-03-02", false},
	} {
		from, _ := time.Parse(time.DateOnly, c.from)
		to, _ := time.Parse(time.DateOnly, c.to)
		got := latestWeek(from, to, now)
		if (got != nil) != c.week || got != nil && *got != (searchWeek{"2026-12-08", "2026-12-14"}) {
			t.Errorf("%s: %v", c.name, got)
		}
	}

	c, asked, file := google(t)
	defer func(api string) { searchAPI = api }(searchAPI)
	searchAPI = c.api
	_, srv := testServer(t)
	owner := signIn(t, srv)
	if code, body := owner("POST", "/api/search-console", keyForm("secret", file)); code != 200 {
		t.Fatal(code, body)
	}
	today := time.Now().UTC()
	day := today.Format(time.DateOnly)
	first, last := today.AddDate(0, 0, -9).Format(time.DateOnly), today.AddDate(0, 0, -3).Format(time.DateOnly)
	_, body := owner("GET", "/api/search?site=example.com&from="+day+"&to="+day, "")
	if !strings.Contains(body, `"week":{"from":"`+first+`","to":"`+last+`"}`) || !strings.Contains(body, "pragma model") {
		t.Error(body)
	}
	if q := (*asked)[len(*asked)-1]; !strings.Contains(q, `"startDate":"`+first+`"`) || !strings.Contains(q, `"endDate":"`+last+`"`) {
		t.Error("asked Google for", q)
	}
	if _, body := owner("GET", "/api/search?site=example.com&from=2026-01-01&to=2026-01-31", ""); strings.Contains(body, "week") {
		t.Error(body)
	}
}

// A term opens to show its pages, with addresses of the same page as one.
func TestSearchPages(t *testing.T) {
	c, asked, file := google(t)
	defer func(api string) { searchAPI = api }(searchAPI)
	searchAPI = c.api
	s, srv := testServer(t)
	owner := signIn(t, srv)
	const path = "/api/search/pages?site=example.com&from=2026-01-01&to=2026-01-31&country=CH&term=pragma+model"
	if code, _ := owner("GET", path, ""); code != 400 {
		t.Error("answered without a key:", code)
	}
	if code, body := owner("POST", "/api/search-console", keyForm("secret", file)); code != 200 {
		t.Fatal(code, body)
	}
	day := time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
	err := s.Append("events", [][]driver.Value{
		Event{TS: day, Site: "example.com", Visitor: 1, Path: "/a", Title: "Old"}.row(),
		Event{TS: day.AddDate(0, 0, 1), Site: "example.com", Visitor: 1, Path: "/a", Title: "New"}.row(),
		Event{TS: day.AddDate(0, 0, 2), Site: "open.org", Visitor: 1, Path: "/a", Title: "Elsewhere"}.row(),
	})
	if err != nil {
		t.Fatal(err)
	}
	code, body := owner("GET", path, "")
	want := `[{"page":"/a","own":true,"title":"New","clicks":4,"impressions":40,"position":5},` +
		`{"page":"https://shop.example.com/a/","own":false,"clicks":2,"impressions":5,"position":1},` +
		`{"page":"/","own":true,"clicks":0,"impressions":4,"position":9}]`
	if code != 200 || strings.TrimSpace(body) != want {
		t.Errorf("%d %s\nwant %s", code, body, want)
	}
	for _, part := range []string{`{"dimension":"query","operator":"equals","expression":"pragma model"}`, `"expression":"che"`, `"startDate":"2026-01-01"`} {
		if q := (*asked)[len(*asked)-1]; !strings.Contains(q, part) {
			t.Errorf("%s is not in %s", part, q)
		}
	}
	// The list of terms and a term's pages are kept apart.
	if _, body := owner("GET", strings.Replace(path, "/pages", "", 1), ""); !strings.Contains(body, `"term":"pragma model"`) {
		t.Error(body)
	}
	if code, _ := owner("GET", strings.TrimSuffix(path, "pragma+model"), ""); code != 400 {
		t.Error("took no term:", code)
	}
}
