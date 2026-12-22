package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"
)

// The counter shows on a site itself how many people visited a page, or all of
// it: as a picture, or as JSON for pages that draw it themselves. It says nothing
// else, and works only for sites in -counter and -public.

// How old a count may be. Strangers can ask for any page as often as they like,
// so each site is counted as a whole, and no more often than this.
const counterAge = time.Minute

// How many pages of a site are counted ahead: those with the most views. Others
// are counted when someone asks. Strangers choose the pages of the hits they
// send, so there can be any number of them.
var countedPages = 20_000

type pageCount struct {
	Visitors int `json:"visitors"` // Distinct people per day, as in the dashboard.
	Views    int `json:"views"`
}

type siteCount struct {
	all   pageCount
	pages map[string]pageCount
	more  bool // There are pages that are not in pages.
}

// siteCounter keeps the last count of a site, also when it failed, so that a
// count that takes too long is not tried again with every request.
type siteCounter struct {
	mu    sync.Mutex // Held while counting, so that others wait for the same count.
	count siteCount
	err   error
	at    time.Time
}

type counters struct {
	sites []string
	limit limiter // Per address, for pages that are counted one by one.
	mu    sync.Mutex
	known map[string]*siteCounter
}

func newCounters(sites []string) counters {
	return counters{sites: sites, limit: limiter{max: 60, window: time.Minute}}
}

func (a *App) handleCounter(w http.ResponseWriter, r *http.Request) {
	h, q := w.Header(), r.URL.Query()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Cross-Origin-Resource-Policy", "cross-origin")
	site := q.Get("site")
	if !slices.Contains(a.counters.sites, site) && !slices.Contains(a.public, site) {
		http.Error(w, "no counter for this site: start GoCounter with -counter and its name", http.StatusNotFound)
		return
	}
	c, err := a.counters.of(a.store, site)
	if err != nil {
		http.Error(w, "could not count", http.StatusInternalServerError)
		return
	}
	n := c.all
	if path := q.Get("path"); path != "" {
		path = pagePath(path)
		var known bool
		if n, known = c.pages[path]; !known && c.more {
			if !a.counters.limit.Allow(limitKey(clientIP(r, a.auth.ipHeader))) {
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
			if n, err = a.store.countPage(r.Context(), site, path); err != nil {
				if r.Context().Err() == nil {
					slog.Error("counter", "site", site, "err", err)
				}
				http.Error(w, "could not count", http.StatusInternalServerError)
				return
			}
		}
	}
	h.Set("Cache-Control", "public, max-age="+strconv.Itoa(int(counterAge.Seconds())))
	if r.URL.Path == "/counter.json" {
		writeJSON(w, n)
		return
	}
	h.Set("Content-Type", "image/svg+xml")
	fmt.Fprint(w, counterSVG(n.Visitors))
}

func (c *counters) of(s *Store, site string) (siteCount, error) {
	c.mu.Lock()
	if c.known == nil {
		c.known = map[string]*siteCounter{}
	}
	k := c.known[site]
	if k == nil {
		k = &siteCounter{}
		c.known[site] = k
	}
	c.mu.Unlock()

	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.at.IsZero() && time.Since(k.at) < counterAge {
		return k.count, k.err
	}
	// Not the request's context: others wait for this count too.
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()
	k.count, k.err = s.countPages(ctx, site)
	k.at = time.Now()
	if k.err != nil {
		slog.Error("counter", "site", site, "err", k.err)
	}
	return k.count, k.err
}

func (s *Store) countPages(ctx context.Context, site string) (siteCount, error) {
	n := siteCount{pages: map[string]pageCount{}}
	rows, err := s.db.QueryContext(ctx, `
		select path, count(distinct visitor), count(*) as views, grouping(path) = 1 as whole
		from events where site = ? and name = '' group by grouping sets ((path), ())
		order by whole desc, views desc limit ?`, site, 1+countedPages+1)
	if err != nil {
		return n, err
	}
	defer rows.Close()
	for rows.Next() {
		var path *string
		var c pageCount
		var all bool
		if err := rows.Scan(&path, &c.Visitors, &c.Views, &all); err != nil {
			return n, err
		}
		switch {
		case all:
			n.all = c
		case len(n.pages) == countedPages:
			n.more = true
		default:
			n.pages[*path] = c
		}
	}
	return n, rows.Err()
}

func (s *Store) countPage(ctx context.Context, site, path string) (c pageCount, err error) {
	err = s.db.QueryRowContext(ctx, `select count(distinct visitor), count(*) from events where site = ? and name = '' and path = ?`,
		site, path).Scan(&c.Visitors, &c.Views)
	return c, err
}

// counterSVG is plain text in the reader's light or dark colours.
func counterSVG(visitors int) string {
	text := thousands(visitors) + " visitors"
	if visitors == 1 {
		text = "1 visitor"
	}
	width := len(text) * 13 / 2 // Fonts differ, so textLength makes it fit.
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="%s">`+
		`<style>text{font:14px system-ui,sans-serif;fill:#57606a}@media(prefers-color-scheme:dark){text{fill:#a3aab3}}</style>`+
		`<text x="0" y="15" textLength="%d" lengthAdjust="spacingAndGlyphs">%s</text></svg>`, width, text, width, text)
}

// thousands writes 12345 as 12,345.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
