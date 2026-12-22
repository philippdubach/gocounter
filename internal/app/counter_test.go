package app

import (
	"database/sql/driver"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCounter(t *testing.T) {
	s, _ := testServer(t)
	auth, err := NewAuth(s, "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: s, auth: auth, sites: []string{"example.com", "open.org", "closed.org"}, public: []string{"open.org"},
		guests: newGuestLimits(), counters: newCounters([]string{"example.com"})}
	srv := httptest.NewServer(app.routes(&Ingest{store: s}))
	defer srv.Close()

	now := time.Now().UTC().Truncate(time.Microsecond)
	var rows [][]driver.Value
	add := func(site, path, name string, visitor int64) {
		rows = append(rows, Event{TS: now, Site: site, Visitor: visitor, ViewID: fmt.Sprintf("%024x", len(rows)), Path: path, Name: name}.row())
	}
	for i := range int64(1200) {
		add("example.com", "/", "", i)
	}
	add("example.com", "/", "", 1) // Again.
	add("example.com", "/über?id=1&b=2", "", 1)
	add("example.com", "/", "signup", 5000) // Not a view.
	add("closed.org", "/", "", 1)
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{
		"?site=example.com":        `{"visitors":1200,"views":1202}`,
		"?site=example.com&path=/": `{"visitors":1200,"views":1201}`,
		"?site=example.com&path=%2F%C3%BCber%2F%3Fid%3D1%26b%3D2": `{"visitors":1,"views":1}`,
		"?site=example.com&path=/none":                            `{"visitors":0,"views":0}`,
		"?site=open.org":                                          `{"visitors":0,"views":0}`, // Public, without hits.
	} {
		if code, body := call(t, srv, "GET", "/counter.json"+path, ""); code != 200 || strings.TrimSpace(body) != want {
			t.Errorf("%s: %d %s, want %s", path, code, body, want)
		}
	}
	for _, path := range []string{"", "?site=closed.org", "?site=nobody.com", "?site=closed.org&site=example.com"} {
		for _, kind := range []string{"/counter.json", "/counter.svg"} {
			if code, body := call(t, srv, "GET", kind+path, ""); code != 404 || strings.Contains(body, "1") {
				t.Errorf("%s%s: %d %s", kind, path, code, body)
			}
		}
	}
	// A picture others may show, and that browsers can read.
	resp, err := http.Get(srv.URL + "/counter.svg?site=example.com")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var svg struct {
		Text string `xml:"text"`
	}
	if err := xml.NewDecoder(resp.Body).Decode(&svg); err != nil || svg.Text != "1,200 visitors" {
		t.Errorf("picture says %q, %v", svg.Text, err)
	}
	for name, want := range map[string]string{"Content-Type": "image/svg+xml", "Access-Control-Allow-Origin": "*", "Cross-Origin-Resource-Policy": "cross-origin", "Cache-Control": "public, max-age=60"} {
		if got := resp.Header.Get(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}

	// Counted again only after a minute.
	if err := s.Append("events", [][]driver.Value{Event{TS: now, Site: "example.com", Visitor: 9999, ViewID: "a", Path: "/"}.row()}); err != nil {
		t.Fatal(err)
	}
	if _, body := call(t, srv, "GET", "/counter.json?site=example.com", ""); !strings.Contains(body, "1200") {
		t.Error("counted too early:", body)
	}
	app.counters.mu.Lock()
	old := app.counters.known["example.com"]
	old.at = old.at.Add(-counterAge)
	app.counters.known["example.com"] = old
	app.counters.mu.Unlock()
	if _, body := call(t, srv, "GET", "/counter.json?site=example.com", ""); !strings.Contains(body, "1201") {
		t.Error("not counted again:", body)
	}

	// Only the pages with the most views are kept. Others are counted one by one,
	// and not for one address as often as it likes.
	defer func(n int) { countedPages = n }(countedPages)
	countedPages = 1
	app.counters.limit.max = 2
	old.at = time.Time{}
	for i, want := range []string{`{"visitors":1201,"views":1202}`, `{"visitors":1,"views":1}`, `{"visitors":0,"views":0}`} {
		path := []string{"/", "%2F%C3%BCber%2F%3Fid%3D1%26b%3D2", "/none"}[i]
		if code, body := call(t, srv, "GET", "/counter.json?site=example.com&path="+path, ""); code != 200 || strings.TrimSpace(body) != want {
			t.Errorf("one page kept, %s: %d %s, want %s", path, code, body, want)
		}
	}
	if kept := len(old.count.pages); kept != 1 {
		t.Errorf("%d pages kept", kept)
	}
	for path, want := range map[string]int{"/other": 429, "/": 200} {
		if code, _ := call(t, srv, "GET", "/counter.json?site=example.com&path="+path, ""); code != want {
			t.Errorf("after the limit, %s: %d, want %d", path, code, want)
		}
	}
	// A count that failed is not tried again with every request.
	old.err, old.at = errors.New("too slow"), time.Now()
	if code, _ := call(t, srv, "GET", "/counter.json?site=example.com", ""); code != 500 {
		t.Errorf("after an error: %d", code)
	}

	for n, want := range map[int]string{0: "0 visitors", 1: "1 visitor", 999: "999 visitors", 1000: "1,000 visitors", 1234567: "1,234,567 visitors"} {
		if svg := counterSVG(n); !strings.Contains(svg, ">"+want+"<") {
			t.Errorf("%d: %s", n, svg)
		}
	}
}
