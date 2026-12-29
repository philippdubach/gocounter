package app

import (
	"bytes"
	"cmp"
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

// searchAPI and verifyAPI are variables so that tests can send their questions
// elsewhere.
var (
	searchAPI   = "https://www.googleapis.com/webmasters/v3"
	verifyAPI   = "https://www.googleapis.com/siteVerification/v1"
	searchToken = "https://oauth2.googleapis.com/token"
)

// searchKeyMeta names the key file the owner gave in Settings, kept in meta.
const searchKeyMeta = "search-console-key"

const (
	searchScope = "https://www.googleapis.com/auth/webmasters.readonly"
	// Only to make the account an owner of a domain; see verify.
	ownerScope = "https://www.googleapis.com/auth/siteverification https://www.googleapis.com/auth/webmasters"
	searchKept = time.Hour // Google's numbers are days old anyway.
)

type SearchConsole struct {
	api, verifyAPI, email, keyID, tokenURL string
	key                                    *rsa.PrivateKey
	client                                 *http.Client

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
	// The token endpoint is fixed, not whatever the uploaded file names.
	return &SearchConsole{api: searchAPI, verifyAPI: verifyAPI, email: f.Email, keyID: f.KeyID, tokenURL: searchToken, key: private,
		client: &http.Client{Timeout: 20 * time.Second}, answers: map[string]searchAnswer{}}, nil
}

// Terms returns what people searched for before they came, most clicks first.
func (c *SearchConsole) Terms(ctx context.Context, q SearchQuery) ([]SearchTerm, error) {
	return c.rows(ctx, q, "")
}

// SearchPage is a page Google listed for a term.
type SearchPage struct {
	Page        string  `json:"page"` // Its path, or the whole address if it is not of the site itself.
	Own         bool    `json:"own"`  // Whether it is a page of the site, which can be filtered by.
	Title       string  `json:"title,omitempty"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	Position    float64 `json:"position"`
}

// Pages returns the pages Google listed for one term, most clicks first. Google
// tells addresses with and without www or #section apart; here they are one page.
func (c *SearchConsole) Pages(ctx context.Context, q SearchQuery, term string) ([]SearchPage, error) {
	rows, err := c.rows(ctx, q, term)
	if err != nil {
		return nil, err
	}
	pages := []SearchPage{}
	for _, r := range rows {
		p := SearchPage{Page: r.Term, Clicks: r.Clicks, Impressions: r.Impressions, Position: r.Position}
		if u, err := url.Parse(r.Term); err == nil && normalizeHost(u.Host) == q.Site {
			p.Page, p.Own = u.EscapedPath(), true
			if u.RawQuery != "" {
				p.Page += "?" + u.RawQuery
			}
			p.Page = pagePath(p.Page)
		}
		i := slices.IndexFunc(pages, func(o SearchPage) bool { return o.Page == p.Page })
		if i < 0 {
			pages = append(pages, p)
			continue
		}
		o := &pages[i]
		if sum := o.Impressions + p.Impressions; sum > 0 {
			o.Position = (o.Position*o.Impressions + p.Position*p.Impressions) / sum
		}
		o.Clicks, o.Impressions = o.Clicks+p.Clicks, o.Impressions+p.Impressions
	}
	slices.SortStableFunc(pages, func(a, b SearchPage) int {
		return cmp.Or(cmp.Compare(b.Clicks, a.Clicks), cmp.Compare(b.Impressions, a.Impressions))
	})
	return pages, nil
}

// rows asks for all terms or, with a term, for its pages; their addresses are
// then in place of the term.
func (c *SearchConsole) rows(ctx context.Context, q SearchQuery, term string) ([]SearchTerm, error) {
	c.mu.Lock() // One question at a time is enough for one owner.
	defer c.mu.Unlock()
	cacheKey := strings.Join([]string{q.Site, q.From, q.To, q.Page, q.Country, term}, "\x00")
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
	dimension := "query"
	if term != "" {
		dimension = "page"
		filters = append(filters, filter{"query", "equals", term})
	}
	ask := map[string]any{"startDate": q.From, "endDate": q.To, "dimensions": []string{dimension}, "rowLimit": 100}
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
	return "", badInput(fmt.Sprintf("Search Console does not show %s to this account. Verify the site for it with a DNS record in Settings, or add %s as a user of the site in Search Console.", site, c.email))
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
	return c.send(ctx, c.token, method, c.api+path, ask, answer)
}

func (c *SearchConsole) send(ctx context.Context, token, method, address string, ask, answer any) error {
	var body io.Reader
	if ask != nil {
		b, err := json.Marshal(ask)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	r, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	return c.do(r, answer)
}

// signIn gets a token to read Search Console.
func (c *SearchConsole) signIn(ctx context.Context) error {
	token, expires, err := c.newToken(ctx, searchScope)
	if err != nil {
		return err
	}
	c.token, c.expires = token, expires
	return nil
}

// newToken swaps a note signed with the private key for a token that lasts an
// hour and allows what scope names.
func (c *SearchConsole) newToken(ctx context.Context, scope string) (string, time.Time, error) {
	now := time.Now()
	part := func(v any) string {
		b, _ := json.Marshal(v) // Maps of strings and numbers always work.
		return base64.RawURLEncoding.EncodeToString(b)
	}
	unsigned := part(map[string]string{"alg": "RS256", "typ": "JWT", "kid": c.keyID}) + "." +
		part(map[string]any{"iss": c.email, "scope": scope, "aud": c.tokenURL, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()})
	sum := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", time.Time{}, err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion": {unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)}}
	r, err := http.NewRequestWithContext(ctx, "POST", c.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", time.Time{}, err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var got struct {
		Token   string `json:"access_token"`
		Expires int    `json:"expires_in"`
	}
	if err := c.do(r, &got); err != nil {
		return "", time.Time{}, err
	}
	if got.Token == "" {
		return "", time.Time{}, errors.New("no token in the answer")
	}
	return got.Token, now.Add(time.Duration(got.Expires)*time.Second - time.Minute), nil
}

// Google's "Add user" in Search Console refuses many service accounts with
// "email not found". The account can instead prove that it owns a domain, as a
// person does: Google gives it a DNS record, the owner adds the record, and
// Google checks it. Then the account is a verified owner and reads the domain's
// property like any other.

// dnsRecord returns the TXT record that proves the account owns site.
func (c *SearchConsole) dnsRecord(ctx context.Context, site string) (string, error) {
	token, _, err := c.newToken(ctx, ownerScope)
	if err != nil {
		return "", fmt.Errorf("sign in to Google: %w", err)
	}
	var got struct{ Token string }
	ask := map[string]any{"site": map[string]string{"type": "INET_DOMAIN", "identifier": site}, "verificationMethod": "DNS_TXT"}
	if err := c.send(ctx, token, "POST", c.verifyAPI+"/token", ask, &got); err != nil {
		return "", ownerError(err)
	}
	if got.Token == "" {
		return "", errors.New("Google sent no record")
	}
	return got.Token, nil
}

// verify asks Google to look up the record, and then adds the domain to the
// account's properties in Search Console.
func (c *SearchConsole) verify(ctx context.Context, site string) error {
	token, _, err := c.newToken(ctx, ownerScope)
	if err != nil {
		return fmt.Errorf("sign in to Google: %w", err)
	}
	ask := map[string]any{"site": map[string]string{"type": "INET_DOMAIN", "identifier": site}}
	err = c.send(ctx, token, "POST", c.verifyAPI+"/webResource?verificationMethod=DNS_TXT", ask, nil)
	var refused googleError
	if errors.As(err, &refused) && refused.status == http.StatusBadRequest {
		return badInput(fmt.Sprintf("Google did not find the record for %s yet. A new record can take a few minutes, sometimes an hour, to show. Check again later.", site))
	}
	if err != nil {
		return ownerError(err)
	}
	if err := c.send(ctx, token, "PUT", c.api+"/sites/"+url.PathEscape("sc-domain:"+site), nil, nil); err != nil {
		return ownerError(err)
	}
	c.mu.Lock()
	c.properties = nil // Read the list again with the next question.
	c.mu.Unlock()
	return nil
}

// ownerError explains the refusal Google gives most often here.
func ownerError(err error) error {
	var refused googleError
	if errors.As(err, &refused) && refused.status == http.StatusForbidden &&
		(strings.Contains(refused.text, "siteverification") || strings.Contains(strings.ToLower(refused.text), "site verification api")) {
		return badInput("Google refused: turn on the Site Verification API in the project of this key, in the Google Cloud console, and try again.")
	}
	return err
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
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return googleError{resp.StatusCode, fmt.Sprintf("%s answered %s: %s", r.URL.Host, resp.Status, clip(string(b), 300))}
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(b, answer)
}

// searchBehind is how many days pass until Google has all of a day's numbers.
const searchBehind = 3

type searchWeek struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// latestWeek returns the last seven days Google has in full, for a shorter
// period that ends after them: of today, Google knows nothing yet. Other periods
// get nil, and are asked for as they are.
func latestWeek(from, to, now time.Time) *searchWeek {
	last := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -searchBehind)
	if !to.After(last) || !to.AddDate(0, 0, -6).Before(from) {
		return nil
	}
	return &searchWeek{last.AddDate(0, 0, -6).Format(time.DateOnly), last.Format(time.DateOnly)}
}

// searchQuery reads what a request asks for. It answers the request itself if
// that makes no sense.
func (a *App) searchQuery(w http.ResponseWriter, r *http.Request) (q SearchQuery, week *searchWeek, ok bool) {
	v := r.URL.Query()
	q = SearchQuery{v.Get("site"), v.Get("from"), v.Get("to"), v.Get("page"), v.Get("country")}
	from, err1 := time.Parse(time.DateOnly, q.From)
	to, err2 := time.Parse(time.DateOnly, q.To)
	if err1 != nil || err2 != nil || !slices.Contains(a.sites, q.Site) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return q, nil, false
	}
	if week = latestWeek(from, to, time.Now()); week != nil {
		q.From, q.To = week.From, week.To
	}
	return q, week, true
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request) {
	q, week, ok := a.searchQuery(w, r)
	if !ok {
		return
	}
	type answer struct {
		Connected bool         `json:"connected"`
		Terms     []SearchTerm `json:"terms"`
		Week      *searchWeek  `json:"week,omitempty"` // Set if the terms are of these days instead.
	}
	c, _ := a.search.get()
	if c == nil {
		writeJSON(w, answer{Terms: []SearchTerm{}})
		return
	}
	terms, err := c.Terms(r.Context(), q)
	if err != nil {
		refuseSearch(w, r, err)
		return
	}
	writeJSON(w, answer{true, terms, week})
}

func refuseSearch(w http.ResponseWriter, r *http.Request, err error) {
	var bad badInput
	if errors.As(err, &bad) {
		http.Error(w, string(bad), http.StatusConflict)
		return
	}
	if r.Context().Err() == nil {
		slog.Error("search console", "err", err)
	}
	http.Error(w, "Google did not answer as expected. The server's log has the reason.", http.StatusBadGateway)
}

// handleSearchPages tells which pages Google listed for a term, in the same days
// as handleSearch.
func (a *App) handleSearchPages(w http.ResponseWriter, r *http.Request) {
	q, _, ok := a.searchQuery(w, r)
	if !ok {
		return
	}
	term := r.URL.Query().Get("term")
	c, _ := a.search.get()
	if term == "" || c == nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	pages, err := c.Pages(r.Context(), q, term)
	if err == nil {
		err = a.store.titlePages(r.Context(), q.Site, pages)
	}
	if err != nil {
		refuseSearch(w, r, err)
		return
	}
	writeJSON(w, pages)
}

// titlePages adds the latest title of each page that was ever visited.
func (s *Store) titlePages(ctx context.Context, site string, pages []SearchPage) error {
	args, marks := []any{site}, []string{}
	for _, p := range pages {
		if p.Own {
			args, marks = append(args, p.Page), append(marks, "?")
		}
	}
	if len(marks) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `select path, arg_max(title, ts) from events
		where site = ? and name = '' and title <> '' and path in (`+strings.Join(marks, ", ")+`) group by path`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var path, title string
		if err := rows.Scan(&path, &title); err != nil {
			return err
		}
		for i := range pages {
			if pages[i].Own && pages[i].Page == path {
				pages[i].Title = title
			}
		}
	}
	return rows.Err()
}

// searchSource says where the key to Search Console comes from. The zero
// value is searchNone.
//
//	none    no key; the owner may add one in Settings
//	stored  added in Settings and kept in the database; the owner may replace or remove it
//	flag    given with -search-console when the server started; Settings cannot change it
//
//	none ──add──▶ stored ──add──▶ stored ──remove──▶ none     flag stays flag
type searchSource int

const (
	searchNone searchSource = iota
	searchStored
	searchFlag
)

func (s searchSource) MarshalText() ([]byte, error) {
	return []byte([...]string{"none", "stored", "flag"}[s]), nil
}

var errSearchFlag = refusal{http.StatusConflict, "The server was started with -search-console. Change the key there."}

// searchLink is the connection to Search Console. c is nil exactly when source
// is searchNone.
type searchLink struct {
	mu     sync.RWMutex
	source searchSource
	c      *SearchConsole
}

func (l *searchLink) get() (*SearchConsole, searchSource) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.c, l.source
}

// set adds, replaces or, with nil, removes the key from Settings. save runs
// first, under the lock, so that the database and the link agree.
func (l *searchLink) set(c *SearchConsole, save func() error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.source == searchFlag {
		return errSearchFlag
	}
	if err := save(); err != nil {
		return err
	}
	l.c, l.source = c, searchStored
	if c == nil {
		l.source = searchNone
	}
	return nil
}

// loadSearchKey connects with the key of -search-console, or else with the one
// saved in Settings, if there is one.
func (a *App) loadSearchKey(flag *SearchConsole) {
	l := &a.search
	l.mu.Lock()
	defer l.mu.Unlock()
	if flag != nil {
		l.c, l.source = flag, searchFlag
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
	l.c, l.source = c, searchStored
}

type searchState struct {
	State   searchSource `json:"state"`
	Account string       `json:"account"` // Empty in none.
	Sites   []string     `json:"sites"`   // Those Google shows to the account.
	Missing []string     `json:"missing"` // Those it does not, which a DNS record can add.
}

func (a *App) handleSearchConsole(w http.ResponseWriter, r *http.Request) {
	c, source := a.search.get()
	s := searchState{State: source, Sites: []string{}, Missing: []string{}}
	if c != nil {
		s.Account = c.email
		c.mu.Lock()
		s.Sites, s.Missing, _ = a.searchSites(r.Context(), c)
		c.mu.Unlock()
	}
	writeJSON(w, s)
}

// searchSites sorts the sites into those Google shows to the account and those
// it does not. Without an answer from Google, both are empty.
func (a *App) searchSites(ctx context.Context, c *SearchConsole) (seen, missing []string, err error) {
	seen, missing = []string{}, []string{}
	for _, site := range a.sites {
		_, err := c.property(ctx, site)
		var bad badInput
		switch {
		case err == nil:
			seen = append(seen, site)
		case errors.As(err, &bad):
			missing = append(missing, site)
		default:
			return []string{}, []string{}, err
		}
	}
	return seen, missing, nil
}

// searchFor returns the connection for a question about one of the sites.
func (a *App) searchFor(w http.ResponseWriter, site string) *SearchConsole {
	if !slices.Contains(a.sites, site) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return nil
	}
	c, _ := a.search.get()
	if c == nil {
		http.Error(w, "Add a key file first.", http.StatusConflict)
	}
	return c
}

// refuseGoogle answers a question that Google did not answer as hoped.
func refuseGoogle(w http.ResponseWriter, r *http.Request, err error) {
	var bad badInput
	if errors.As(err, &bad) {
		http.Error(w, string(bad), http.StatusConflict)
		return
	}
	if r.Context().Err() == nil {
		slog.Error("search console", "err", err)
	}
	http.Error(w, "Google did not answer as expected. The server's log has the reason.", http.StatusBadGateway)
}

// handleSearchRecord gives the DNS record that lets the account verify a site.
func (a *App) handleSearchRecord(w http.ResponseWriter, r *http.Request) {
	site := r.URL.Query().Get("site")
	c := a.searchFor(w, site)
	if c == nil {
		return
	}
	if !a.auth.still(r) {
		http.Error(w, signInFirst, http.StatusUnauthorized)
		return
	}
	record, err := c.dnsRecord(r.Context(), site)
	if err != nil {
		refuseGoogle(w, r, err)
		return
	}
	writeJSON(w, map[string]string{"site": site, "record": record})
}

// handleSearchVerify asks Google to check the record, and answers as
// handleSearchConsole.
func (a *App) handleSearchVerify(w http.ResponseWriter, r *http.Request) {
	site := r.URL.Query().Get("site")
	c := a.searchFor(w, site)
	if c == nil {
		return
	}
	if !a.auth.still(r) {
		http.Error(w, signInFirst, http.StatusUnauthorized)
		return
	}
	if err := c.verify(r.Context(), site); err != nil {
		refuseGoogle(w, r, err)
		return
	}
	a.handleSearchConsole(w, r)
}

// handleSearchKey takes a key file from the owner. It keeps the key only if
// Google accepts it, and says which sites the account may read. It asks for the
// password, because the key outlives the session: with one of their own, someone
// with a copied session could have the owner verify the domain for them.
func (a *App) handleSearchKey(w http.ResponseWriter, r *http.Request) {
	if _, source := a.search.get(); source == searchFlag {
		refuseKey(w, errSearchFlag)
		return
	}
	var sent struct{ Password, Key string }
	err := a.auth.readSlowly(w, r, &sent, 32<<10)
	if err == nil {
		err = a.auth.checkPassword(r, sent.Password)
	}
	if err != nil {
		refuseKey(w, err)
		return
	}
	c, err := ParseSearchConsole([]byte(sent.Key))
	if err != nil {
		http.Error(w, "This is not the key file of a Google service account. Download a key in JSON from the service account's Keys tab.", http.StatusBadRequest)
		return
	}
	seen, missing, err := a.searchSites(r.Context(), c)
	if err != nil {
		slog.Warn("search console key", "err", err)
		http.Error(w, "Google did not accept this key. Check that the Google Search Console API is on in the key's project.", http.StatusBadGateway)
		return
	}
	if err := a.auth.guard(r, func() error {
		return a.search.set(c, func() error { return a.store.SetMeta(searchKeyMeta, sent.Key) })
	}); err != nil {
		refuseKey(w, err)
		return
	}
	writeJSON(w, searchState{State: searchStored, Account: c.email, Sites: seen, Missing: missing})
}

// refuseKey answers a change of the key that did not work.
func refuseKey(w http.ResponseWriter, err error) {
	var r refusal
	if errors.As(err, &r) {
		http.Error(w, r.text, r.status)
		return
	}
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func (a *App) handleSearchKeyDelete(w http.ResponseWriter, r *http.Request) {
	if err := a.auth.guard(r, func() error {
		return a.search.set(nil, func() error { return a.store.SetMeta(searchKeyMeta, "") })
	}); err != nil {
		refuseKey(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
