package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
)

// PageHits is everything ever recorded on a page, whatever period is open.
type PageHits struct {
	Views  int        `json:"views"`
	Events int        `json:"events"`
	First  *time.Time `json:"first"`
}

func (s *Store) PageHits(ctx context.Context, site, path string) (p PageHits, err error) {
	err = s.db.QueryRowContext(ctx, `
		select count(*) filter (where name = ''), count(*) filter (where name <> ''), min(ts)
		from events where site = ? and path = ?`, site, path).Scan(&p.Views, &p.Events, &p.First)
	return p, err
}

// DeletePage removes the views of a page, what was measured on them, and the events
// that happened on it. It returns how many views and events there were.
func (s *Store) DeletePage(ctx context.Context, site, path string) (n int64, err error) {
	err = s.change(ctx, func(tx *sql.Tx, _ *sql.Conn) error {
		for _, table := range measurements {
			_, err := tx.Exec(`delete from `+table+` where site = ? and view_id in (
				select view_id from events where site = ? and path = ? and name = '')`, site, site, path)
			if err != nil {
				return err
			}
		}
		r, err := tx.Exec(`delete from events where site = ? and path = ?`, site, path)
		if err != nil {
			return err
		}
		n, err = r.RowsAffected()
		return err
	})
	return n, err
}

// MergePage moves everything recorded on a page to another one, which keeps its
// title if it has one.
func (s *Store) MergePage(ctx context.Context, site, path, into string) (n int64, err error) {
	err = s.change(ctx, func(tx *sql.Tx, _ *sql.Conn) error {
		r, err := tx.Exec(`
			update events set path = ?, title = coalesce((
				select arg_max(title, ts) from events where site = ? and path = ? and name = '' and title <> ''
			), title)
			where site = ? and path = ?`, into, site, into, site, path)
		if err != nil {
			return err
		}
		n, err = r.RowsAffected()
		return err
	})
	return n, err
}

func (a *App) handlePage(w http.ResponseWriter, r *http.Request) {
	site := r.URL.Query().Get("site")
	if !slices.Contains(a.sites, site) {
		http.Error(w, "unknown site", http.StatusBadRequest)
		return
	}
	p, err := a.store.PageHits(r.Context(), site, r.URL.Query().Get("path"))
	if err != nil {
		slog.Error("page", "err", err)
		http.Error(w, "could not read the page", http.StatusInternalServerError)
		return
	}
	writeJSON(w, p)
}

type pageEdit struct {
	Site string `json:"site"`
	Path string `json:"path"`
	Into string `json:"into"` // Only when merging.
}

func (a *App) handleDeletePage(w http.ResponseWriter, r *http.Request) {
	a.editPage(w, r, func(e pageEdit) (int64, error) {
		return a.store.DeletePage(r.Context(), e.Site, e.Path)
	})
}

func (a *App) handleMergePage(w http.ResponseWriter, r *http.Request) {
	a.editPage(w, r, func(e pageEdit) (int64, error) {
		if strings.HasPrefix(e.Into, "/") {
			e.Into = pagePath(e.Into)
		}
		if !strings.HasPrefix(e.Into, "/") || e.Into != clip(e.Into, maxPath) || e.Into == e.Path {
			return 0, errBadTarget
		}
		return a.store.MergePage(r.Context(), e.Site, e.Path, e.Into)
	})
}

var errBadTarget = errors.New("Merge into another page. Its address starts with /.")

func (a *App) editPage(w http.ResponseWriter, r *http.Request, edit func(pageEdit) (int64, error)) {
	var e pageEdit
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&e); err != nil || !slices.Contains(a.sites, e.Site) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	var n int64
	err := a.auth.guard(r, func() error {
		var err error
		n, err = edit(e)
		return err
	})
	switch {
	case answerIfRefusal(w, err):
	case errors.Is(err, errBadTarget):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case err != nil:
		slog.Error("edit page", "err", err)
		http.Error(w, "The database reported an error, so nothing changed.", http.StatusInternalServerError)
	case n == 0:
		http.Error(w, "This page has no visits.", http.StatusNotFound)
	default:
		slog.Info("page edited", "action", r.URL.Path, "site", e.Site, "path", e.Path, "into", e.Into, "hits", n)
		w.WriteHeader(http.StatusNoContent)
	}
}
