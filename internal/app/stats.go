package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// A view counts as finished when 90% of the article was on screen and the
// reader spent at least 10 seconds on the page.
const finishedSQL = `(scroll >= 90 and seconds >= 10)`

// breakdowns maps the name used in the API to a column: of events (e), or of
// visit, for what belongs to a whole visit. Filters accept the same names.
var breakdowns = map[string]string{
	"page": "e.path", "event": "e.name", "ref": "e.ref",
	"channel": "visit.channel", "source": "visit.source", "campaign": "visit.campaign", "entry": "visit.entry",
	"country": "e.country", "lang": "e.lang", "browser": "e.browser", "os": "e.os", "device": "e.device",
	"region": "e.region", "browserVersion": "e.browser_version", "osVersion": "e.os_version",
	"detail": "e.detail",
}

// details are breakdowns that only make sense within one value of another: the
// regions of a country, or what an event was about. They are left out unless
// that one is filtered.
var details = map[string]string{"region": "country", "browserVersion": "browser", "osVersion": "os", "detail": "event"}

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
	Converted int `json:"converted"` // Visitors who reached the goal then.
}

type Row struct {
	Value    string `json:"value"`
	Title    string `json:"title,omitempty"`
	Visitors int    `json:"visitors"`
	Previous int    `json:"previous"`
	Views    int    `json:"views,omitempty"` // Only for pages.
	// Only for pages, fields and where visits came from.
	Seconds  *float64 `json:"seconds,omitempty"`
	Finished *float64 `json:"finished,omitempty"`
	// How many of the visitors reached the goal that day.
	Converted int      `json:"converted,omitempty"`
	LCP       *float64 `json:"lcp,omitempty"`      // Only for pages.
	LCPViews  int      `json:"lcpViews,omitempty"` // Views that the LCP is of; about, if there are very many.
}

// Pace is how fast pages were for three of four views, or better.
type Pace struct {
	Views int      `json:"views"` // With anything measured; about, if there are very many.
	LCP   *float64 `json:"lcp"`
	INP   *float64 `json:"inp"`
	CLS   *float64 `json:"cls"`
	TTFB  *float64 `json:"ttfb"`
	Load  *float64 `json:"load"`
}

const paceSample = 200_000

// Depth is the share of views that got at least this far.
type Depth struct {
	Percent int     `json:"percent"`
	Share   float64 `json:"share"`
}

type Stats struct {
	HasData    bool             `json:"hasData"` // False until the site's first hit, whatever the period.
	Unit       string           `json:"unit"`
	Totals     Totals           `json:"totals"`
	Previous   Totals           `json:"previous"`
	Series     []Point          `json:"series"`
	Breakdowns map[string][]Row `json:"breakdowns"`
	Goals      []Goal           `json:"goals"`
	Goal       string           `json:"goal"` // The one that Converted is about.
	Notes      []Note           `json:"notes"`
	// Average views per hour of the week, Monday first, in the viewer's time.
	// Null if the period is shorter than a week.
	Hours    [][]float64 `json:"hours"`
	Pace     Pace        `json:"pace"`
	PrevPace Pace        `json:"prevPace"`
	Depth    []Depth     `json:"depth"` // Only with one page open.
}

// Split over two tables: fact has every hit, reading the measured views.
const (
	// A visitor with only one hit has only one row, so no distinct is needed.
	visitsSQL = `
		count(distinct visitor) as visitors, count(*) filter (where is_view) as views,
		count(*) filter (where only_hit) / nullif(count(distinct visitor) filter (where only_hit is not null), 0) as bounce`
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
	Search              string // Only pages with these words in their address and title.
	Unit                string // Of the chart; empty to choose by the length of the period.
	Goal                string // Its id; without one, the first.
}

const (
	maxQueryFilters = 20
	maxQueryFields  = 12
	maxQuerySearch  = 200
	maxQueryName    = 64
	maxQueryValue   = maxPath
)

