package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"zgo.at/isbot"
)

// Page views from the log files of a web server: the common and combined
// formats of nginx and Apache, with or without the host in front, and the JSON
// lines of Caddy.

type logLine struct {
	ts                       time.Time
	host, ip, method, uri    string
	status                   int
	size, ref, ua, lang, typ string // typ is the Content-Type, if the log has it.
}

// Quotes inside a quoted field are escaped.
var combined = regexp.MustCompile(`^(?:(\S+) )?(\S+) \S+ \S+ \[([^\]]+)\] "((?:[^"\\]|\\.)*)" (\d{3}) (\S+)(?: "((?:[^"\\]|\\.)*)" "((?:[^"\\]|\\.)*)")?`)

func parseLogLine(line string) (l logLine, ok bool) {
	if strings.HasPrefix(line, "{") {
		return parseCaddy(line)
	}
	f := combined.FindStringSubmatch(line)
	if f == nil {
		return l, false
	}
	ts, err := time.Parse("02/Jan/2006:15:04:05 -0700", f[3])
	request := strings.Fields(f[4]) // GET /path HTTP/1.1
	if err != nil || len(request) < 2 {
		return l, false
	}
	host, _, _ := strings.Cut(f[1], ":")
	l = logLine{ts: ts.UTC(), host: host, ip: f[2], method: request[0], uri: request[1], size: f[6], ref: f[7], ua: f[8]}
	l.status, _ = strconv.Atoi(f[5])
	return l, true
}

func parseCaddy(line string) (l logLine, ok bool) {
	var c struct {
		TS      json.RawMessage `json:"ts"`
		Status  int             `json:"status"`
		Size    int             `json:"size"`
		Headers http.Header     `json:"resp_headers"`
		Request struct {
			RemoteIP string      `json:"remote_ip"`
			ClientIP string      `json:"client_ip"` // Behind a proxy that Caddy trusts.
			Method   string      `json:"method"`
			Host     string      `json:"host"`
			URI      string      `json:"uri"`
			Headers  http.Header `json:"headers"`
		} `json:"request"`
	}
	if json.Unmarshal([]byte(line), &c) != nil || c.Request.URI == "" {
		return l, false
	}
	var text string
	if sec, err := strconv.ParseFloat(string(c.TS), 64); err == nil {
		l.ts = time.UnixMicro(int64(sec * 1e6)).UTC()
	} else if json.Unmarshal(c.TS, &text) != nil {
		return l, false
	} else if t, err := time.Parse(time.RFC3339Nano, text); err != nil {
		return l, false
	} else {
		l.ts = t.UTC()
	}
	r := c.Request
	l.host, _, _ = strings.Cut(r.Host, ":")
	l.ip, l.method, l.uri, l.status, l.size = r.ClientIP, r.Method, r.URI, c.Status, strconv.Itoa(c.Size)
	if l.ip == "" {
		l.ip = r.RemoteIP
	}
	l.ref, l.ua, l.lang, l.typ = r.Headers.Get("Referer"), r.Headers.Get("User-Agent"), r.Headers.Get("Accept-Language"), c.Headers.Get("Content-Type")
	return l, true
}

// files are the endings of what pages load. All else is a page: "/about",
// "/index.html", "/release-1.2".
var files = regexp.MustCompile(`(?i)\.(css|m?js|map|json|xml|rss|atom|txt|md|csv|pdf|zip|gz|png|jpe?g|gif|svg|webp|avif|ico|woff2?|ttf|otf|eot|mp[34]|webm|ogg|wasm|webmanifest)$`)

// isPage tells pages from pictures, styles, redirects and errors.
func (l logLine) isPage(u *url.URL) bool {
	if l.method != http.MethodGet || l.status != http.StatusOK && l.status != http.StatusNotModified {
		return false
	}
	if l.typ != "" {
		return strings.HasPrefix(l.typ, "text/html")
	}
	return !files.MatchString(u.Path)
}

