package app

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// pageStore has two sites with 40 views each, on the pages /0 to /9, all of them
// measured, and their indexes. Both have the same addresses and the same view ids,
// so that an edit that forgets the site changes the other one too.
func pageStore(t *testing.T) (*Store, Query, Query) {
	t.Helper()
	s, _ := testServer(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	var asked []Query
	for _, site := range []string{"example.com", "open.org"} {
		var views, reading, pace [][]driver.Value
		for n := range 40 {
			at, id := now.Add(-time.Duration(n)*5*time.Hour), fmt.Sprintf("%024x", n+1)
			views = append(views, Event{TS: at, Site: site, Visitor: int64(n / 3), ViewID: id, Path: fmt.Sprint("/", n%10), Title: fmt.Sprint("Page ", n%10)}.row())
			reading = append(reading, Engagement{at, site, id, int32(n + 1), 50}.row())
			pace = append(pace, Speed{at, site, id, int32(1000 + n), 50, 20, 300, 2000}.row())
		}
		for table, rows := range map[string][][]driver.Value{"events": views, "engagement": reading, "speed": pace} {
			if err := s.Append(table, rows); err != nil {
				t.Fatal(err)
			}
		}
		end := now.Truncate(24*time.Hour).AddDate(0, 0, 1)
		asked = append(asked, Query{Site: site, Loc: time.UTC, Start: end.AddDate(0, 0, -30), End: end, FullEnd: end,
			PrevStart: end.AddDate(0, 0, -60), PrevEnd: end.AddDate(0, 0, -30)})
	}
	s.Warm(t.Context(), []string{"example.com", "open.org"})
	return s, asked[0], asked[1]
}

// indexNow returns the index that would answer now, without asking for one.
func indexNow(s *Store, site string) *siteIndex {
	s.index.feed.Lock()
	defer s.index.feed.Unlock()
	if slot := s.index.sites[site]; slot != nil {
		return slot.index
	}
	return nil
}

func TestPageEditsKeepOtherIndexes(t *testing.T) {
	s, edited, other := pageStore(t)
	mine, others := indexNow(s, edited.Site), indexNow(s, other.Site)
	if mine == nil || others == nil {
		t.Fatal("no index")
	}

	// Nothing to delete or merge.
	if n, err := s.DeletePage(t.Context(), edited.Site, "/none"); n != 0 || err != nil {
		t.Error("deleted a page without visits:", n, err)
	}
	if n, err := s.MergePage(t.Context(), edited.Site, "/none", "/1"); n != 0 || err != nil {
		t.Error("merged a page without visits:", n, err)
	}
	if indexNow(s, edited.Site) != mine || indexNow(s, other.Site) != others {
		t.Error("an edit that changed nothing dropped an index")
	}

	for name, edit := range map[string]func() (int64, error){
		"delete": func() (int64, error) { return s.DeletePage(t.Context(), edited.Site, "/1") },
		"merge":  func() (int64, error) { return s.MergePage(t.Context(), edited.Site, "/2", "/3") },
	} {
		before := indexNow(s, edited.Site)
		if n, err := edit(); n != 4 || err != nil {
			t.Fatal(name, n, err)
		}
		if indexNow(s, other.Site) != others {
			t.Error(name, "dropped the index of another site")
		}
		s.index.jobs.Wait()
		if x := indexNow(s, edited.Site); x == nil || x == before {
			t.Error(name, "built no new index before someone asked")
		}
		agree(t, s, edited)
		agree(t, s, other)
	}
	st, err := s.Stats(t.Context(), edited)
	if err != nil {
		t.Fatal(err)
	}
	if st.Totals.Views != 36 || len(st.Breakdowns["page"]) != 8 {
		t.Errorf("%d views of %d pages", st.Totals.Views, len(st.Breakdowns["page"]))
	}
}

// Whatever an edit asks for, it changes no row of a site whose index is kept.
func TestSiteEditsStayInTheirSite(t *testing.T) {
	s, edited, other := pageStore(t)
	others := indexNow(s, other.Site)
	rows := func(site string) (list string) {
		for _, table := range append([]string{"events"}, measurements...) {
			var all string
			if err := s.db.QueryRow(`select coalesce(string_agg(r::varchar, ' ' order by r::varchar), '') from `+table+` r where site = ?`, site).Scan(&all); err != nil {
				t.Fatal(err)
			}
			list += table + ": " + all + "\n"
		}
		return list
	}
	before, own := rows(other.Site), rows(edited.Site)
	for name, fn := range map[string]func(siteEdit) error{
		"delete page": func(siteEdit) error { _, err := s.DeletePage(t.Context(), edited.Site, "/1"); return err },
		"merge page":  func(siteEdit) error { _, err := s.MergePage(t.Context(), edited.Site, "/2", "/3"); return err },
		"every row":   func(edit siteEdit) error { _, err := edit(`update events set title = 'x'`, `true`); return err },
		"or": func(edit siteEdit) error {
			_, err := edit(`delete from engagement`, `view_id = '' or true`)
			return err
		},
		"the other's": func(edit siteEdit) error {
			_, err := edit(`delete from speed`, `site = $other or site <> $site`, sql.Named("other", other.Site))
			return err
		},
	} {
		if err := s.changeSite(t.Context(), edited.Site, fn); err != nil {
			t.Fatal(name, err)
		}
		if rows(other.Site) != before {
			t.Fatal(name, "changed another site")
		}
		if indexNow(s, other.Site) != others {
			t.Fatal(name, "dropped the index of another site")
		}
		agree(t, s, other)
		agree(t, s, edited)
	}
	if rows(edited.Site) == own {
		t.Error("nothing was edited")
	}
}

// A build that began before the edit has read what the edit changed.
func TestPageEditDuringBuild(t *testing.T) {
	s, edited, other := pageStore(t)
	others := indexNow(s, other.Site)
	for i := range 8 { // Two edits right after each other, too.
		slot := s.index.slotOf(edited.Site)
		s.build(edited.Site, slot)
		if _, err := s.DeletePage(t.Context(), edited.Site, fmt.Sprint("/", i)); err != nil {
			t.Fatal(err)
		}
		s.index.feed.Lock()
		if slot.state != slotGone || s.index.sites[edited.Site] == slot {
			t.Error("the edit left the old index")
		}
		s.index.feed.Unlock()
	}
	s.index.jobs.Wait()
	agree(t, s, edited)
	agree(t, s, other)
	if indexNow(s, other.Site) != others {
		t.Error("the index of another site was dropped")
	}
}

// The build that an edit makes useless ends early. If not, several edits in a row
// would read a large site side by side.
func TestPageEditStopsBuild(t *testing.T) {
	s, edited, _ := pageStore(t)
	var calls atomic.Int32
	reading, goOn := make(chan struct{}), make(chan struct{})
	block := false
	was := roughHash
	roughHash = func(cols string) string {
		if calls.Add(1) == 1 && block {
			close(reading)
			<-goOn
		}
		return was(cols)
	}
	defer func() {
		s.index.jobs.Wait()
		roughHash = was
	}()
	<-s.build(edited.Site, s.index.slotOf(edited.Site))
	whole := calls.Swap(0) // Of a build that nothing stops.

	s.index.feed.Lock()
	s.index.forget()
	s.index.feed.Unlock()
	block = true
	s.build(edited.Site, s.index.slotOf(edited.Site))
	<-reading
	_, err := s.DeletePage(t.Context(), edited.Site, "/1")
	close(goOn)
	if err != nil {
		t.Fatal(err)
	}
	s.index.jobs.Wait()
	if n := calls.Load(); n != 1+whole {
		t.Errorf("%d steps of reading, want 1 of the old build and %d of the new one", n, whole)
	}
	agree(t, s, edited)
}

// Hits and viewers do not wait for an edit, and a request can be given up at any
// moment of it.
func TestPageEditsBesideHits(t *testing.T) {
	s, edited, other := pageStore(t)
	others := indexNow(s, other.Site)
	var beside sync.WaitGroup
	for _, q := range []Query{edited, other} {
		beside.Go(func() {
			for i := range 60 {
				at, id := time.Now().UTC().Truncate(time.Microsecond), fmt.Sprintf("%s%020x", q.Site[:4], i)
				err := s.Save("events", Event{TS: at, Site: q.Site, Visitor: int64(100 + i/2), ViewID: id, Path: fmt.Sprint("/", i%10), Title: "New"}.row())
				if err != nil {
					t.Error(err)
				}
				if err := s.Save("engagement", Engagement{at, q.Site, id, 5, 90}.row()); err != nil {
					t.Error(err)
				}
			}
		})
		beside.Go(func() {
			for range 30 {
				if _, err := s.Stats(t.Context(), q); err != nil {
					t.Error(err)
				}
			}
		})
	}
	for i := range 40 {
		ctx, giveUp := context.WithTimeout(t.Context(), time.Duration(i)*time.Millisecond/4)
		if i%5 == 4 {
			ctx = t.Context()
		}
		var err error
		if i%2 == 0 {
			_, err = s.DeletePage(ctx, edited.Site, fmt.Sprint("/", i%10))
		} else {
			_, err = s.MergePage(ctx, edited.Site, fmt.Sprint("/", i%10), fmt.Sprint("/", (i+1)%10))
		}
		if err != nil && ctx.Err() == nil {
			t.Error(err)
		}
		giveUp()
	}
	beside.Wait()
	s.index.jobs.Wait()
	agree(t, s, edited)
	agree(t, s, other)
	if indexNow(s, other.Site) != others {
		t.Error("the index of another site was dropped")
	}
}

// Someone who leaves just as an edit begins must not leave a transaction open:
// the next hits could not be saved over its connection.
func TestGivenUpTransactions(t *testing.T) {
	s, _ := testServer(t)
	nothing := func(*sql.Tx, *sql.Conn) error { return nil }
	for i := range 2000 {
		ctx, giveUp := context.WithTimeout(t.Context(), time.Duration(i%200)*time.Microsecond)
		s.commit(ctx, nothing)
		giveUp()
		if err := s.commit(t.Context(), nothing); err != nil {
			t.Fatal("after ", i, ": ", err)
		}
	}

	// Given up during the edit: nothing changes.
	ctx, giveUp := context.WithCancel(t.Context())
	err := s.commit(ctx, func(tx *sql.Tx, _ *sql.Conn) error {
		_, err := tx.Exec(`insert into meta values ('given up', '1')`)
		giveUp()
		return err
	})
	if v, _ := s.readMeta("given up"); err == nil || v != "" {
		t.Errorf("saved %q, %v", v, err)
	}
}
