//go:build demo

package app

// The demo at gocounter.philippd.workers.dev is the dashboard without a server. Demo
// makes up a year of visits to a blog that does not exist, asks the real handlers
// every question a click on the dashboard can lead to, and saves each answer as a
// file. ui/src/demo.ts answers the dashboard's requests from those files; both
// name a file with demoKey.

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mileusna/useragent"
)

// DemoSite is the made-up site of the demo.
const DemoSite = "blog.example.com"

// Demo writes the answers of the demo into out, for visits up to now. r and c
// are the release and commit that the demo says it shows.
func Demo(out string, now time.Time, r, c string) error {
	release, commit = r, c
	now = now.UTC()
	tmp, err := os.MkdirTemp("", "gocounter-demo")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	store, err := OpenStore(filepath.Join(tmp, "demo.duckdb"))
	if err != nil {
		return err
	}
	defer store.Close()
	if err := demoVisits(store, now); err != nil {
		return err
	}
	auth, err := NewAuth(store, "demo-password-not-used-anywhere", "")
	if err != nil {
		return err
	}
	in := &Ingest{store: store, sites: map[string]bool{DemoSite: true}, auth: auth, limit: &limiter{max: 1 << 20, window: time.Minute}}
	app := &App{store: store, auth: auth, sites: []string{DemoSite}, guests: newGuestLimits()}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	crawl := &demoCrawl{h: app.routes(in), out: out, now: now, today: now.Truncate(24 * time.Hour), opened: map[string]bool{}}
	if err := crawl.signIn(); err != nil {
		return err
	}
	return crawl.all()
}

// demoKey names the file of an answer: the path and the sorted query, with tz left
// out and from and to as days before today. A demo opened in any time zone then
// finds the answers that were made in UTC.
func demoKey(path string, q url.Values, today time.Time) string {
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range q {
			if k != "tz" && !yield(k) {
				return
			}
		}
	})
	var pairs []string
	for _, k := range keys {
		for _, v := range q[k] {
			if d, err := time.Parse(time.DateOnly, v); err == nil && (k == "from" || k == "to") {
				v = strconv.Itoa(int(d.Sub(today).Hours() / 24))
			}
			pairs = append(pairs, k+"="+v)
		}
	}
	sum := sha256.Sum256([]byte(path + "?" + strings.Join(pairs, "&")))
	return hex.EncodeToString(sum[:8])
}

// The blog. Posts get visitors from the day they appear, many on their first days.
type demoPage struct {
	path, title, author, topic string
	age                        int     // Days since it appeared.
	pull                       float64 // How many visitors it draws, against the others.
}

var demoPages = []demoPage{
	{"/", "Field notes", "", "", 9999, 5},
	{"/about", "About", "", "", 9999, 0.8},
	{"/newsletter", "Newsletter", "", "", 9999, 0.4},
	{"/archive", "All posts", "", "", 9999, 0.6},
	{"/posts/one-sqlite-file", "One SQLite file is enough", "Ann", "Databases", 360, 2.2},
	{"/posts/reading-time", "What reading time really measures", "Ravi", "Design", 320, 1.1},
	{"/posts/cache-headers", "Cache headers, slowly explained", "Ann", "Web", 290, 1.4},
	{"/posts/go-iterators", "Iterators in Go after two years", "Ravi", "Go", 250, 1.6},
	{"/posts/no-cookies", "Counting visitors without cookies", "Ann", "Privacy", 210, 1.9},
	{"/posts/duckdb-appender", "Fast inserts with DuckDB's appender", "Ravi", "Databases", 170, 1.2},
	{"/posts/small-servers", "The case for small servers", "Ann", "Web", 130, 1.5},
	{"/posts/state-machines-ui", "State machines for buttons", "Ravi", "Design", 95, 1.0},
	{"/posts/backups", "Backups I have actually restored", "Ann", "Databases", 60, 1.3},
	{"/posts/release-notes", "Writing release notes people read", "Ravi", "Writing", 34, 1.0},
	{"/posts/time-zones", "Every day starts somewhere", "Ann", "Go", 12, 1.4},
	{"/posts/quiet-dashboards", "Quiet dashboards", "Ravi", "Design", 3, 1.2},
}

// Days on which a post reached the front page of a large site, in days before now.
var demoPeaks = map[int]string{12: "/posts/time-zones", 95: "/posts/state-machines-ui", 210: "/posts/no-cookies", 290: "/posts/cache-headers"}

