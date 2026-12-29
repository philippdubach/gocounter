package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"database/sql/driver"
	"encoding/csv"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/mileusna/useragent"
)

func TestExportNeutralizesFormulas(t *testing.T) {
	s, _ := testServer(t)
	when := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Minute)
	view := Event{TS: when, Site: "example.com", ViewID: "view-formula", Path: "/safe",
		Title: "=1+1", Ref: "+cmd", Source: "-2+3", Campaign: "@SUM(A1)"}
	ev := Event{TS: when.Add(time.Second), Site: "example.com", Name: "event", ViewID: "event-formula",
		Path: "/safe", Title: "'quoted;=HYPERLINK(1)", Detail: "\t=cmd", Campaign: "a;'=b;@c\n-d"}
	if err := s.Append("events", [][]driver.Value{view.row(), ev.row()}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := s.Export(context.Background(), "example.com", &out); err != nil {
		t.Fatal(err)
	}
	file := out.String()
	rows, err := csv.NewReader(strings.NewReader(file)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows[1:] {
		for _, cell := range row {
			if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				t.Errorf("exported a formula cell: %q", cell)
			}
		}
	}
	for _, want := range []string{"'=1+1", "'+cmd", "'-2+3", "'@SUM(A1)", "'\t=cmd", "''quoted;'=HYPERLINK(1)", "a;''=b;'@c\n'-d"} {
		if !strings.Contains(file, want) {
			t.Errorf("export lacks %q", want)
		}
	}
	other, _ := testServer(t)
	if _, err := other.Restore("example.com", strings.NewReader(file), true); err != nil {
		t.Fatal(err)
	}
	if got := export(t, other, "example.com"); got != file {
		t.Errorf("export and restore lost the original text:\n%s\n%s", file, got)
	}
}

func TestRestoreRejectsOutOfRangeMeasurements(t *testing.T) {
	s, _ := testServer(t)
	when := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Minute)
	if err := s.Append("events", [][]driver.Value{Event{TS: when, Site: "example.com", ViewID: "view-range", Path: "/a"}.row()}); err != nil {
		t.Fatal(err)
	}
	if err := s.Append("engagement", [][]driver.Value{Engagement{when, "example.com", "view-range", 5, 10}.row()}); err != nil {
		t.Fatal(err)
	}
	file := export(t, s, "example.com")
	mutate := func(col int, val string) string {
		rows, err := csv.NewReader(strings.NewReader(file)).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		rows[1][col] = val
		var b strings.Builder
		w := csv.NewWriter(&b)
		w.WriteAll(rows)
		return b.String()
	}
	for _, tc := range []struct {
		col int
		val string
	}{{17, "101"}, {17, "-1"}, {16, "14401"}, {16, "-1"}} {
		if _, err := s.Restore("example.com", strings.NewReader(mutate(tc.col, tc.val)), true); err == nil {
			t.Errorf("restored column %d with out-of-range value %s", tc.col, tc.val)
		}
	}
	if _, err := s.Restore("example.com", strings.NewReader(mutate(16, "14400")), true); err != nil {
		t.Errorf("rejected the allowed boundary: %v", err)
	}
}

func TestParseQueryLimits(t *testing.T) {
	now := time.Now()
	parse := func(vals url.Values) error {
		vals.Set("site", "example.com")
		vals.Set("from", "2026-01-01")
		vals.Set("to", "2026-01-02")
		vals.Set("tz", "UTC")
		r := httptest.NewRequest("GET", "/api/stats?"+vals.Encode(), nil)
		_, err := ParseQuery(r, now)
		return err
	}
	withFields := func(n int) url.Values {
		v := url.Values{}
		for i := range n {
			v.Set(fmt.Sprintf("f.field.a%d", i), "x")
		}
		return v
	}
	if err := parse(withFields(maxQueryFields + 1)); err == nil {
		t.Error("accepted too many field filters")
	}
	all := withFields(maxQueryFields)
	for _, name := range []string{"page", "event", "ref", "channel", "source", "campaign", "entry", "country", "lang"} {
		all.Set("f."+name, "x")
	}
	if err := parse(all); err == nil {
		t.Error("accepted more than the total filter limit")
	}
	all.Del("f.lang")
	if err := parse(all); err != nil {
		t.Errorf("rejected %d filters: %v", len(all)-4, err)
	}
	long := url.Values{"f.page": {strings.Repeat("x", maxQueryValue+1)}}
	if err := parse(long); err == nil {
		t.Error("accepted a filter value that is too long")
	}
	search := url.Values{"f.search": {strings.Repeat("x", maxQuerySearch+1)}}
	if err := parse(search); err == nil {
		t.Error("accepted a search value that is too long")
	}
}

func TestLimiterTokenBucketAndBound(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	l := &limiter{max: 2, window: 10 * time.Second, clock: func() time.Time { return now }}
	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("initial burst refused")
	}
	if l.Allow("a") {
		t.Error("allowed more than max")
	}
	now = now.Add(10*time.Second - time.Millisecond)
	if !l.Allow("a") {
		t.Error("refill refused")
	}
	if l.Allow("a") {
		t.Error("window boundary gave a second burst")
	}
	now = now.Add(2 * time.Millisecond)
	if !l.Allow("a") {
		t.Error("next refill refused")
	}
	if l.Allow("a") {
		t.Error("window boundary gave more than a continuous refill")
	}

	l2 := &limiter{max: 1 << 20, window: time.Minute}
	for i := range maxLimitKeys + 100 {
		l2.Allow(fmt.Sprintf("key-%d", i))
	}
	if n := len(l2.counts); n > maxLimitKeys {
		t.Errorf("limiter keeps %d keys, want at most %d", n, maxLimitKeys)
	}
}

