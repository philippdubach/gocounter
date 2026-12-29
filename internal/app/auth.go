package app

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const sessionLength = 30 * 24 * time.Hour

// Shown in a dialog or panel when the sign-in ended while the dashboard was open.
const signInFirst = "You are not signed in any more. Sign in again in a new tab, or reload this page."

type Auth struct {
	store     *Store
	given     string // The password as it was set.
	password  [32]byte
	ipHeader  string
	limit     *limiter // Per address, for everything that checks a password or passkey.
	passwords *limiter // For all strangers together; see checkPassword.
	ways      *limiter // For /api/signin.
	answers   *limiter // Per address, for the answers of passkeys.
	codes     *limiter // For all addresses together; see checkCode.
	waiting   *ceremonies
	knownKey  []byte // Signs the cookies of browsers that signed in before.

	mu      sync.RWMutex
	key     []byte // Signs session cookies.
	gen     uint64 // Changes whenever key rotates.
	factors factors
	friends []string // Addresses that signed in since the start, newest last.
}

// How many addresses that signed in are kept, in memory only.
const maxFriends = 20

const passwordMeta = "password_tag"

// A browser that signed in gets a second cookie, which outlives the session and
// a restart. It opens nothing: it only keeps strangers who guess from using up
// the tries of this browser. See checkPassword.
const (
	knownMeta   = "known_secret"
	knownCookie = "gocounter-known"
	knownLength = 400 * 24 * time.Hour // Browsers keep no cookie longer.
)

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
// so that changing the password ends all sessions and removes the ways to sign
// in that the old password could reach. An empty password makes one for this run
// only, in given. It does not count as a change, or a start that forgot the
// variable would drop the codes, and the old password alone would do again.
func NewAuth(store *Store, password, ipHeader string) (*Auth, error) {
	oneRun := password == ""
	if oneRun {
		password = rand.Text()
	}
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
		limit: &limiter{max: 10, window: time.Minute}, passwords: &limiter{max: 60, window: time.Minute},
		ways: &limiter{max: 60, window: time.Minute}, answers: &limiter{max: 20, window: time.Minute},
		codes: &limiter{max: 10, window: time.Hour}, waiting: newCeremonies()}
	a.key = a.keyFrom(secret)
	browsers, err := store.Meta(knownMeta)
	if err != nil {
		return nil, err
	}
	if browsers == "" {
		browsers = rand.Text()
		if err := store.SetMeta(knownMeta, browsers); err != nil {
			return nil, err
		}
	}
	a.knownKey = a.keyFrom(browsers)
	tag, err := store.Meta(passwordMeta)
	if err != nil {
		return nil, err
	}
	same, known, err := samePassword(tag, password)
	if err != nil {
		return nil, err
	}
	if known && !same && !oneRun {
		// Whoever knew the old password may have added a passkey, codes, a key of
		// their own for Search Console or addresses to leave out, and may still have
		// a cookie or a skip link. A new secret ends the last two for good, also when
		// an earlier password is set again.
		secret := rand.Text()
		next, err := newPasswordTag(password)
		if err == nil {
			err = store.SetMeta("sign_in", "", passwordMeta, next, "session_secret", secret, ignoreMeta, "", searchKeyMeta, "")
		}
		if err != nil {
			return nil, err
		}
		a.key = a.keyFrom(secret)
		slog.Warn("the password changed, so authenticator codes, passkeys, links that leave a browser out, and the ignored addresses and the Search Console key from Settings were removed")
		return a, nil
	}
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
	if !known && !oneRun {
		if a.factors.Secret != nil || len(a.factors.Passkeys) > 0 {
			slog.Warn("this database does not say yet which password it had, so authenticator codes and passkeys were kept; if you just changed the password, stop the server and run \"gocounter reset-signin\"",
				"codes", a.factors.Secret != nil, "passkeys", len(a.factors.Passkeys))
		}
		next, err := newPasswordTag(password)
		if err == nil {
			err = store.SetMeta(passwordMeta, next)
		}
		if err != nil {
			return nil, err
		}
	}
	return a, nil
}