type demoChoice struct {
	value  string
	weight float64
}

var demoSources = []demoChoice{
	{"", 30}, {"https://www.google.com/", 28}, {"https://duckduckgo.com/", 6}, {"https://www.bing.com/", 3},
	{"https://news.ycombinator.com/", 6}, {"https://lobste.rs/", 3}, {"https://www.reddit.com/r/programming/", 4},
	{"https://mastodon.social/", 3}, {"https://www.linkedin.com/", 3}, {"https://github.com/", 2},
	{"https://bsky.app/", 2}, {"https://kagi.com/", 1}, {"https://another-blog.example.org/links/", 1},
	{"newsletter", 5},
}

// Countries and their regions; the regions' names are those of ISO 3166-2.
type demoCountry struct {
	code    string
	weight  float64
	regions [][2]string
}

var demoCountries = []demoCountry{
	{"US", 32, [][2]string{{"CA", "California"}, {"NY", "New York"}, {"WA", "Washington"}, {"TX", "Texas"}, {"MA", "Massachusetts"}}},
	{"DE", 11, [][2]string{{"BE", "Berlin"}, {"BY", "Bavaria"}, {"HH", "Hamburg"}}},
	{"GB", 9, [][2]string{{"ENG", "England"}, {"SCT", "Scotland"}}},
	{"CH", 5, [][2]string{{"ZH", "Zurich"}, {"GE", "Geneva"}, {"BE", "Bern"}}},
	{"FR", 5, [][2]string{{"IDF", "Île-de-France"}, {"ARA", "Auvergne-Rhône-Alpes"}}},
	{"NL", 4, [][2]string{{"NH", "North Holland"}, {"ZH", "South Holland"}}},
	{"CA", 4, [][2]string{{"ON", "Ontario"}, {"BC", "British Columbia"}, {"QC", "Quebec"}}},
	{"IN", 5, [][2]string{{"KA", "Karnataka"}, {"MH", "Maharashtra"}}},
	{"BR", 3, [][2]string{{"SP", "São Paulo"}}},
	{"JP", 3, [][2]string{{"13", "Tokyo"}}},
	{"AU", 3, [][2]string{{"NSW", "New South Wales"}, {"VIC", "Victoria"}}},
	{"SE", 2, [][2]string{{"AB", "Stockholm County"}}},
	{"ES", 2, [][2]string{{"MD", "Madrid"}, {"CT", "Catalonia"}}},
	{"PL", 2, [][2]string{{"14", "Mazowieckie"}}},
	{"IT", 2, [][2]string{{"25", "Lombardy"}}},
	{"FI", 1, [][2]string{{"18", "Uusimaa"}}},
	{"SG", 1, nil},
	{"ZA", 1, [][2]string{{"GP", "Gauteng"}}},
}

// Browsers, with the width of their screens.
type demoAgent struct {
	ua     string
	width  int
	weight float64
}

