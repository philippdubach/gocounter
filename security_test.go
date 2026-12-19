package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql/driver"
	"encoding/csv"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

func TestExportNeutralizesFormulas(t *testing.T) {
	s, _ := testServer(t)
	when := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Minute)
	view := Event{TS: when, Site: "example.com", ViewID: "view-formula", Path: "/safe",
		Title: "=1+1", Ref: "+cmd", Source: "-2+3", Campaign: "@SUM(A1)"}
	ev := Event{TS: when.Add(time.Second), Site: "example.com", Name: "event", ViewID: "view-formula",
		Path: "/safe", Title: "'quoted", Detail: "\t=cmd"}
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
	for _, want := range []string{"'=1+1", "'+cmd", "'-2+3", "'@SUM(A1)", "'\t=cmd", "''quoted"} {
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
	if err := rotated.checkPassword("old"); err == nil {
		t.Error("old password accepted")
	}
	if err := rotated.checkPassword("new"); err != nil {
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
	cookie := rec.Result().Cookies()[0]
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
	again := &Ingest{store: s}
	if again.skipToken("example.com") != token {
		t.Error("skip token changed across instances")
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

func TestForgottenSlotIsNotRebuilt(t *testing.T) {
	s, _ := testServer(t)
	slot := s.index.slotOf("example.com")
	s.index.feed.Lock()
	s.index.forget()
	s.index.feed.Unlock()
	if !slot.gone {
		t.Error("forget did not mark the slot")
	}
	if done := s.build("example.com", slot); done != nil {
		t.Error("a forgotten slot started a build")
	}
}
