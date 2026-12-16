package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const sessionLength = 30 * 24 * time.Hour

// Shown in a dialog or panel when the sign-in ended while the dashboard was open.
const signInFirst = "You are not signed in any more. Sign in again in a new tab, or reload this page."

type Auth struct {
	key      []byte // Signs session cookies.
	password [32]byte
	ipHeader string
	limit    *limiter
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
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(password))
	return &Auth{key: m.Sum(nil), password: sha256.Sum256([]byte(password)), ipHeader: ipHeader,
		limit: &limiter{max: 10, window: time.Minute}}, nil
}

func (a *Auth) sign(expires string) string {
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

func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	if !a.limit.Allow(clientIP(r, a.ipHeader)) {
		http.Error(w, "Too many attempts. Wait a minute and try again.", http.StatusTooManyRequests)
		return
	}
	var req struct{ Password string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	got := sha256.Sum256([]byte(req.Password))
	if subtle.ConstantTimeCompare(got[:], a.password[:]) != 1 {
		http.Error(w, "That password is not right.", http.StatusUnauthorized)
		return
	}
	expires := strconv.FormatInt(time.Now().Add(sessionLength).Unix(), 10)
	a.setCookie(w, r, expires+"."+a.sign(expires), int(sessionLength.Seconds()))
	w.WriteHeader(http.StatusNoContent)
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