func TestIPv6LimiterKeyAndGlobalPasswordLimit(t *testing.T) {
	if got := limitKey("2001:db8:1:2:aaaa::1"); got != "2001:db8:1:2::/64" {
		t.Errorf("IPv6 key = %q", got)
	}
	if got := limitKey("::ffff:192.0.2.7"); got != "192.0.2.7" {
		t.Errorf("mapped IPv4 key = %q", got)
	}
	l := &limiter{max: 1, window: time.Minute}
	if !l.Allow(limitKey("2001:db8:1:2:aaaa::1")) || l.Allow(limitKey("2001:db8:1:2:bbbb::2")) {
		t.Error("IPv6 addresses in one /64 did not share a limit")
	}
	if !l.Allow(limitKey("192.0.2.7")) || l.Allow(limitKey("::ffff:192.0.2.7")) {
		t.Error("mapped IPv4 address did not share a limit")
	}

	login := func(srv *httptest.Server, ip string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/api/login", strings.NewReader(`{"password":"wrong"}`))
		req.Header.Set("X-Test-IP", ip)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	auth, srv := signInServer(t)
	auth.ipHeader = "X-Test-IP"
	auth.limit.max = 100
	auth.passwords.max = 1
	if got := login(srv, "198.51.100.1"); got != http.StatusUnauthorized {
		t.Fatalf("first password attempt: %d", got)
	}
	if got := login(srv, "203.0.113.1"); got != http.StatusTooManyRequests {
		t.Errorf("global password limit not applied across addresses: %d", got)
	}

	auth2, srv2 := signInServer(t)
	auth2.ipHeader = "X-Test-IP"
	auth2.limit.max = 1
	auth2.passwords.max = 1000
	if got := login(srv2, "2001:db8:1:2::1"); got != http.StatusUnauthorized {
		t.Fatalf("first IPv6 attempt: %d", got)
	}
	if got := login(srv2, "2001:db8:1:2:ffff::2"); got != http.StatusTooManyRequests {
		t.Errorf("another address in the /64 bypassed the limit: %d", got)
	}
	if got := login(srv2, "2001:db8:1:3::1"); got != http.StatusUnauthorized {
		t.Errorf("another /64 was refused: %d", got)
	}
}

func rawRequest(t *testing.T, srv *httptest.Server, method, path, body string, cookie *http.Cookie) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestLogoutEndsSessionsAndNeedsCookie(t *testing.T) {
	_, srv := signInServer(t)
	me := &person{t: t, srv: srv}
	other := &person{t: t, srv: srv}
	me.want(204, "POST", "/api/login", form{"password": "secret"})
	other.want(204, "POST", "/api/login", form{"password": "secret"})
	oldMe := &http.Cookie{Name: me.cookie.Name, Value: me.cookie.Value}
	oldOther := &http.Cookie{Name: other.cookie.Name, Value: other.cookie.Value}

	// A cross-site form without the cookie does not delete the browser's cookie.
	resp, _ := rawRequest(t, srv, "POST", "/api/logout", "", nil)
	if resp.StatusCode != http.StatusUnauthorized || len(resp.Header.Values("Set-Cookie")) != 0 {
		t.Errorf("logout without a cookie: %d %v", resp.StatusCode, resp.Header.Values("Set-Cookie"))
	}

	resp, _ = rawRequest(t, srv, "POST", "/api/logout", "", oldMe)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	for name, cookie := range map[string]*http.Cookie{"this": oldMe, "another": oldOther} {
		if resp, _ := rawRequest(t, srv, "GET", "/api/security", "", cookie); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s copied session still works after logout: %d", name, resp.StatusCode)
		}
	}
	again := &person{t: t, srv: srv}
	again.want(204, "POST", "/api/login", form{"password": "secret"})
	again.want(200, "GET", "/api/security", nil)
}

func TestPasswordRotationClearsFactors(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	auth, err := NewAuth(store, "old", "")
	if err != nil {
		t.Fatal(err)
	}
	if tag, _ := store.Meta(passwordMeta); !strings.HasPrefix(tag, "pbkdf2-sha256$1$") {
		t.Errorf("password tag %q", tag)
	}
	auth.limit.max, auth.passwords.max, auth.ways.max, auth.codes.max = 1000, 1000, 1000, 1000
	if _, _, err := auth.change(false, func(f *factors) error {
		f.Secret = []byte("12345678901234567890")
		f.Recovery = [][]byte{{1, 2, 3}}
		f.User = []byte("user")
		f.Passkeys = []passkey{{Key: webauthn.Credential{ID: []byte("key")}, Origin: local}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	same, err := NewAuth(store, "old", "")
	if err != nil {
		t.Fatal(err)
	}
	if f := same.current(); f.Secret == nil || len(f.Recovery) != 1 || len(f.Passkeys) != 1 {
		t.Fatalf("same password lost factors: %+v", f)
	}
	// A database from before password tags keeps its factors on the first start.
	if err := store.SetMeta(passwordMeta, ""); err != nil {
		t.Fatal(err)
	}
	upgraded, err := NewAuth(store, "old", "")
	if err != nil {
		t.Fatal(err)
	}
	if f := upgraded.current(); f.Secret == nil || len(f.Passkeys) != 1 {
		t.Errorf("upgrade dropped factors: %+v", f)
	}
	rotated, err := NewAuth(store, "new", "")
	if err != nil {
		t.Fatal(err)
	}
	if f := rotated.current(); f.Secret != nil || len(f.Recovery) != 0 || len(f.Passkeys) != 0 {
		t.Errorf("new password kept old factors: %+v", f)
	}
	if err := rotated.checkPassword(httptest.NewRequest("POST", "/", nil), "old"); err == nil {
		t.Error("old password accepted")
	}
	if err := rotated.checkPassword(httptest.NewRequest("POST", "/", nil), "new"); err != nil {
		t.Errorf("new password refused: %v", err)
	}
}

type rotateDuringRead struct {
	r  io.Reader
	fn func()
}

func (b *rotateDuringRead) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if b.fn != nil {
		fn := b.fn
		b.fn = nil
		fn()
	}
	return n, err
}

func staleRequest(auth *Auth, handler http.HandlerFunc, method, target, body string, cookie *http.Cookie, rotate func()) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, &rotateDuringRead{r: strings.NewReader(body), fn: rotate})
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	auth.Require(handler).ServeHTTP(rec, req)
	return rec
}

func TestStaleGenerationCannotMutateOrMintSession(t *testing.T) {
	t.Parallel()
	t.Run("codes off", func(t *testing.T) {
		auth, srv := signInServer(t)
		me := &person{t: t, srv: srv}
		me.want(204, "POST", "/api/login", form{"password": "secret"})
		if _, _, err := auth.change(false, func(f *factors) error { f.Secret = []byte("12345678901234567890"); return nil }); err != nil {
			t.Fatal(err)
		}
		rotated := false
		rec := staleRequest(auth, auth.CodesOff, "POST", "/api/codes/off", `{"password":"secret"}`, me.cookie, func() {
			rotated = true
			if _, _, err := auth.change(true, func(f *factors) error { return nil }); err != nil {
				t.Error(err)
			}
		})
		if !rotated || rec.Code != http.StatusUnauthorized {
			t.Errorf("stale codes off: rotated=%v code=%d", rotated, rec.Code)
		}
		if auth.current().Secret == nil {
			t.Error("stale request cleared codes after rotation")
		}
	})
	t.Run("codes on", func(t *testing.T) {
		auth, srv := signInServer(t)
		me := &person{t: t, srv: srv}
		me.want(204, "POST", "/api/login", form{"password": "secret"})
		body, _ := json.Marshal(form{"password": "secret", "secret": base32Text.EncodeToString([]byte("12345678901234567890")), "code": "000000"})
		rec := staleRequest(auth, auth.CodesOn, "POST", "/api/codes/on", string(body), me.cookie, func() {
			if _, _, err := auth.change(true, func(f *factors) error { return nil }); err != nil {
				t.Error(err)
			}
		})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("stale codes on: %d", rec.Code)
		}
		if auth.current().Secret != nil || len(rec.Header().Values("Set-Cookie")) != 0 {
			t.Error("stale request installed codes or a session")
		}
	})
	t.Run("new recovery", func(t *testing.T) {
		auth, srv := signInServer(t)
		me := &person{t: t, srv: srv}
		me.want(204, "POST", "/api/login", form{"password": "secret"})
		old := [][]byte{{9, 9}}
		if _, _, err := auth.change(false, func(f *factors) error {
			f.Secret = []byte("12345678901234567890")
			f.Recovery = old
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		rec := staleRequest(auth, auth.NewRecovery, "POST", "/api/codes/recovery", `{"password":"secret"}`, me.cookie, func() {
			if _, _, err := auth.change(true, func(f *factors) error { return nil }); err != nil {
				t.Error(err)
			}
		})
		if rec.Code != http.StatusUnauthorized || len(rec.Header().Values("Set-Cookie")) != 0 {
			t.Errorf("stale recovery: %d %v", rec.Code, rec.Header().Values("Set-Cookie"))
		}
		if got := auth.current().Recovery; len(got) != 1 || string(got[0]) != string(old[0]) {
			t.Errorf("recovery codes replaced after rotation: %v", got)
		}
	})
	t.Run("passkey delete", func(t *testing.T) {
		auth, srv := signInServer(t)
		me := &person{t: t, srv: srv}
		me.want(204, "POST", "/api/login", form{"password": "secret"})
		p := passkey{Key: webauthn.Credential{ID: []byte("key-1")}, Origin: local}
		if _, _, err := auth.change(false, func(f *factors) error { f.Passkeys = []passkey{p}; return nil }); err != nil {
			t.Fatal(err)
		}
		rec := staleRequest(auth, auth.PasskeyDelete, "POST", "/api/passkey/delete?id="+p.id(), `{"password":"secret"}`, me.cookie, func() {
			if _, _, err := auth.change(true, func(f *factors) error { return nil }); err != nil {
				t.Error(err)
			}
		})
		if rec.Code != http.StatusUnauthorized || len(rec.Header().Values("Set-Cookie")) != 0 {
			t.Errorf("stale passkey delete: %d %v", rec.Code, rec.Header().Values("Set-Cookie"))
		}
		if len(auth.current().Passkeys) != 1 {
			t.Error("stale request deleted the passkey")
		}
	})
	t.Run("settings", func(t *testing.T) {
		auth, srv := signInServer(t)
		me := &person{t: t, srv: srv}
		me.want(204, "POST", "/api/login", form{"password": "secret"})
		a := &App{store: auth.store, auth: auth}
		rec := staleRequest(auth, a.handleSettings, "POST", "/api/settings", `{"theme":"classic"}`, me.cookie, func() {
			if _, _, err := auth.change(true, func(f *factors) error { return nil }); err != nil {
				t.Error(err)
			}
		})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("stale settings: %d", rec.Code)
		}
		if v, _ := auth.store.Meta("theme"); v != "" {
			t.Errorf("stale request saved theme %q", v)
		}
	})
}