// ParseQuery reads site, from, to (both inclusive days), tz and f.<name>.
// hours=24 takes the place of from and to: the hour in progress and the 23 before.
// hour (0 to 23) keeps one hour of a single day, and compares it with the hour
// before.
func ParseQuery(r *http.Request, now time.Time) (Query, error) {
	v := r.URL.Query()
	q := Query{Site: v.Get("site"), Filters: map[string]string{}}
	var err error
	if q.Loc, err = time.LoadLocation(v.Get("tz")); err != nil {
		return q, errors.New("invalid tz")
	}
	switch v.Get("hours") {
	case "":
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
		q.Start, q.FullEnd, q.PrevStart = from, to.AddDate(0, 0, 1), from.AddDate(0, 0, -days)
		if v.Has("hour") {
			hour, err := strconv.Atoi(v.Get("hour"))
			if err != nil || hour < 0 || hour > 23 || days != 1 {
				return q, errors.New("hour must be 0 to 23, with from and to the same day")
			}
			q.Start = time.Date(from.Year(), from.Month(), from.Day(), hour, 0, 0, 0, q.Loc)
			q.FullEnd, q.PrevStart = q.Start.Add(time.Hour), q.Start.Add(-time.Hour)
		}
	case "24":
		q.Start, q.FullEnd = lastDay(now.In(q.Loc))
		q.PrevStart = q.Start.Add(-24 * time.Hour)
	default:
		return q, errors.New("hours must be 24")
	}
	q.End = q.FullEnd
	if now.Before(q.End) {
		q.End = now
	}
	if q.End.Before(q.Start) {
		q.End = q.Start
	}
	// The time before is cut off at the same point, so that a day still in
	// progress is not compared with a whole one.
	q.PrevEnd = q.PrevStart.Add(q.End.Sub(q.Start))
	if q.PrevEnd.After(q.Start) {
		q.PrevEnd = q.Start
	}
	fieldFilters := 0
	for k, vals := range v {
		name, ok := strings.CutPrefix(k, "f.")
		if !ok {
			continue
		}
		if name == "search" {
			q.Search = strings.TrimSpace(vals[0])
			if len(q.Search) > maxQuerySearch {
				return q, errors.New("search is too long")
			}
			continue
		}
		if _, ok := breakdowns[name]; !ok && !strings.HasPrefix(name, fieldFilter) {
			return q, fmt.Errorf("unknown filter %q", name)
		}
		if len(name) > maxQueryName || len(vals[0]) > maxQueryValue {
			return q, fmt.Errorf("filter %q is too long", name)
		}
		if _, duplicate := q.Filters[name]; !duplicate {
			if len(q.Filters) >= maxQueryFilters {
				return q, errors.New("too many filters")
			}
			if strings.HasPrefix(name, fieldFilter) {
				if fieldFilters >= maxQueryFields {
					return q, errors.New("too many field filters")
				}
				fieldFilters++
			}
		}
		q.Filters[name] = vals[0]
	}
	if _, ok := q.Filters["detail"]; ok && q.Filters["event"] == "" {
		return q, errors.New("a detail needs its event")
	}
	q.Goal, q.Unit = v.Get("goal"), v.Get("unit")
	if !slices.Contains([]string{"", "hour", "day", "week", "month"}, q.Unit) {
		return q, errors.New("unit must be hour, day, week or month")
	}
	if v.Has("hours") {
		q.Unit = "hour" // The others begin at midnight.
	}
	return q, nil
}

// lastDay is 24 whole hours by the viewer's clock, the last of them in progress.
func lastDay(now time.Time) (start, end time.Time) {
	past := time.Duration(now.Minute())*time.Minute + time.Duration(now.Second())*time.Second + time.Duration(now.Nanosecond())
	end = now.Add(time.Hour - past)
	return end.Add(-24 * time.Hour), end
}

// More points than this are no chart, so the unit asked for is not used.
const maxPoints = 800

// Buckets splits the range into calendar units in the viewer's time zone. An
// hour has only its minutes.
func (q Query) Buckets() (unit string, starts []time.Time) {
	span := q.FullEnd.Sub(q.Start)
	days := int(span.Hours()/24 + 0.5)
	switch {
	case span <= time.Hour:
		unit = "minute"
	case days <= 2:
		unit = "hour"
	case days <= 92:
		unit = "day"
	case days <= 400:
		unit = "week"
	default:
		unit = "month"
	}
	perDay := map[string]float64{"hour": 24, "day": 1, "week": 1. / 7, "month": 1. / 30}
	if unit != "minute" && q.Unit != "" && float64(days)*perDay[q.Unit] <= maxPoints {
		unit = q.Unit
	}

	start := q.Start
	var next func(time.Time) time.Time
	switch unit {
	case "minute":
		next = func(t time.Time) time.Time { return t.Add(time.Minute) }
	case "hour":
		next = func(t time.Time) time.Time { return t.Add(time.Hour) }
	case "day":
		next = func(t time.Time) time.Time { return t.AddDate(0, 0, 1) }
	case "week":
		next = func(t time.Time) time.Time { return t.AddDate(0, 0, 7) }
		start = start.AddDate(0, 0, -(int(start.Weekday())+6)%7) // Monday
	case "month":
		next = func(t time.Time) time.Time { return t.AddDate(0, 1, 0) }
		start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, q.Loc)
	}
	for t := start; t.Before(q.FullEnd); t = next(t) {
		starts = append(starts, t)
	}
	return unit, starts
}

