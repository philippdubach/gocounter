package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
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
	view_id      varchar   not null,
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
	imported     boolean   not null
);
create table if not exists engagement (
	ts       timestamp not null,
	site     varchar   not null,
	view_id  varchar   not null,
	seconds  integer   not null,
	scroll   integer   not null  -- percent of the article that was on screen
);
create table if not exists meta (key varchar primary key, value varchar not null);
`

type Event struct {
	TS                                 time.Time
	Site, Name                         string
	Visitor                            int64
	ViewID, Path, Title                string
	Ref, Source, Campaign              string
	Browser, OS, Device, Country, Lang string
	Imported                           bool
}

func (e Event) row() []driver.Value {
	return []driver.Value{e.TS, e.Site, e.Name, e.Visitor, e.ViewID, e.Path, e.Title,
		e.Ref, e.Source, e.Campaign, e.Browser, e.OS, e.Device, e.Country, e.Lang, e.Imported}
}

type Engagement struct {
	TS              time.Time
	Site, ViewID    string
	Seconds, Scroll int32
}

func (e Engagement) row() []driver.Value {
	return []driver.Value{e.TS, e.Site, e.ViewID, e.Seconds, e.Scroll}
}

type write struct {
	table string
	row   []driver.Value
	done  chan error
}

// Store is open until Close, then closed for good:
//
//	open     Save queues rows; the writer commits them in batches.
//	closing  Save returns errClosed; the writer commits what is queued.
//	closed   The database file is released.
type Store struct {
	db      *sql.DB
	writes  chan write
	drained chan struct{} // Closed by the writer when the queue is empty.

	mu   sync.RWMutex // Keeps Save from sending on writes after Close closed it.
	open bool
}

var (
	errBusy   = errors.New("write queue is full")
	errClosed = errors.New("store is closed")
)

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("duckdb", path+"?enable_external_access=false&memory_limit=1GB")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	s := &Store{db: db, writes: make(chan write, 4096), drained: make(chan struct{}), open: true}
	go s.writer()
	return s, nil
}

// Close writes what is queued and closes the database. Later calls do nothing.
func (s *Store) Close() error {
	s.mu.Lock()
	wasOpen := s.open
	s.open = false
	if wasOpen {
		close(s.writes)
	}
	s.mu.Unlock()
	<-s.drained
	if !wasOpen {
		return nil
	}
	return s.db.Close()
}

// Save returns once the row is committed to disk. Concurrent calls share one
// commit, so a crash never loses a hit that was acknowledged.
func (s *Store) Save(table string, row []driver.Value) error {
	w := write{table, row, make(chan error, 1)}
	if err := s.enqueue(w); err != nil {
		return err
	}
	return <-w.done
}

func (s *Store) enqueue(w write) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.open {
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
	return s.replace(table, rows, "")
}

// replace runs a statement that removes old rows, if there is one, and adds the
// new rows. Both happen or neither does.
func (s *Store) replace(table string, rows [][]driver.Value, remove string, args ...any) error {
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if remove != "" {
		if _, err := tx.ExecContext(ctx, remove, args...); err != nil {
			return err
		}
	}
	err = conn.Raw(func(c any) error {
		a, err := duckdb.NewAppenderFromConn(c.(driver.Conn), "", table)
		if err != nil {
			return err
		}
		for _, r := range rows {
			if err := a.AppendRow(r...); err != nil {
				return errors.Join(err, a.Close())
			}
		}
		return a.Close()
	})
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Meta(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`select value from meta where key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetMeta(key, value string) error {
	_, err := s.db.Exec(`insert or replace into meta values (?, ?)`, key, value)
	return err
}
