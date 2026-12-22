package app

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Two ways to count without the script: a picture, and an API for servers.

var emptyGIF, _ = base64.StdEncoding.DecodeString("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7")

// Pixel counts a view each time a browser loads the picture.
func (in *Ingest) Pixel(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	ip, q := clientIP(r, in.ipHeader), r.URL.Query()
	code := http.StatusOK
	switch {
	case !in.limit.Allow(limitKey(ip)):
		code = http.StatusTooManyRequests
	case in.isBot(r, ip) || in.ignored(ip):
	default:
		fields := map[string]string{}
		for name := range q {
			if field, ok := strings.CutPrefix(name, fieldFilter); ok {
				fields[field] = q.Get(name)
			}
		}
		h := hit{Kind: kindView, Site: q.Get("site"), ViewID: newViewID(), Path: q.Get("path"), Title: q.Get("title"),
			Ref: q.Get("ref"), Source: q.Get("source"), Campaign: q.Get("campaign"), Fields: fields}
		// Browsers send no Origin with pictures, but say which site shows it.
		var err error
		if code, err = in.save(h, pageOf(r, r.Referer()), requestSender(r, ip)); err != nil {
			w.Header().Set("X-Error", err.Error())
		} else {
			code = http.StatusOK
		}
	}
	w.WriteHeader(code)
	w.Write(emptyGIF)
}

type apiRequest struct {
	Site string   `json:"site"`
	Hits []apiHit `json:"hits"`
}

type apiHit struct {
	Path      string    `json:"path"`
	Title     string    `json:"title"`
	Event     string    `json:"event"`  // Empty for a page view.
	Detail    string    `json:"detail"` // Of the event.
	Ref       string    `json:"ref"`
	Source    string    `json:"source"`
	Campaign  string    `json:"campaign"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
	Language  string    `json:"language"`
	Visitor   string    `json:"visitor"`
	Width     int       `json:"width"`
	Time      time.Time `json:"time"` // Now, if missing.
	// Such as {"author": "Ann"}; | separates several values.
	Fields map[string]string `json:"fields"`
}

const maxAPIHits = 1000

// API takes hits from a server that has the key. It counts all or, if one is
// wrong, none.
func (in *Ingest) API(w http.ResponseWriter, r *http.Request) {
	if in.apiKey == "" {
		http.Error(w, "the API is off: set GOCOUNTER_API_KEY", http.StatusNotFound)
		return
	}
	if in.limit != nil && !in.limit.Allow(limitKey(clientIP(r, in.ipHeader))) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	got, want := sha256.Sum256([]byte(key)), sha256.Sum256([]byte(in.apiKey))
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		http.Error(w, "wrong key: send the header Authorization: Bearer <GOCOUNTER_API_KEY>", http.StatusUnauthorized)
		return
	}
	var req apiRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	d.DisallowUnknownFields() // A misspelled field would be lost without a word.
	if err := d.Decode(&req); err != nil {
		http.Error(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	req.Site = normalizeHost(req.Site)
	if !in.sites[req.Site] {
		http.Error(w, "unknown site: add it to -sites", http.StatusForbidden)
		return
	}
	if len(req.Hits) == 0 || len(req.Hits) > maxAPIHits {
		http.Error(w, fmt.Sprintf("send 1 to %d hits", maxAPIHits), http.StatusBadRequest)
		return
	}

	now := time.Now().UTC()
	var rows [][]driver.Value
	for i, a := range req.Hits {
		h := hit{Kind: kindView, Site: req.Site, ViewID: newViewID(), Path: a.Path, Title: a.Title, Name: a.Event, Detail: a.Detail,
			Ref: a.Ref, Source: a.Source, Campaign: a.Campaign, Width: a.Width, Fields: a.Fields}
		if a.Event != "" {
			h.Kind = kindEvent
		}
		ts := now
		if !a.Time.IsZero() {
			ts = a.Time.UTC()
		}
		err := h.check()
		if err == nil && ts.After(now.Add(time.Minute)) {
			err = fmt.Errorf("time is in the future")
		}
		if err != nil {
			http.Error(w, fmt.Sprintf("hit %d: %v; nothing was counted", i, err), http.StatusBadRequest)
			return
		}
		// The owner's server knows what it sends, so an address in a cloud is fine.
		if in.ignored(a.IP) || h.spam() || a.UserAgent != "" && botAgent(a.UserAgent) {
			continue
		}
		if ts.After(now) {
			ts = now // The other server's clock is a little ahead.
		}
		e, err := in.event(ts, h, sender{a.IP, a.UserAgent, a.Language, a.Visitor})
		if err != nil {
			slog.Error("api", "err", err)
			http.Error(w, "could not save", http.StatusInternalServerError)
			return
		}
		rows = append(rows, e.row())
	}
	if len(rows) > 0 {
		if err := in.store.room(); err != nil {
			http.Error(w, "the server has "+err.Error()+"; nothing was counted", http.StatusServiceUnavailable)
			return
		}
		if err := in.store.Append("events", rows); err != nil {
			slog.Error("api", "err", err)
			http.Error(w, "could not save", http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, map[string]int{"counted": len(rows), "ignored": len(req.Hits) - len(rows)})
}
