package main

import (
	"cmp"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const sessionLength = 30 * 24 * time.Hour

// Shown in a dialog or panel when the sign-in ended while the dashboard was open.
const signInFirst = "You are not signed in any more. Sign in again in a new tab, or reload this page."

type Auth struct {
	store    *Store
	given    string // The password as it was set.
	password [32]byte
	ipHeader string
	limit    *limiter // Per address, for everything that checks a password or passkey.
	codes    *limiter // For all addresses together; see checkCode.
	waiting  ceremonies

	mu      sync.RWMutex
	key     []byte // Signs session cookies.
	factors factors
}

// factors are the ways to sign in besides the password. They are one value in
// the database, because they change together.
type factors struct {
	Secret   []byte    `json:"secret,omitempty"`   // Of the authenticator app; none while codes are off.
	LastStep int64     `json:"lastStep,omitempty"` // Of the last code that was used, so that none works twice.
	Recovery [][]byte  `json:"recovery,omitempty"` // Hashes of the recovery codes left.
	User     []byte    `json:"user,omitempty"`     // Names the owner to passkeys; random.
	Passkeys []passkey `json:"passkeys,omitempty"`
}

// NewAuth derives the signing key from a stored random secret and the password,
// so that changing the password ends all sessions.
func NewAuth(store *Store, password, ipHeader string) (*Auth, error) {
	secret, err := store.Meta("session_secret")
	if err != nil {
		return nil, err
	}
	if secret == "" {
		secret = rand.Text()
		if err := store.SetMeta("session_secret", secret); err != nil {
			return nil, err
		}
	}
	a := &Auth{store: store, given: password, password: sha256.Sum256([]byte(password)), ipHeader: ipHeader,
		limit: &limiter{max: 10, window: time.Minute}, codes: &limiter{max: 10, window: time.Hour}}
	a.key = a.keyFrom(secret)
	saved, err := store.Meta("sign_in")
	if err != nil {
		return nil, err
	}
	if saved != "" {
		if err := json.Unmarshal([]byte(saved), &a.factors); err != nil {
			// Going on would let the password alone in.
			return nil, fmt.Errorf("the saved sign-in settings cannot be read (%w); run \"gocounter reset-signin\" to remove them", err)
		}
	}
	return a, nil
}

// ResetSignIn turns codes off, removes all passkeys and ends all sessions.
func ResetSignIn(store *Store) error {
	return store.SetMeta("sign_in", "", "session_secret", "")
}

func (a *Auth) keyFrom(secret string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(a.given))
	return m.Sum(nil)
}

// change saves what edit makes of the factors. They stay as they were if edit or
// the database fails. edit must not write into the slices it gets.
func (a *Auth) change(endSessions bool, edit func(*factors) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next, key := a.factors, a.key
	if err := edit(&next); err != nil {
		return err
	}
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	values := []string{}
	if endSessions {
		secret := rand.Text()
		key, values = a.keyFrom(secret), []string{"session_secret", secret}
	}
	if err := a.store.SetMeta("sign_in", string(b), values...); err != nil {
		return err
	}
	a.factors, a.key = next, key
	return nil
}

func (a *Auth) current() factors {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.factors
}

func (a *Auth) sign(expires string) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte(expires))
	return hex.EncodeToString(m.Sum(nil))
}

func (a *Auth) valid(r *http.Request) bool {
	c, err := r.Cookie("gocounter")
	if err != nil {
		return false
	}
	expires, sig, _ := strings.Cut(c.Value, ".")
	if !hmac.Equal([]byte(sig), []byte(a.sign(expires))) {
		return false
	}
	t, err := strconv.ParseInt(expires, 10, 64)
	return err == nil && time.Now().Unix() < t
}

func (a *Auth) Require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !a.valid(r) {
			http.Error(w, signInFirst, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// refusal is an error whose text is for the person at the dashboard.
type refusal struct {
	status int
	text   string
}

func (r refusal) Error() string { return r.text }

// refuse answers with what went wrong. Only refusals say why.
func refuse(w http.ResponseWriter, err error) {
	var r refusal
	if !errors.As(err, &r) {
		slog.Error("sign-in", "err", err)
		r = refusal{http.StatusInternalServerError, "That did not work because of an error on the server. Its log has the reason."}
	}
	http.Error(w, r.text, r.status)
}

// readSmall reads the JSON of a request about signing in, and slows guessing.
func (a *Auth) readSmall(w http.ResponseWriter, r *http.Request, into any) error {
	if !a.limit.Allow(clientIP(r, a.ipHeader)) {
		return refusal{http.StatusTooManyRequests, "Too many attempts. Wait a minute and try again."}
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(into); err != nil {
		return refusal{http.StatusBadRequest, "invalid request"}
	}
	return nil
}

func (a *Auth) checkPassword(password string) error {
	got := sha256.Sum256([]byte(password))
	if subtle.ConstantTimeCompare(got[:], a.password[:]) != 1 {
		return refusal{http.StatusForbidden, "That password is not right."}
	}
	return nil
}

// Login takes the password, and a code if codes are on. Without the code it says
// that one is needed, but only to someone who knows the password.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req struct{ Password, Code string }
	err := a.readSmall(w, r, &req)
	if err == nil {
		err = a.checkPassword(req.Password)
	}
	if err == nil && a.current().Secret != nil {
		if strings.TrimSpace(req.Code) == "" {
			writeJSON(w, map[string]string{"needs": "code"})
			return
		}
		err = a.useCode(req.Code)
	}
	if err != nil {
		var wrong refusal
		if errors.As(err, &wrong) && wrong.status == http.StatusForbidden {
			wrong.status = http.StatusUnauthorized
			err = wrong
		}
		refuse(w, err)
		return
	}
	a.start(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// start begins a session.
func (a *Auth) start(w http.ResponseWriter, r *http.Request) {
	expires := strconv.FormatInt(time.Now().Add(sessionLength).Unix(), 10)
	a.setCookie(w, r, expires+"."+a.sign(expires), int(sessionLength.Seconds()))
}

func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	a.setCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: "gocounter", Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
}

// Security tells the owner which ways to sign in there are.
func (a *Auth) Security(w http.ResponseWriter, r *http.Request) {
	type key struct {
		ID     string     `json:"id"`
		Name   string     `json:"name"`
		Origin string     `json:"origin"`
		Added  time.Time  `json:"added"`
		Used   *time.Time `json:"used"`
	}
	f := a.current()
	keys := []key{}
	for _, p := range f.Passkeys {
		keys = append(keys, key{p.id(), cmp.Or(p.Name, "Passkey"), p.Origin, p.Added, p.Used})
	}
	writeJSON(w, struct {
		Codes    bool  `json:"codes"`
		Recovery int   `json:"recovery"`
		Passkeys []key `json:"passkeys"`
	}{f.Secret != nil, len(f.Recovery), keys})
}