func TestSessionCookieBindsKeySnapshot(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	auth, err := NewAuth(store, "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	key, needs, err := auth.passwordSession("")
	if err != nil || needs || key == nil {
		t.Fatalf("password session: %v %v", needs, err)
	}
	if _, _, err := auth.change(true, func(f *factors) error { f.Secret = []byte("12345678901234567890"); return nil }); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/", nil)
	auth.startWith(rec, req, key)
	cookie := sessionOf(rec.Result())
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.AddCookie(cookie)
	if auth.valid(req2) {
		t.Error("a cookie signed with the key from before the rotation was accepted")
	}
	if _, needs, _ := auth.passwordSession(""); !needs {
		t.Error("password-only login did not need a code after rotation")
	}
}

func TestSearchKeyTokenURLIsFixed(t *testing.T) {
	old := searchToken
	searchToken = "https://oauth2.googleapis.com/token"
	t.Cleanup(func() { searchToken = old })
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	file, _ := json.Marshal(map[string]string{
		"type": "service_account", "client_email": "gc@x.iam", "private_key_id": "1",
		"token_uri":   "http://127.0.0.1:1/token",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	})
	c, err := ParseSearchConsole(file)
	if err != nil {
		t.Fatal(err)
	}
	if c.tokenURL != searchToken {
		t.Errorf("token URL = %q, want the fixed %q", c.tokenURL, searchToken)
	}
}

func TestAPIKeyGuessingIsLimited(t *testing.T) {
	_, in, srv := collector(t)
	in.limit.max = 1
	callAPI := func(key string) int {
		req, _ := http.NewRequest("POST", srv.URL+"/api/hits", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if got := callAPI("guess"); got != http.StatusUnauthorized {
		t.Fatalf("first key guess: %d", got)
	}
	if got := callAPI("guess2"); got != http.StatusTooManyRequests {
		t.Errorf("second key guess was not limited: %d", got)
	}
}

func TestSkipTokens(t *testing.T) {
	s, srv := testServer(t)
	owner := signIn(t, srv)
	_, body := owner("GET", "/api/ignore", "")
	var st ignoreState
	if err := json.Unmarshal([]byte(body), &st); err != nil {
		t.Fatal(err)
	}
	token := st.Tokens["example.com"]
	if len(token) != 64 {
		t.Fatalf("skip token = %q", token)
	}
	skip := func(q string) (int, http.Header) {
		resp, _ := rawRequest(t, srv, "GET", "/api/skip?"+q, "", nil)
		return resp.StatusCode, resp.Header
	}
	if code, h := skip("site=example.com&token=" + token); code != http.StatusNoContent || h.Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("valid skip token: %d %v", code, h)
	}
	for _, q := range []string{
		"site=example.com",
		"site=example.com&token=" + strings.Repeat("0", 64),
		"site=other.com&token=" + token,
	} {
		if code, _ := skip(q); code != http.StatusForbidden {
			t.Errorf("invalid skip token %q: %d", q, code)
		}
	}
	auth, err := NewAuth(s, "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	if (&Ingest{store: s, auth: auth}).skipToken("example.com") != token {
		t.Error("a restart ended the links")
	}
	// Whoever copied the session has the links too, so they end with it.
	if code, _ := owner("POST", "/api/logout", ""); code != http.StatusNoContent {
		t.Fatal("signing out:", code)
	}
	if code, _ := skip("site=example.com&token=" + token); code != http.StatusForbidden {
		t.Error("a link works after its session ended:", code)
	}
}

func TestHeaderValuesAreBounded(t *testing.T) {
	r := httptest.NewRequest("POST", "/", nil)
	r.Header.Set("User-Agent", strings.Repeat("A", 4096))
	r.Header.Set("Accept-Language", strings.Repeat("x", 4096))
	s := requestSender(r, "192.0.2.7")
	if len(s.ua) > maxHeaderText || len(s.lang) > maxHeaderText {
		t.Errorf("sender kept long headers: %d %d", len(s.ua), len(s.lang))
	}
	if len(deviceName(r.UserAgent())) > 60 {
		t.Error("device name is not bounded")
	}
	_ = botAgent(r.UserAgent())
}

// The tries of the owner are for those who are signed in, or were at the same
// address. Someone whose session the owner ended is a stranger again.
func TestEndedSessionsAreStrangers(t *testing.T) {
	auth, _ := signInServer(t)
	for name, end := range map[string]func(cookie *http.Cookie){
		"signing out": func(c *http.Cookie) {
			r := httptest.NewRequest("POST", "/api/logout", nil)
			r.AddCookie(c)
			auth.Logout(httptest.NewRecorder(), r)
		},
		"a change": func(*http.Cookie) {
			if _, _, err := auth.change(true, func(*factors) error { return nil }); err != nil {
				t.Fatal(err)
			}
		},
	} {
		r, rec := httptest.NewRequest("POST", "/api/login", nil), httptest.NewRecorder()
		auth.startWith(rec, r, auth.key)
		if !auth.friend(r) {
			t.Fatal("the address of a new session is not known")
		}
		if end(sessionOf(rec.Result())); auth.friend(r) {
			t.Error("after", name, "the address still takes the owner's tries")
		}
	}
}

func TestForgottenSlotIsNotRebuilt(t *testing.T) {
	s, _ := testServer(t)
	slot := s.index.slotOf("example.com")
	s.index.feed.Lock()
	s.index.forget()
	s.index.feed.Unlock()
	if slot.state != slotGone {
		t.Error("forget did not mark the slot")
	}
	if done := s.build("example.com", slot); done != nil {
		t.Error("a forgotten slot started a build")
	}
}

// A page on blog.example.com is "same-site" to stats.example.com, so its
// requests carry the cookie.
func TestChangesNeedTheDashboardsAddress(t *testing.T) {
	s, srv := testServer(t)
	resp, _ := rawRequest(t, srv, "POST", "/api/login", `{"password":"secret"}`, nil)
	cookie := sessionOf(resp)
	send := func(path, body string, headers ...string) int {
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("User-Agent", firefox)
		for i := 0; i < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	const settings = `{"theme":"classic"}`
	for _, from := range [][]string{
		{"Sec-Fetch-Site", "same-site", "Origin", "https://blog.example.com"},
		{"Sec-Fetch-Site", "cross-site", "Origin", "https://evil.com"},
		{"Origin", "http://blog.example.com"}, // Over plain HTTP, browsers send no Sec-Fetch-Site.
		{"Origin", "null"},
	} {
		for _, path := range []string{"/api/settings", "/api/ignore", "/api/logout", "/api/login", "/api/page/delete",
			"/api/search-console", "/api/search-console/delete"} {
			if code := send(path, settings, from...); code != http.StatusForbidden {
				t.Errorf("%s from %v: %d", path, from, code)
			}
		}
	}
	if theme, _ := s.Meta("theme"); theme != "" {
		t.Errorf("another address set the theme to %q", theme)
	}
	for _, from := range [][]string{{"Sec-Fetch-Site", "same-origin", "Origin", "https://stats.example.com"}, {"Origin", srv.URL}, nil} {
		if code := send("/api/settings", settings, from...); code != http.StatusNoContent {
			t.Errorf("settings from %v: %d", from, code)
		}
	}
	// Hits come from the sites themselves.
	hit := `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"/"}`
	if code := send("/api/event", hit, "Sec-Fetch-Site", "same-site", "Origin", "https://www.example.com"); code != http.StatusAccepted {
		t.Errorf("hit: %d", code)
	}
	if code := send("/api/hits", "{}", "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.com"); code == http.StatusForbidden {
		t.Error("the API for servers is behind the check for browsers")
	}
}

// Another host of the domain can set a cookie of the same name.
func TestForeignCookieDoesNotHideTheSession(t *testing.T) {
	_, srv := signInServer(t)
	me := &person{t: t, srv: srv}
	me.want(204, "POST", "/api/login", form{"password": "secret"})
	send := func(method, path, cookies string) int {
		req, _ := http.NewRequest(method, srv.URL+path, nil)
		req.Header.Set("Cookie", cookies)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	mine := "gocounter=" + me.cookie.Value
	for _, cookies := range []string{"gocounter=x; " + mine, mine + "; gocounter=9999999999.00"} {
		if code := send("GET", "/api/security", cookies); code != http.StatusOK {
			t.Errorf("%q: %d", cookies, code)
		}
	}
	if code := send("GET", "/api/security", "gocounter=x; gocounter=9999999999.00"); code != http.StatusUnauthorized {
		t.Errorf("wrong cookies: %d", code)
	}
	if code := send("POST", "/api/logout", "gocounter=x; "+mine); code != http.StatusNoContent {
		t.Errorf("logout: %d", code)
	}
}

func TestPasswordChangeEndsWhatTheOldOneGave(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	start := func(password string) *Auth {
		t.Helper()
		auth, err := NewAuth(store, password, "")
		if err != nil {
			t.Fatal(err)
		}
		return auth
	}
	signedIn := func(auth *Auth) *http.Request {
		rec := httptest.NewRecorder()
		auth.startWith(rec, httptest.NewRequest("POST", "/", nil), auth.key)
		req := httptest.NewRequest("GET", "/", nil)
		req.AddCookie(sessionOf(rec.Result()))
		return req
	}
	left := func() (all string) {
		for _, k := range []string{ignoreMeta, searchKeyMeta, "sign_in"} {
			v, _ := store.Meta(k)
			all += v
		}
		return all
	}
	leave := func() {
		t.Helper()
		if err := store.SetMeta(ignoreMeta, "0.0.0.0/0", searchKeyMeta, "{}", "sign_in", `{"passkeys":[{}]}`); err != nil {
			t.Fatal(err)
		}
	}

	first := start("first")
	old := signedIn(first)
	leave()
	if same := start("first"); !same.valid(old) || left() == "" {
		t.Error("a start with the same password ended something")
	}
	// A start without the variable has a password of its own and changes nothing.
	run := start("")
	if len(run.given) < 20 || run.checkPassword(old, "") == nil || run.checkPassword(old, run.given) != nil {
		t.Errorf("password for one run: %q", run.given)
	}
	if run.valid(old) {
		t.Error("the cookie of another password works in a run without one")
	}
	if len(run.current().Passkeys) != 1 || !start("first").valid(old) {
		t.Error("a start without a password removed passkeys or sessions")
	}

	if second := start("second"); second.valid(old) || left() != "" {
		t.Errorf("after the change: cookie %v, left %q", second.valid(old), left())
	}
	if start("first").valid(old) {
		t.Error("the old cookie works again with the old password")
	}
	leave()
	if err := ResetSignIn(store); err != nil || left() != "" {
		t.Errorf("reset-signin left %q, %v", left(), err)
	}
}

func TestNewRecoveryCodesEndOtherSessions(t *testing.T) {
	auth, srv := signInServer(t)
	if _, _, err := auth.change(false, func(f *factors) error {
		f.Secret, f.Recovery = []byte("12345678901234567890"), [][]byte{{1}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	enter := func(step int64) *person {
		p := &person{t: t, srv: srv}
		p.want(204, "POST", "/api/login", form{"password": "secret", "code": appCode(auth.current().Secret, step)})
		return p
	}
	step := time.Now().Unix() / 30
	stranger, me := enter(step), enter(step+1)
	me.want(200, "POST", "/api/codes/recovery", form{"password": "secret"})
	me.want(200, "GET", "/api/security", nil)
	stranger.want(401, "GET", "/api/security", nil)
}

// Strangers who use up the tries for a password must not lock the owner out.
func TestStrangersDoNotUseUpTheOwnersTries(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "test.duckdb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	auth, err := NewAuth(store, "secret", "X-Test-IP")
	if err != nil {
		t.Fatal(err)
	}
	login := func(ip, password string) int {
		req := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"password":"`+password+`"}`))
		req.Header.Set("X-Test-IP", ip)
		rec := httptest.NewRecorder()
		auth.Login(rec, req)
		return rec.Code
	}
	if code := login("192.0.2.1", "secret"); code != http.StatusNoContent {
		t.Fatal(code)
	}
	for i := range auth.passwords.max {
		login(fmt.Sprintf("198.51.100.%d", i), "guess")
	}
	if code := login("203.0.113.5", "secret"); code != http.StatusTooManyRequests {
		t.Errorf("a new address after the limit: %d", code)
	}
	if code := login("192.0.2.1", "secret"); code != http.StatusNoContent {
		t.Errorf("the owner's address after the limit: %d", code)
	}

	// A browser that signed in before gets in from anywhere, also after a restart
	// and without a session. Its tries are its own, and its cookie opens nothing.
	from := func(auth *Auth, ip, password string, c *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"password":"`+password+`"}`))
		req.Header.Set("X-Test-IP", ip)
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		auth.Login(rec, req)
		return rec
	}
	knownOf := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == knownCookie {
				return c
			}
		}
		t.Fatal("no cookie of a known browser")
		return nil
	}
	known, second := knownOf(from(auth, "192.0.2.1", "secret", nil)), knownOf(from(auth, "192.0.2.1", "secret", nil))
	if !known.HttpOnly || known.SameSite != http.SameSiteStrictMode || known.Path != "/api/" || known.Value == second.Value {
		t.Errorf("%+v", known)
	}
	again, err := NewAuth(store, "secret", "X-Test-IP")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 * again.passwords.max {
		from(again, fmt.Sprintf("198.51.100.%d", i), "guess", nil)
		from(again, fmt.Sprintf("198.51.100.%d", i), "guess", second)
	}
	forged := &http.Cookie{Name: knownCookie, Value: "x." + signKey([]byte("no"), "x")}
	n := 0
	for c, want := range map[*http.Cookie]int{known: 204, second: 429, forged: 429, nil: 429} {
		n++ // The address of who gets in is known from then on.
		if rec := from(again, fmt.Sprint("203.0.113.", n), "secret", c); rec.Code != want {
			t.Errorf("%v: %d, want %d", c, rec.Code, want)
		} else if want == 204 && knownOf(rec).Value != known.Value {
			t.Error("a known browser got another id")
		}
	}
	if r := httptest.NewRequest("GET", "/", nil); true {
		r.AddCookie(known)
		r.AddCookie(&http.Cookie{Name: "gocounter", Value: known.Value})
		if again.valid(r) {
			t.Error("the cookie of a known browser is a session")
		}
	}
	if err := ResetSignIn(store); err != nil {
		t.Fatal(err)
	}
	if reset, err := NewAuth(store, "secret", ""); err != nil || reset.knownKey == nil || hmac.Equal(reset.knownKey, again.knownKey) {
		t.Error("reset-signin keeps the known browsers", err)
	}
	if changed, err := NewAuth(store, "another secret", ""); err != nil || hmac.Equal(changed.knownKey, again.knownKey) {
		t.Error("a new password keeps the known browsers", err)
	}
	for i := range 2 * maxFriends {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("X-Test-IP", fmt.Sprintf("192.0.2.%d", i))
		auth.befriend(r)
	}
	if len(auth.friends) != maxFriends {
		t.Errorf("%d addresses kept", len(auth.friends))
	}
}

func TestPasskeyAnswersAreLimited(t *testing.T) {
	auth, srv := signInServer(t)
	auth.answers.max = 2
	for i, want := range []int{401, 401, 429} {
		if resp, _ := rawRequest(t, srv, "POST", "/api/passkey/login", "{}", nil); resp.StatusCode != want && !(want == 401 && resp.StatusCode < 429) {
			t.Errorf("answer %d: %d, want %d", i, resp.StatusCode, want)
		}
	}
}

func TestSecureCookie(t *testing.T) {
	auth, _ := signInServer(t)
	for _, c := range []struct {
		name, value string
		want        bool
	}{
		{"Origin", "https://stats.example.com", true},
		{"X-Forwarded-Proto", "https", true},
		{"Origin", "http://localhost:8080", false},
		{"Origin", "", false},
	} {
		req := httptest.NewRequest("POST", "/api/login", nil)
		req.Header.Set(c.name, c.value)
		rec := httptest.NewRecorder()
		auth.startWith(rec, req, auth.key)
		if got := rec.Result().Cookies()[0].Secure; got != c.want {
			t.Errorf("%s %q: secure %v", c.name, c.value, got)
		}
	}
}

// stuckWriter is a guest who never reads: a write takes until its deadline.
type stuckWriter struct {
	*httptest.ResponseRecorder
	writing chan struct{}
	ends    chan struct{}
}

func (w stuckWriter) Write(b []byte) (int, error) {
	w.writing <- struct{}{}
	<-w.ends
	return 0, io.ErrClosedPipe
}

func TestSlowGuestsHoldNoPlace(t *testing.T) {
	app := &App{public: []string{"open.org"}, guests: newGuestLimits(), auth: &Auth{}}
	handler := app.readable(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		fmt.Fprint(w, "numbers")
	})
	ends := make(chan struct{})
	places := cap(app.guests.atOnce)
	writing := make(chan struct{}, places)
	for range places {
		go handler(stuckWriter{httptest.NewRecorder(), writing, ends}, httptest.NewRequest("GET", "/api/stats?site=open.org", nil))
	}
	for range places {
		<-writing
	}
	defer close(ends)
	done := make(chan *httptest.ResponseRecorder)
	go func() {
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest("GET", "/api/stats?site=open.org", nil))
		done <- rec
	}()
	select {
	case rec := <-done:
		if rec.Code != http.StatusTeapot || rec.Body.String() != "numbers" {
			t.Errorf("%d %q", rec.Code, rec.Body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("two guests who do not read keep out the others")
	}
}

// Before the server answers, it waits for a body that was announced. A guest who
// never sends one must not hold a place meanwhile.
// Answers wait in memory for those who read slowly.
func TestUnreadAnswersAreBounded(t *testing.T) {
	u := &unread{by: map[string]int{}}
	const each = 3 << 20
	held := 0
	for i := range 100 {
		for range 20 {
			if u.add(fmt.Sprint(i), each) {
				held++
			}
		}
		if n := u.by[fmt.Sprint(i)]; n > maxUnreadEach {
			t.Fatal("one address holds", n)
		}
	}
	if u.all != held*each || u.all > maxUnread || u.all < maxUnread-each {
		t.Errorf("%d answers with %d bytes wait", held, u.all)
	}
	for who, n := range u.by {
		u.done(who, n)
	}
	if u.all != 0 || len(u.by) != 0 {
		t.Errorf("left: %+v", u)
	}

	// The same through the server: a guest who takes nothing gets no more.
	store, _ := testServer(t)
	auth, err := NewAuth(store, "secret", "X-Test-IP")
	if err != nil {
		t.Fatal(err)
	}
	a := &App{store: store, auth: auth, sites: []string{"example.com"}, public: []string{"example.com"}, guests: newGuestLimits()}
	big := a.readable(func(w http.ResponseWriter, _ *http.Request) { w.Write(make([]byte, maxUnreadEach/4)) })
	ask := func(ip string, w http.ResponseWriter) {
		r := httptest.NewRequest("GET", "/api/stats?site=example.com", nil)
		r.Header.Set("X-Test-IP", ip)
		big(w, r)
	}
	free, waiting := make(chan struct{}), make(chan struct{})
	var slow sync.WaitGroup
	for range 4 {
		slow.Go(func() { ask("192.0.2.1", stuckWriter{httptest.NewRecorder(), waiting, free}) })
		<-waiting
	}
	for ip, want := range map[string]int{"192.0.2.1": http.StatusServiceUnavailable, "192.0.2.2": http.StatusOK} {
		rec := httptest.NewRecorder()
		if ask(ip, rec); rec.Code != want {
			t.Errorf("%s: %d, want %d", ip, rec.Code, want)
		}
	}
	close(free)
	slow.Wait()
	if a.guests.unread.all != 0 {
		t.Error("bytes left after all were read:", a.guests.unread.all)
	}
}

func TestGuestsWhoAnnounceABodyHoldNoPlace(t *testing.T) {
	_, srv := testServer(t)
	const path = "/api/stats?site=open.org&from=2026-01-01&to=2026-01-02&tz=UTC"
	for range cap(newGuestLimits().atOnce) + 1 {
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: x\r\nContent-Length: 1000\r\n\r\n", path)
	}
	time.Sleep(200 * time.Millisecond) // Until all of them wait.
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("%d", resp.StatusCode)
	}
}

// What an export changes for spreadsheets, a restore undoes.
func TestCSVCellsComeBack(t *testing.T) {
	t.Parallel()
	parts := []string{";", "'", "=", "+", "-", "@", "\t", "\r", "\n", "a", " ", `"`, "\u00a0"}
	formula := regexp.MustCompile(`(^|[;\r\n])[\s\v\p{Z}"]*[=+\-@]`)
	var try func(s string, left int)
	try = func(s string, left int) {
		cell := csvCell(s)
		if got := csvValue(cell); got != s {
			t.Fatalf("%q became %q, then %q", s, cell, got)
		}
		if formula.MatchString(cell) {
			t.Fatalf("%q still has a formula: %q", s, cell)
		}
		if left > 0 {
			for _, p := range parts {
				try(s+p, left-1)
			}
		}
	}
	try("", 5)
}

// An older export has events with the ids of their views. A path without a
// slash would make the dashboard link to another host.
func TestRestoreTidies(t *testing.T) {
	t.Parallel()
	old, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Minute)
	if err := old.Append("events", [][]driver.Value{
		Event{TS: now, Site: "example.com", Visitor: 1, ViewID: "one", Path: "@evil.example/x", Browser: "Mozilla/5.0 (X)", BrowserVersion: "5"}.row(),
		Event{TS: now.Add(time.Second), Site: "example.com", Visitor: 2, ViewID: "one", Name: "signup", Path: "/x", Browser: "Firefox"}.row(),
		Event{TS: now.Add(2 * time.Second), Site: "example.com", Visitor: 2, ViewID: "own", Name: "signup", Path: "/x"}.row(),
	}); err != nil {
		t.Fatal(err)
	}
	file := export(t, old, "example.com")
	check := func(s *Store, path string) {
		t.Helper()
		e := events(t, s)
		if len(e) != 3 || e[0].ViewID != "one" || e[0].Path != path || e[0].Browser != "" || e[0].BrowserVersion != "" ||
			e[1].ViewID == "one" || len(e[1].ViewID) != 32 || e[1].Browser != "Firefox" || e[2].ViewID != "own" {
			t.Errorf("%+v", e)
		}
	}
	s, _ := testServer(t)
	if _, err := s.Restore("example.com", strings.NewReader(file), false); err != nil {
		t.Fatal(err)
	}
	check(s, "/@evil.example/x")

	// The same for a database from before, once.
	if err := old.tidy(); err != nil || events(t, old)[1].ViewID != "one" {
		t.Error("tidied a second time:", err)
	}
	old.SetMeta(tidied, "")
	if err := old.tidy(); err != nil {
		t.Fatal(err)
	}
	check(old, "@evil.example/x")
}

