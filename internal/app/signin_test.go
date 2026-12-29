package app

import (
	"cmp"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fxamacker/cbor/v2"
	"github.com/go-webauthn/webauthn/webauthn"
)

// person is a browser that keeps its cookie.
type person struct {
	t      *testing.T
	srv    *httptest.Server
	origin string
	host   string
	from   string // Sec-Fetch-Site; same-origin if empty.
	cookie *http.Cookie
}

func (p *person) do(method, path string, body any) (int, string) {
	p.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, p.srv.URL+path, strings.NewReader(string(b)))
	req.Header.Set("Origin", p.origin)
	if p.origin != "" {
		req.Header.Set("Sec-Fetch-Site", cmp.Or(p.from, "same-origin"))
	}
	if p.host != "" {
		req.Host = p.host
	} else if p.origin != "" {
		req.Host = strings.TrimPrefix(strings.TrimPrefix(p.origin, "https://"), "http://")
	}
	req.Header.Set("User-Agent", firefox)
	if p.cookie != nil {
		req.AddCookie(p.cookie)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		p.t.Fatal(err)
	}
	defer r.Body.Close()
	if c := sessionOf(r); c != nil {
		p.cookie = c
	}
	text, _ := io.ReadAll(r.Body)
	return r.StatusCode, strings.TrimSpace(string(text))
}

func (p *person) want(code int, method, path string, body any) string {
	p.t.Helper()
	got, text := p.do(method, path, body)
	if got != code {
		p.t.Fatalf("%s %s: %d %s, want %d", method, path, got, text, code)
	}
	return text
}

// signInServer has no limits on tries, and returns its Auth to set them.
func signInServer(t *testing.T) (*Auth, *httptest.Server) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	auth := newTestAuth(t, store)
	srv := httptest.NewServer((&App{store: store, auth: auth, sites: []string{"example.com"}, guests: newGuestLimits()}).routes(&Ingest{store: store}))
	t.Cleanup(func() { srv.Close(); store.Close() })
	return auth, srv
}

// Tests start many servers, and a slow password tag would only slow them.
func init() { passwordRounds = 1 }

func newTestAuth(t *testing.T, store *Store) *Auth {
	t.Helper()
	auth, err := NewAuth(store, "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	auth.limit.max, auth.passwords.max, auth.ways.max, auth.codes.max = 1000, 1000, 1000, 1000
	return auth
}

type form = map[string]string

const local = "http://localhost:8080"

// The examples of RFC 6238, shortened from eight digits to six.
func TestAppCode(t *testing.T) {
	secret := []byte("12345678901234567890")
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := appCode(secret, at/30); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
	}
	now := time.Unix(1234567890, 0)
	step := now.Unix() / 30
	for d, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		if _, ok := matchCode(secret, appCode(secret, step+d), now, 0); ok != want {
			t.Errorf("a code %d steps off: %v", d, ok)
		}
	}
	if _, ok := matchCode(secret, appCode(secret, step), now, step); ok {
		t.Error("a code worked twice")
	}
}

