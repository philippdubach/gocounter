package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
)

// A view counts as finished when 90% of the article was on screen and the
// reader spent at least 10 seconds on the page.
const finishedSQL = `(scroll >= 90 and seconds >= 10)`

// breakdowns maps the name used in the API to a column: of events (e), or of
// visit, for what belongs to a whole visit. Filters accept the same names.
var breakdowns = map[string]string{
	"page": "e.path", "event": "e.name", "ref": "e.ref",
	"source": "visit.source", "campaign": "visit.campaign", "entry": "visit.entry",
	"country": "e.country", "lang": "e.lang", "browser": "e.browser", "os": "e.os", "device": "e.device",
}

type Totals struct {
	Visitors int      `json:"visitors"`
	Views    int      `json:"views"`
	Bounce   *float64 `json:"bounce"`   // Share of visitors who saw one page and did nothing else.
	Seconds  *float64 `json:"seconds"`  // Median reading time of a view.
	Finished *float64 `json:"finished"` // Share of measured views that were finished.
}

type Point struct {
	Start string `json:"start"`
	Totals
}

type Row struct {
	Value    string `json:"value"`
	Title    string `json:"title,omitempty"`
	Visitors int    `json:"visitors"`
	Previous int    `json:"previous"`
	// Only for pages.
	Views    int      `json:"views,omitempty"`
	Seconds  *float64 `json:"seconds,omitempty"`
	Finished *float64 `json:"finished,omitempty"`
}

type Stats struct {
	HasData    bool             `json:"hasData"` // False until the site's first hit, whatever the period.
	Unit       string           `json:"unit"`
	Totals     Totals           `json:"totals"`
	Previous   Totals           `json:"previous"`
	Series     []Point          `json:"series"`
	Breakdowns map[string][]Row `json:"breakdowns"`
}

// Split over two tables: fact has every hit, reading the measured views.
const (
	// A visitor with only one hit has only one row, so no distinct is needed.
	visitsSQL = `
		count(distinct visitor) as visitors, count(*) filter (where is_view) as views,
		count(*) filter (where only_hit) / nullif(count(distinct visitor), 0) as bounce`
	readingSQL = `
		median(seconds) as seconds,
		count(*) filter (where ` + finishedSQL + `) / nullif(count(*), 0) as finished`
)

func (t *Totals) dest() []any {
	return []any{&t.Visitors, &t.Views, &t.Bounce, &t.Seconds, &t.Finished}
}

type Query struct {
	Site                string
	PrevStart, PrevEnd  time.Time
	Start, End, FullEnd time.Time // End is capped at now; FullEnd is not.
	Loc                 *time.Location
	Filters             map[string]string
}

// ParseQuery reads site, from, to (both inclusive days), tz and f.<name>.
func ParseQuery(r *http.Request, now time.Time) (Query, error) {
	v := r.URL.Query()
	q := Query{Site: v.Get("site"), Filters: map[string]string{}}
	var err error
	if q.Loc, err = time.LoadLocation(v.Get("tz")); err != nil {
		return q, errors.New("invalid tz")
	}
	from, err := time.ParseInLocation(time.DateOnly, v.Get("from"), q.Loc)
	if err != nil {
		return q, errors.New("from must be YYYY-MM-DD")
	}
	to, err := time.ParseInLocation(time.DateOnly, v.Get("to"), q.Loc)
	if err != nil || to.Before(from) {
		return q, errors.New("to must be YYYY-MM-DD and not before from")
	}
	days := 1
	for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
		if days++; days > 366*20 {
			return q, errors.New("range is too long")
		}
	}
	q.Start, q.FullEnd = from, to.AddDate(0, 0, 1)
	q.End = q.FullEnd
	if now.Before(q.End) {
		q.End = now
	}
	if q.End.Before(q.Start) {
		q.End = q.Start
	}
	// Compare with the same number of days before, cut off at the same point,
	// so that a day still in progress is not compared with a whole one.
	q.PrevStart = from.AddDate(0, 0, -days)
	q.PrevEnd = q.PrevStart.Add(q.End.Sub(q.Start))
	if q.PrevEnd.After(q.Start) {
		q.PrevEnd = q.Start
	}
	for k, vals := range v {
		name, ok := strings.CutPrefix(k, "f.")
		if !ok {
			continue
		}
		if _, ok := breakdowns[name]; !ok {
			return q, fmt.Errorf("unknown filter %q", name)
		}
		q.Filters[name] = vals[0]
	}
	return q, nil
}

