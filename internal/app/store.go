package app

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/duckdb/duckdb-go/v2"
)

// Every breakdown reads from events; there are no per-dimension totals tables,
// so any combination of filters works.
const schema = `
create table if not exists events (
	ts           timestamp not null, -- UTC
	site         varchar   not null,
	name         varchar   not null, -- '' is a pageview, anything else a custom event
	visitor      bigint    not null, -- salted hash; the salt changes every day
	view_id      varchar   not null, -- empty if made from totals, see goatJSON
	path         varchar   not null,
	title        varchar   not null,
	ref          varchar   not null, -- referring page without its query string
	source       varchar   not null, -- utm_source, or the referring site
	campaign     varchar   not null,
	browser      varchar   not null,
	os           varchar   not null,
	device       varchar   not null,
	country      varchar   not null,
	lang         varchar   not null,
	imported     boolean   not null, -- from GoatCounter; importing the same time again replaces these
	region       varchar   default '', -- code, such as CH-ZH
	browser_version varchar default '',
	os_version   varchar   default '',
	detail       varchar   default '', -- of an event, such as the address a link leads to
	fields       varchar   default '' -- what the owner says about the page, see fields.go
);
-- Databases from before these columns existed. New columns go at the end.
alter table events add column if not exists region varchar default '';
alter table events add column if not exists browser_version varchar default '';
alter table events add column if not exists os_version varchar default '';
alter table events add column if not exists detail varchar default '';
alter table events add column if not exists fields varchar default '';
create table if not exists regions (code varchar primary key, name varchar not null);
create table if not exists engagement (
	ts       timestamp not null,
	site     varchar   not null,
	view_id  varchar   not null,
	seconds  integer   not null,
	scroll   integer   not null  -- percent of the article that was on screen
);
-- How fast a page was for a visitor. Null means not measured.
create table if not exists speed (
	ts       timestamp not null,
	site     varchar   not null,
	view_id  varchar   not null,
	lcp      integer, -- milliseconds until the largest part was on screen
	inp      integer, -- milliseconds the slowest reaction to an input took
	cls      integer, -- how much the page jumped about, times 1000
	ttfb     integer, -- milliseconds until the server began to answer
	load     integer  -- milliseconds until everything was there, pictures too
);
alter table speed add column if not exists load integer;
create table if not exists goals (
	id       varchar primary key,
	site     varchar not null,
	name     varchar not null,
	kind     varchar not null, -- 'event' or 'page'
	pattern  varchar not null, -- of the event's name or the page's path; * stands for anything
	made     timestamp not null
);
create table if not exists notes (
	id       varchar primary key,
	site     varchar not null,
	day      varchar not null, -- YYYY-MM-DD, as the owner's calendar has it
	text     varchar not null
);
create table if not exists meta (key varchar primary key, value varchar not null);
`

// measurements are the tables with what was measured on a view.
var measurements = []string{"engagement", "speed"}

type Event struct {
	TS                                 time.Time
	Site, Name                         string
	Visitor                            int64
	ViewID, Path, Title                string
	Ref, Source, Campaign              string
	Browser, OS, Device, Country, Lang string
	Imported                           bool
	Region, BrowserVersion, OSVersion  string
	Detail, Fields                     string
}

// ownRow copies the texts. Most are parts of a request or of a line of a log
// file, and would keep all of it in memory for as long as the row is there.
func ownRow(row ...driver.Value) []driver.Value {
	for i, v := range row {
		if s, ok := v.(string); ok {
			row[i] = strings.Clone(s)
		}
	}
	return row
}

func (e Event) row() []driver.Value {
	return ownRow(e.TS, e.Site, e.Name, e.Visitor, e.ViewID, e.Path, e.Title,
		e.Ref, e.Source, e.Campaign, e.Browser, e.OS, e.Device, e.Country, e.Lang, e.Imported,
		e.Region, e.BrowserVersion, e.OSVersion, e.Detail, e.Fields)
}

type Engagement struct {
	TS              time.Time
	Site, ViewID    string
	Seconds, Scroll int32
}

func (e Engagement) row() []driver.Value {
	return ownRow(e.TS, e.Site, e.ViewID, e.Seconds, e.Scroll)
}

// Speed holds what a browser measured; -1 is what it could not.
type Speed struct {
	TS                        time.Time
	Site, ViewID              string
	LCP, INP, CLS, TTFB, Load int32
}

func (p Speed) row() []driver.Value {
	row := ownRow(p.TS, p.Site, p.ViewID)
	for _, n := range []int32{p.LCP, p.INP, p.CLS, p.TTFB, p.Load} {
		if n < 0 {
			row = append(row, nil)
		} else {
			row = append(row, n)
		}
	}
	return row
}

type write struct {
	table string
	row   []driver.Value
	done  chan error
}

// storeState is where a store stands. Close moves open to closing to closed.
type storeState string

const (
	storeOpen    storeState = "open"
	storeClosing storeState = "closing"
	storeClosed  storeState = "closed"
)

