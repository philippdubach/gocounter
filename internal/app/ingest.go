package app

import (
	"container/list"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mileusna/useragent"
	"github.com/oschwald/maxminddb-golang/v2"
	"zgo.at/isbot"
)

type hitKind string

const (
	kindView   hitKind = "view"   // A page was opened.
	kindEvent  hitKind = "event"  // Something named happened on it.
	kindEngage hitKind = "engage" // How long and how far it was read so far.
	kindSpeed  hitKind = "speed"  // How fast it was so far.
)

// hit is what script.js sends.
type hit struct {
	Kind     hitKind `json:"k"`
	Site     string  `json:"s"`
	Name     string  `json:"n"`
	ViewID   string  `json:"v"`
	Path     string  `json:"p"`
	Title    string  `json:"t"`
	Ref      string  `json:"r"`
	Source   string  `json:"us"`
	Campaign string  `json:"uc"`
	Width    int     `json:"w"`
	Seconds  int     `json:"d"`
	Scroll   int     `json:"y"`
	Detail   string  `json:"x"` // Of an event.
	// What the owner says about the page. | separates several values.
	Fields map[string]string `json:"f"`
	// Of a page's speed; missing if the browser could not measure it.
	LCP  *float64 `json:"lcp"`
	INP  *float64 `json:"inp"`
	CLS  *float64 `json:"cls"`
	TTFB *float64 `json:"ttfb"`
	Load *float64 `json:"load"`
}

// measured rounds what a browser sent. Anyone can send anything, so values no
// page has are cut off.
func measured(v *float64, times, most float64) int32 {
	if v == nil || *v < 0 {
		return -1
	}
	return int32(min(*v*times, most) + 0.5)
}

const maxPath = 1000

// maxHeaderText bounds the User-Agent and Accept-Language text that is parsed.
const maxHeaderText = 512

var validViewID = regexp.MustCompile(`^[0-9a-f]{16,32}$`)

// sender is who a hit comes from, as far as we know.
type sender struct {
	ip, ua, lang string
	visitor      string // Set by callers of the API that know their visitors.
}

// Ingest turns hits into rows. Everything that counts visits goes through it:
// the script, the pixel, the API and log files.
type Ingest struct {
	store     *Store
	sites     map[string]bool
	ipHeader  string
	apiKey    string
	geo       *maxminddb.Reader
	limit     *limiter
	ignoreIPs []netip.Prefix                 // From -ignore-ip.
	savedIPs  atomic.Pointer[[]netip.Prefix] // From Settings; see ignore.go.
	ignoreMu  sync.Mutex                     // Held while those change.
	auth      *Auth                          // For guards on owner writes.
	omit      map[string]bool
	salt      salt
	regions   sync.Map // Codes whose names are stored.
	cloudTold sync.Once
}

// omittable is what -omit can leave out.
var omittable = []string{"visitor", "referrer", "country", "region", "language", "browser", "system", "device", "reading", "speed"}

func (in *Ingest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, in.ipHeader)
	if !in.limit.Allow(limitKey(ip)) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	if in.isBot(r, ip) || in.ignored(ip) {
		w.WriteHeader(http.StatusAccepted) // Not counted, and not told.
		return
	}
	var h hit
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if err != nil || json.Unmarshal(body, &h) != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if !validViewID.MatchString(h.ViewID) {
		http.Error(w, "invalid view id", http.StatusBadRequest)
		return
	}
	if code, err := in.save(h, pageOf(r, r.Header.Get("Origin")), requestSender(r, ip)); err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func requestSender(r *http.Request, ip string) sender {
	return sender{ip: ip, ua: clip(r.UserAgent(), maxHeaderText), lang: clip(r.Header.Get("Accept-Language"), maxHeaderText)}
}

// isBot is isbot.Bot with the User-Agent bounded before the check parses it,
// and with the visitor's address, which RemoteAddr is not.
func (in *Ingest) isBot(r *http.Request, ip string) bool {
	if isbot.Prefetch(r.Header) || botAgent(r.UserAgent()) {
		return true
	}
	if !inCloud(ip) {
		return false
	}
	// If that is the proxy's address, every hit is lost, and nobody is told.
	in.cloudTold.Do(func() {
		const what = "a visit from the address of a cloud provider was not counted, as programs run there; if visits are missing, -ip-header has to name the header in which your proxy puts the visitor's address"
		if in.ipHeader == "" {
			slog.Warn(what)
		} else {
			slog.Info(what, "ip-header", in.ipHeader)
		}
	})
	return true
}