// Buckets splits the range into calendar units in the viewer's time zone.
func (q Query) Buckets() (unit string, starts []time.Time) {
	days := int(q.FullEnd.Sub(q.Start).Hours()/24 + 0.5)
	start := q.Start
	var next func(time.Time) time.Time
	switch {
	case days <= 2:
		unit, next = "hour", func(t time.Time) time.Time { return t.Add(time.Hour) }
	case days <= 92:
		unit, next = "day", func(t time.Time) time.Time { return t.AddDate(0, 0, 1) }
	case days <= 400:
		unit, next = "week", func(t time.Time) time.Time { return t.AddDate(0, 0, 7) }
		start = start.AddDate(0, 0, -(int(start.Weekday())+6)%7) // Monday
	default:
		unit, next = "month", func(t time.Time) time.Time { return t.AddDate(0, 1, 0) }
		start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, q.Loc)
	}
	for t := start; t.Before(q.FullEnd); t = next(t) {
		starts = append(starts, t)
	}
	return unit, starts
}

// Stats answers one dashboard view. Text is stored compressed, and DuckDB reads
// it fast that way, but copying it into a temporary table unpacks it: that once
// took longer than everything else together. So the temporary tables hold
// numbers, with hashes in place of text, and the text is looked up at the end:
//
//	visit   one row per visitor and period, with where the visit began
//	fact    one row per hit that passes the filters
//	reading one row per view in fact whose reading time is known
//	profile each combination of country, language, browser, system and device
//	people  how many visitors have each profile
func (s *Store) Stats(ctx context.Context, q Query) (*Stats, error) {
	// Temporary tables belong to one connection.
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	defer conn.ExecContext(context.WithoutCancel(ctx), `
		drop table if exists temp.visit; drop table if exists temp.fact; drop table if exists temp.reading;
		drop table if exists temp.profile; drop table if exists temp.people`)

	// The hits of both periods, without filters.
	const hits = `(
		select *, ts >= ? as cur from events
		where site = ? and ts >= ? and ts < ? and (ts < ? or ts >= ?)
	) e`
	hitArgs := []any{q.Start.UTC(), q.Site, q.PrevStart.UTC(), q.End.UTC(), q.PrevEnd.UTC(), q.Start.UTC()}

	// The source and entry page belong to the whole visit, so filtering on
	// "Hacker News" also shows the second page such a visitor read.
	_, err = conn.ExecContext(ctx, `
		create or replace temp table visit as
		select visitor, cur,
			arg_min(source, ts) as source, arg_min(campaign, ts) as campaign,
			coalesce(arg_min(path, ts) filter (where name = ''), '') as entry,
			count(*) as hits
		from `+hits+` group by visitor, cur`, hitArgs...)
	if err != nil {
		return nil, fmt.Errorf("visit: %w", err)
	}

	const profileHash = `hash(country, lang, browser, os, device)`
	args := slices.Clone(hitArgs)
	var where strings.Builder
	for name, val := range q.Filters {
		fmt.Fprintf(&where, " and %s = ?", breakdowns[name])
		args = append(args, val)
	}
	_, err = conn.ExecContext(ctx, `
		create or replace temp table fact as
		select e.ts, cur, visitor, e.name, e.name = '' as is_view, visit.hits = 1 as only_hit,
			hash(e.path) as path, hash(e.ref) as ref, `+profileHash+` as profile, hash(view_id) as view
		from `+hits+` join visit using (visitor, cur)
		where true`+where.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("fact: %w", err)
	}
	measured := ""
	if len(q.Filters) > 0 {
		measured = ` and hash(view_id) in (select view from fact)`
	}
	// On its own: joined in the step above, DuckDB carries the text along.
	_, err = conn.ExecContext(ctx, `
		create or replace temp table reading as
		select ts, cur, path, seconds, scroll
		from (
			select hash(view_id) as view, max(seconds) as seconds, max(scroll) as scroll
			from engagement where site = ? and ts >= ?`+measured+` group by 1
		) join fact using (view) where is_view`, q.Site, q.PrevStart.UTC())
	if err != nil {
		return nil, fmt.Errorf("reading: %w", err)
	}

	_, err = conn.ExecContext(ctx, `
		create or replace temp table profile as
		select `+profileHash+` as profile, any_value(country) as country, any_value(lang) as lang,
			any_value(browser) as browser, any_value(os) as os, any_value(device) as device
		from `+hits+` group by 1`, hitArgs...)
	if err != nil {
		return nil, fmt.Errorf("profile: %w", err)
	}
	// Nearly all visitors have one profile, so they can be counted once for all
	// five breakdowns. The others keep a row per profile and are counted there.
	_, err = conn.ExecContext(ctx, `
		create or replace temp table people as
		with v as (
			select visitor, cur, min(profile) as profile, max(profile) as other from fact group by visitor, cur
		)
		select profile, cur, count(*) as n, null::bigint as visitor from v where profile = other group by profile, cur
		union all
		select distinct fact.profile, cur, 0, visitor from fact join v using (visitor, cur) where v.profile <> v.other`)
	if err != nil {
		return nil, fmt.Errorf("people: %w", err)
	}

	st := &Stats{Breakdowns: map[string][]Row{}}
	err = conn.QueryRowContext(ctx, `select exists(select 1 from events where site = ?)`, q.Site).Scan(&st.HasData)
	if err != nil {
		return nil, fmt.Errorf("has data: %w", err)
	}
	if err := totals(ctx, conn, st); err != nil {
		return nil, fmt.Errorf("totals: %w", err)
	}
	if st.Series, st.Unit, err = series(ctx, conn, q); err != nil {
		return nil, fmt.Errorf("series: %w", err)
	}

	for name, col := range breakdowns {
		_, col, _ := strings.Cut(col, ".") // From the map, never from the request.
		var sql string
		var args []any
		switch name {
		case "page":
			sql, args = pagesSQL+` join (
				select hash(path) as path, any_value(path) as value,
					coalesce(arg_max(title, ts) filter (where title <> ''), '') as title
				from `+hits+` where name = '' group by 1
			) using (path)`, hitArgs
		case "ref":
			sql, args = `
				select value, visitors, previous from (
					select ref, `+countVisitors+` from (select distinct ref, visitor, cur from temp.fact) group by ref
				) join (select hash(ref) as ref, any_value(ref) as value from `+hits+` where ref <> '' group by 1) using (ref)`, hitArgs
		case "event":
			sql = `
				select name as value, ` + countVisitors + `
				from (select distinct name, visitor, cur from temp.fact where not is_view) group by name`
		case "source", "campaign", "entry":
			sql = `select ` + col + ` as value, ` + countVisitors + ` from temp.visit`
			if len(q.Filters) > 0 {
				sql += ` semi join temp.fact using (visitor, cur)`
			}
			if name != "source" {
				sql += ` where value <> ''`
			}
			sql += ` group by value`
		default:
			sql = `
				select ` + col + ` as value,
					coalesce(sum(n) filter (where cur), 0) + count(distinct visitor) filter (where cur) as visitors,
					coalesce(sum(n) filter (where not cur), 0) + count(distinct visitor) filter (where not cur) as previous
				from temp.people join temp.profile using (profile) group by value`
		}
		if st.Breakdowns[name], err = breakdown(ctx, conn, name == "page", sql, args); err != nil {
			return nil, fmt.Errorf("breakdown %s: %w", name, err)
		}
	}
	return st, nil
}