// Store is open until Close, then closed for good:
//
//	open     Save queues rows; the writer commits them in batches.
//	closing  Save returns errClosed; the writer commits what is queued.
//	closed   The database file is released.
type Store struct {
	db      *sql.DB
	writes  chan write
	drained chan struct{} // Closed by the writer when the queue is empty.

	mu    sync.RWMutex // Keeps Save from sending on writes after Close closed it.
	state storeState   // open, closing, closed; guarded by mu.

	index indexes
	kept  kept
	space space
	ctx   context.Context // Ends when Close begins; for building indexes.
	stop  context.CancelFunc
}

var (
	errBusy   = errors.New("write queue is full")
	errClosed = errors.New("store is closed")
)

func OpenStore(path string) (*Store, error) {
	// Times are stored in UTC. DuckDB reads some of them in the time zone of the
	// machine when it compares them with a time from Go, so that is UTC as well.
	// On Linux, DuckDB's allocator keeps most of what building an index took,
	// unless its background threads give it back.
	connector, err := duckdb.NewConnector(path+"?enable_external_access=false&memory_limit=1GB&allocator_background_threads=true", func(conn driver.ExecerContext) error {
		_, err := conn.ExecContext(context.Background(), `set TimeZone = 'UTC'`, nil)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	db := sql.OpenDB(connector)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	s := &Store{db: db, writes: make(chan write, 4096), drained: make(chan struct{}), state: storeOpen, index: newIndexes(),
		space: space{path: path, free: freeSpace}}
	if err := s.tidy(); err != nil {
		slog.Warn("tidying old hits failed; the next start tries again", "err", err)
	}
	s.ctx, s.stop = context.WithCancel(context.Background())
	go s.writer()
	return s, nil
}

// tidied is the setting that says that tidy is done.
const tidied = "tidied"

// tidy runs once for each database, to repair hits that older versions stored.
func (s *Store) tidy() error {
	if done, err := s.readMeta(tidied); err != nil || done != "" {
		return err
	}
	return s.commit(context.Background(), func(tx *sql.Tx, _ *sql.Conn) error {
		if err := tidyEvents(tx, "true"); err != nil {
			return err
		}
		_, err := tx.Exec(`insert or replace into meta values (?, '1')`, tidied)
		return err
	})
}

// tidyEvents repairs what versions up to 0.4.1 stored and what could tell
// visitors apart. An event had the id of its view, which joined the visitor ids
// of two days if the page stayed open past midnight. And of a browser without a
// known name, something else was stored, such as the model of the phone or all it
// says about itself. Names from GoatCounter stay. where picks the hits.
func tidyEvents(tx *sql.Tx, where string, args ...any) error {
	_, err := tx.Exec(`update events set view_id = replace(uuid()::varchar, '-', '')
		where `+where+` and name <> '' and view_id in (
			select view_id from events where `+where+` and view_id <> '' group by view_id having count(*) > 1)`,
		slices.Concat(args, args)...)
	if err != nil {
		return err
	}
	args = slices.Clone(args)
	for _, name := range knownBrowsers {
		args = append(args, name)
	}
	_, err = tx.Exec(`update events set browser = '', browser_version = ''
		where `+where+` and browser <> '' and (contains(browser, '/') or contains(browser, '(') or browser like '% Build'
			or not imported and browser not in (?`+strings.Repeat(", ?", len(knownBrowsers)-1)+`)
				and (browser_version = '' or not regexp_full_match(browser, '[A-Za-z][A-Za-z ._-]{1,30}')))`, args...)
	return err
}

// Close writes what is queued and closes the database. Later calls do nothing.
func (s *Store) Close() error {
	s.mu.Lock()
	wasOpen := s.state == storeOpen
	if wasOpen {
		s.state = storeClosing
		close(s.writes)
	}
	s.mu.Unlock()
	<-s.drained
	if !wasOpen {
		return nil
	}
	s.stop()
	s.index.feed.Lock()
	s.index.forget()
	s.index.sites = nil // No more builds.
	s.index.feed.Unlock()
	s.index.jobs.Wait()
	err := s.db.Close()
	s.mu.Lock()
	s.state = storeClosed
	s.mu.Unlock()
	return err
}

// Save returns once the row is committed to disk. Concurrent calls share one
// commit, so a crash never loses a hit that was acknowledged.
func (s *Store) Save(table string, row []driver.Value) error {
	if err := s.room(); err != nil {
		return err
	}
	w := write{table, row, make(chan error, 1)}
	if err := s.enqueue(w); err != nil {
		return err
	}
	return <-w.done
}

func (s *Store) enqueue(w write) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state != storeOpen {
		return errClosed
	}
	select {
	case s.writes <- w:
		return nil
	default:
		return errBusy
	}
}

func (s *Store) writer() {
	defer close(s.drained)
	for first := range s.writes {
		// Take what is waiting, but wait for nothing. Hits that arrive during this
		// commit share the next one, so batches grow with the load by themselves.
		batch := []write{first}
		for len(batch) < cap(s.writes) && len(s.writes) > 0 {
			batch = append(batch, <-s.writes)
		}

		byTable := map[string][]write{}
		for _, w := range batch {
			byTable[w.table] = append(byTable[w.table], w)
		}
		for table, ws := range byTable {
			rows := make([][]driver.Value, len(ws))
			for i, w := range ws {
				rows[i] = w.row
			}
			err := s.Append(table, rows)
			if err != nil {
				slog.Error("write failed", "table", table, "rows", len(rows), "err", err)
			}
			for _, w := range ws {
				w.done <- err
			}
		}
	}
}

// Append adds all rows in one transaction.
func (s *Store) Append(table string, rows [][]driver.Value) error {
	s.index.feed.Lock()
	defer s.index.feed.Unlock()
	err := s.commit(context.Background(), addRows(table, rows))
	if err == nil {
		s.took(rows)
		s.index.fed(table, rows)
	}
	return err
}

// replace runs a statement that removes old rows, if there is one, and adds the
// new rows. Both happen or neither does.
func (s *Store) replace(table string, rows [][]driver.Value, remove string, args ...any) error {
	return s.change(context.Background(), func(tx *sql.Tx, conn *sql.Conn) error {
		if remove != "" {
			if _, err := tx.Exec(remove, args...); err != nil {
				return err
			}
		}
		return addRows(table, rows)(tx, conn)
	})
}

func addRows(table string, rows [][]driver.Value) func(*sql.Tx, *sql.Conn) error {
	return func(_ *sql.Tx, conn *sql.Conn) error {
		return appendTo(conn, []string{table}, func(to ...*duckdb.Appender) error {
			for _, r := range rows {
				if err := to[0].AppendRow(r...); err != nil {
					return err
				}
			}
			return nil
		})
	}
}

// change is for all that deletes or alters hits, or adds old ones: it makes the
// indexes start again.
func (s *Store) change(ctx context.Context, fn func(tx *sql.Tx, conn *sql.Conn) error) error {
	err := s.commit(ctx, fn)
	if err == nil {
		s.index.feed.Lock()
		s.index.forget()
		s.index.feed.Unlock()
		s.kept.forget() // An import brings names of regions.
	}
	return err
}

// siteEdit runs a statement on the rows of one site that where picks, and returns
// how many there were. Both texts can use $site; other values are named arguments.
type siteEdit func(statement, where string, args ...any) (int64, error)

// changeSite is change for the hits of one site. The other indexes stay, so fn can
// only change rows of this site: each statement gets the site as a condition. A new
// index of the site is built at once. If no row changed, all indexes stay.
func (s *Store) changeSite(ctx context.Context, site string, fn func(siteEdit) error) error {
	var changed int64
	err := s.commit(ctx, func(tx *sql.Tx, _ *sql.Conn) error {
		return fn(func(statement, where string, args ...any) (int64, error) {
			r, err := tx.Exec(statement+` where site = $site and (`+where+`)`, append(args, sql.Named("site", site))...)
			if err != nil {
				return 0, err
			}
			n, err := r.RowsAffected()
			changed += n
			return n, err
		})
	})
	if err != nil || changed == 0 {
		return err
	}
	s.index.feed.Lock()
	s.index.forgetSite(site)
	s.index.feed.Unlock()
	s.kept.forget()
	if slot := s.index.slotOf(site); slot != nil {
		s.build(site, slot)
	}
	return nil
}

// commit runs fn in a transaction: all it does happens, or nothing, also if ctx
// ends before the last step. conn is the connection of tx, for appendTo.
func (s *Store) commit(ctx context.Context, fn func(tx *sql.Tx, conn *sql.Conn) error) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// If ctx ends while the transaction begins, the driver reports an error but leaves
	// it open, and no hit could be saved over this connection any more.
	tx, err := conn.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx, conn); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return tx.Commit()
}

// appendTo opens one appender per table, the fast way to add many rows.
func appendTo(conn *sql.Conn, tables []string, fn func(to ...*duckdb.Appender) error) error {
	return conn.Raw(func(c any) (err error) {
		var to []*duckdb.Appender
		defer func() {
			for _, a := range to {
				err = errors.Join(err, a.Close())
			}
		}()
		for _, t := range tables {
			a, err := duckdb.NewAppenderFromConn(c.(driver.Conn), "", t)
			if err != nil {
				return err
			}
			to = append(to, a)
		}
		return fn(to...)
	})
}

func (s *Store) NameRegion(code, name string) error {
	defer s.kept.forget()
	_, err := s.db.Exec(`insert or replace into regions values (?, ?)`, code, name)
	return err
}

func (s *Store) readMeta(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`select value from meta where key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetMeta saves a value, and any further keys and values in the same step.
func (s *Store) SetMeta(key, value string, more ...string) error {
	defer s.kept.forget()
	args := []any{key, value}
	for _, m := range more {
		args = append(args, m)
	}
	_, err := s.db.Exec(`insert or replace into meta values (?, ?)`+strings.Repeat(`, (?, ?)`, len(more)/2), args...)
	return err
}
