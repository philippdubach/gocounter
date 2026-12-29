package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// benchStore has two sites and five million hits over 400 days, or as many as
// BENCH_HITS says. Set BENCH_DB to keep the file for the next run.
func benchStore(b *testing.B) *Store {
	b.Helper()
	path := os.Getenv("BENCH_DB")
	if path == "" {
		path = filepath.Join(b.TempDir(), "bench.duckdb")
	}
	s, err := OpenStore(path)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { s.Close() })
	var n int
	s.db.QueryRow(`select count(*) from events`).Scan(&n)
	if n > 0 {
		return s
	}
	hits := "5000000"
	if h := os.Getenv("BENCH_HITS"); h != "" {
		hits = h
	}
	for _, q := range []string{`
		create temp table gen as
		select i, i * 400 * 86400.0 / ` + hits + ` as sec, hash(i // 2 - hash(i, 9) % 40) as who, random() as r, random() as r2
		from range(` + hits + `) t(i)`, `
		insert into events
		select now()::timestamp - interval 400 day + to_microseconds((sec * 1e6)::bigint),
			case when who % 10 < 8 then 'example.com' else 'other.org' end,
			case when r2 < 0.04 then 'event ' || (hash(i, 1) % 5) else '' end,
			(hash(who, (sec // 86400)::int) >> 1)::bigint,
			substr(md5(i::varchar), 1, 24),
			'/posts/' || (500 * r * r * r)::int || '/', 'A title for post ' || (500 * r * r * r)::int,
			case when who % 3 = 0 then 'site' || (who % 2000) || '.com/page' else '' end,
			case when who % 3 = 0 then 'site' || (who % 200) || '.com' else '' end,
			case when who % 50 = 0 then 'campaign ' || (who % 7) else '' end,
			'Browser ' || (who % 6), 'OS ' || (who % 5), ['phone', 'tablet', 'desktop'][(1 + who % 3)::int],
			chr((65 + who % 11)::int) || chr((65 + who % 9)::int), 'l' || (who % 30), false, 'R-' || (who % 90), (who % 12)::varchar, (who % 9)::varchar, '',
			'author=Author+' || (500 * r * r * r)::int % 7 || '&topic=Topic+' || (500 * r * r * r)::int % 20
		from gen order by i`, `
		insert into engagement
		select e.ts + to_seconds(k * 20), site, view_id, (k * (hash(view_id) % 90))::int, (hash(view_id, k) % 101)::int
		from events e, range(1, 3) t(k) where name = '' and hash(view_id, k) % 10 < 7 order by 1`, `
		insert into speed
		select ts + to_seconds(5), site, view_id, 500 + (hash(view_id) % 4000)::int, (hash(view_id, 5) % 400)::int, (hash(view_id, 6) % 300)::int, (hash(view_id, 7) % 900)::int, 700 + (hash(view_id) % 9000)::int
		from events where name = '' and hash(view_id, 8) % 10 < 7 order by 1`, `
		insert into goals values ('goal', 'example.com', 'Event 3', 'event', 'event 3', now()::timestamp)`,
		`drop table gen`, `checkpoint`} {
		if _, err := s.db.Exec(q); err != nil {
			b.Fatal(err)
		}
	}
	return s
}

func benchQuery(days int, filters map[string]string) Query {
	now := time.Now().UTC().Truncate(24 * time.Hour)
	start := now.AddDate(0, 0, -days)
	return Query{Site: "example.com", Loc: time.UTC, Filters: filters,
		PrevStart: start.AddDate(0, 0, -days), PrevEnd: start, Start: start, End: now, FullEnd: now}
}

func BenchmarkStats(b *testing.B) {
	s := benchStore(b)
	heap := func() float64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		return float64(m.HeapAlloc) / (1 << 20)
	}
	before, start := heap(), time.Now()
	s.Warm(context.Background(), []string{"example.com"})
	took := time.Since(start)
	b.Logf("index: built in %s, %.0f MB", took.Round(time.Millisecond), heap()-before)
	x := s.indexOf(context.Background(), "example.com")

	ask := map[string]func(Query) error{
		"index": func(q Query) error {
			if x == nil || !x.covers(q) {
				b.Skip("the index does not reach this far")
			}
			_, err := s.Stats(context.Background(), q)
			return err
		},
		"sql": func(q Query) error {
			_, err := s.statsSQL(context.Background(), q)
			return err
		},
	}
	for _, how := range []string{"index", "sql"} {
		run := func(name string, q Query) {
			b.Run(how+"/"+name, func(b *testing.B) {
				for b.Loop() {
					if err := ask[how](q); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
		for _, days := range []int{1, 30, 180} {
			run(fmt.Sprintf("%ddays", days), benchQuery(days, nil))
		}
		if how == "index" && x != nil {
			// As after each new hit: the visitors of today and yesterday are sorted again.
			b.Run("index/1days-new-hit", func(b *testing.B) {
				q := benchQuery(1, nil)
				for b.Loop() {
					x.mu.Lock()
					x.liveSeg = nil
					x.mu.Unlock()
					if err := ask["index"](q); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
		run("180days-page", benchQuery(180, map[string]string{"page": "/posts/7/"}))
		run("180days-browser", benchQuery(180, map[string]string{"browser": "Browser 3"}))
		run("180days-country", benchQuery(180, map[string]string{"country": "BB"})) // With its regions.
		q := benchQuery(180, nil)
		q.Search = "title for post 7"
		run("180days-search", q)
	}
}

// After a start, an import or a deleted page, SQL answers until the index is built.
func BenchmarkBuild(b *testing.B) {
	s := benchStore(b)
	for b.Loop() {
		s.index.feed.Lock()
		s.index.forget()
		s.index.feed.Unlock()
		s.Warm(context.Background(), []string{"example.com"})
	}
}

// The first view after the hourly clean-up of -keep-days, which nearly always
// finds nothing old enough.
func BenchmarkCleanUp(b *testing.B) {
	s, q := benchStore(b), benchQuery(30, nil)
	s.Warm(context.Background(), []string{"example.com"})
	for b.Loop() {
		b.StopTimer()
		s.index.jobs.Wait()
		s.DeleteBefore(context.Background(), time.Now().UTC().AddDate(-10, 0, 0))
		b.StartTimer()
		if _, err := s.Stats(context.Background(), q); err != nil {
			b.Fatal(err)
		}
	}
}

// A download of all hits of a site.
func BenchmarkExport(b *testing.B) {
	s := benchStore(b)
	for b.Loop() {
		if err := s.Export(context.Background(), "example.com", io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

// Every client saves one hit after another, as fast as the store answers.
// ns/op is the time per hit across all clients; ms/save is what one client waits.
func BenchmarkSave(b *testing.B) {
	for _, clients := range []int{1, 64, 1000} {
		b.Run(fmt.Sprintf("%dclients", clients), func(b *testing.B) {
			s, err := OpenStore(filepath.Join(b.TempDir(), "b.duckdb"))
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			row := Event{TS: time.Now().UTC(), Site: "example.com", ViewID: "0123456789abcdef01234567", Path: "/"}.row()
			var left atomic.Int64
			left.Store(int64(b.N))
			b.ResetTimer()
			var wg sync.WaitGroup
			for range clients {
				wg.Go(func() {
					for left.Add(-1) >= 0 {
						if err := s.Save("events", row); err != nil {
							b.Error(err)
							return
						}
					}
				})
			}
			wg.Wait()
			b.ReportMetric(b.Elapsed().Seconds()*1000*float64(min(clients, b.N))/float64(b.N), "ms/save")
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "hits/s")
		})
	}
}