// inCloud tells whether an address belongs to a cloud provider. People do not
// browse from there.
func inCloud(ip string) bool {
	if addr, err := netip.ParseAddr(ip); err == nil {
		ip = addr.Unmap().WithZone("").String()
	}
	return isbot.Is(isbot.IPRange(ip))
}

func botAgent(ua string) bool {
	return isbot.Is(isbot.UserAgent(clip(ua, maxHeaderText)))
}

// hiddenPage stands for the page of a hit whose browser says that it is on
// another host, but not on which.
const hiddenPage = "hidden"

// pageOf returns where a request comes from: named, what the browser said, or
// hiddenPage. Any page can keep browsers from naming it. Then they still tell
// that it is not of this host, unless GoCounter is on plain http. A page on
// another host of the same domain (same-site) may be a stranger's too.
func pageOf(r *http.Request, named string) string {
	if from := r.Header.Get("Sec-Fetch-Site"); named == "" && (from == "cross-site" || from == "same-site") {
		return hiddenPage
	}
	return named
}

// save stores a hit that a browser sent from a page of origin. The code is for
// the answer if there is an error.
func (in *Ingest) save(h hit, origin string, from sender) (code int, err error) {
	h.Site = normalizeHost(h.Site)
	if !in.sites[h.Site] {
		return http.StatusForbidden, errors.New("unknown site: add it to -sites")
	}
	if !originAllowed(origin, h.Site) {
		return http.StatusForbidden, errors.New("origin does not match site")
	}
	now := time.Now().UTC()
	switch h.Kind {
	case kindEngage:
		if in.omit["reading"] {
			return 0, nil
		}
		err = in.store.Save("engagement", Engagement{now, h.Site, h.ViewID,
			int32(min(max(h.Seconds, 0), 4*3600)), int32(min(max(h.Scroll, 0), 100))}.row())
	case kindSpeed:
		if in.omit["speed"] {
			return 0, nil
		}
		const most = 10 * 60 * 1000
		err = in.store.Save("speed", Speed{now, h.Site, h.ViewID,
			measured(h.LCP, 1, most), measured(h.INP, 1, most), measured(h.CLS, 1000, 100_000), measured(h.TTFB, 1, most), measured(h.Load, 1, most)}.row())
	default:
		if err := h.check(); err != nil {
			return http.StatusBadRequest, err
		}
		if h.spam() {
			return 0, nil
		}
		var e Event
		if e, err = in.event(now, h, from); err == nil {
			err = in.store.Save("events", e.row())
		}
	}
	switch {
	case errors.Is(err, errBusy) || errors.Is(err, errClosed) || errors.Is(err, errFull):
		return http.StatusServiceUnavailable, errors.New("busy")
	case err != nil:
		slog.Error("save hit", "err", err)
		return http.StatusInternalServerError, errors.New("could not save")
	}
	return 0, nil
}

// check looks at what a view or an event must have.
func (h hit) check() error {
	switch {
	case h.Kind != kindView && h.Kind != kindEvent:
		return errors.New("invalid kind")
	case (h.Kind == kindEvent) != (strings.TrimSpace(h.Name) != ""):
		return errors.New("invalid name")
	case !strings.HasPrefix(h.Path, "/"):
		return errors.New("invalid path: it must start with /")
	}
	return nil
}

func (h hit) spam() bool {
	ref, _ := parseRef(h.Ref, h.Site)
	host, _, _ := strings.Cut(ref, "/")
	return isSpam(host)
}

func (in *Ingest) ignored(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	addr = addr.Unmap().WithZone("")
	has := func(p netip.Prefix) bool { return p.Contains(addr) }
	return slices.ContainsFunc(in.ignoreIPs, has) || slices.ContainsFunc(in.saved(), has)
}

