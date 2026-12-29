// Package app is GoCounter's server and commands. cmd/gocounter starts it.
package app

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/oschwald/maxminddb-golang/v2"
)

// web is built from ui; see docs/guide.md.
//
//go:embed web
var webFiles embed.FS

const usage = `Usage:
  gocounter serve  -sites example.com[,other.com] [flags]
  gocounter import -site example.com [flags] file
  gocounter reset-signin [-db file]
  gocounter version

Import reads exports of GoCounter, exports of GoatCounter (JSON or CSV), and log
files of nginx, Apache and Caddy. The files may be gzipped.

Set the dashboard password in GOCOUNTER_PASSWORD. To count visits from your own
server, set a key for the API in GOCOUNTER_API_KEY. To get mail from GoCounter,
set GOCOUNTER_SMTP and -mail-to.

Use reset-signin when you cannot sign in any more: it turns authenticator codes
off, removes all passkeys, the links that leave a browser out, the addresses
left out and the Search Console key from Settings, and ends all sessions. The
password stays.
Stop the server before you run import or reset-signin: only one process can
open the database.

Run "gocounter serve -h" or "gocounter import -h" for all flags.
`

type App struct {
	store    *Store
	auth     *Auth
	sites    []string
	public   []string // Those of sites that need no sign-in to read.
	guests   guestLimits
	search   searchLink
	counters counters
}

// Main runs the command that os.Args names. r and c are the release and
// commit that cmd/gocounter got from the build.
func Main(r, c string) {
	release, commit = r, c
	log.SetFlags(0)
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "import":
		err = importCmd(os.Args[2:])
	case "reset-signin":
		err = resetSignInCmd(os.Args[2:])
	case "version", "-version", "--version":
		fmt.Println("gocounter", versionText())
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		log.Fatal("gocounter: ", err)
	}
}

func importCmd(args []string) error {
	fl := flag.NewFlagSet("import", flag.ExitOnError)
	dbPath := fl.String("db", "gocounter.duckdb", "database file")
	site := fl.String("site", "", "site the export belongs to")
	replace := fl.Bool("replace", false, "for an export of GoCounter: replace the hits already there from the same time")
	overlap := fl.Bool("overlap", false, "for an export of GoatCounter: also import hits from after GoCounter itself began to count")
	paramList := fl.String("params", "", "for log files: comma-separated query parameters that make a different page, as in data-params")
	ingestFrom := ingestFlags(fl)
	fl.Parse(args)
	if *site == "" || fl.NArg() != 1 {
		return errors.New("import needs -site and one file")
	}
	if _, err := os.Stat(fl.Arg(0)); err != nil {
		return err // Before a new database is made.
	}
	store, err := openPrivate(*dbPath)
	if err != nil {
		return err
	}
	in, err := ingestFrom(store)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	result, err := importPath(in, normalizeHost(*site), fl.Arg(0), importOptions{*replace, *overlap, splitList(*paramList)})
	if err := errors.Join(err, store.Close()); err != nil {
		return err
	}
	fmt.Println(result)
	return nil
}

func resetSignInCmd(args []string) error {
	fl := flag.NewFlagSet("reset-signin", flag.ExitOnError)
	dbPath := fl.String("db", "gocounter.duckdb", "database file")
	fl.Parse(args)
	if fl.NArg() != 0 {
		return errors.New("reset-signin takes no arguments besides -db")
	}
	if _, err := os.Stat(*dbPath); err != nil {
		return err // Before a new database is made.
	}
	store, err := openPrivate(*dbPath)
	if err != nil {
		return err
	}
	if err := errors.Join(ResetSignIn(store), store.Close()); err != nil {
		return err
	}
	fmt.Println("You can now sign in with the password alone.")
	return nil
}

