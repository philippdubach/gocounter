// GoCounter is self-hosted web analytics for people who write.
package main

import (
	"context"
	"crypto/rand"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/oschwald/maxminddb-golang/v2"
)

// web is built from ui; see the README.
//
//go:embed web
var webFiles embed.FS

const usage = `Usage:
  gocounter serve  -sites example.com[,other.com] [flags]
  gocounter import -site example.com [-db gocounter.duckdb] export.csv.gz

Set the dashboard password in GOCOUNTER_PASSWORD.
Stop the server before importing: only one process can open the database.
Run "gocounter serve -h" for all flags.
`

type App struct {
	store *Store
	sites []string
}

func main() {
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
	fl.Parse(args)
	if *site == "" || fl.NArg() != 1 {
		return errors.New("import needs -site and one file")
	}
	f, err := os.Open(fl.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	store, err := OpenStore(*dbPath)
	if err != nil {
		return err
	}
	n, err := store.ImportGoatCounter(normalizeHost(*site), f)
	if err := errors.Join(err, store.Close()); err != nil {
		return err
	}
	fmt.Printf("Imported %d hits into %s\n", n, normalizeHost(*site))
	return nil
}

// How long requests may take to finish once the server was told to stop.
// Docker kills a program 10 seconds after asking it to stop.
const drainTime = 8 * time.Second

// serve goes through these phases in order and logs each one:
//
//	starting   flags, database and address; any error ends the program here
//	listening  until a signal or a network error
//	stopping   no new requests; running ones get drainTime to finish
//	stopped    all acknowledged hits are on disk
//
// A second signal while stopping ends the program at once.
func serve(args []string) error {
	fl := flag.NewFlagSet("serve", flag.ExitOnError)
	dbPath := fl.String("db", "gocounter.duckdb", "database file")
	listen := fl.String("listen", "127.0.0.1:8080", "address to listen on")
	siteList := fl.String("sites", "", "comma-separated domains to collect for")
	geoPath := fl.String("geoip", "", "country database in MaxMind format (.mmdb); countries stay empty without it")
	ipHeader := fl.String("ip-header", "", "header in which your proxy puts the visitor's address, such as X-Forwarded-For; leave empty without a proxy")
	fl.Parse(args)

	var sites []string
	siteSet := map[string]bool{}
	for s := range strings.SplitSeq(*siteList, ",") {
		if s = normalizeHost(s); s != "" && !siteSet[s] {
			sites, siteSet[s] = append(sites, s), true
		}
	}
	if len(sites) == 0 {
		return errors.New("serve needs -sites, for example -sites example.com")
	}
	password := os.Getenv("GOCOUNTER_PASSWORD")
	if password == "" {
		password = rand.Text()
		fmt.Printf("GOCOUNTER_PASSWORD is not set. Password for this run: %s\n", password)
	}

	store, err := OpenStore(*dbPath)
	if err != nil {
		return err
	}
	auth, err := NewAuth(store, password, *ipHeader)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	ingest := &Ingest{store: store, sites: siteSet, ipHeader: *ipHeader, limit: &limiter{max: 300, window: time.Minute}}
	if *geoPath != "" {
		if ingest.geo, err = maxminddb.Open(*geoPath); err != nil {
			return errors.Join(err, store.Close())
		}
		defer ingest.geo.Close()
	}

	// Bind first, so that "listening" is only logged when it is true.
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	srv := &http.Server{Handler: (&App{store, sites}).routes(auth, ingest),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	slog.Info("listening", "url", "http://"+ln.Addr().String(), "sites", sites)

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
	if err = errors.Join(err, store.Close()); err == nil {
		slog.Info("stopped")
	}
	return err
}

func (a *App) routes(auth *Auth, ingest http.Handler) http.Handler {
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("POST /api/event", ingest)
	mux.HandleFunc("POST /api/login", auth.Login)
	mux.HandleFunc("POST /api/logout", auth.Logout)
	mux.HandleFunc("GET /api/sites", auth.Require(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, a.sites) }))
	mux.HandleFunc("GET /api/stats", auth.Require(a.handleStats))
	mux.HandleFunc("GET /api/export.csv", auth.Require(a.handleExport))
	mux.Handle("GET /", staticHandler(web))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		mux.ServeHTTP(w, r)
	})
}