func TestCodes(t *testing.T) {
	auth, srv := signInServer(t)
	me, other := &person{t: t, srv: srv}, &person{t: t, srv: srv}
	password := form{"password": "secret"}
	me.want(204, "POST", "/api/login", password)
	other.want(204, "POST", "/api/login", password)

	var made struct{ Secret string }
	json.Unmarshal([]byte(me.want(200, "GET", "/api/codes/secret", nil)), &made)
	secret, err := base32Text.DecodeString(made.Secret)
	if err != nil || len(secret) != 20 {
		t.Fatal("bad secret", err)
	}
	// Near the end of a step, the next one is also fine.
	step := time.Now().Unix() / 30
	me.want(403, "POST", "/api/codes/on", form{"password": "wrong", "secret": made.Secret, "code": appCode(secret, step)})
	me.want(403, "POST", "/api/codes/on", form{"password": "secret", "secret": made.Secret, "code": appCode(secret, step+50)})
	me.want(400, "POST", "/api/codes/on", form{"password": "secret", "secret": "AAAA", "code": appCode(secret, step)})
	if auth.current().Secret != nil {
		t.Fatal("codes are on without a right code")
	}
	var given struct{ Recovery []string }
	json.Unmarshal([]byte(me.want(200, "POST", "/api/codes/on", form{"password": "secret", "secret": made.Secret, "code": appCode(secret, step)})), &given)
	if len(given.Recovery) != recoveryCodes {
		t.Fatal("recovery codes:", given)
	}
	me.want(200, "GET", "/api/security", nil)
	other.want(401, "GET", "/api/security", nil) // Signed in without a code.
	me.want(409, "POST", "/api/codes/on", form{"password": "secret", "secret": made.Secret, "code": appCode(secret, step+1)})

	in := func(code string) (int, string) {
		p := &person{t: t, srv: srv}
		status, text := p.do("POST", "/api/login", form{"password": "secret", "code": code})
		if (status == 204) != (p.cookie != nil) {
			t.Error("a cookie with status", status)
		}
		return status, text
	}
	if status, text := in(""); status != 200 || text != `{"needs":"code"}` {
		t.Error("password alone:", status, text)
	}
	if status, text := (&person{t: t, srv: srv}).do("POST", "/api/login", form{"password": "wrong"}); status != 401 || strings.Contains(text, "code") {
		t.Error("wrong password:", status, text)
	}
	if status, _ := in(appCode(secret, step)); status != 401 {
		t.Error("the code from turning codes on worked again")
	}
	next := appCode(secret, step+1)
	if status, text := in(next[:3] + " " + next[3:]); status != 204 {
		t.Error("right code:", status, text)
	}
	if status, _ := in(next); status != 401 {
		t.Error("a code worked twice")
	}
	if status, _ := in(strings.ToLower(given.Recovery[0])); status != 204 {
		t.Error("recovery code refused")
	}
	if status, _ := in(given.Recovery[0]); status != 401 {
		t.Error("a recovery code worked twice")
	}
	if text := me.want(200, "GET", "/api/security", nil); text != `{"codes":true,"recovery":7,"passkeys":[]}` {
		t.Error(text)
	}

	// Guessing stops for the app's codes, and recovery codes go on working.
	auth.codes.max = 0
	if status, _ := in("123456"); status != 429 {
		t.Error("guessing goes on:", status)
	}
	if status, _ := in(given.Recovery[1]); status != 204 {
		t.Error("recovery code refused after too many codes")
	}

	// After a restart all of it holds.
	again := newTestAuth(t, auth.store)
	if f := again.current(); string(f.Secret) != string(secret) || len(f.Recovery) != 6 || f.LastStep != step+1 {
		t.Errorf("after a restart: %+v", f)
	}

	me.want(403, "POST", "/api/codes/recovery", form{"password": "wrong"})
	me.want(200, "POST", "/api/codes/recovery", password)
	if status, _ := in(given.Recovery[2]); status != 401 {
		t.Error("a replaced recovery code worked")
	}
	me.want(403, "POST", "/api/codes/off", form{"password": "wrong"})
	me.want(204, "POST", "/api/codes/off", password)
	if status, _ := in(""); status != 204 {
		t.Error("codes are still asked for")
	}
	me.want(409, "POST", "/api/codes/recovery", password)
}

func TestSignInLimit(t *testing.T) {
	auth, srv := signInServer(t)
	me := &person{t: t, srv: srv}
	me.want(204, "POST", "/api/login", form{"password": "secret"})
	auth.limit.max = 5
	status := 0
	for range 6 {
		status, _ = me.do("POST", "/api/codes/off", form{"password": "wrong"})
	}
	if status != 429 {
		t.Error("the password can be guessed from an open dashboard:", status)
	}
}

