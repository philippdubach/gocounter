package main

import (
	"net/http"
	"slices"
	"time"
)

// Public sites can be read without signing in. Such guests see the statistics
// and nothing else: no export and no changes.

// guestLimits keeps strangers from slowing down the collecting of hits.
type guestLimits struct {
	perVisitor *limiter
	atOnce     chan struct{}
}

func newGuestLimits() guestLimits {
	return guestLimits{&limiter{max: 60, window: time.Minute}, make(chan struct{}, 2)}
}

type viewer struct {
	Owner bool     `json:"owner"`
	Sites []string `json:"sites"`
}

func (a *App) viewer(r *http.Request) viewer {
	if a.auth.valid(r) {
		return viewer{true, a.sites}
	}
	return viewer{false, a.public}
}

func (a *App) handleViewer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	v := a.viewer(r)
	if len(v.Sites) == 0 {
		http.Error(w, "sign in first", http.StatusUnauthorized)
		return
	}
	writeJSON(w, v)
}

// readable lets the owner through, and guests if the site is public.
func (a *App) readable(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v := a.viewer(r)
		if v.Owner || !slices.Contains(v.Sites, r.URL.Query().Get("site")) {
			a.auth.Require(next)(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if !a.guests.perVisitor.Allow(clientIP(r, a.auth.ipHeader)) {
			http.Error(w, "Too many requests. Wait a minute and try again.", http.StatusTooManyRequests)
			return
		}
		select {
		case a.guests.atOnce <- struct{}{}:
			defer func() { <-a.guests.atOnce }()
			next(w, r)
		case <-r.Context().Done():
		}
	}
}
