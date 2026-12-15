package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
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
}

var validViewID = regexp.MustCompile(`^[0-9a-f]{16,32}$`)

type Ingest struct {
	store    *Store
	sites    map[string]bool
	ipHeader string
	geo      *maxminddb.Reader
	limit    *limiter
	salt     salt
}

func (in *Ingest) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, in.ipHeader)
	if !in.limit.Allow(ip) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	if isbot.Is(isbot.Bot(r)) {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	var h hit
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if err != nil || json.Unmarshal(body, &h) != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	h.Site = normalizeHost(h.Site)
	if !in.sites[h.Site] {
		http.Error(w, "unknown site: add it to -sites", http.StatusForbidden)
		return
	}
	if !originAllowed(r.Header.Get("Origin"), h.Site) {
		http.Error(w, "origin does not match site", http.StatusForbidden)
		return
	}
	if !validViewID.MatchString(h.ViewID) {
		http.Error(w, "invalid view id", http.StatusBadRequest)
		return
	}

	now := time.Now().UTC()
	switch h.Kind {
	case kindEngage:
		err = in.store.Save("engagement", Engagement{now, h.Site, h.ViewID,
			int32(min(max(h.Seconds, 0), 4*3600)), int32(min(max(h.Scroll, 0), 100))}.row())
	case kindView, kindEvent:
		if (h.Kind == kindEvent) != (h.Name != "") || !strings.HasPrefix(h.Path, "/") {
			http.Error(w, "invalid name or path", http.StatusBadRequest)
			return
		}
		var visitor int64
		visitor, err = in.salt.visitor(in.store, now, h.Site, ip, r.UserAgent())
		if err == nil {
			ua := useragent.Parse(r.UserAgent())
			ref, source := parseRef(h.Ref, h.Site)
			if h.Source != "" {
				source = sourceName(h.Source)
			}
			err = in.store.Save("events", Event{
				TS: now, Site: h.Site, Name: clip(h.Name, 200), Visitor: visitor, ViewID: h.ViewID,
				Path: clip(h.Path, 1000), Title: clip(h.Title, 500),
				Ref: clip(ref, 1000), Source: clip(source, 200), Campaign: clip(h.Campaign, 200),
				Browser: ua.Name, OS: ua.OS, Device: device(h.Width),
				Country: in.country(ip), Lang: language(r.Header.Get("Accept-Language")),
			}.row())
		}
	default:
		http.Error(w, "invalid kind", http.StatusBadRequest)
		return
	}
	if errors.Is(err, errBusy) || errors.Is(err, errClosed) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
		return
	}
	if err != nil {
		slog.Error("save hit", "err", err)
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (in *Ingest) country(ip string) string {
	if in.geo == nil {
		return ""
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	var iso string
	if err := in.geo.Lookup(addr).DecodePath(&iso, "country", "iso_code"); err != nil {
		slog.Warn("geoip lookup", "err", err)
	}
	return iso
}

// salt makes visitor ids impossible to link across days: it is replaced every
// UTC day and the old one is not kept.
type salt struct {
	mu  sync.Mutex
	day string
	val []byte
}

func (s *salt) visitor(store *Store, now time.Time, site, ip, ua string) (int64, error) {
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
	return hashID(string(s.val), site, ip, ua), nil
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

func normalizeHost(h string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "www.")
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

func language(accept string) string {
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

// limiter allows max calls per key in each window.
type limiter struct {
	max    int
	window time.Duration
	mu     sync.Mutex
	start  time.Time
	counts map[string]int
}

func (l *limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); l.counts == nil || now.Sub(l.start) > l.window {
		l.start, l.counts = now, map[string]int{}
	}
	l.counts[key]++
	return l.counts[key] <= l.max
}
