package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Posts are compared by age: how many visitors each had after its first day,
// its second day and so on.

type Run struct {
	Path  string    `json:"path"`
	Title string    `json:"title"`
	First time.Time `json:"first"` // The first view, which stands for the day it was published.
	// Older posts were there before the site was counted, so day 1 is not their first.
	Older bool  `json:"older"`
	Days  []int `json:"days"` // Visitors up to the end of each day, until now.
}

const maxRuns = 5

// A page first seen this soon after the site's first hit was probably there before.
const settled = 2 * 24 * time.Hour

// Compare follows the pages for so many days each. Without pages it takes the
// newest ones that someone read.
func (s *Store) Compare(ctx context.Context, site string, pages []string, days int, now time.Time) ([]Run, error) {
	var began *time.Time
	if err := s.db.QueryRowContext(ctx, `select min(ts) from events where site = ?`, site).Scan(&began); err != nil || began == nil {
		return []Run{}, err
	}
	args := []any{site}
	which := ""
	if len(pages) > 0 {
		which = " and path in (?" + strings.Repeat(", ?", len(pages)-1) + ")"
		for _, p := range pages {
			args = append(args, p)
		}
	} else {
		// Enough readers to make a line: the newest of the 50 most read.
		which = ` and path in (select path from events where site = ? and name = '' group by path
			having count(*) >= 10 and min(ts) > ? order by count(*) desc, path limit 50)`
		args = append(args, site, began.Add(settled))
	}
	rows, err := s.db.QueryContext(ctx, `
		select path, coalesce(arg_max(title, ts) filter (where title <> ''), ''), min(ts) as first
		from events where site = ? and name = ''`+which+` group by path order by first desc limit `+strconv.Itoa(maxRuns), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := []Run{}
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.Path, &r.Title, &r.First); err != nil {
			return nil, err
		}
		r.Older = r.First.Sub(*began) < settled
		runs = append(runs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range runs {
		if err := s.follow(ctx, site, &runs[i], days, now); err != nil {
			return nil, err
		}
	}
	return runs, nil
}

func (s *Store) follow(ctx context.Context, site string, r *Run, days int, now time.Time) error {
	lived := int(now.Sub(r.First)/(24*time.Hour)) + 1
	r.Days = make([]int, max(1, min(days, lived))) // A wrong clock can put the first view in the future.
	rows, err := s.db.QueryContext(ctx, `
		select day, count(*) from (
			select visitor, min(epoch_us(ts) - epoch_us(?::timestamp)) // 86400000000 as day
			from events where site = ? and name = '' and path = ? and ts >= ? and ts < ? group by visitor
		) group by day`, r.First, site, r.Path, r.First, r.First.AddDate(0, 0, len(r.Days)))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var day, n int
		if err := rows.Scan(&day, &n); err != nil {
			return err
		}
		if day < len(r.Days) {
			r.Days[day] = n
		}
	}
	for i := 1; i < len(r.Days); i++ {
		r.Days[i] += r.Days[i-1]
	}
	return rows.Err()
}

func (a *App) handleCompare(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	days, err := strconv.Atoi(q.Get("days"))
	if err != nil || days < 1 || days > 365 {
		err = errors.New("days must be 1 to 365")
	} else if !slices.Contains(a.sites, q.Get("site")) {
		err = errors.New("unknown site")
	} else if len(q["page"]) > maxRuns {
		err = errors.New("too many pages")
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	runs, err := a.store.Compare(r.Context(), q.Get("site"), q["page"], days, time.Now().UTC())
	if err != nil {
		if r.Context().Err() == nil {
			slog.Error("compare", "err", err)
		}
		http.Error(w, "could not read statistics", http.StatusInternalServerError)
		return
	}
	writeJSON(w, runs)
}
