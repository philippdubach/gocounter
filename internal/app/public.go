package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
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
	// Of the program, for the owner alone.
	Version string `json:"version,omitempty"`
}

// setting is something the owner chooses for everyone. usual counts until then.
type setting struct {
	name, usual string
	allowed     *regexp.Regexp
}

// settings are the period the dashboard opens with (days up to today, or hours),
// the form of its chart and whether its bars touch, the column its lists show beside visitors on a
// narrow screen, the number the list of pages is sorted by, whether it begins with a summary in words, the order of
// its parts and those it leaves out, and its colours. Only the dashboard knows the parts, and skips names
// it does not know.
var settings = []setting{
	{"period", "30", regexp.MustCompile(`^(1|24h|7|30|90|365)$`)},
	{"chart", "line", regexp.MustCompile(`^(line|bars)$`)},
	{"bars", "joined", regexp.MustCompile(`^(joined|apart)$`)},
	{"column", "goal", regexp.MustCompile(`^(goal|finished|reading|change)$`)},
	{"sort", "views", regexp.MustCompile(`^(views|visitors)$`)},
	{"summary", "shown", regexp.MustCompile(`^(shown|hidden)$`)},
	{"order", "", regexp.MustCompile(`^([a-z]{1,20}(,[a-z]{1,20}){0,30})?$`)},
	{"hidden", "", regexp.MustCompile(`^([a-z]{1,20}(,[a-z]{1,20}){0,30})?$`)},
	{"theme", "stone", regexp.MustCompile(`^(stone|harbour|graphite|fern|slate|mono|berry|classic)$`)},
}

func (a *App) viewer(r *http.Request) viewer {
	if a.auth.valid(r) {
		return viewer{Owner: true, Sites: a.sites, Version: versionText()}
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
	chosen := map[string]string{}
	for _, c := range settings {
		value, err := a.store.Meta(c.name)
		if err != nil {
			slog.Error("settings", "err", err)
		}
		if value == "" || !c.allowed.MatchString(value) {
			value = c.usual
		}
		chosen[c.name] = value
	}
	writeJSON(w, struct {
		viewer
		Settings map[string]string `json:"settings"`
	}{v, chosen})
}

// handleSettings saves what the owner chose for the dashboard, guests included.
// What the request does not name stays.
func (a *App) handleSettings(w http.ResponseWriter, r *http.Request) {
	var chosen map[string]string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&chosen); err != nil || len(chosen) == 0 {
		http.Error(w, "send the settings to change", http.StatusBadRequest)
		return
	}
	var save []string
	for name, value := range chosen {
		i := slices.IndexFunc(settings, func(s setting) bool { return s.name == name })
		if i < 0 {
			http.Error(w, "there is no setting "+name, http.StatusBadRequest)
			return
		}
		if !settings[i].allowed.MatchString(value) {
			http.Error(w, name+" must match "+settings[i].allowed.String(), http.StatusBadRequest)
			return
		}
		save = append(save, name, value)
	}
	err := a.auth.guard(r, func() error { return a.store.SetMeta(save[0], save[1], save[2:]...) })
	if err != nil {
		if answerIfRefusal(w, err) {
			return
		}
		slog.Error("settings", "err", err)
		http.Error(w, "The database reported an error, so nothing changed.", http.StatusInternalServerError)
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
		if !a.guests.perVisitor.Allow(limitKey(clientIP(r, a.auth.ipHeader))) {
			http.Error(w, "Too many requests. Wait a minute and try again.", http.StatusTooManyRequests)
			return
		}
		answer := heldAnswer{ResponseWriter: w, code: http.StatusOK}
		select {
		case a.guests.atOnce <- struct{}{}:
			func() {
				defer func() { <-a.guests.atOnce }()
				next(&answer, r)
			}()
			answer.send()
		case <-r.Context().Done():
		}
	}
}

// heldAnswer keeps an answer until it is complete, so that a guest who reads
// slowly, or not at all, does not hold a place that others wait for.
type heldAnswer struct {
	http.ResponseWriter
	code int
	body bytes.Buffer
}

// How long a guest may take to read an answer.
const guestReadTime = 30 * time.Second

func (h *heldAnswer) WriteHeader(code int)        { h.code = code }
func (h *heldAnswer) Write(b []byte) (int, error) { return h.body.Write(b) }

func (h *heldAnswer) send() {
	allowMore(h.ResponseWriter, guestReadTime)
	h.ResponseWriter.WriteHeader(h.code)
	h.ResponseWriter.Write(h.body.Bytes())
}

// allowMore ends a connection that has not taken what is written to it within d.
func allowMore(w http.ResponseWriter, d time.Duration) {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(d)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		slog.Warn("write deadline", "err", err)
	}
}

// patientWriter allows an answer to take long, as long as the other side keeps
// on reading.
type patientWriter struct {
	http.ResponseWriter
	next time.Time // When the deadline moves again.
}

func (p *patientWriter) Write(b []byte) (int, error) {
	if now := time.Now(); now.After(p.next) {
		allowMore(p.ResponseWriter, time.Minute)
		p.next = now.Add(time.Second)
	}
	return p.ResponseWriter.Write(b)
}
