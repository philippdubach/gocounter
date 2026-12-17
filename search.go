package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/language"
)

// Google keeps what people searched for to itself, except in Search Console.
// GoCounter asks there when the owner looks and stores no answer. Google learns
// which site, days, page and country were asked about, and nothing about visitors.

// searchAPI is a variable so that tests can send its questions elsewhere.
var searchAPI = "https://www.googleapis.com/webmasters/v3"

// searchKeyMeta names the key file the owner gave in Settings, kept in meta.
const searchKeyMeta = "search-console-key"

const (
	searchScope = "https://www.googleapis.com/auth/webmasters.readonly"
	searchKept  = time.Hour // Google's numbers are days old anyway.
)

type SearchConsole struct {
	api, email, keyID, tokenURL string
	key                         *rsa.PrivateKey
	client                      *http.Client

	mu         sync.Mutex
	token      string // Signed in while this is set and not expired.
	expires    time.Time
	properties []string // Forgotten when Google refuses one of them.
	answers    map[string]searchAnswer
}

type searchAnswer struct {
	at    time.Time
	terms []SearchTerm
}

type SearchTerm struct {
	Term        string  `json:"term"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	Rate        float64 `json:"rate"`
	Position    float64 `json:"position"`
}

type SearchQuery struct {
	Site, From, To string
	Page, Country  string // Empty for all.
}

// OpenSearchConsole reads the key file Google gives out for a service account.
func OpenSearchConsole(path string) (*SearchConsole, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseSearchConsole(b)
}

// ParseSearchConsole reads the contents of such a key file.
func ParseSearchConsole(b []byte) (*SearchConsole, error) {
	var f struct {
		Type     string `json:"type"`
		Email    string `json:"client_email"`
		KeyID    string `json:"private_key_id"`
		Key      string `json:"private_key"`
		TokenURL string `json:"token_uri"`
	}
	if err := json.Unmarshal(b, &f); err != nil || f.Type != "service_account" {
		return nil, errors.New("this is not the key file of a service account")
	}
	block, _ := pem.Decode([]byte(f.Key))
	if block == nil {
		return nil, errors.New("the file has no private key")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("the private key is damaged")
	}
	private, ok := key.(*rsa.PrivateKey)
	if !ok || f.Email == "" || f.TokenURL == "" {
		return nil, errors.New("the key file is incomplete")
	}
	return &SearchConsole{api: searchAPI, email: f.Email, keyID: f.KeyID, tokenURL: f.TokenURL, key: private,
		client: &http.Client{Timeout: 20 * time.Second}, answers: map[string]searchAnswer{}}, nil
}

// Terms returns what people searched for before they came, most clicks first.
func (c *SearchConsole) Terms(ctx context.Context, q SearchQuery) ([]SearchTerm, error) {
	c.mu.Lock() // One question at a time is enough for one owner.
	defer c.mu.Unlock()
	cacheKey := strings.Join([]string{q.Site, q.From, q.To, q.Page, q.Country}, "\x00")
	for k, a := range c.answers {
		if time.Since(a.at) > searchKept {
			delete(c.answers, k)
		}
	}
	if a, ok := c.answers[cacheKey]; ok {
		return a.terms, nil
	}
	property, err := c.property(ctx, q.Site)
	if err != nil {
		return nil, err
	}

	type filter struct {
		Dimension  string `json:"dimension"`
		Operator   string `json:"operator"`
		Expression string `json:"expression"`
	}
	filters := []filter{}
	if q.Page != "" {
		path := strings.TrimSuffix(q.Page, "/")
		filters = append(filters, filter{"page", "includingRegex", `^https?://([a-z0-9-]+\.)*` + regexp.QuoteMeta(q.Site+path) + `/?$`})
	}
	if q.Country != "" {
		region, err := language.ParseRegion(q.Country)
		if err != nil {
			return []SearchTerm{}, nil
		}
		filters = append(filters, filter{"country", "equals", strings.ToLower(region.ISO3())})
	}
	ask := map[string]any{"startDate": q.From, "endDate": q.To, "dimensions": []string{"query"}, "rowLimit": 100}
	if len(filters) > 0 {
		ask["dimensionFilterGroups"] = []any{map[string]any{"filters": filters}}
	}
	var answer struct {
		Rows []struct {
			Keys                               []string
			Clicks, Impressions, CTR, Position float64
		}
	}
	if err := c.call(ctx, "POST", "/sites/"+url.PathEscape(property)+"/searchAnalytics/query", ask, &answer); err != nil {
		return nil, err
	}
	terms := []SearchTerm{}
	for _, r := range answer.Rows {
		if len(r.Keys) == 1 {
			terms = append(terms, SearchTerm{r.Keys[0], r.Clicks, r.Impressions, r.CTR, r.Position})
		}
	}
	c.answers[cacheKey] = searchAnswer{time.Now(), terms}
	return terms, nil
}