// ingestFlags adds the flags that say what is counted. Call the result after
// the flags are parsed.
func ingestFlags(fl *flag.FlagSet) func(*Store) (*Ingest, error) {
	geoPath := fl.String("geoip", "", "location database in MaxMind format (.mmdb); a city database also gives regions")
	ignoreList := fl.String("ignore-ip", "", "comma-separated addresses or networks that are not counted, such as your own")
	omitList := fl.String("omit", "", "comma-separated things not to collect: "+strings.Join(omittable, ", "))
	return func(store *Store) (*Ingest, error) {
		in := &Ingest{store: store, omit: map[string]bool{}}
		var err error
		if in.ignoreIPs, err = parsePrefixes(*ignoreList); err != nil {
			return nil, fmt.Errorf("-ignore-ip: %w", err)
		}
		if err = in.loadIgnored(); err != nil {
			return nil, fmt.Errorf("addresses left out in Settings: %w", err)
		}
		for _, o := range splitList(*omitList) {
			if !slices.Contains(omittable, o) {
				return nil, fmt.Errorf("-omit does not know %q; it knows %s", o, strings.Join(omittable, ", "))
			}
			in.omit[o] = true
		}
		if *geoPath != "" {
			// Open until the program ends.
			if in.geo, err = maxminddb.Open(*geoPath); err != nil {
				return nil, fmt.Errorf("-geoip: %w", err)
			}
		}
		return in, nil
	}
}

// How long requests may take to finish once the server was told to stop.
// Docker kills a program 10 seconds after asking it to stop.
const drainTime = 8 * time.Second

// How long an answer may take, with the time to count. It ends connections of
// those who ask and never read. An export may take longer; see patientWriter.
const answerTime = 5 * time.Minute