// Stats answers one dashboard view: from the index if it is ready, and from the
// database if not. Both give the same numbers.
func (s *Store) Stats(ctx context.Context, q Query) (*Stats, error) {
	x := s.indexOf(ctx, q.Site)
	if x == nil || !x.covers(q) {
		return s.statsSQL(ctx, q)
	}
	st := &Stats{Breakdowns: map[string][]Row{}}
	if err := s.own(ctx, q, st); err != nil {
		return nil, err
	}
	switch err := x.stats(ctx, q, st); {
	case errors.Is(err, errNumbers):
		return s.statsSQL(ctx, q)
	case err != nil:
		return nil, fmt.Errorf("index: %w", err)
	}
	return st, s.nameRegions(ctx, st)
}

// own adds what the owner made: notes, and goals without their numbers.
func (s *Store) own(ctx context.Context, q Query, st *Stats) (err error) {
	if st.Notes, err = s.Notes(ctx, q.Site, q.Start.Format(time.DateOnly), q.FullEnd.Add(-1).Format(time.DateOnly)); err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	if st.Goals, err = s.Goals(ctx, q.Site); err != nil {
		return fmt.Errorf("goals: %w", err)
	}
	for i, g := range st.Goals {
		if i == 0 || g.ID == q.Goal {
			st.Goal = g.ID
		}
	}
	return nil
}

func (s *Store) nameRegions(ctx context.Context, st *Stats) error {
	rows := st.Breakdowns["region"]
	if len(rows) == 0 {
		return nil
	}
	names, err := s.regionNames(ctx)
	if err != nil {
		return fmt.Errorf("region names: %w", err)
	}
	for i, r := range rows {
		rows[i].Title = names[r.Value]
	}
	return nil
}