// A saved value that cannot be read must not let the password alone in.
func TestSignInDamaged(t *testing.T) {
	auth, _ := signInServer(t)
	if err := auth.store.SetMeta("sign_in", "{"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAuth(auth.store, "secret", ""); err == nil {
		t.Error("started")
	}
	if err := ResetSignIn(auth.store); err != nil {
		t.Fatal(err)
	}
	newTestAuth(t, auth.store)
}

// fob is an authenticator in software.
type fob struct {
	key     *ecdsa.PrivateKey
	id      []byte
	user    string
	count   uint32
	careful bool // Checks who holds it.
}

func newFob() *fob {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	return &fob{key: key, id: []byte(rand.Text()), careful: true}
}

var b64 = base64.RawURLEncoding

func (d *fob) data(rp string, flags byte) []byte {
	if d.careful {
		flags |= 4
	}
	hash := sha256.Sum256([]byte(rp))
	return binary.BigEndian.AppendUint32(append(hash[:], flags|1), d.count)
}

func client(kind, challenge, origin string) []byte {
	return fmt.Appendf(nil, `{"type":"webauthn.%s","challenge":%q,"origin":%q,"crossOrigin":false}`, kind, challenge, origin)
}

func (d *fob) answer(response map[string]any) map[string]any {
	return map[string]any{"id": b64.EncodeToString(d.id), "rawId": b64.EncodeToString(d.id), "type": "public-key",
		"clientExtensionResults": map[string]any{}, "response": response}
}

func (d *fob) create(options, origin string) map[string]any {
	var o struct {
		PublicKey struct {
			Challenge string
			RP        struct{ ID string }
			User      struct{ ID string }
		}
	}
	json.Unmarshal([]byte(options), &o)
	d.user = o.PublicKey.User.ID
	public, _ := d.key.PublicKey.Bytes()
	cose, _ := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: public[1:33], -3: public[33:]})
	data := append(d.data(o.PublicKey.RP.ID, 64), make([]byte, 16)...)
	data = binary.BigEndian.AppendUint16(data, uint16(len(d.id)))
	data = append(append(data, d.id...), cose...)
	made, _ := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": data})
	return d.answer(map[string]any{"clientDataJSON": b64.EncodeToString(client("create", o.PublicKey.Challenge, origin)), "attestationObject": b64.EncodeToString(made)})
}

func (d *fob) get(options, origin string) map[string]any {
	var o struct {
		PublicKey struct{ Challenge, RPID string }
	}
	json.Unmarshal([]byte(options), &o)
	d.count++
	data, c := d.data(o.PublicKey.RPID, 0), client("get", o.PublicKey.Challenge, origin)
	hash := sha256.Sum256(c)
	sum := sha256.Sum256(append(data[:len(data):len(data)], hash[:]...))
	sig, _ := ecdsa.SignASN1(rand.Reader, d.key, sum[:])
	return d.answer(map[string]any{"clientDataJSON": b64.EncodeToString(c), "authenticatorData": b64.EncodeToString(data),
		"signature": b64.EncodeToString(sig), "userHandle": d.user})
}