// A page can stay open past midnight. Its events must not carry its id, or they
// would join the visitor ids of two days.
func TestEventsHaveTheirOwnIDs(t *testing.T) {
	s, srv := testServer(t)
	const id = "aaaaaaaaaaaaaaa1"
	post(t, srv, "1.1.1.1", "", `{"k":"view","s":"example.com","v":"`+id+`","p":"/"}`)
	for range 2 {
		post(t, srv, "1.1.1.1", "", `{"k":"event","n":"signup","s":"example.com","v":"`+id+`","p":"/"}`)
	}
	e := events(t, s)
	if len(e) != 3 || e[0].ViewID != id || e[1].ViewID == id || e[1].ViewID == e[2].ViewID || !validViewID.MatchString(e[1].ViewID) {
		t.Errorf("%+v", e)
	}
}

// Older versions stored other things in the place of a browser's name.
func TestTidyBrowsers(t *testing.T) {
	s, _ := testServer(t)
	cases := []struct {
		name, version string
		imported      bool
		want          string
	}{
		{"Firefox", "140", false, "Firefox"}, {"Safari", "", false, "Safari"}, {"YaBrowser", "25", false, "YaBrowser"}, {"Samsung Browser", "29", false, "Samsung Browser"},
		{"Intel Mac OS X 10_15_7", "", false, ""}, {"iPhone", "", false, ""}, {"SM-G991B", "", false, ""}, {"SM-G991B Build", "1", false, ""},
		{"a text about its reader", "", false, ""}, {"Someone's phone", "5", false, ""}, {"Mozilla/5.0 (X)", "5", true, ""},
		{"360 Browser", "", true, "360 Browser"}, {"", "", false, ""},
	}
	var rows [][]driver.Value
	for i, c := range cases {
		rows = append(rows, Event{TS: time.Now().UTC().Add(time.Duration(i-100) * time.Second), Site: "example.com", ViewID: fmt.Sprint("v", i), Path: "/",
			Browser: c.name, BrowserVersion: c.version, Imported: c.imported}.row())
	}
	if err := s.Append("events", rows); err != nil {
		t.Fatal(err)
	}
	s.SetMeta(tidied, "")
	if err := s.tidy(); err != nil {
		t.Fatal(err)
	}
	for i, e := range events(t, s) {
		if e.Browser != cases[i].want || e.Browser == "" && e.BrowserVersion != "" {
			t.Errorf("%q became %q %q", cases[i].name, e.Browser, e.BrowserVersion)
		}
	}
}