type logResult struct {
	Added, Known, Ignored, Unreadable int
}

func (r logResult) String() string {
	return fmt.Sprintf("Added %d page views. Left out %d added before, %d requests that are not visits (files, errors, bots, other sites) and %d unreadable lines.",
		r.Added, r.Known, r.Ignored, r.Unreadable)
}

// ImportLog adds the page views in a log file. Lines that were added before are
// left out, so files may overlap and a second run adds nothing.
func (in *Ingest) ImportLog(site string, r io.Reader, params []string) (res logResult, err error) {
	type view struct {
		id  string
		row []driver.Value
	}
	var views []view
	var first, last time.Time
	seen := map[string]int{}
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" {
			continue
		}
		l, ok := parseLogLine(line)
		if !ok {
			res.Unreadable++
			continue
		}
		u, err := url.ParseRequestURI(l.uri)
		if err != nil || !strings.HasPrefix(u.Path, "/") || !l.isPage(u) || l.host != "" && normalizeHost(l.host) != site ||
			l.ua != "" && isbot.Is(isbot.UserAgent(l.ua)) || in.ignored(l.ip) {
			res.Ignored++
			continue
		}
		if l.ref == "-" {
			l.ref = ""
		}
		q := u.Query()
		h := hit{Kind: kindView, Site: site, Path: withParams(u, params), Ref: l.ref, Source: q.Get("utm_source"), Campaign: q.Get("utm_campaign")}
		if h.Source == "" {
			h.Source = q.Get("ref")
		}
		if h.spam() {
			res.Ignored++
			continue
		}
		// The id recognises the line later. It is made without the address and the
		// browser, which could be guessed from it. Equal lines are numbered.
		key := strings.Join([]string{site, l.ts.Format(time.RFC3339Nano), l.uri, l.ref, l.size}, "\x00")
		seen[key]++
		sum := sha256.Sum256([]byte(key + "\x00" + strconv.Itoa(seen[key])))
		h.ViewID = "log-" + hex.EncodeToString(sum[:12])

		// Most logs have whole seconds. Microseconds keep the order of the lines,
		// which decides a visit's entry page and source.
		ts := l.ts
		if ts.Nanosecond() == 0 {
			ts = ts.Add(time.Duration(len(views)%1_000_000) * time.Microsecond)
		}
		e, err := in.event(ts, h, sender{ip: l.ip, ua: l.ua, lang: l.lang})
		if err != nil {
			return res, err
		}
		if len(views) == 0 || ts.Before(first) {
			first = ts
		}
		if len(views) == 0 || ts.After(last) {
			last = ts
		}
		views = append(views, view{h.ViewID, e.row()})
	}
	if err := lines.Err(); err != nil {
		return res, err
	}
	if len(views) == 0 {
		return res, nil
	}

	rows, err := in.store.db.QueryContext(context.Background(), `
		select view_id from events where site = ? and view_id like 'log-%' and ts between ? and ?`,
		site, first.Add(-time.Second), last.Add(time.Second))
	if err != nil {
		return res, err
	}
	defer rows.Close()
	known := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return res, err
		}
		known[id] = true
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return res, err
	}
	var added [][]driver.Value
	for _, v := range views {
		if known[v.id] {
			res.Known++
		} else {
			added = append(added, v.row)
		}
	}
	res.Added = len(added)
	return res, in.store.Append("events", added)
}

// withParams adds the named query parameters to a path, as script.js does.
func withParams(u *url.URL, params []string) string {
	path, all, kept := u.EscapedPath(), u.Query(), []string{}
	for _, p := range params {
		if all.Has(p) {
			kept = append(kept, url.QueryEscape(p)+"="+url.QueryEscape(all.Get(p)))
		}
	}
	if len(kept) > 0 {
		path += "?" + strings.Join(kept, "&")
	}
	return path
}