// passwordRounds slows guessing the password from a copy of the database, which
// keeps a tag of it to notice when it changes. Tests lower it.
var passwordRounds = 600_000

// newPasswordTag is "pbkdf2-sha256$rounds$salt$key".
func newPasswordTag(password string) (string, error) {
	salt := rand.Text()
	key, err := passwordKey(password, salt, passwordRounds)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", passwordRounds, salt, key), err
}

func passwordKey(password, salt string, rounds int) (string, error) {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), rounds, 32)
	return hex.EncodeToString(key), err
}

// samePassword tells whether tag was made from password. A database from before
// tags has none, so known is false and its codes and passkeys stay.
func samePassword(tag, password string) (same, known bool, err error) {
	parts := strings.Split(tag, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false, false, nil
	}
	rounds, err := strconv.Atoi(parts[1])
	if err != nil || rounds < 1 || rounds > 10_000_000 {
		return false, false, nil
	}
	key, err := passwordKey(password, parts[2], rounds)
	return hmac.Equal([]byte(parts[3]), []byte(key)), true, err
}

// ResetSignIn turns codes off, removes all passkeys and ends all sessions. It
// also removes what a stranger who was signed in may have left or taken: the
// Search Console key, and the addresses and links that leave a browser out of
// the counts.
func ResetSignIn(store *Store) error {
	return store.SetMeta("sign_in", "", "session_secret", "", knownMeta, "", ignoreMeta, "", searchKeyMeta, "")
}

func (a *Auth) keyFrom(secret string) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(a.given))
	return m.Sum(nil)
}

// change saves what edit makes of the factors. They stay as they were if edit or
// the database fails. edit must not write into the slices it gets. It returns
// the key the factors are signed under, for a cookie that must match them.
func (a *Auth) change(endSessions bool, edit func(*factors) error) ([]byte, uint64, error) {
	return a.changeGen(0, false, endSessions, edit)
}

// changeReq is change for a request that passed Require. A key rotation while
// the request read its body makes it fail instead of applying stale authority.
func (a *Auth) changeReq(r *http.Request, endSessions bool, edit func(*factors) error) ([]byte, uint64, error) {
	gen, ok := sessionGenFrom(r)
	if !ok {
		return nil, 0, refusal{http.StatusUnauthorized, signInFirst}
	}
	return a.changeGen(gen, true, endSessions, edit)
}

func (a *Auth) changeGen(expect uint64, check, endSessions bool, edit func(*factors) error) ([]byte, uint64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if check && a.gen != expect {
		return nil, 0, refusal{http.StatusUnauthorized, signInFirst}
	}
	next, key, gen := a.factors, a.key, a.gen
	if err := edit(&next); err != nil {
		return nil, 0, err
	}
	b, err := json.Marshal(next)
	if err != nil {
		return nil, 0, err
	}
	values := []string{}
	if endSessions {
		secret := rand.Text()
		key, gen, values = a.keyFrom(secret), gen+1, []string{"session_secret", secret}
	}
	if err := a.store.SetMeta("sign_in", string(b), values...); err != nil {
		return nil, 0, err
	}
	a.factors, a.key, a.gen = next, key, gen
	if endSessions {
		a.friends = nil // They came with a session that has ended now.
	}
	return key, gen, nil
}

func (a *Auth) current() factors {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.factors
}

func signKey(key []byte, expires string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(expires))
	return hex.EncodeToString(m.Sum(nil))
}

// sign returns a tag for text that holds until the sessions end. text must not
// be a number, or the tag would make a session.
func (a *Auth) sign(text string) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return signKey(a.key, text)
}

func validCookieValue(value string, key []byte) bool {
	expires, sig, _ := strings.Cut(value, ".")
	if !hmac.Equal([]byte(sig), []byte(signKey(key, expires))) {
		return false
	}
	t, err := strconv.ParseInt(expires, 10, 64)
	return err == nil && time.Now().Unix() < t
}

type sessionGenKey struct{}

func sessionGenFrom(r *http.Request) (uint64, bool) {
	g, ok := r.Context().Value(sessionGenKey{}).(uint64)
	return g, ok
}