// What a browser says about itself is stored only if it is a name, not a model
// or the whole text.
func TestBrowserName(t *testing.T) {
	for ua, want := range map[string]string{
		firefox: "Firefox 140", iphone: "Safari 18",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36":                                                  "Chrome 143",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0":                                    "Edge 143",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/29.0 Chrome/136.0.0.0 Mobile Safari/537.36":                              "Samsung Browser 29",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15 Ddg/18.1":                                   "Safari 18",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 YaBrowser/25.8 Safari/537.36":                                   "YaBrowser 25",
		"Mozilla/5.0 (Linux; Android 13; SM-G991B) AppleWebKit/537.36 (KHTML, like Gecko)":                                                                                 "",
		"Mozilla/5.0 (Linux; Android 13; SM-G991B Build/TP1A.220624.014; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/119.0.6045.66 Mobile Safari/537.36": "Chrome 119",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148":                                                    "",
		"Mozilla/5.0 (Linux; Android 14; My very own phone 0123456789 Build/1.2) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.6045.66 Mobile Safari/537.36":         "Chrome 119",
		"Dalvik/2.1.0 (Linux; U; Android 9; Someone's phone)":                                                                                                              "Dalvik 2",
		"nothing known": "", "": "",
	} {
		name, v := browserName(useragent.Parse(ua))
		if got := strings.TrimSpace(name + " " + v); got != want {
			t.Errorf("%s: %q, want %q", ua, got, want)
		}
	}
}

