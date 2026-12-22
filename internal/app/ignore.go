package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// Addresses the owner leaves out of the counts, such as their own. Those of
// -ignore-ip stay until the server restarts; those saved in Settings change at
// once. A visitor's address is only compared with them, never kept.

const (
	ignoreMeta = "ignore-ip"
	skipMeta   = "skip_secret"
	maxIgnored = 100
)

// loadIgnored reads the addresses saved in Settings.
func (in *Ingest) loadIgnored() error {
	saved, err := in.store.Meta(ignoreMeta)
	if err != nil {
		return err
	}
	list, err := parsePrefixes(saved)
	if err != nil {
		return err
	}
	in.savedIPs.Store(&list)
	return nil
}

func (in *Ingest) saved() []netip.Prefix {
	if p := in.savedIPs.Load(); p != nil {
		return *p
	}
	return nil
}

type ignoreState struct {
	// What to add to leave out the browser that asks: its address, or for IPv6
	// its /64 network, because devices change the rest of it every day.
	Here    string            `json:"here"`
	Ignored bool              `json:"ignored"` // Whether that browser is left out now.
	Fixed   []string          `json:"fixed"`   // From -ignore-ip.
	Saved   []string          `json:"saved"`
	Tokens  map[string]string `json:"tokens"` // Per-site tokens for skip and count links.
}

func (in *Ingest) ignoreState(r *http.Request) ignoreState {
	ip := clientIP(r, in.ipHeader)
	s := ignoreState{Here: ip, Ignored: in.ignored(ip), Fixed: texts(in.ignoreIPs), Saved: texts(in.saved()), Tokens: map[string]string{}}
	for site := range in.sites {
		if token := in.skipToken(site); token != "" {
			s.Tokens[site] = token
		}
	}
	if a, err := netip.ParseAddr(ip); err == nil && a.Unmap().Is6() {
		s.Here = netip.PrefixFrom(a.WithZone(""), 64).Masked().String()
	}
	return s
}

// skipToken is unguessable and only shown to the signed-in owner, so a bare
// #gocounter-skip link cannot leave a visitor out.
func (in *Ingest) skipToken(site string) string {
	in.skipMu.Lock()
	defer in.skipMu.Unlock()
	if in.skipSecret == "" {
		saved, err := in.store.Meta(skipMeta)
		if err != nil {
			slog.Error("skip token", "err", err)
			return ""
		}
		if saved == "" {
			saved = rand.Text()
			if err := in.store.SetMeta(skipMeta, saved); err != nil {
				slog.Error("skip token", "err", err)
				return ""
			}
		}
		in.skipSecret = saved
	}
	m := hmac.New(sha256.New, []byte(in.skipSecret))
	m.Write([]byte("skip\x00" + site))
	return hex.EncodeToString(m.Sum(nil))
}

// handleSkip checks the token in an owner's skip or count link before the
// script changes what the browser stores.
func (in *Ingest) handleSkip(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "no-store")
	if in.limit != nil && !in.limit.Allow(limitKey(clientIP(r, in.ipHeader))) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	site := normalizeHost(r.URL.Query().Get("site"))
	token := r.URL.Query().Get("token")
	want := ""
	if in.sites[site] {
		want = in.skipToken(site)
	}
	if want == "" || !hmac.Equal([]byte(token), []byte(want)) {
		http.Error(w, "invalid skip token", http.StatusForbidden)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func texts(list []netip.Prefix) []string {
	out := []string{}
	for _, p := range list {
		if p.IsSingleIP() {
			out = append(out, p.Addr().String())
		} else {
			out = append(out, p.String())
		}
	}
	return out
}

func (in *Ingest) handleIgnore(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, in.ignoreState(r))
}

// handleIgnoreSave replaces the saved addresses with those sent, such as
// ["192.0.2.7", "2001:db8::/64"].
func (in *Ingest) handleIgnoreSave(w http.ResponseWriter, r *http.Request) {
	var sent []string
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&sent); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if len(sent) > maxIgnored {
		http.Error(w, "Leave out at most 100 addresses. A network such as 192.0.2.0/24 covers many.", http.StatusBadRequest)
		return
	}
	list, err := parsePrefixes(strings.Join(sent, ","))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	slices.SortFunc(list, func(a, b netip.Prefix) int { return strings.Compare(a.String(), b.String()) })
	list = slices.Compact(list)
	save := func() error {
		in.ignoreMu.Lock()
		defer in.ignoreMu.Unlock()
		err := in.store.SetMeta(ignoreMeta, strings.Join(texts(list), ","))
		if err == nil {
			in.savedIPs.Store(&list)
		}
		return err
	}
	if in.auth != nil {
		err = in.auth.guard(r, save)
	} else {
		err = save()
	}
	if err != nil {
		if answerIfRefusal(w, err) {
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, in.ignoreState(r))
}