// hasSession tells whether a request has a cookie that key signed. Another host
// of the same domain can set a cookie of this name for all of them, and the
// browser may send that one first, so a wrong one does not hide the right one.
func hasSession(r *http.Request, key []byte) bool {
	return slices.ContainsFunc(r.CookiesNamed("gocounter"), func(c *http.Cookie) bool { return validCookieValue(c.Value, key) })
}

// sessionGen checks the cookie and returns the key generation that signed it.
func (a *Auth) sessionGen(r *http.Request) (uint64, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.gen, hasSession(r, a.key)
}

func (a *Auth) valid(r *http.Request) bool {
	_, ok := a.sessionGen(r)
	return ok
}

func (a *Auth) Require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		gen, ok := a.sessionGen(r)
		if !ok {
			http.Error(w, signInFirst, http.StatusUnauthorized)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), sessionGenKey{}, gen)))
	}
}

// guard runs a change under the key generation that Require accepted. A key
// rotation waits for fn, and an older generation is refused.
func (a *Auth) guard(r *http.Request, fn func() error) error {
	gen, ok := sessionGenFrom(r)
	if !ok {
		return refusal{http.StatusUnauthorized, signInFirst}
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.gen != gen {
		return refusal{http.StatusUnauthorized, signInFirst}
	}
	return fn()
}

// still tells whether the request is still signed in under the current key.
func (a *Auth) still(r *http.Request) bool {
	gen, ok := sessionGenFrom(r)
	if !ok {
		return false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.gen == gen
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

// answerIfRefusal answers with a refusal and reports whether err was one.
func answerIfRefusal(w http.ResponseWriter, err error) bool {
	var r refusal
	if errors.As(err, &r) {
		http.Error(w, r.text, r.status)
		return true
	}
	return false
}

// readSmall reads the JSON of a request about signing in, and slows guessing.
func (a *Auth) readSmall(w http.ResponseWriter, r *http.Request, into any) error {
	return a.readSlowly(w, r, into, 4096)
}

func (a *Auth) readSlowly(w http.ResponseWriter, r *http.Request, into any, most int64) error {
	if !a.limit.Allow(limitKey(clientIP(r, a.ipHeader))) {
		return refusal{http.StatusTooManyRequests, "Too many attempts. Wait a minute and try again."}
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, most)).Decode(into); err != nil {
		return refusal{http.StatusBadRequest, "invalid request"}
	}
	return nil
}

// checkPassword allows few tries a minute for all addresses together, because
// someone who guesses may have many. The owner's tries are counted apart, or a
// stranger could use all of them up and lock the owner out. Known are browsers
// that signed in before, by their cookie, and addresses that did, but only since
// the start: storing them would be against what GoCounter promises. Each known
// browser has a count of its own, so a stolen cookie takes no tries from others.
// On a new device in a new place, a passkey still gets in.
func (a *Auth) checkPassword(r *http.Request, password string) error {
	who := "strangers"
	if a.friend(r) {
		who = "owner"
	} else if id := a.knownBrowser(r); id != "" {
		who = "browser " + id
	}
	if !a.passwords.Allow(who) {
		return refusal{http.StatusTooManyRequests, "Too many attempts. Wait a minute and try again."}
	}
	got := sha256.Sum256([]byte(password))
	if subtle.ConstantTimeCompare(got[:], a.password[:]) != 1 {
		return refusal{http.StatusForbidden, "That password is not right."}
	}
	return nil
}

// friend tells whether a request comes from a browser that is signed in, or from
// an address that signed in before.
func (a *Auth) friend(r *http.Request) bool {
	if a.valid(r) {
		return true
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return slices.Contains(a.friends, limitKey(clientIP(r, a.ipHeader)))
}

// knownBrowser returns the id in the cookie of a browser that signed in before.
func (a *Auth) knownBrowser(r *http.Request) string {
	for _, c := range r.CookiesNamed(knownCookie) {
		id, sig, _ := strings.Cut(c.Value, ".")
		if id != "" && hmac.Equal([]byte(sig), []byte(signKey(a.knownKey, id))) {
			return id
		}
	}
	return ""
}

func (a *Auth) befriend(r *http.Request) {
	ip := limitKey(clientIP(r, a.ipHeader))
	a.mu.Lock()
	defer a.mu.Unlock()
	a.friends = append(slices.DeleteFunc(a.friends, func(f string) bool { return f == ip }), ip)
	a.friends = a.friends[max(0, len(a.friends)-maxFriends):]
}

// Login takes the password, and a code if codes are on. Without the code it says
// that one is needed, but only to someone who knows the password.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var req struct{ Password, Code string }
	err := a.readSmall(w, r, &req)
	if err == nil {
		err = a.checkPassword(r, req.Password)
	}
	var key []byte
	needsCode := false
	if err == nil {
		key, needsCode, err = a.passwordSession(req.Code)
	}
	if err == nil && needsCode {
		writeJSON(w, map[string]string{"needs": "code"})
		return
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
	a.startWith(w, r, key)
	w.WriteHeader(http.StatusNoContent)
}

// passwordSession checks the second factor and signs with the key that was
// current for that check, while one lock keeps a rotation from slipping in.
func (a *Auth) passwordSession(code string) (key []byte, needsCode bool, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.factors.Secret == nil {
		return a.key, false, nil
	}
	if strings.TrimSpace(code) == "" {
		return nil, true, nil
	}
	code = plainCode(code)
	next := a.factors
	if len(code) == 6 {
		step, err := a.checkCode(next.Secret, code, next.LastStep)
		if err != nil {
			return nil, false, err
		}
		next.LastStep = step
	} else {
		hash := sha256.Sum256([]byte(code))
		i := slices.IndexFunc(next.Recovery, func(h []byte) bool { return subtle.ConstantTimeCompare(h, hash[:]) == 1 })
		if i < 0 {
			return nil, false, wrongCode
		}
		next.Recovery = slices.Delete(slices.Clone(next.Recovery), i, i+1)
	}
	b, err := json.Marshal(next)
	if err != nil {
		return nil, false, err
	}
	if err := a.store.SetMeta("sign_in", string(b)); err != nil {
		return nil, false, err
	}
	a.factors = next
	return a.key, false, nil
}

// startWith begins a session signed with the key that authorized it.
func (a *Auth) startWith(w http.ResponseWriter, r *http.Request, key []byte) {
	a.befriend(r)
	id := cmp.Or(a.knownBrowser(r), rand.Text())
	setPrivate(w, r, &http.Cookie{Name: knownCookie, Value: id + "." + signKey(a.knownKey, id), Path: "/api/", MaxAge: int(knownLength.Seconds())})
	expires := strconv.FormatInt(time.Now().Add(sessionLength).Unix(), 10)
	a.setCookie(w, r, expires+"."+signKey(key, expires), int(sessionLength.Seconds()))
}

// Logout ends all sessions, so a copied cookie no longer works. A request
// without a valid cookie does not get to delete one.
func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	if !hasSession(r, a.key) {
		a.mu.Unlock()
		http.Error(w, signInFirst, http.StatusUnauthorized)
		return
	}
	secret := rand.Text()
	key := a.keyFrom(secret)
	if err := a.store.SetMeta("session_secret", secret); err != nil {
		a.mu.Unlock()
		refuse(w, err)
		return
	}
	a.key, a.gen, a.friends = key, a.gen+1, nil
	a.mu.Unlock()
	a.setCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) setCookie(w http.ResponseWriter, r *http.Request, value string, maxAge int) {
	setPrivate(w, r, &http.Cookie{Name: "gocounter", Value: value, Path: "/", MaxAge: maxAge})
}

// setPrivate sets a cookie that no script and no other site can use.
func setPrivate(w http.ResponseWriter, r *http.Request, c *http.Cookie) {
	c.HttpOnly, c.SameSite = true, http.SameSiteStrictMode
	c.Secure = overHTTPS(r) || strings.HasPrefix(r.Header.Get("Origin"), "https://")
	http.SetCookie(w, c)
}

// overHTTPS tells whether the browser came by HTTPS, as far as the connection
// or the proxy in front says. Not every proxy does; then the Origin that
// browsers send with a POST still names the scheme.
func overHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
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