func TestPasskeys(t *testing.T) {
	auth, srv := signInServer(t)
	me, d := &person{t: t, srv: srv, origin: local}, newFob()
	me.want(404, "POST", "/api/passkey/ask", nil)
	me.want(204, "POST", "/api/login", form{"password": "secret"})
	me.want(403, "POST", "/api/passkey/add", form{"password": "wrong"})
	options := me.want(200, "POST", "/api/passkey/add", form{"password": "secret"})
	for _, w := range []string{`"userVerification":"required"`, `"residentKey":"required"`, `"id":"localhost"`} {
		if !strings.Contains(options, w) {
			t.Errorf("no %s in %s", w, options)
		}
	}
	made := d.create(options, local)
	me.want(204, "POST", "/api/passkey/added", made)
	me.want(403, "POST", "/api/passkey/added", made) // The question was answered.
	if text := me.want(200, "GET", "/api/security", nil); !strings.Contains(text, `"name":"Firefox on Linux","origin":"http://localhost:8080"`) {
		t.Error(text)
	}
	// A passkey belongs to the address it was added at; another finds none.
	(&person{t: t, srv: srv, origin: "http://localhost:9090"}).want(404, "POST", "/api/passkey/ask", nil)
	// The browser's Origin decides, whatever Host a proxy passes on.
	(&person{t: t, srv: srv, origin: local, host: "127.0.0.1:8080"}).want(200, "POST", "/api/passkey/ask", nil)

	// A GET carries no Origin, so the answer is about the address the request
	// was made at, never one named in the query.
	for host, want := range map[string]string{"localhost:8080": "true", "localhost:9090": "false", "127.0.0.1:8080": "false"} {
		p := &person{t: t, srv: srv, host: host}
		if text := p.want(200, "GET", "/api/signin?origin=http%3A%2F%2Flocalhost%3A9090", nil); text != `{"passkey":`+want+`}` {
			t.Error(host, text)
		}
	}
	in := func(d *fob, origin string) int {
		p := &person{t: t, srv: srv, origin: local}
		asked := p.want(200, "POST", "/api/passkey/ask", nil)
		if strings.Contains(asked, b64.EncodeToString(d.id)) {
			t.Error("strangers learn which passkeys there are:", asked)
		}
		answer := d.get(asked, origin)
		status, _ := p.do("POST", "/api/passkey/login", answer)
		if status == 204 {
			p.want(200, "GET", "/api/security", nil)
			p.cookie = nil
			p.want(403, "POST", "/api/passkey/login", answer) // Not twice.
		} else if p.cookie != nil {
			t.Error("a cookie with status", status)
		}
		return status
	}
	if got := in(d, local); got != 204 {
		t.Fatal("passkey refused:", got)
	}
	for other, want := range map[string]int{"http://evil.example": 400, "https://evil.example": 403, "http://localhost:9090": 403} {
		if got := in(d, other); got != want {
			t.Errorf("an answer given to %s: %d, want %d", other, got, want)
		}
	}
	careless := *d
	careless.careful = false
	if got := in(&careless, local); got != 401 {
		t.Error("worked without checking who holds the device:", got)
	}
	stranger := newFob()
	stranger.id, stranger.user = d.id, d.user
	if got := in(stranger, local); got != 401 {
		t.Error("another key worked:", got)
	}
	d.count = 20
	if got := in(d, local); got != 204 {
		t.Fatal("passkey refused:", got)
	}
	d.count = 3
	if got := in(d, local); got != 401 {
		t.Error("a copy of the device worked:", got)
	}
	d.count = 30

	// A question for adding does not sign in.
	options = me.want(200, "POST", "/api/passkey/add", form{"password": "secret"})
	(&person{t: t, srv: srv, origin: local}).want(403, "POST", "/api/passkey/login", d.get(options, local))

	// Codes do not matter to a passkey, and a restart does not either.
	auth.factors = newTestAuth(t, auth.store).current()
	if got := in(d, local); got != 204 {
		t.Error("after a restart:", got)
	}

	other := &person{t: t, srv: srv}
	other.want(204, "POST", "/api/login", form{"password": "secret"})
	path := "/api/passkey/delete?id=" + b64.EncodeToString(d.id)
	me.want(403, "POST", path, form{"password": "wrong"})
	me.want(204, "POST", path, form{"password": "secret"})
	me.want(404, "POST", path, form{"password": "secret"})
	other.want(401, "GET", "/api/security", nil)
	me.want(404, "POST", "/api/passkey/ask", nil)
}