// serve goes through these phases in order and logs each one:
//
//	starting   flags, address and database; any error ends the program here.
//	           Hits that come now wait for their answer
//	listening  until a signal or a network error
//	stopping   no new requests; running ones get drainTime to finish, and the
//	           background jobs (mail, deleting old hits) end
//	stopped    all acknowledged hits are on disk
//
// A second signal while stopping ends the program at once.
func serve(args []string) error {
	fl := flag.NewFlagSet("serve", flag.ExitOnError)
	dbPath := fl.String("db", "gocounter.duckdb", "database file")
	listen := fl.String("listen", cmp.Or(os.Getenv("GOCOUNTER_LISTEN"), "127.0.0.1:8080"), "address to listen on, also from GOCOUNTER_LISTEN")
	siteList := fl.String("sites", "", "comma-separated domains to collect for")
	publicList := fl.String("public", "", "comma-separated domains, also listed in -sites, whose statistics anyone may read")
	counterList := fl.String("counter", "", "comma-separated domains, also listed in -sites, that may show how many visitors a page had")
	keepDays := fl.Int("keep-days", 0, "delete hits older than this many days, for good; 0 keeps everything")
	maxGB := fl.Float64("max-gb", 0, "stop counting once the database holds this many gigabytes; 0 sets no limit")
	searchKey := fl.String("search-console", "", "key file (.json) of a Google service account that may read your sites in Search Console")
	mailFrom := mailFlags(fl)
	ingestFrom := ingestFlags(fl)
	ipHeader := fl.String("ip-header", "", "header in which your proxy puts the visitor's address, such as X-Forwarded-For; leave empty without a proxy")
	fl.Parse(args)

	if fl.NArg() != 0 {
		// Flags after it would be lost without a word.
		return fmt.Errorf("serve does not know what to do with %q; lists have commas but no spaces", fl.Arg(0))
	}
	sites, public, counted := splitHosts(*siteList), splitHosts(*publicList), splitHosts(*counterList)
	if len(sites) == 0 {
		return errors.New("serve needs -sites, for example -sites example.com")
	}
	siteSet := map[string]bool{}
	for _, s := range sites {
		siteSet[s] = true
	}
	for name, list := range map[string][]string{"public": public, "counter": counted} {
		for _, s := range list {
			if !siteSet[s] {
				return fmt.Errorf("-%s has %s, which is not in -sites", name, s)
			}
		}
	}
	if *keepDays < 0 {
		return errors.New("-keep-days must not be negative")
	}
	most, err := bytesOf(*maxGB)
	if err != nil {
		return err
	}
	apiKey := os.Getenv("GOCOUNTER_API_KEY")
	if apiKey != "" && len(apiKey) < 16 {
		return errors.New("GOCOUNTER_API_KEY needs at least 16 characters")
	}
	mailer, err := mailFrom(os.Getenv("GOCOUNTER_SMTP"))
	if err != nil {
		return err
	}
	var search *SearchConsole
	if *searchKey != "" {
		if search, err = OpenSearchConsole(*searchKey); err != nil {
			return fmt.Errorf("-search-console: %w", err)
		}
	}

	// Take the address first: opening the database and checking the password take
	// a while, and script.js does not send a refused hit again. From here on the
	// system keeps connections until Serve takes them.
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	defer ln.Close()

	store, err := openPrivate(*dbPath)
	if err != nil {
		return err
	}
	store.space.most = most
	if err := store.checkGuard(); err != nil {
		return errors.Join(err, store.Close())
	}
	password := os.Getenv("GOCOUNTER_PASSWORD")
	auth, err := NewAuth(store, password, *ipHeader)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	if password == "" {
		fmt.Printf("GOCOUNTER_PASSWORD is not set. Password for this run: %s\n", auth.given)
	}
	ingest, err := ingestFrom(store)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	ingest.sites, ingest.ipHeader, ingest.apiKey = siteSet, *ipHeader, apiKey
	ingest.auth = auth
	ingest.limit = &limiter{max: 300, window: time.Minute}

	app := &App{store: store, auth: auth, sites: sites, public: public, guests: newGuestLimits(), counters: newCounters(counted)}
	app.loadSearchKey(search)
	srv := &http.Server{Handler: app.routes(ingest),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: answerTime, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 64 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var jobs sync.WaitGroup // They use the database, so it closes after them.
	if *keepDays > 0 {
		jobs.Go(func() { store.keepOnly(ctx, *keepDays, sites) })
	} else {
		jobs.Go(func() { store.Warm(ctx, sites) })
	}
	if mailer != nil {
		jobs.Go(func() { mailer.run(ctx, store, sites) })
	}
	jobs.Go(func() { store.keepReady(ctx, sites) })
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	slog.Info("listening", "version", versionText(), "url", "http://"+ln.Addr().String(), "sites", sites, "public", public)

	select {
	case err = <-failed:
	case <-ctx.Done():
		stop() // From here on a signal has its usual effect.
		slog.Info("stopping", "wait", drainTime)
		drain, cancel := context.WithTimeout(context.Background(), drainTime)
		defer cancel()
		if err = srv.Shutdown(drain); errors.Is(err, context.DeadlineExceeded) {
			slog.Warn("ending requests that did not finish in time")
			err = srv.Close()
		}
	}
	stop()
	jobs.Wait()
	if err = errors.Join(err, store.Close()); err == nil {
		slog.Info("stopped")
	}
	return err
}

func splitList(list string) (out []string) {
	for s := range strings.SplitSeq(list, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// splitHosts reads a comma-separated list of sites, without repeats.
func splitHosts(list string) (hosts []string) {
	for _, h := range splitList(list) {
		if h = normalizeHost(h); !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

func (a *App) routes(ingest *Ingest) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /api/event", ingest)
	mux.HandleFunc("GET /pixel.gif", ingest.Pixel)
	mux.HandleFunc("POST /api/hits", ingest.API)
	mux.HandleFunc("GET /api/skip", ingest.handleSkip)
	mux.HandleFunc("GET /counter.svg", a.handleCounter)
	mux.HandleFunc("GET /counter.json", a.handleCounter)
	mux.HandleFunc("POST /api/login", a.auth.Login)
	mux.HandleFunc("POST /api/logout", a.auth.Logout)
	mux.HandleFunc("GET /api/signin", a.auth.SignInWays)
	mux.HandleFunc("POST /api/passkey/ask", a.auth.PasskeyAsk)
	mux.HandleFunc("POST /api/passkey/login", a.auth.PasskeyLogin)
	mux.HandleFunc("GET /api/security", a.auth.Require(a.auth.Security))
	mux.HandleFunc("POST /api/passkey/add", a.auth.Require(a.auth.PasskeyAdd))
	mux.HandleFunc("POST /api/passkey/added", a.auth.Require(a.auth.PasskeyAdded))
	mux.HandleFunc("POST /api/passkey/delete", a.auth.Require(a.auth.PasskeyDelete))
	mux.HandleFunc("GET /api/codes/secret", a.auth.Require(a.auth.NewSecret))
	mux.HandleFunc("POST /api/codes/on", a.auth.Require(a.auth.CodesOn))
	mux.HandleFunc("POST /api/codes/off", a.auth.Require(a.auth.CodesOff))
	mux.HandleFunc("POST /api/codes/recovery", a.auth.Require(a.auth.NewRecovery))
	mux.HandleFunc("GET /api/viewer", a.handleViewer)
	mux.HandleFunc("GET /api/stats", a.readable(a.handleStats))
	mux.HandleFunc("GET /api/compare", a.readable(a.handleCompare))
	mux.HandleFunc("GET /api/search", a.auth.Require(a.handleSearch))
	mux.HandleFunc("GET /api/search/pages", a.auth.Require(a.handleSearchPages))
	mux.HandleFunc("GET /api/search-console", a.auth.Require(a.handleSearchConsole))
	mux.HandleFunc("POST /api/search-console", a.auth.Require(a.handleSearchKey))
	mux.HandleFunc("POST /api/search-console/delete", a.auth.Require(a.handleSearchKeyDelete))
	mux.HandleFunc("POST /api/search-console/record", a.auth.Require(a.handleSearchRecord))
	mux.HandleFunc("POST /api/search-console/verify", a.auth.Require(a.handleSearchVerify))
	mux.HandleFunc("POST /api/settings", a.auth.Require(a.handleSettings))
	mux.HandleFunc("GET /api/ignore", a.auth.Require(ingest.handleIgnore))
	mux.HandleFunc("POST /api/ignore", a.auth.Require(ingest.handleIgnoreSave))
	mux.HandleFunc("POST /api/goal", a.auth.Require(a.handleGoal))
	mux.HandleFunc("POST /api/goal/delete", a.auth.Require(a.handleDeleteGoal))
	mux.HandleFunc("POST /api/note", a.auth.Require(a.handleNote))
	mux.HandleFunc("POST /api/note/delete", a.auth.Require(a.handleDeleteNote))
	mux.HandleFunc("GET /api/export.csv", a.auth.Require(a.handleExport))
	mux.HandleFunc("GET /api/page", a.auth.Require(a.handlePage))
	mux.HandleFunc("POST /api/page/delete", a.auth.Require(a.handleDeletePage))
	mux.HandleFunc("POST /api/page/merge", a.auth.Require(a.handleMergePage))
	mux.Handle("GET /", static())

	// The cookie is not sent from other sites, but browsers count all hosts of a
	// domain as one site: blog.example.com could write to stats.example.com.
	// Hits do come from elsewhere, and need no cookie.
	sameOrigin := http.NewCrossOriginProtection()
	sameOrigin.AddInsecureBypassPattern("POST /api/event")
	sameOrigin.AddInsecureBypassPattern("POST /api/hits")
	sameOrigin.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "This request came from another address than the dashboard's, so nothing changed. If you sent it from the dashboard, let your proxy pass on the Host header.", http.StatusForbidden)
	}))
	safe := sameOrigin.Handler(mux)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Robots-Tag", "noindex")
		safe.ServeHTTP(w, r)
	})
}