// parsePrefixes reads addresses and networks, such as 192.0.2.7,2001:db8::/64.
func parsePrefixes(list string) (out []netip.Prefix, err error) {
	for s := range strings.SplitSeq(list, ",") {
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			addr, err := netip.ParseAddr(s)
			if err != nil {
				return nil, fmt.Errorf("%q is not an address or a network like 192.0.2.0/24", s)
			}
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// event builds the row of a view or event that happened at ts, without what
// -omit leaves out. Only here are the address and the user agent used.
func (in *Ingest) event(ts time.Time, h hit, from sender) (Event, error) {
	from.ua, from.lang = clip(from.ua, maxHeaderText), clip(from.lang, maxHeaderText)
	e := Event{TS: ts, Site: h.Site, Name: clip(h.Name, 200), ViewID: h.ViewID,
		Path: pagePath(clip(h.Path, maxPath)), Title: clip(h.Title, 500), Campaign: clip(h.Campaign, 200), Fields: sentFields(h.Fields)}
	if h.Name != "" {
		e.Detail = clip(h.Detail, 500)
	}
	if h.Name != "" && h.ViewID != "" {
		// The view may be from yesterday, with another visitor id. Its own id must
		// not join the two.
		e.ViewID = newViewID()
	}

	if !in.omit["referrer"] {
		ref, source := parseRef(h.Ref, h.Site)
		e.Ref, e.Source = clip(ref, 1000), clip(source, 200)
	}
	if h.Source != "" {
		e.Source = clip(sourceName(h.Source), 200)
	}
	ua := useragent.Parse(from.ua)
	if !in.omit["browser"] {
		e.Browser, e.BrowserVersion = browserName(ua)
	}
	if !in.omit["system"] {
		e.OS, e.OSVersion = ua.OS, version(ua.OSVersion, 2)
	}
	if !in.omit["device"] {
		e.Device = device(h.Width)
		switch { // The pixel, the API and log files know no width.
		case e.Device != "":
		case ua.Mobile:
			e.Device = "Phone"
		case ua.Tablet:
			e.Device = "Tablet"
		case ua.Desktop:
			e.Device = "Desktop"
		}
	}
	if !in.omit["language"] {
		e.Lang = acceptedLanguage(from.lang)
	}
	if !in.omit["country"] {
		e.Country, e.Region = in.location(from.ip)
	}

	who := []string{h.Site, from.ip, from.ua}
	if from.visitor != "" {
		who = []string{h.Site, "visitor", from.visitor}
	}
	if in.omit["visitor"] || from.visitor == "" && from.ip == "" && from.ua == "" {
		e.Visitor = hashID("view", h.ViewID) // Every view is its own visitor.
		return e, nil
	}
	now := time.Now().UTC()
	if day := ts.Format(time.DateOnly); day != now.Format(time.DateOnly) {
		who = append(who, day) // The salt of an earlier day is gone.
	}
	var err error
	e.Visitor, err = in.salt.visitor(in.store, now, who...)
	return e, err
}

// pagePath gives /about and /about/ one name, as GoatCounter does.
func pagePath(p string) string {
	path, query, has := strings.Cut(p, "?")
	if path = strings.TrimRight(path, "/"); path == "" {
		path = "/"
	}
	if has {
		path += "?" + query
	}
	return path
}

// Names that the parser gives browsers itself.
var knownBrowsers = []string{useragent.Opera, useragent.OperaMini, useragent.OperaTouch, useragent.Chrome, useragent.HeadlessChrome,
	useragent.Firefox, useragent.InternetExplorer, useragent.Safari, useragent.Edge, useragent.Vivaldi, useragent.NetFront,
	useragent.SamsungBrowser, useragent.FacebookApp, useragent.InstagramApp, useragent.TiktokApp, useragent.BlackBerry,
	"Huawei Browser", "Miui Browser", "Android browser"}

var (
	nameAndVersion = regexp.MustCompile(`^[A-Za-z][A-Za-z ._-]{1,30}/[0-9]`)
	chromeVersion  = regexp.MustCompile(` Chrome/([0-9.]+)`)
)

// browserName returns a browser's name and version. For one the parser does not
// know it takes other parts of what the browser says, such as the model of the
// phone, or all of it. That could tell visitors apart, so only what looks like
// a name and a version counts as one.
func browserName(ua useragent.UserAgent) (name, v string) {
	if slices.Contains(knownBrowsers, ua.Name) {
		return ua.Name, version(ua.Version, 1)
	}
	if i := strings.Index(ua.String, ua.Name+"/"); i >= 0 && nameAndVersion.MatchString(ua.String[i:]) && !strings.HasSuffix(ua.Name, " Build") {
		return ua.Name, version(ua.Version, 1)
	}
	if m := chromeVersion.FindStringSubmatch(ua.String); m != nil {
		return useragent.Chrome, version(m[1], 1) // In an app on Android.
	}
	return "", ""
}

// version keeps the first parts of a version number: full ones would tell
// visitors apart. Not every system has a number.
func version(v string, parts int) string {
	if v == "" || v[0] < '0' || v[0] > '9' {
		return ""
	}
	n := strings.Split(strings.ReplaceAll(v, "_", "."), ".")
	return strings.TrimSuffix(strings.Join(n[:min(parts, len(n))], "."), ".0")
}

func newViewID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// location returns codes such as CH and CH-ZH. The region needs a city database.
func (in *Ingest) location(ip string) (country, region string) {
	if in.geo == nil {
		return "", ""
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "", ""
	}
	found := in.geo.Lookup(addr)
	if err := found.DecodePath(&country, "country", "iso_code"); err != nil {
		slog.Warn("geoip lookup", "err", err)
	}
	if in.omit["region"] || country == "" {
		return country, ""
	}
	var code, name string
	// A country database has no regions; then both stay empty.
	if found.DecodePath(&code, "subdivisions", 0, "iso_code") != nil || code == "" {
		return country, ""
	}
	region = country + "-" + code
	if _, known := in.regions.Load(region); !known {
		if found.DecodePath(&name, "subdivisions", 0, "names", "en") == nil && name != "" {
			if err := in.store.NameRegion(region, name); err != nil {
				slog.Warn("store region name", "err", err)
				return country, region
			}
		}
		in.regions.Store(region, true)
	}
	return country, region
}

// salt makes visitor ids impossible to link across days: it is replaced every
// UTC day and the old one is not kept.
type salt struct {
	mu  sync.Mutex
	day string
	val []byte
}

// visitor needs the current time: an earlier one would replace the salt.
func (s *salt) visitor(store *Store, now time.Time, who ...string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if day := now.Format(time.DateOnly); s.day != day {
		stored, err := store.Meta("salt")
		if err != nil {
			return 0, err
		}
		// The stored salt lets a restart keep recognising today's visitors.
		d, hexVal, _ := strings.Cut(stored, " ")
		val, err := hex.DecodeString(hexVal)
		if d != day || err != nil || len(val) != 32 {
			val = make([]byte, 32)
			rand.Read(val)
			if err := store.SetMeta("salt", day+" "+hex.EncodeToString(val)); err != nil {
				return 0, err
			}
		}
		s.day, s.val = day, val
	}
	return hashID(append([]string{string(s.val)}, who...)...), nil
}

func hashID(parts ...string) int64 {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return int64(binary.BigEndian.Uint64(h[:8]))
}

func clientIP(r *http.Request, header string) string {
	if header != "" {
		// The last entry is the one our own proxy added; earlier ones can be forged.
		all := strings.Split(strings.Join(r.Header.Values(header), ","), ",")
		if a, err := netip.ParseAddr(strings.TrimSpace(all[len(all)-1])); err == nil {
			return a.Unmap().String()
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// limitKey groups IPv6 addresses by their /64, as ignore.go does for devices,
// so that rotating the rest of the address does not reset a limit.
func limitKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap().WithZone("")
	if a.Is6() {
		return netip.PrefixFrom(a, 64).Masked().String()
	}
	return a.String()
}

func normalizeHost(h string) string {
	// example.com. with a dot at the end is the same host.
	return strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), "."), "www.")
}

func originAllowed(origin, site string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	h := normalizeHost(u.Hostname())
	return h == site || strings.HasSuffix(h, "."+site) || h == "localhost" || h == "127.0.0.1"
}

func parseRef(ref, site string) (page, source string) {
	u, err := url.Parse(ref)
	if err != nil || u.Hostname() == "" {
		return "", ""
	}
	host := normalizeHost(u.Hostname())
	if host == site {
		return "", ""
	}
	return host + strings.TrimSuffix(u.EscapedPath(), "/"), sourceName(host)
}

var sourceNames = map[string]string{
	"news.ycombinator.com": "Hacker News", "hn": "Hacker News", "hackernews": "Hacker News",
	"duckduckgo.com": "DuckDuckGo", "bing.com": "Bing", "ecosia.org": "Ecosia", "kagi.com": "Kagi",
	"search.brave.com": "Brave Search", "t.co": "X", "x.com": "X", "twitter.com": "X", "twitter": "X",
	"linkedin.com": "LinkedIn", "lnkd.in": "LinkedIn", "com.linkedin.android": "LinkedIn", "linkedin": "LinkedIn",
	"bsky.app": "Bluesky", "go.bsky.app": "Bluesky", "lobste.rs": "Lobsters", "github.com": "GitHub",
	"chatgpt.com": "ChatGPT", "claude.ai": "Claude", "perplexity.ai": "Perplexity",
	"chatgpt": "ChatGPT", "perplexity": "Perplexity", "gemini.google.com": "Gemini", "gemini": "Gemini",
	"cn.bing.com": "Bing", "com.twitter.android": "X", "com.reddit.frontpage": "Reddit",
	"google": "Google", "reddit": "Reddit", "facebook": "Facebook",
}

var googleHost = regexp.MustCompile(`^google\.(com|[a-z]{2}|com?\.[a-z]{2})$`)

func sourceName(s string) string {
	h := normalizeHost(s)
	if n, ok := sourceNames[h]; ok {
		return n
	}
	switch {
	case googleHost.MatchString(h):
		return "Google"
	case h == "reddit.com" || strings.HasSuffix(h, ".reddit.com"):
		return "Reddit"
	case h == "facebook.com" || strings.HasSuffix(h, ".facebook.com"):
		return "Facebook"
	}
	return h
}

func device(width int) string {
	switch {
	case width <= 0:
		return ""
	case width < 640:
		return "Phone"
	case width < 1024:
		return "Tablet"
	}
	return "Desktop"
}

func acceptedLanguage(accept string) string {
	l := strings.ToLower(strings.TrimSpace(accept))
	if i := strings.IndexAny(l, ",;-_"); i >= 0 {
		l = l[:i]
	}
	if len(l) != 2 && len(l) != 3 {
		return ""
	}
	return l
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(s, "")
}

const maxLimitKeys = 10_000

// limiter allows max calls per key in each window, as a token bucket. Each key
// refills continuously, so a window boundary does not give a double burst, and
// the number of keys kept is bounded.
type limiter struct {
	max    int
	window time.Duration
	clock  func() time.Time // For tests; nil means time.Now.

	mu     sync.Mutex
	counts map[string]*limitEntry
	order  *list.List // Most recently used first.
}

type limitEntry struct {
	key    string
	tokens float64
	last   time.Time
	elem   *list.Element
}

func (l *limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.clock != nil {
		now = l.clock()
	}
	if l.counts == nil {
		l.counts, l.order = map[string]*limitEntry{}, list.New()
	}
	e, ok := l.counts[key]
	if !ok {
		if len(l.counts) >= maxLimitKeys {
			if oldest := l.order.Back(); oldest != nil {
				old := l.order.Remove(oldest).(*limitEntry)
				delete(l.counts, old.key)
			}
		}
		e = &limitEntry{key: key, tokens: float64(l.max), last: now}
		e.elem = l.order.PushFront(e)
		l.counts[key] = e
	} else {
		l.order.MoveToFront(e.elem)
	}
	if l.window > 0 {
		if elapsed := now.Sub(e.last); elapsed > 0 {
			e.tokens = min(float64(l.max), e.tokens+elapsed.Seconds()*float64(l.max)/l.window.Seconds())
			e.last = now
		}
	}
	if e.tokens > float64(l.max) {
		e.tokens = float64(l.max)
	}
	if e.tokens < 1 {
		return false
	}
	e.tokens--
	return true
}