// property finds the name Search Console has for a site.
func (c *SearchConsole) property(ctx context.Context, site string) (string, error) {
	names := []string{"sc-domain:" + site, "https://" + site + "/", "https://www." + site + "/", "http://" + site + "/", "http://www." + site + "/"}
	find := func() string {
		for _, n := range names {
			if slices.Contains(c.properties, n) {
				return n
			}
		}
		return ""
	}
	if p := find(); p != "" {
		return p, nil
	}
	var list struct {
		SiteEntry []struct{ SiteURL, PermissionLevel string }
	}
	if err := c.call(ctx, "GET", "/sites", nil, &list); err != nil {
		return "", err
	}
	c.properties = nil
	for _, s := range list.SiteEntry {
		if s.PermissionLevel != "siteUnverifiedUser" {
			c.properties = append(c.properties, s.SiteURL)
		}
	}
	if p := find(); p != "" {
		return p, nil
	}
	return "", badInput(fmt.Sprintf("Search Console does not show %s to this account. Add %s as a user of the site there.", site, c.email))
}

// googleError is an answer of Google's other than 200.
type googleError struct {
	status int
	text   string
}

func (e googleError) Error() string { return e.text }

// call asks Google. It moves between two states:
//
//	signed out -> signed in   signIn, before the next question
//	signed in  -> signed out  the token expired, or Google refused it early
//
// After an early refusal it signs in and asks once more.
func (c *SearchConsole) call(ctx context.Context, method, path string, ask, answer any) error {
	wasSignedIn := c.signedIn()
	err := c.askOnce(ctx, method, path, ask, answer)
	var refused googleError
	if !errors.As(err, &refused) {
		return err
	}
	switch refused.status {
	case http.StatusUnauthorized:
		c.token = ""
		if wasSignedIn {
			return c.askOnce(ctx, method, path, ask, answer)
		}
	case http.StatusForbidden, http.StatusNotFound:
		c.properties = nil // The site may have moved to another property.
	}
	return err
}

func (c *SearchConsole) signedIn() bool { return c.token != "" && time.Now().Before(c.expires) }

func (c *SearchConsole) askOnce(ctx context.Context, method, path string, ask, answer any) error {
	if !c.signedIn() {
		if err := c.signIn(ctx); err != nil {
			return fmt.Errorf("sign in to Google: %w", err)
		}
	}
	var body io.Reader
	if ask != nil {
		b, err := json.Marshal(ask)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, c.api+path, body)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("Content-Type", "application/json")
	return c.do(r, answer)
}