// statsSQL answers while there is no index, and for hits older than it. Text is stored compressed, and DuckDB reads
// it fast that way, but copying it into a temporary table unpacks it: that once
// took longer than everything else together. So the temporary tables hold
// numbers, with hashes in place of text, and the text is looked up at the end:
//
//	visit   one row per visitor and period, with where the visit began
//	fact    one row per hit that passes the filters
//	reading one row per view in fact whose reading time is known
//	profile each combination of country, language, browser, system and device
//	people  how many visitors have each profile
//	sample  the views whose speed is known, or some of them if there are very many
//	pace    those of them in fact
//	tagged  which fields, each a name with a value, belong together
//	origins which channel, source and campaign belong together
//	reached who reached which goal, and when first, whatever the filters
//	won     the hits that pass the filters, of visitors who reached the open goal;
//	        these are few, so it may hold text
func (s *Store) statsSQL(ctx context.Context, q Query) (*Stats, error) {
	// Temporary tables belong to one connection.
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	defer conn.ExecContext(context.WithoutCancel(ctx), `
		drop table if exists temp.visit; drop table if exists temp.fact; drop table if exists temp.reading;
		drop table if exists temp.profile; drop table if exists temp.people; drop table if exists temp.sample; drop table if exists temp.pace;
		drop table if exists temp.tagged; drop table if exists temp.origins; drop table if exists temp.reached; drop table if exists temp.won`)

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
		select *, `+channelSQL+` as channel, hash(source, campaign) as origin from (select visitor, cur,
			arg_min(source, ts) as source, arg_min(campaign, ts) as campaign,
			coalesce(arg_min(path, ts) filter (where name = '' and view_id <> ''), '') as entry,
			count(*) as hits
		from `+hits+` group by visitor, cur)`, hitArgs...)
	if err != nil {
		return nil, fmt.Errorf("visit: %w", err)
	}

	profile := []string{"country", "lang", "browser", "os", "device"}
	for name, of := range details {
		if _, ok := q.Filters[of]; ok && name != "detail" {
			profile = append(profile, strings.TrimPrefix(breakdowns[name], "e."))
		}
	}
	profileHash := "hash(" + strings.Join(profile, ", ") + ")"
	args := slices.Clone(hitArgs)
	var where strings.Builder
	for name, val := range q.Filters {
		if pair, ok := filteredPair(name, val); ok {
			where.WriteString(" and list_contains(string_split(e.fields, '&'), ?)")
			args = append(args, pair)
			continue
		}
		fmt.Fprintf(&where, " and %s = ?", breakdowns[name])
		args = append(args, val)
	}
	if q.Search != "" {
		// A page that matches is in with all its views, whatever it was called then.
		where.WriteString(` and e.path in (select path from events where site = ? and name = ''`)
		args = append(args, q.Site)
		for _, w := range searchWords(q.Search) {
			where.WriteString(` and contains(strip_accents(lower(path || ' ' || title)), ?)`)
			args = append(args, w)
		}
		where.WriteString(`)`)
	}
	filtered := where.Len() > 0
	detail := "0"
	if _, ok := q.Filters["event"]; ok {
		detail = "e.detail" // Text, but only of one event.
	}
	_, err = conn.ExecContext(ctx, `
		create or replace temp table fact as
		select e.ts, cur, visitor, e.name, e.name = '' as is_view, case when view_id <> '' then visit.hits = 1 end as only_hit,
			hash(e.path) as path, hash(e.ref) as ref, `+profileHash+` as profile, hash(view_id) as view, origin, hash(e.fields) as fields, `+detail+` as detail
		from `+hits+` join visit using (visitor, cur)
		where true`+where.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("fact: %w", err)
	}
	measured := ""
	if filtered {
		measured = ` and hash(view_id) in (select view from fact)`
	}
	// On its own: joined in the step above, DuckDB carries the text along.
	_, err = conn.ExecContext(ctx, `
		create or replace temp table reading as
		select ts, cur, origin, path, fields, seconds, scroll
		from (
			select hash(view_id) as view, max(seconds) as seconds, max(scroll) as scroll
			from engagement where site = ? and ts >= ?`+measured+` group by 1
		) join fact using (view) where is_view`, q.Site, q.PrevStart.UTC())
	if err != nil {
		return nil, fmt.Errorf("reading: %w", err)
	}
	// Where a quarter of the views is slower hardly depends on how many are asked,
	// so of very many, a half, a third and so on is enough. View ids are random
	// hexadecimal numbers, so those below a limit are an even share.
	var speeds int
	err = conn.QueryRowContext(ctx, `select count(*) from speed where site = ? and ts >= ?`, q.Site, q.PrevStart.UTC()).Scan(&speeds)
	if err != nil {
		return nil, fmt.Errorf("pace: %w", err)
	}
	every := 1
	if !filtered { // A filter may leave few.
		every = speeds/paceSample + 1
	}
	below := "g" // After every number.
	if every > 1 {
		below = fmt.Sprintf("%06x", 1<<24/every)
	}
	_, err = conn.ExecContext(ctx, `
		create or replace temp table sample as
		select hash(view_id) as view, max(lcp) as lcp, max(inp) as inp, max(cls) as cls, max(ttfb) as ttfb, max(load) as load
		from speed where site = ? and ts >= ? and view_id < ?`+measured+` group by 1`, q.Site, q.PrevStart.UTC(), below)
	if err == nil { // Two steps, so that DuckDB knows how small the sample is.
		_, err = conn.ExecContext(ctx, `
			create or replace temp table pace as
			select cur, path, lcp, inp, cls, ttfb, load from sample join fact using (view) where is_view`)
	}
	if err != nil {
		return nil, fmt.Errorf("pace: %w", err)
	}

	var values strings.Builder
	for _, col := range profile {
		fmt.Fprintf(&values, ", any_value(%[1]s) as %[1]s", col)
	}
	_, err = conn.ExecContext(ctx, `
		create or replace temp table profile as
		select `+profileHash+` as profile`+values.String()+`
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

	_, err = conn.ExecContext(ctx, `
		create or replace temp table origins as
		select origin, any_value(channel) as channel, any_value(source) as source, any_value(campaign) as campaign from visit group by origin`)
	if err != nil {
		return nil, fmt.Errorf("origins: %w", err)
	}

	st := &Stats{Breakdowns: map[string][]Row{}}
	if err := s.own(ctx, q, st); err != nil {
		return nil, err
	}
	if err := reachGoals(ctx, conn, st, q, hits, hitArgs, where.String(), args[len(hitArgs):]); err != nil {
		return nil, fmt.Errorf("goals: %w", err)
	}
	err = conn.QueryRowContext(ctx, `select exists(select 1 from events where site = ?)`, q.Site).Scan(&st.HasData)
	if err != nil {
		return nil, fmt.Errorf("has data: %w", err)
	}
	if err := totals(ctx, conn, st); err != nil {
		return nil, fmt.Errorf("totals: %w", err)
	}
	if st.Series, st.Unit, err = series(ctx, conn, q, st.Goal); err != nil {
		return nil, fmt.Errorf("series: %w", err)
	}
	if st.Hours, err = hours(ctx, conn, q); err != nil {
		return nil, fmt.Errorf("hours: %w", err)
	}
	if err := paces(ctx, conn, st, every); err != nil {
		return nil, fmt.Errorf("paces: %w", err)
	}
	if _, ok := q.Filters["page"]; ok {
		if st.Depth, err = depth(ctx, conn); err != nil {
			return nil, fmt.Errorf("depth: %w", err)
		}
	}

	for name, col := range breakdowns {
		if of, ok := details[name]; ok {
			if _, ok := q.Filters[of]; !ok {
				continue
			}
		}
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
		case "detail":
			sql = `
				select detail as value, ` + countVisitors + `
				from (select distinct detail, visitor, cur from temp.fact where not is_view and detail <> '') group by detail`
		case "entry", "channel", "source", "campaign":
			sql = `select ` + col + ` as value, ` + countVisitors + ` from temp.visit`
			if filtered {
				sql += ` semi join temp.fact using (visitor, cur)`
			}
			if name == "campaign" || name == "entry" {
				sql += ` where value <> ''`
			}
			sql += ` group by value`
			if name == "entry" {
				break
			}
			sql = `
				select value, visitors, previous, seconds, finished from (` + sql + `) left join (
					select ` + col + ` as value, ` + readingSQL + ` from temp.reading join temp.origins using (origin)
					where cur group by value
				) using (value)`
		default:
			sql = `
				select ` + col + ` as value,
					coalesce(sum(n) filter (where cur), 0) + count(distinct visitor) filter (where cur) as visitors,
					coalesce(sum(n) filter (where not cur), 0) + count(distinct visitor) filter (where not cur) as previous
				from temp.people join temp.profile using (profile) group by value`
		}
		if st.Breakdowns[name], err = breakdown(ctx, conn, name, sql, args); err != nil {
			return nil, fmt.Errorf("breakdown %s: %w", name, err)
		}
		if name == "page" {
			for i := range st.Breakdowns[name] {
				st.Breakdowns[name][i].LCPViews *= every
			}
		}
	}
	if err := fieldRows(ctx, conn, st, hits, hitArgs); err != nil {
		return nil, fmt.Errorf("fields: %w", err)
	}
	if err := convertedOf(ctx, conn, st); err != nil {
		return nil, fmt.Errorf("converted: %w", err)
	}
	return st, s.nameRegions(ctx, st)
}