var demoAgents = []demoAgent{
	{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36", 1536, 22},
	{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36", 1512, 16},
	{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Safari/605.1.15", 1440, 10},
	{"Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1", 393, 14},
	{"Mozilla/5.0 (Linux; Android 16; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36", 412, 11},
	{"Mozilla/5.0 (X11; Linux x86_64; rv:146.0) Gecko/20100101 Firefox/146.0", 1920, 7},
	{"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:146.0) Gecko/20100101 Firefox/146.0", 1920, 6},
	{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0", 1600, 6},
	{"Mozilla/5.0 (Linux; Android 15; SAMSUNG SM-S921B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/29.0 Chrome/136.0.0.0 Mobile Safari/537.36", 384, 3},
	{"Mozilla/5.0 (iPad; CPU OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1", 820, 2},
	{"Mozilla/5.0 (Android 16; Mobile; rv:146.0) Gecko/146.0 Firefox/146.0", 412, 2},
}

var demoLanguages = []demoChoice{
	{"en-US,en;q=0.9", 40}, {"en-GB,en;q=0.9", 10}, {"de-DE,de;q=0.9,en;q=0.8", 12}, {"fr-FR,fr;q=0.9", 5},
	{"es-ES,es;q=0.9", 4}, {"pt-BR,pt;q=0.9", 3}, {"ja-JP,ja;q=0.9", 3}, {"nl-NL,nl;q=0.9", 3}, {"zh-CN,zh;q=0.9", 2}, {"sv-SE,sv;q=0.9", 2},
}

func demoPick[T any](r *rand.Rand, list []T, weight func(T) float64) T {
	var sum float64
	for _, x := range list {
		sum += weight(x)
	}
	n := r.Float64() * sum
	for _, x := range list {
		if n -= weight(x); n < 0 {
			return x
		}
	}
	return list[len(list)-1]
}

// demoVisits fills the store with a year of visits up to now. Each day comes from
// its own seed, so the same day looks the same in every build.
func demoVisits(store *Store, now time.Time) error {
	today := now.Truncate(24 * time.Hour)
	for _, c := range demoCountries {
		for _, rg := range c.regions {
			if err := store.NameRegion(c.code+"-"+rg[0], rg[1]); err != nil {
				return err
			}
		}
	}
	for back := 400; back >= 0; back-- {
		day := today.AddDate(0, 0, -back)
		events, engagement, speed := demoDay(day, back, now)
		for _, t := range []struct {
			name string
			rows [][]driver.Value
		}{{"events", events}, {"engagement", engagement}, {"speed", speed}} {
			if len(t.rows) > 0 {
				if err := store.Append(t.name, t.rows); err != nil {
					return err
				}
			}
		}
	}
	ctx := context.Background()
	for _, g := range []Goal{
		{Name: "Newsletter signup", Kind: goalEvent, Pattern: "Newsletter signup"},
		{Name: "Read about the authors", Kind: goalPage, Pattern: "/about"},
		{Name: "Read a post", Kind: goalPage, Pattern: "/posts/*"},
	} {
		if err := store.SaveGoal(ctx, DemoSite, g); err != nil {
			return err
		}
	}
	for back, text := range map[int]string{
		12: "On the front page of Hacker News", 95: "Shared on Lobsters", 210: "Linked from a newsletter with 40,000 readers",
		150: "Started the newsletter", 45: "New design of the blog",
	} {
		if err := store.SaveNote(ctx, DemoSite, Note{Day: today.AddDate(0, 0, -back).Format(time.DateOnly), Text: text}); err != nil {
			return err
		}
	}
	return nil
}

// demoDay makes the rows of one day, back days before today, up to now.
func demoDay(day time.Time, back int, now time.Time) (events, engagement, speed [][]driver.Value) {
	r := rand.New(rand.NewPCG(uint64(day.Unix()), 7))
	// More readers as the year goes on, fewer at weekends.
	visitors := 150 + 120*float64(400-back)/400
	if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
		visitors *= 0.68
	}
	visitors *= 0.85 + 0.3*r.Float64()
	peakPage, peakAge := "", -1
	for p, path := range demoPeaks {
		if a := p - back; a >= 0 && a < 4 && (peakAge < 0 || a < peakAge) {
			peakPage, peakAge = path, a
		}
	}
	if peakAge >= 0 {
		visitors += 2400 / math.Pow(3, float64(peakAge))
	}
	for i := range int(visitors) {
		// Most read in the afternoon of Europe and the morning of America.
		hour := math.Mod(r.NormFloat64()*4.5+15, 24)
		if hour < 0 {
			hour += 24
		}
		ts := day.Add(time.Duration(hour*float64(time.Hour)) + time.Duration(r.IntN(60))*time.Second)
		if ts.After(now) {
			continue
		}
		e, en, sp := demoVisit(r, ts, back, i, peakPage)
		events = append(events, e...)
		engagement = append(engagement, en...)
		speed = append(speed, sp...)
	}
	return events, engagement, speed
}

// demoVisit makes the views of one visitor, and what they did.
func demoVisit(r *rand.Rand, ts time.Time, back, n int, peak string) (events, engagement, speed [][]driver.Value) {
	live := slices.DeleteFunc(slices.Clone(demoPages), func(p demoPage) bool { return p.age < back })
	first := demoPick(r, live, func(p demoPage) float64 {
		w := p.pull
		if age := p.age - back; age < 7 {
			w *= 4 - float64(age)/2 // New posts draw more.
		}
		return w
	})
	source := demoPick(r, demoSources, func(c demoChoice) float64 { return c.weight }).value
	if peak != "" && r.Float64() < 0.75 {
		first = live[slices.IndexFunc(live, func(p demoPage) bool { return p.path == peak })]
		source = []string{"https://news.ycombinator.com/", "https://lobste.rs/", "https://www.reddit.com/r/programming/"}[r.IntN(3)]
	}
	agent := demoPick(r, demoAgents, func(a demoAgent) float64 { return a.weight })
	ua := useragent.Parse(agent.ua)
	country := demoPick(r, demoCountries, func(c demoCountry) float64 { return c.weight })
	region := ""
	if len(country.regions) > 0 {
		region = country.code + "-" + country.regions[r.IntN(len(country.regions))][0]
	}
	lang := acceptedLanguage(demoPick(r, demoLanguages, func(c demoChoice) float64 { return c.weight }).value)
	visitor := hashID("demo", ts.Format(time.DateOnly), strconv.Itoa(n))
	views := 1
	for views < 5 && r.Float64() < 0.28 {
		views++
	}
	page, ref, utm := first, source, ""
	if source == "newsletter" {
		ref, utm = "", "newsletter"
	}
	for v := range views {
		id := fmt.Sprintf("%016x%08x", uint64(visitor), uint32(v))[:24]
		e := Event{TS: ts, Site: DemoSite, Visitor: visitor, ViewID: id, Path: page.path, Title: page.title,
			Browser: ua.Name, BrowserVersion: version(ua.Version, 1), OS: ua.OS, OSVersion: version(ua.OSVersion, 2),
			Device: device(agent.width), Country: country.code, Region: region, Lang: lang}
		if v == 0 {
			e.Ref, e.Source = parseRef(ref, DemoSite)
			if utm != "" {
				e.Source, e.Campaign = sourceName(utm), "weekly"
			}
		}
		if page.author != "" {
			e.Fields = sentFields(map[string]string{"author": page.author, "topic": page.topic})
		}
		events = append(events, e.row())
		// Reading: long on posts, short elsewhere, and longer from people who stay.
		read := math.Exp(r.NormFloat64()*0.9 + 3.2)
		if page.author == "" {
			read /= 3
		}
		scroll := int32(min(100, 15+read*1.4+r.Float64()*40))
		engagement = append(engagement, Engagement{ts.Add(time.Duration(read) * time.Second), DemoSite, id, int32(read), scroll}.row())
		if v == 0 && r.Float64() < 0.8 {
			lcp := int32(math.Exp(r.NormFloat64()*0.45 + 7))
			speed = append(speed, Speed{ts, DemoSite, id, lcp, int32(math.Exp(r.NormFloat64()*0.6 + 4.2)),
				int32(r.ExpFloat64() * 30), int32(math.Exp(r.NormFloat64()*0.5 + 5)), lcp + int32(r.IntN(900))}.row())
		}
		if page.author != "" && r.Float64() < 0.03 {
			events = append(events, demoEvent(e, "Newsletter signup", "footer", ts.Add(time.Duration(read/2)*time.Second)))
		}
		if r.Float64() < 0.06 {
			events = append(events, demoEvent(e, "Outbound link", []string{"https://duckdb.org/docs/", "https://go.dev/blog/", "https://sqlite.org/whentouse.html", "https://developer.mozilla.org/"}[r.IntN(4)], ts.Add(time.Duration(read)*time.Second)))
		}
		ts = ts.Add(time.Duration(read+5) * time.Second)
		page = live[r.IntN(len(live))]
	}
	return events, engagement, speed
}

func demoEvent(view Event, name, detail string, ts time.Time) []driver.Value {
	e := view
	e.TS, e.Name, e.Detail, e.Title, e.Fields = ts, name, detail, "", ""
	return e.row()
}

// demoCrawl asks the handlers as the signed-in owner and keeps their answers.
type demoCrawl struct {
	h          http.Handler
	cookie     []*http.Cookie
	out        string
	now, today time.Time
	files      int
	opened     map[string]bool // Periods behind the points of charts, asked for once.
}

func (c *demoCrawl) signIn() error {
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"password":"demo-password-not-used-anywhere"}`)))
	c.cookie = w.Result().Cookies()
	if w.Code >= 300 || len(c.cookie) == 0 {
		return fmt.Errorf("demo sign-in: %d %s", w.Code, w.Body)
	}
	return nil
}

// get keeps the answer to one request, if there is one.
func (c *demoCrawl) get(path string, q url.Values) []byte {
	req := httptest.NewRequest("GET", path+"?"+q.Encode(), nil)
	for _, k := range c.cookie {
		req.AddCookie(k)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		return nil
	}
	c.save(path, q, w.Body.Bytes())
	return w.Body.Bytes()
}

func (c *demoCrawl) save(path string, q url.Values, body []byte) {
	if err := os.WriteFile(filepath.Join(c.out, demoKey(path, q, c.today)+".json"), body, 0o644); err == nil {
		c.files++
	}
}

func (c *demoCrawl) day(back int) string { return c.today.AddDate(0, 0, back).Format(time.DateOnly) }

// back is the number of days from today to day, the opposite of c.day.
func (c *demoCrawl) back(day string) int {
	t, _ := time.Parse(time.DateOnly, day)
	return int(t.Sub(c.today).Hours() / 24)
}

func (c *demoCrawl) stats(from, to int, extra ...string) *Stats {
	q := url.Values{"site": {DemoSite}, "tz": {"UTC"}}
	if from == 1 { // The last 24 hours.
		q.Set("hours", "24")
	} else {
		q.Set("from", c.day(from))
		q.Set("to", c.day(to))
	}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	var st Stats
	if body := c.get("/api/stats", q); body == nil || json.Unmarshal(body, &st) != nil {
		return nil
	}
	return &st
}

// open asks for the periods that a click on a point of a chart opens, as
// pointPeriod in ui/src/lib/stats.ts finds them: the hours of the last 30
// days, the period that the dashboard opens with, and the weeks and months of
// the latest periods, cut to the period from to. The days are among the spans
// of all.
func (c *demoCrawl) open(st *Stats, from, to string, latest bool) {
	for _, p := range st.Series {
		start, err := time.Parse("2006-01-02T15:04:05", p.Start)
		// The page may stay open into the next hour.
		if err != nil || start.After(c.now.Add(time.Hour)) {
			continue
		}
		day := start.Format(time.DateOnly)
		q := url.Values{"site": {DemoSite}, "tz": {"UTC"}, "from": {day}, "to": {day}}
		switch st.Unit {
		case "hour":
			if start.Before(c.today.AddDate(0, 0, -29)) {
				continue
			}
			q.Set("hour", strconv.Itoa(start.Hour()))
		case "week", "month":
			if !latest {
				continue
			}
			end := start.AddDate(0, 0, 6)
			if st.Unit == "month" {
				end = start.AddDate(0, 1, -1)
			}
			q.Set("from", max(day, from))
			q.Set("to", min(end.Format(time.DateOnly), to))
		default:
			continue
		}
		if key := q.Encode(); !c.opened[key] {
			c.opened[key] = true
			c.get("/api/stats", q)
			// An hour shows the search terms of its day, which all asks for.
			if st.Unit != "hour" {
				c.search(c.back(q.Get("from")), c.back(q.Get("to")), &Stats{})
			}
		}
	}
}

func (c *demoCrawl) all() error {
	for _, path := range []string{"/api/viewer", "/api/signin", "/api/security", "/api/ignore", "/api/search-console"} {
		c.get(path, url.Values{})
	}
	// The presets, and three steps back with the arrows. 1 is the last 24 hours.
	type span struct{ from, to int }
	var spans []span
	for _, days := range []int{1, 7, 30, 90, 365} {
		for k := range 4 {
			spans = append(spans, span{-(days - 1) - k*days, -k * days})
		}
	}
	spans = append(spans, span{1, 0})
	for back := 1; back <= 90; back++ {
		spans = append(spans, span{-back, -back})
	}
	// A filter, a goal or a unit stays when the arrows step back, so the presets
	// get them at every step, with the rows of the latest period too.
	var latest *Stats
	for i, s := range spans {
		st := c.stats(s.from, s.to)
		if st == nil {
			return fmt.Errorf("demo: no answer for %d to %d", s.from, s.to)
		}
		if i >= 20 && s.from != 1 {
			// Search terms without a filter, as when a day of the chart opens.
			c.search(s.from, s.to, &Stats{})
			continue
		}
		if i%4 == 0 {
			latest = st
		}
		c.open(st, c.day(s.from), c.day(s.to), i%4 == 0)
		for _, unit := range []string{"hour", "day", "week", "month"} {
			if st := c.stats(s.from, s.to, "unit", unit); st != nil {
				c.open(st, c.day(s.from), c.day(s.to), i%4 == 0)
			}
		}
		for _, g := range st.Goals {
			c.stats(s.from, s.to, "goal", g.ID)
		}
		// Every row the dashboard lists can become a filter.
		filters := map[[2]string]bool{}
		for _, from := range []*Stats{latest, st} {
			for name, rows := range from.Breakdowns {
				for _, row := range rows {
					if row.Value != "" {
						filters[[2]string{name, row.Value}] = true
					}
				}
			}
		}
		for f := range filters {
			c.stats(s.from, s.to, "f."+f[0], f[1])
		}
		c.search(s.from, s.to, st)
	}
	for _, days := range []string{"7", "30", "90"} {
		c.get("/api/compare", url.Values{"site": {DemoSite}, "days": {days}})
	}
	for _, p := range demoPages {
		c.get("/api/page", url.Values{"site": {DemoSite}, "path": {p.path}})
	}
	if c.files < 500 {
		return fmt.Errorf("demo: only %d answers", c.files)
	}
	fmt.Printf("%d answers in %s\n", c.files, c.out)
	return nil
}

// What people searched for comes from Google, which knows nothing of the demo
// site. These terms are made up like the visits.
type demoTerm struct {
	term, page string
	pull       float64
}

var demoTerms = []demoTerm{
	{"sqlite in production", "/posts/one-sqlite-file", 9}, {"is sqlite enough", "/posts/one-sqlite-file", 5},
	{"cookieless analytics", "/posts/no-cookies", 8}, {"count visitors without cookies", "/posts/no-cookies", 4},
	{"go iterators", "/posts/go-iterators", 7}, {"range over func go", "/posts/go-iterators", 4},
	{"cache-control explained", "/posts/cache-headers", 6}, {"stale-while-revalidate", "/posts/cache-headers", 3},
	{"duckdb appender", "/posts/duckdb-appender", 5}, {"duckdb fast insert", "/posts/duckdb-appender", 3},
	{"reading time metric", "/posts/reading-time", 3}, {"small vps vs serverless", "/posts/small-servers", 3},
	{"test your backups", "/posts/backups", 2}, {"field notes blog", "/", 2}, {"state machine button react", "/posts/state-machines-ui", 2},
}

// search saves the search terms of a period, and of each page and country in
// st. An empty st leaves those out.
func (c *demoCrawl) search(from, to int, st *Stats) {
	if from == 1 {
		return // The search terms have no last 24 hours.
	}
	days := float64(to - from + 1)
	answer := func(q url.Values, page, country string) {
		share := 1.0
		if country != "" {
			share = 0
			for _, row := range st.Breakdowns["country"] {
				if row.Value == country && st.Totals.Visitors > 0 {
					share = float64(row.Visitors) / float64(st.Totals.Visitors)
				}
			}
		}
		terms := []SearchTerm{}
		for i, t := range demoTerms {
			if page != "" && t.page != page {
				continue
			}
			impressions := math.Round(t.pull * days * 14 * share)
			clicks := math.Round(impressions * (0.02 + 0.05/float64(i%5+1)))
			if impressions < 1 {
				continue
			}
			terms = append(terms, SearchTerm{t.term, clicks, impressions, clicks / impressions, 2 + float64(i%7)*1.3})
		}
		slices.SortFunc(terms, func(a, b SearchTerm) int { return int(b.Clicks - a.Clicks) })
		body, _ := json.Marshal(struct {
			Connected bool         `json:"connected"`
			Terms     []SearchTerm `json:"terms"`
		}{true, terms})
		c.save("/api/search", q, body)
		for _, t := range terms {
			p := demoTerms[slices.IndexFunc(demoTerms, func(d demoTerm) bool { return d.term == t.Term })]
			title := demoPages[slices.IndexFunc(demoPages, func(d demoPage) bool { return d.path == p.page })].title
			pages, _ := json.Marshal([]SearchPage{{Page: p.page, Own: true, Title: title, Clicks: t.Clicks, Impressions: t.Impressions, Position: t.Position}})
			pq := url.Values{}
			for k, v := range q {
				pq[k] = v
			}
			pq.Set("term", t.Term)
			c.save("/api/search/pages", pq, pages)
		}
	}
	base := url.Values{"site": {DemoSite}, "from": {c.day(from)}, "to": {c.day(to)}}
	answer(base, "", "")
	for _, row := range st.Breakdowns["page"] {
		q := url.Values{"site": base["site"], "from": base["from"], "to": base["to"], "page": {row.Value}}
		answer(q, row.Value, "")
	}
	for _, row := range st.Breakdowns["country"] {
		q := url.Values{"site": base["site"], "from": base["from"], "to": base["to"], "country": {row.Value}}
		answer(q, "", row.Value)
	}
}