// Other sites can hide who they are, but browsers still say that it is another.
func TestHitsOfHiddenPages(t *testing.T) {
	s, srv := testServer(t)
	for _, c := range []struct {
		site, origin string
		want         int
	}{
		{"cross-site", "", 403}, {"cross-site", "null", 403}, {"cross-site", "https://example.com", 200},
		{"same-site", "", 403}, {"same-site", "https://www.example.com", 200}, {"same-origin", "", 200}, {"none", "", 200}, {"", "", 200},
	} {
		view, _ := http.NewRequest("POST", srv.URL+"/api/event", strings.NewReader(`{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"/"}`))
		pixel, _ := http.NewRequest("GET", srv.URL+"/pixel.gif?site=example.com&path=/", nil)
		view.Header.Set("Origin", c.origin)
		pixel.Header.Set("Referer", c.origin)
		for _, r := range []*http.Request{view, pixel} {
			for _, name := range []string{"Origin", "Referer"} {
				if r.Header.Get(name) == "" {
					r.Header.Del(name)
				}
			}
			r.Header.Set("User-Agent", firefox)
			if c.site != "" {
				r.Header.Set("Sec-Fetch-Site", c.site)
			}
			resp, err := http.DefaultClient.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if code := resp.StatusCode; code != c.want && !(c.want == 200 && code == 202) {
				t.Errorf("%s %+v: %d", r.URL.Path, c, code)
			}
		}
	}
	if e := events(t, s); len(e) != 10 {
		t.Errorf("%d hits, want 10", len(e))
	}
	if normalizeHost("WWW.Example.com. ") != "example.com" || !originAllowed("https://example.com.", "example.com") {
		t.Error("a dot at the end makes another host")
	}
}

