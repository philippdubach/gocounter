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
// GoCounter asks there when the owner looks and stores nothing. Google learns
// which site, days, page and country were asked about, and nothing about visitors.

const (
	searchAPI   = "https://www.googleapis.com/webmasters/v3"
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
	if a.search == nil {
		writeJSON(w, answer{false, []SearchTerm{}})
		return
	}
	terms, err := a.search.Terms(r.Context(), q)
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