// fieldRows adds a breakdown for each field. DuckDB leaves out what putFields
// would, because a site can have millions of values.
func fieldRows(ctx context.Context, conn *sql.Conn, st *Stats, hits string, hitArgs []any) error {
	_, err := conn.ExecContext(ctx, `
		create or replace temp table tagged as
		select hash(fields) as fields, unnest(string_split(fields, '&')) as pair
		from (select distinct fields from `+hits+` where fields <> '')`, hitArgs...)
	if err != nil {
		return err
	}
	const decoded = `url_decode(replace(%s, '+', ' '))`
	rows, err := conn.QueryContext(ctx, `
		with counted as (
			select pair, split_part(pair, '=', 1) as name, visitors, previous from (
				select pair, `+countVisitors+`
				from (select distinct pair, visitor, cur from temp.fact join temp.tagged using (fields)) group by pair
			) where visitors > 0
		), most as (
			select name from counted group by name order by sum(visitors) desc, `+fmt.Sprintf(decoded, "name")+` limit `+strconv.Itoa(maxNames)+`
		), shown as (
			select pair, visitors, previous from counted semi join most using (name)
			qualify row_number() over (partition by name order by visitors desc, `+fmt.Sprintf(decoded, "pair")+`) <= `+strconv.Itoa(mostRows)+`
		)
		select pair, visitors, previous, seconds, finished from shown left join (
			select pair, `+readingSQL+` from temp.reading join (select * from temp.tagged semi join shown using (pair)) using (fields) where cur group by pair
		) using (pair)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var list []Row
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Value, &r.Visitors, &r.Previous, &r.Seconds, &r.Finished); err != nil {
			return err
		}
		list = append(list, r)
	}
	st.putFields(list)
	return rows.Err()
}

// For rows that name each visitor once per value and period.
const countVisitors = `count(*) filter (where cur) as visitors, count(*) filter (where not cur) as previous`

const pagesSQL = `
	select value, visitors, previous, seconds, finished, title, views, lcp, coalesce(measured, 0) from (
		select path, ` + countVisitors + `, sum(n) filter (where cur) as views
		from (select path, visitor, cur, count(*) as n from temp.fact where is_view group by all) group by path
	) left join (
		select path, ` + readingSQL + ` from temp.reading where cur group by path
	) using (path) left join (
		select path, quantile_cont(lcp, 0.75) as lcp, count(lcp) as measured from temp.pace where cur group by path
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

// reachGoals finds who reached which goal, and fills in the goals.
func reachGoals(ctx context.Context, conn *sql.Conn, st *Stats, q Query, hits string, hitArgs []any, where string, whereArgs []any) error {
	if len(st.Goals) == 0 {
		return nil
	}
	var reached []string
	var args []any
	for _, g := range st.Goals {
		cond, pattern := g.match()
		reached = append(reached, `select ? as goal, visitor, cur, min(ts) as ts from `+hits+` where `+cond+` group by visitor, cur`)
		args = append(append(append(args, g.ID), hitArgs...), pattern)
	}
	_, err := conn.ExecContext(ctx, `create or replace temp table reached as `+strings.Join(reached, " union all "), args...)
	if err != nil {
		return err
	}

	sql := `select goal, ` + countVisitors + ` from temp.reached`
	if where != "" {
		sql += ` semi join temp.fact using (visitor, cur)`
	}
	rows, err := conn.QueryContext(ctx, sql+` group by goal`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var got Goal
		if err := rows.Scan(&got.ID, &got.Visitors, &got.Previous); err != nil {
			return err
		}
		for i, g := range st.Goals {
			if g.ID == got.ID {
				st.Goals[i].Visitors, st.Goals[i].Previous = got.Visitors, got.Previous
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}

	_, err = conn.ExecContext(ctx, `
		create or replace temp table won as
		select e.* exclude (source, campaign, title, view_id), visit.channel, visit.source, visit.campaign, visit.entry
		from (select *, true as cur from events where site = ? and ts >= ? and ts < ?) e join visit using (visitor, cur)
		where visitor in (select visitor from reached where cur and goal = ?)`+where,
		append([]any{q.Site, q.Start.UTC(), q.End.UTC(), st.Goal}, whereArgs...)...)
	return err
}

// convertedOf fills in how many visitors of each value shown reached the open
// goal.
func convertedOf(ctx context.Context, conn *sql.Conn, st *Stats) error {
	if len(st.Goals) == 0 {
		return nil
	}
	rows := map[[2]string]*Row{}
	var by []string
	var args []any
	for name, shown := range st.Breakdowns {
		if len(shown) == 0 {
			continue
		}
		_, col, _ := strings.Cut(breakdowns[name], ".")
		from := "temp.won"
		of, isField := strings.CutPrefix(name, fieldFilter)
		switch {
		case isField:
			col, from = "pair", "(select visitor, unnest(string_split(fields, '&')) as pair from temp.won where fields <> '')"
		case name == "page":
			from = "(from temp.won where name = '')"
		case name == "event" || name == "detail":
			from = "(from temp.won where name <> '')"
		}
		args = append(args, name)
		for i := range shown {
			value := shown[i].Value
			if isField {
				value = field{of, value}.String()
			}
			args = append(args, value)
			rows[[2]string{name, value}] = &shown[i]
		}
		by = append(by, `select ?, `+col+`, count(distinct visitor) from `+from+`
			where `+col+` in (?`+strings.Repeat(", ?", len(shown)-1)+`) group by `+col)
	}
	if len(by) == 0 {
		return nil
	}
	found, err := conn.QueryContext(ctx, strings.Join(by, " union all "), args...)
	if err != nil {
		return err
	}
	defer found.Close()
	for found.Next() {
		var name, value string
		var n int
		if err := found.Scan(&name, &value, &n); err != nil {
			return err
		}
		rows[[2]string{name, value}].Converted = n
	}
	return found.Err()
}

// hours averages the views of each hour of the week.
func hours(ctx context.Context, conn *sql.Conn, q Query) ([][]float64, error) {
	if !q.hasHours() {
		return nil, nil
	}
	// Every time zone is a whole number of quarter hours away from UTC.
	rows, err := conn.QueryContext(ctx, `
		select epoch_us(ts) // 900000000 as quarter, count(*) from temp.fact where cur and is_view group by quarter`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	views := map[int64]float64{}
	for rows.Next() {
		var quarter int64
		var n float64
		if err := rows.Scan(&quarter, &n); err != nil {
			return nil, err
		}
		views[quarter] = n
	}
	return hoursOf(q, maps.All(views)), rows.Err()
}

func (q Query) hasHours() bool { return q.End.Sub(q.Start) >= 6*24*time.Hour+time.Hour } // Also the week that ends today.

func hoursOf(q Query, views iter.Seq2[int64, float64]) [][]float64 {
	var sum, times [7][24]float64
	at := func(t time.Time) (day, hour int) { return (int(t.Weekday()) + 6) % 7, t.Hour() }
	for t := q.Start; t.Before(q.End); t = t.Add(time.Hour) {
		day, hour := at(t.In(q.Loc))
		times[day][hour]++
	}
	for quarter, n := range views {
		day, hour := at(time.Unix(quarter*900, 0).In(q.Loc))
		sum[day][hour] += n
	}
	out := make([][]float64, 7)
	for day := range out {
		out[day] = make([]float64, 24)
		for hour := range out[day] {
			out[day][hour] = sum[day][hour] / max(times[day][hour], 1)
		}
	}
	return out
}

func paces(ctx context.Context, conn *sql.Conn, st *Stats, every int) error {
	rows, err := conn.QueryContext(ctx, `
		select cur, count(*), quantile_cont(lcp, 0.75), quantile_cont(inp, 0.75), quantile_cont(cls, 0.75) / 1000, quantile_cont(ttfb, 0.75), quantile_cont(load, 0.75)
		from temp.pace group by cur`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cur bool
		var p Pace
		if err := rows.Scan(&cur, &p.Views, &p.LCP, &p.INP, &p.CLS, &p.TTFB, &p.Load); err != nil {
			return err
		}
		p.Views *= every
		if cur {
			st.Pace = p
		} else {
			st.PrevPace = p
		}
	}
	return rows.Err()
}

// depth says how many views got how far, in steps of 5%.
func depth(ctx context.Context, conn *sql.Conn) ([]Depth, error) {
	rows, err := conn.QueryContext(ctx, `select scroll // 5, count(*) from temp.reading where cur group by 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var views [21]int
	for rows.Next() {
		var step, n int
		if err := rows.Scan(&step, &n); err != nil {
			return nil, err
		}
		views[step] += n
	}
	return depthOf(views), rows.Err()
}

func depthOf(views [21]int) []Depth {
	all := 0
	for _, n := range views {
		all += n
	}
	if all == 0 {
		return nil
	}
	out := make([]Depth, len(views))
	left := all
	for step, n := range views {
		out[step] = Depth{step * 5, float64(left) / float64(all)}
		left -= n
	}
	return out
}

func series(ctx context.Context, conn *sql.Conn, q Query, goal string) ([]Point, string, error) {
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
	if err := rows.Err(); err != nil || goal == "" {
		return points, unit, err
	}
	rows, err = conn.QueryContext(ctx, `
		with b(i, start) as (values `+strings.Join(values, ",")+`)
		select i, count(*) from (
			select ts from temp.reached where cur and goal = ? and (visitor, cur) in (select visitor, cur from temp.won)
		) e asof join b on e.ts >= b.start group by i`, append(args, goal)...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	for rows.Next() {
		var i, n int
		if err := rows.Scan(&i, &n); err != nil {
			return nil, "", err
		}
		points[i].Converted = n
	}
	return points, unit, rows.Err()
}

// searchWords are the words of a search, in lower case and without accents. A
// page matches when its address and title together have every word, in any
// order, as the search boxes of the dashboard match in ui/src/lib/search.ts.
func searchWords(text string) []string { return strings.Fields(fold(text)) }

// fold returns text in lower case and without accents, as DuckDB's
// strip_accents(lower(text)) does.
func fold(text string) string {
	for i := range len(text) {
		if text[i] >= utf8.RuneSelf {
			strip := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.M)), norm.NFC)
			if out, _, err := transform.String(strip, text); err == nil {
				text = out
			}
			break
		}
	}
	return strings.ToLower(text)
}

const mostRows = 300 // Of any breakdown.

func rowLimit(name string) int {
	if name == "country" {
		return mostRows // All there are, for the map.
	}
	return 100
}

// breakdown runs a query that returns value, visitors and previous; for pages
// and where visits came from also seconds and finished; and for pages also
// title, views, lcp and its views. Pages are those with the most visitors and those with
// the most views, so that the dashboard can sort them by either.
func breakdown(ctx context.Context, conn *sql.Conn, name string, query string, args []any) ([]Row, error) {
	limit := strconv.Itoa(rowLimit(name))
	keep := ` order by visitors desc, value limit ` + limit
	if name == "page" {
		keep = ` qualify row_number() over (order by visitors desc, value) <= ` + limit +
			` or row_number() over (order by views desc, value) <= ` + limit + ` order by visitors desc, value`
	}
	rows, err := conn.QueryContext(ctx, `select * from (`+query+`) where visitors > 0`+keep, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		dest := []any{&r.Value, &r.Visitors, &r.Previous}
		switch name {
		case "page":
			dest = append(dest, &r.Seconds, &r.Finished, &r.Title, &r.Views, &r.LCP, &r.LCPViews)
		case "channel", "source", "campaign":
			dest = append(dest, &r.Seconds, &r.Finished)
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
	if err == nil && !a.viewer(r).Owner {
		st.Notes = []Note{} // The owner's own words, not statistics.
	}
	if err != nil {
		if r.Context().Err() == nil {
			slog.Error("stats", "err", err)
		}
		http.Error(w, "could not read statistics", http.StatusInternalServerError)
		return
	}
	writeStats(w, r, st)
}

// A new writer takes 750 kB of memory, so they are used again.
var zippers = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

// writeStats sends statistics, which an open dashboard asks for again every
// minute: compressed, and not at all if the page still has the same. The page
// keeps the last answer and its tag itself. The browser may not (no-store), or
// the numbers would stay on its disk after signing out.
//
// The size of a compressed answer says something about its contents. So what
// holds a secret goes through writeJSON, which does not compress.
func writeStats(w http.ResponseWriter, r *http.Request, v any) {
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(v); err != nil {
		slog.Error("stats", "err", err)
		http.Error(w, "could not read statistics", http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(body.Bytes())
	tag := `"` + hex.EncodeToString(sum[:16]) + `"`
	h := w.Header()
	h.Set("ETag", "W/"+tag) // Weak, as it is the same for both forms.
	h.Set("Vary", "Accept-Encoding")
	if strings.Contains(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	answer := body.Bytes()
	if takesGzip(r) {
		var small bytes.Buffer
		z := zippers.Get().(*gzip.Writer)
		z.Reset(&small)
		z.Write(answer) // Writes to a buffer cannot fail.
		z.Close()
		z.Reset(io.Discard) // Or the pool would keep this answer in memory.
		zippers.Put(z)
		answer = small.Bytes()
		h.Set("Content-Encoding", "gzip")
	}
	h.Set("Content-Type", "application/json")
	h.Set("Content-Length", strconv.Itoa(len(answer))) // So that a browser notices when the rest is missing.
	if _, err := w.Write(answer); err != nil {
		slog.Warn("write response", "err", err)
	}
}

// takesGzip tells whether a client reads gzip. One with q=0 names it to refuse it.
func takesGzip(r *http.Request) bool {
	for part := range strings.SplitSeq(strings.Join(r.Header.Values("Accept-Encoding"), ","), ",") {
		name, q, _ := strings.Cut(part, ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			_, weight, _ := strings.Cut(q, "=")
			n, err := strconv.ParseFloat(strings.TrimSpace(weight), 64)
			return err != nil || n > 0
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write response", "err", err)
	}
}