// signIn swaps a note signed with the private key for a token that lasts an hour.
func (c *SearchConsole) signIn(ctx context.Context) error {
	now := time.Now()
	part := func(v any) string {
		b, _ := json.Marshal(v) // Maps of strings and numbers always work.
		return base64.RawURLEncoding.EncodeToString(b)
	}
	unsigned := part(map[string]string{"alg": "RS256", "typ": "JWT", "kid": c.keyID}) + "." +
		part(map[string]any{"iss": c.email, "scope": searchScope, "aud": c.tokenURL, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
	sum := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, sum[:])
	if err != nil {
		return err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion": {unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)}}
	r, err := http.NewRequestWithContext(ctx, "POST", c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var got struct {
		Token   string `json:"access_token"`
		Expires int    `json:"expires_in"`
	}
	if err := c.do(r, &got); err != nil {
		return err
	}
	if got.Token == "" {
		return errors.New("no token in the answer")
	}
	c.token, c.expires = got.Token, now.Add(time.Duration(got.Expires)*time.Second-time.Minute)
	return nil
}

func (c *SearchConsole) do(r *http.Request, answer any) error {
	resp, err := c.client.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return googleError{resp.StatusCode, fmt.Sprintf("%s answered %s: %s", r.URL.Host, resp.Status, clip(string(b), 300))}
	}
	return json.Unmarshal(b, answer)
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := SearchQuery{v.Get("site"), v.Get("from"), v.Get("to"), v.Get("page"), v.Get("country")}
	_, err1 := time.Parse(time.DateOnly, q.From)
	_, err2 := time.Parse(time.DateOnly, q.To)
	if err1 != nil || err2 != nil || !slices.Contains(a.sites, q.Site) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	type answer struct {
		Connected bool         `json:"connected"`
		Terms     []SearchTerm `json:"terms"`
	}
	c := a.search.get()
	if c == nil {
		writeJSON(w, answer{false, []SearchTerm{}})
		return
	}
	terms, err := c.Terms(r.Context(), q)
	var bad badInput
	switch {
	case errors.As(err, &bad):
		http.Error(w, string(bad), http.StatusConflict)
	case err != nil:
		if r.Context().Err() == nil {
			slog.Error("search console", "err", err)
		}
		http.Error(w, "Google did not answer as expected. The server's log has the reason.", http.StatusBadGateway)
	default:
		writeJSON(w, answer{true, terms})
	}
}

// searchLink is the connection to Search Console. The owner may change it in
// Settings, unless the server was started with -search-console.
type searchLink struct {
	mu    sync.RWMutex
	c     *SearchConsole // Nil if not connected.
	fixed bool
}

func (l *searchLink) get() *SearchConsole {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.c
}

// loadSearchKey connects with the key saved in Settings, if there is one.
func (a *App) loadSearchKey() {
	if a.search.fixed {
		return
	}
	saved, err := a.store.Meta(searchKeyMeta)
	if err != nil || saved == "" {
		return
	}
	c, err := ParseSearchConsole([]byte(saved))
	if err != nil {
		slog.Error("search console key in settings", "err", err)
		return
	}
	a.search.c = c
}

type searchState struct {
	Account string   `json:"account"` // Empty if not connected.
	Fixed   bool     `json:"fixed"`   // Set with -search-console.
	Sites   []string `json:"sites"`   // Those Google shows to the account, after a change.
}

func (a *App) handleSearchConsole(w http.ResponseWriter, r *http.Request) {
	s := searchState{Fixed: a.search.fixed, Sites: []string{}}
	if c := a.search.get(); c != nil {
		s.Account = c.email
	}
	writeJSON(w, s)
}

// handleSearchKey takes a key file from the owner. It keeps the key only if
// Google accepts it, and says which sites the account may read.
func (a *App) handleSearchKey(w http.ResponseWriter, r *http.Request) {
	if a.search.fixed {
		http.Error(w, "The server was started with -search-console. Change the key there.", http.StatusConflict)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	if err != nil {
		http.Error(w, "This file is too big for a key file.", http.StatusBadRequest)
		return
	}
	c, err := ParseSearchConsole(b)
	if err != nil {
		http.Error(w, "This is not the key file of a Google service account. Download a key in JSON from the service account's Keys tab.", http.StatusBadRequest)
		return
	}
	sites := []string{}
	for _, site := range a.sites {
		_, err := c.property(r.Context(), site)
		var bad badInput
		switch {
		case err == nil:
			sites = append(sites, site)
		case errors.As(err, &bad):
		default:
			slog.Warn("search console key", "err", err)
			http.Error(w, "Google did not accept this key. Check that the Google Search Console API is on in the key's project.", http.StatusBadGateway)
			return
		}
	}
	if err := a.store.SetMeta(searchKeyMeta, string(b)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.search.mu.Lock()
	a.search.c = c
	a.search.mu.Unlock()
	writeJSON(w, searchState{Account: c.email, Sites: sites})
}

func (a *App) handleSearchKeyDelete(w http.ResponseWriter, r *http.Request) {
	if a.search.fixed {
		http.Error(w, "The server was started with -search-console. Change the key there.", http.StatusConflict)
		return
	}
	if err := a.store.SetMeta(searchKeyMeta, ""); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	a.search.mu.Lock()
	a.search.c = nil
	a.search.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