// Cloud providers' addresses count as bots, whether they come from the
// connection or from a proxy.
func TestCloudAddresses(t *testing.T) {
	s, in, _ := collector(t)
	const cloud = "3.5.140.2" // Of AWS.
	for _, c := range []struct {
		remote, header string
		want           int
	}{
		{cloud + ":1234", "", 0}, {"[::ffff:" + cloud + "]:1234", "", 0}, {"10.0.0.1:1234", cloud, 0},
		{"10.0.0.1:1234", "81.2.69.142", 1}, {"81.2.69.142:1234", "", 2},
	} {
		r := httptest.NewRequest("POST", "/api/event", strings.NewReader(`{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"/"}`))
		r.RemoteAddr = c.remote
		r.Header.Set("User-Agent", firefox)
		if c.header != "" {
			r.Header.Set("X-Test-IP", c.header)
		}
		w := httptest.NewRecorder()
		in.ServeHTTP(w, r)
		if n := len(events(t, s)); w.Code != 202 || n != c.want {
			t.Errorf("%+v: %d, %d hits", c, w.Code, n)
		}
	}
}

func TestRoomForHits(t *testing.T) {
	s, in, srv := collector(t)
	again := func() { s.space.mu.Lock(); s.space.asked = time.Time{}; s.space.mu.Unlock() }
	view := `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaaa1","p":"/"}`
	send := func(want int) {
		t.Helper()
		again()
		if c := post(t, srv, "1.1.1.1", "", view); c != want {
			t.Errorf("status %d, want %d", c, want)
		}
	}
	send(202)
	left := uint64(keepFree / 2)
	s.space.free = func(string) (uint64, error) { return left, nil }
	send(503)
	r := httptest.NewRequest("POST", "/api/hits", strings.NewReader(`{"site":"example.com","hits":[{"path":"/"}]}`))
	r.Header.Set("Authorization", "Bearer "+in.apiKey)
	w := httptest.NewRecorder()
	if in.API(w, r); w.Code != 503 {
		t.Error("the API counts on a full disk:", w.Code)
	}
	left = keepFree
	send(202)
	s.space.most = 1
	send(503)
	s.space.most = 1 << 30
	send(202)
	s.space.free = func(string) (uint64, error) { return 0, errors.New("unknown") }
	send(202)
	if n := len(events(t, s)); n != 4 {
		t.Errorf("%d hits", n)
	}
	// Where the disk cannot be asked, only -max-gb is left to end the counting.
	s.space.free = func(string) (uint64, error) { return 0, errors.ErrUnsupported }
	if s.checkGuard() != nil {
		t.Error("-max-gb is not enough:", s.checkGuard())
	}
	s.space.most = 1
	send(503)
	if s.space.most = 0; s.checkGuard() == nil {
		t.Error("counts without any limit")
	}
	if free, err := freeSpace(filepath.Dir(s.space.path)); err != nil || free == 0 {
		t.Error(free, err)
	}
	for in, ok := range map[float64]bool{0: true, 0.5: true, 2000: true, -1: false, math.NaN(): false, math.Inf(1): false, 1e300: false} {
		if _, err := bytesOf(in); (err == nil) != ok {
			t.Errorf("-max-gb %v: %v", in, err)
		}
	}
}

// Many hits at once make GoCounter look at the disk before roomTime is over.
func TestFloodLooksAtTheDisk(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	left := uint64(keepFree)
	s.space.free = func(string) (uint64, error) { return left, nil }
	row := Event{TS: time.Now().UTC(), Site: "example.com", ViewID: "a", Path: "/" + strings.Repeat("x", 100_000)}.row()
	if err := s.Save("events", row); err != nil {
		t.Fatal(err)
	}
	left = 0
	if err := s.Save("events", row); err != nil {
		t.Fatal("looked again at once:", err)
	}
	if err := s.Append("events", slices.Repeat([][]driver.Value{row}, roomBytes/100_000)); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("events", row); !errors.Is(err, errFull) {
		t.Error("a flood goes on with a full disk:", err)
	}
}