// For rows that name each visitor once per value and period.
const countVisitors = `count(*) filter (where cur) as visitors, count(*) filter (where not cur) as previous`

const pagesSQL = `
	select value, visitors, previous, title, views, seconds, finished from (
		select path, ` + countVisitors + `, sum(n) filter (where cur) as views
		from (select path, visitor, cur, count(*) as n from temp.fact where is_view group by all) group by path
	) left join (
		select path, ` + readingSQL + ` from temp.reading where cur group by path
	) using (path)`

func totals(ctx context.Context, conn *sql.Conn, st *Stats) error {
	rows, err := conn.QueryContext(ctx, `
		select cur, visitors, views, bounce, seconds, finished
		from (select cur, `+visitsSQL+` from temp.fact group by cur)
		left join (select cur, `+readingSQL+` from temp.reading group by cur) using (cur)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cur bool
		var t Totals
		if err := rows.Scan(append([]any{&cur}, t.dest()...)...); err != nil {
			return err
		}
		if cur {
			st.Totals = t
		} else {
			st.Previous = t
		}
	}
	return rows.Err()
}

func series(ctx context.Context, conn *sql.Conn, q Query) ([]Point, string, error) {
	unit, starts := q.Buckets()
	points := make([]Point, len(starts))
	values := make([]string, len(starts))
	args := make([]any, len(starts))
	for i, t := range starts {
		points[i].Start = t.Format("2006-01-02T15:04:05")
		values[i] = fmt.Sprintf("(%d, ?::timestamp)", i)
		args[i] = t.UTC()
	}
	rows, err := conn.QueryContext(ctx, `
		with b(i, start) as (values `+strings.Join(values, ",")+`)
		select i, visitors, views, bounce, seconds, finished
		from (
			select i, `+visitsSQL+` from (select * from temp.fact where cur) e asof join b on e.ts >= b.start group by i
		) left join (
			select i, `+readingSQL+` from (select * from temp.reading where cur) e asof join b on e.ts >= b.start group by i
		) using (i)`, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var t Totals
		if err := rows.Scan(append([]any{&i}, t.dest()...)...); err != nil {
			return nil, "", err
		}
		points[i].Totals = t
	}
	return points, unit, rows.Err()
}

// breakdown runs a query that returns value, visitors and previous, and for
// pages also title, views, seconds and finished.
func breakdown(ctx context.Context, conn *sql.Conn, pages bool, query string, args []any) ([]Row, error) {
	rows, err := conn.QueryContext(ctx, `select * from (`+query+`) where visitors > 0
		order by visitors desc, value limit 100`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		dest := []any{&r.Value, &r.Visitors, &r.Previous}
		if pages {
			dest = append(dest, &r.Title, &r.Views, &r.Seconds, &r.Finished)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (a *App) handleStats(w http.ResponseWriter, r *http.Request) {
	q, err := ParseQuery(r, time.Now())
	if err == nil && !slices.Contains(a.sites, q.Site) {
		err = errors.New("unknown site")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	st, err := a.store.Stats(r.Context(), q)
	if err != nil {
		if r.Context().Err() == nil {
			slog.Error("stats", "err", err)
		}
		http.Error(w, "could not read statistics", http.StatusInternalServerError)
		return
	}
	writeJSON(w, st)
}

func (a *App) handleExport(w http.ResponseWriter, r *http.Request) {
	site := r.URL.Query().Get("site")
	if !slices.Contains(a.sites, site) {
		http.Error(w, "unknown site", http.StatusBadRequest)
		return
	}
	rows, err := a.store.db.QueryContext(r.Context(), `
		select e.*, g.seconds, g.scroll from events e left join (
			select view_id, max(seconds) as seconds, max(scroll) as scroll
			from engagement where site = ? group by view_id
		) g on g.view_id = e.view_id and e.name = ''
		where site = ? order by ts`, site, site)
	if err != nil {
		slog.Error("export", "err", err)
		http.Error(w, "could not export", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	cols, _ := rows.Columns()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", site+".csv"))
	c := csv.NewWriter(w)
	c.Write(cols)
	vals, ptrs, line := make([]any, len(cols)), make([]any, len(cols)), make([]string, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err = rows.Scan(ptrs...); err != nil {
			break
		}
		for i, v := range vals {
			switch v := v.(type) {
			case nil:
				line[i] = ""
			case time.Time:
				line[i] = v.Format(time.RFC3339Nano)
			default:
				line[i] = fmt.Sprint(v)
			}
		}
		c.Write(line)
	}
	c.Flush()
	if err := errors.Join(err, rows.Err(), c.Error()); err != nil {
		slog.Error("export", "err", err)
		panic(http.ErrAbortHandler) // Show the download as failed, not as complete.
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write response", "err", err)
	}
}
