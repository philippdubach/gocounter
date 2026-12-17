package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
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

// periods are what the dashboard can open with: days up to today, or hours.
var periods = []string{"1", "24h", "7", "30", "90", "365"}

const usualPeriod = "30"

func (a *App) viewer(r *http.Request) viewer {
	if a.auth.valid(r) {
		return viewer{Owner: true, Sites: a.sites}
	}
	return viewer{Sites: a.public}
}

func (a *App) handleViewer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	v := a.viewer(r)
	if len(v.Sites) == 0 {
		http.Error(w, signInFirst, http.StatusUnauthorized)
		return
	}
	period, err := a.store.Meta("period")
	if err != nil {
		slog.Error("settings", "err", err)
	}
	if !slices.Contains(periods, period) {
		period = usualPeriod
	}
	writeJSON(w, struct {
		viewer
		Period string `json:"period"`
	}{v, period})
}

// handleSettings saves what the owner chose for the dashboard, guests included.
func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Period string `json:"period"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&v); err != nil || !slices.Contains(periods, v.Period) {
		http.Error(w, "period must be one of "+strings.Join(periods, ", "), http.StatusBadRequest)
		return
	}
	if err := a.store.SetMeta("period", v.Period); err != nil {
		slog.Error("settings", "err", err)
		http.Error(w, "Nothing was changed, because the database reported an error.", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