// Hits that were deleted leave room for new ones, without a restart.
func TestDeletingMakesRoom(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	fill := func() {
		t.Helper()
		// Texts that DuckDB cannot compress much.
		if err := s.change(context.Background(), func(tx *sql.Tx, _ *sql.Conn) error {
			_, err := tx.Exec(`insert into events by name select now()::timestamp - interval 2 day as ts, 'example.com' as site, '' as name, i as visitor,
				uuid()::varchar as view_id, '/' || uuid() as path, uuid() || uuid()::varchar as title, '' as ref, '' as source, '' as campaign, '' as browser,
				'' as os, '' as device, '' as country, '' as lang, false as imported from range(300000) t(i)`)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec("checkpoint"); err != nil {
			t.Fatal(err)
		}
	}
	room := func() error { s.space.asked = time.Time{}; return s.room() }
	free := s.space.free
	for name, limit := range map[string]func(used int64){
		"-max-gb": func(used int64) { s.space.most = used },
		"disk":    func(int64) { s.space.free = func(string) (uint64, error) { return keepFree - 5<<20, nil } },
	} {
		fill()
		s.space.most = 1 // Or roomLeft does not look at the file.
		full, err := s.roomLeft()
		if s.space.most = 0; err != nil || full.used < 10<<20 {
			t.Fatal(full, err)
		}
		limit(full.used)
		if err := room(); err != errFull {
			t.Fatal(name, err)
		}
		if n, _, err := s.DeleteBefore(context.Background(), time.Now().UTC().AddDate(0, 0, -1)); n != 300000 || err != nil {
			t.Fatal(name, n, err)
		}
		if err := room(); err != nil {
			t.Error(name, "still full after hits were deleted:", err)
		}
		s.space.free, s.space.most = free, 0
	}
	// But DuckDB needs some of the disk itself.
	s.space.free = func(string) (uint64, error) { return leastFree - 1, nil }
	if _, _, err := s.DeleteBefore(context.Background(), time.Now().UTC()); err != nil || room() != errFull {
		t.Error("counts on a full disk:", err)
	}
}

// A mail server that never ends its line must not fill the memory.
func TestMailAnswersAreBounded(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	go func() {
		for line := bytes.Repeat([]byte("2"), 4096); ; {
			if _, err := server.Write(line); err != nil {
				return
			}
		}
	}()
	c := &boundedConn{client, maxMailAnswer}
	n, err := io.Copy(io.Discard, c)
	client.Close()
	if n != maxMailAnswer || err == nil {
		t.Error(n, err)
	}
}

// ask sends a request as a browser with these headers would, and unpacks nothing.
func ask(t *testing.T, srv *httptest.Server, method, path string, cookie *http.Cookie, headers ...string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, srv.URL+path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for i := 0; i < len(headers); i += 2 {
		req.Header.Add(headers[i], headers[i+1])
	}
	resp, err := (&http.Transport{DisableCompression: true, DisableKeepAlives: true}).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

func TestStatsAreCompressed(t *testing.T) {
	s, srv := testServer(t)
	me := &person{t: t, srv: srv}
	me.want(204, "POST", "/api/login", form{"password": "secret"})
	day := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	var views []Event
	for i := range 40 {
		views = append(views, Event{TS: day, Visitor: int64(i), Path: fmt.Sprintf("/page-%d", i)})
	}
	add(t, s, views...)
	const full = "/api/stats?site=example.com&from=2026-01-01&to=2026-01-01&tz=UTC"
	_, plain := ask(t, srv, "GET", full, me.cookie)
	if !json.Valid([]byte(plain)) {
		t.Fatal(plain)
	}
	for accept, want := range map[string]string{
		"gzip": "gzip", "br, GZIP;q=0.5, *;q=0": "gzip", "gzip, deflate, br, zstd": "gzip", "gzip; q=1.0": "gzip",
		"gzip;q=0": "", "gzip; q=0.000, br": "", "br": "", "identity": "", "*": "", "x-gzip": "", "": "",
	} {
		resp, body := ask(t, srv, "GET", full, me.cookie, "Accept-Encoding", accept)
		h := resp.Header
		if got := h.Get("Content-Encoding"); got != want {
			t.Errorf("%q: encoding %q, want %q", accept, got, want)
			continue
		}
		if h.Get("Vary") != "Accept-Encoding" || h.Get("Content-Type") != "application/json" || resp.ContentLength != int64(len(body)) {
			t.Errorf("%q: %v, %d bytes", accept, h, len(body))
		}
		if want == "gzip" {
			z, err := gzip.NewReader(strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(z)
			if err != nil || len(body) >= len(plain) {
				t.Errorf("%q: %d bytes for %d, %v", accept, len(body), len(plain), err)
			}
			body = string(b)
		}
		if body != plain {
			t.Errorf("%q: another answer: %s", accept, body)
		}
		head, none := ask(t, srv, "HEAD", full, me.cookie, "Accept-Encoding", accept)
		if none != "" || head.StatusCode != 200 || head.ContentLength != resp.ContentLength || head.Header.Get("ETag") != h.Get("ETag") || head.Header.Get("Content-Encoding") != want {
			t.Errorf("%q: HEAD %d %v", accept, head.StatusCode, head.Header)
		}
	}
	// Errors and secrets stay as they are.
	for path, want := range map[string]int{"/api/stats?site=example.com": 400, "/api/codes/secret": 200, "/api/security": 200} {
		resp, _ := ask(t, srv, "GET", path, me.cookie, "Accept-Encoding", "gzip")
		if resp.StatusCode != want || resp.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s: %d %v", path, resp.StatusCode, resp.Header)
		}
	}
}

// The dashboard keeps an answer and asks whether it still holds. The server says so
// only to someone who may read it, and lets no browser keep any of it.
func TestKeptStatsNeedTheSession(t *testing.T) {
	s, srv := testServer(t)
	me := &person{t: t, srv: srv}
	me.want(204, "POST", "/api/login", form{"password": "secret"})
	const day = "&from=2026-01-01&to=2026-01-01&tz=UTC"
	const private, public = "/api/stats?site=example.com" + day, "/api/stats?site=open.org" + day

	get := func(cookie *http.Cookie, path, tag string, want int) (string, string) {
		t.Helper()
		resp, body := ask(t, srv, "GET", path, cookie, "If-None-Match", tag)
		h := resp.Header
		if resp.StatusCode != want {
			t.Fatalf("%s: %d, want %d", path, resp.StatusCode, want)
		}
		if want == 304 && (body != "" || h.Get("Content-Encoding") != "" || h.Get("Vary") != "Accept-Encoding") {
			t.Errorf("%s: %v %q", path, h, body)
		}
		if h.Get("Cache-Control") != "no-store" || want == 401 && h.Get("ETag") != "" {
			t.Errorf("%s: %d with %v", path, want, h)
		}
		return h.Get("ETag"), body
	}
	mine, _ := get(me.cookie, private, "", 200)
	if tag, _ := get(me.cookie, private, mine, 304); tag != mine {
		t.Errorf("%s became %s", mine, tag)
	}
	get(me.cookie, private, `"other", `+mine, 304)
	get(me.cookie, private, `"other"`, 200)
	get(me.cookie, private, "*", 200)
	add(t, s, Event{TS: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC), Visitor: 1, Path: "/new"})
	changed, body := get(me.cookie, private, mine, 200)
	if changed == mine || !strings.Contains(body, "/new") {
		t.Errorf("a new visit changed nothing: %s %s", changed, body)
	}

	// A guest who comes with the owner's tag gets the guest's answer.
	guests, _ := get(nil, public, "", 200)
	me.want(204, "POST", "/api/note?site=open.org", form{"day": "2026-01-01", "text": "my own words"})
	owners, body := get(me.cookie, public, guests, 200)
	if owners == guests || !strings.Contains(body, "my own words") {
		t.Errorf("the owner sees no note: %s", body)
	}
	if tag, body := get(nil, public, owners, 200); tag != guests || strings.Contains(body, "my own words") {
		t.Errorf("a guest sees the owner's answer: %s", body)
	}
	get(nil, public, guests, 304)

	// Once signed out, neither the old cookie nor none at all is told anything.
	old := *me.cookie
	me.want(204, "POST", "/api/logout", nil)
	for _, cookie := range []*http.Cookie{&old, nil} {
		if _, body := get(cookie, private, changed, 401); strings.Contains(body, "/new") {
			t.Error(body)
		}
		if _, body := get(cookie, public, owners, 200); strings.Contains(body, "my own words") {
			t.Error(body)
		}
	}
}