func TestPasskeyAddresses(t *testing.T) {
	for origin, ok := range map[string]bool{local: true, "https://stats.example.com": true, "https://stats.example.com:8443": true, "http://a.localhost:1": true,
		"http://stats.example.com": false, "http://127.0.0.1:8080": false, "https://192.0.2.1": false, "https://[::1]:8080": false, "": false, "null": false, "https://a.com/x": false} {
		if _, err := relyingParty(origin); (err == nil) != ok {
			t.Errorf("%q: %v", origin, err)
		}
	}
}

// Strangers can ask as often as they like: the owner's questions stay.
func TestCeremonies(t *testing.T) {
	auth, srv := signInServer(t)
	me, d := &person{t: t, srv: srv, origin: local}, newFob()
	me.want(204, "POST", "/api/login", form{"password": "secret"})
	adding := me.want(200, "POST", "/api/passkey/add", form{"password": "secret"})
	first := newFob()
	me.want(204, "POST", "/api/passkey/added", first.create(me.want(200, "POST", "/api/passkey/add", form{"password": "secret"}), local))
	auth.limit.max = 1 << 20
	mine := me.want(200, "POST", "/api/passkey/ask", nil)
	stranger := &person{t: t, srv: srv, origin: local}
	for range 1100 {
		stranger.want(200, "POST", "/api/passkey/ask", nil)
	}
	me.want(204, "POST", "/api/passkey/added", d.create(adding, local))
	if len(auth.waiting.open) != 0 || len(auth.waiting.used) != 0 {
		t.Error(len(auth.waiting.open), "open,", len(auth.waiting.used), "used")
	}
	me.want(204, "POST", "/api/passkey/login", first.get(mine, local))
	me.want(403, "POST", "/api/passkey/login", first.get(mine, local))
	if len(auth.waiting.used) != 1 {
		t.Error(len(auth.waiting.used), "used")
	}
}

func TestQuestionsToAdd(t *testing.T) {
	c := newCeremonies()
	for i := range maxCeremonies + 1 {
		c.begin(&webauthn.SessionData{Challenge: fmt.Sprint(i)}, local)
	}
	if _, err := c.end("0"); err == nil || len(c.open) != maxCeremonies {
		t.Error("the oldest question is still open:", len(c.open))
	}
	if _, err := c.end("1"); err != nil {
		t.Error(err)
	}
	if _, err := c.end("1"); err == nil {
		t.Error("answered twice")
	}
	late := c.open["2"]
	late.ends = time.Now().Add(-time.Second)
	c.open["2"] = late
	if _, err := c.end("2"); err == nil {
		t.Error("answered too late")
	}
}

func TestQuestionsToSignIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, other := newCeremonies(), newCeremonies()
		q := c.question(local)
		ask := func(c *ceremonies, q []byte, origin string) bool {
			_, ok := c.asked(b64.EncodeToString(q), origin)
			return ok
		}
		changed := slices.Clone(q)
		changed[chanceSize]++ // A later end.
		for name, ok := range map[string]bool{
			"another address": ask(c, q, "https://stats.example.com"), "another server": ask(other, q, local), "changed": ask(c, changed, local),
			"cut": ask(c, q[:untaggedSize], local), "empty": ask(c, nil, local),
		} {
			if ok {
				t.Errorf("%s: accepted", name)
			}
		}
		if _, err := c.end(b64.EncodeToString(q)); err == nil {
			t.Error("a question to sign in adds a passkey")
		}
		ends, ok := c.asked(b64.EncodeToString(q), local)
		if !ok {
			t.Fatal("refused")
		}
		c.use(b64.EncodeToString(q), ends)
		if ask(c, q, local) {
			t.Error("used twice")
		}
		q = c.question(local)
		time.Sleep(ceremonyTime + time.Second)
		if ask(c, q, local) {
			t.Error("accepted too late")
		}
		if c.use("x", time.Now().Add(time.Minute)); len(c.used) != 1 {
			t.Error("used questions are kept for ever")
		}
	})
}
