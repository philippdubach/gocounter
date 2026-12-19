package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Goals are what the owner hopes visitors do: an event, or opening a page. They
// are looked up in the hits when someone looks, so a new goal covers the past.

type goalKind string

const (
	goalEvent goalKind = "event"
	goalPage  goalKind = "page"
)

type Goal struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    goalKind `json:"kind"`
	Pattern string   `json:"pattern"` // * stands for anything.
	// Who reached it in the period and view that is open.
	Visitors int `json:"visitors"`
	Previous int `json:"previous"`
}

// Note marks a day in the chart.
type Note struct {
	ID   string `json:"id"`
	Day  string `json:"day"`
	Text string `json:"text"`
}

const maxGoals = 20 // Each one makes the dashboard a little slower.

// match returns the condition for the hits that reach the goal.
func (g Goal) match() (where, arg string) {
	col, is := "e.path", "e.name = '' and "
	if g.Kind == goalEvent {
		col, is = "e.name", "e.name <> '' and "
	}
	if !strings.Contains(g.Pattern, "*") {
		return is + col + " = ?", g.Pattern
	}
	p := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`, `*`, `%`).Replace(g.Pattern)
	return is + col + ` like ? escape '\'`, p
}

func (s *Store) readGoals(ctx context.Context, site string) ([]Goal, error) {
	rows, err := s.db.QueryContext(ctx, `select id, name, kind, pattern from goals where site = ? order by made, id`, site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Goal{}
	for rows.Next() {
		var g Goal
		if err := rows.Scan(&g.ID, &g.Name, &g.Kind, &g.Pattern); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) readNotes(ctx context.Context, site string) ([]Note, error) {
	rows, err := s.db.QueryContext(ctx, `select id, day, text from notes where site = ? order by day, id`, site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Note{}
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.Day, &n.Text); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// badInput is an error the owner can mend; its text is shown to them.
type badInput string

func (e badInput) Error() string { return string(e) }

// SaveGoal adds a goal, or changes the one with the same id.
func (s *Store) SaveGoal(ctx context.Context, site string, g Goal) error {
	g.Name, g.Pattern = strings.TrimSpace(g.Name), strings.TrimSpace(g.Pattern)
	if g.Kind == goalPage && g.Pattern != "" {
		g.Pattern = pagePath(g.Pattern)
	}
	switch {
	case g.Name == "" || g.Name != clip(g.Name, 60):
		return badInput("Give the goal a name of at most 60 characters.")
	case g.Kind != goalEvent && g.Kind != goalPage:
		return badInput("A goal is an event or a page.")
	case strings.Trim(g.Pattern, "*") == "" || len(g.Pattern) > maxPath:
		return badInput("Say which event or page counts.")
	case g.Kind == goalPage && g.Pattern[0] != '/' && g.Pattern[0] != '*':
		return badInput("The address of a page starts with /.")
	}
	defer s.kept.forget()
	return s.commit(ctx, func(tx *sql.Tx, _ *sql.Conn) error {
		if g.ID != "" {
			return changed(tx.Exec(`update goals set name = ?, kind = ?, pattern = ? where site = ? and id = ?`, g.Name, string(g.Kind), g.Pattern, site, g.ID))
		}
		var n int
		if err := tx.QueryRow(`select count(*) from goals where site = ?`, site).Scan(&n); err != nil {
			return err
		}
		if n >= maxGoals {
			return badInput("A site can have 20 goals. Delete one first.")
		}
		_, err := tx.Exec(`insert into goals values (?, ?, ?, ?, ?, ?)`, rand.Text(), site, g.Name, string(g.Kind), g.Pattern, time.Now().UTC())
		return err
	})
}

// SaveNote adds a note, or changes the one with the same id.
func (s *Store) SaveNote(ctx context.Context, site string, n Note) error {
	n.Text = strings.TrimSpace(n.Text)
	if _, err := time.Parse(time.DateOnly, n.Day); err != nil {
		return badInput("Choose a day.")
	}
	if n.Text == "" || n.Text != clip(n.Text, 200) {
		return badInput("Write a note of at most 200 characters.")
	}
	defer s.kept.forget()
	if n.ID != "" {
		return changed(s.db.ExecContext(ctx, `update notes set day = ?, text = ? where site = ? and id = ?`, n.Day, n.Text, site, n.ID))
	}
	_, err := s.db.ExecContext(ctx, `insert into notes values (?, ?, ?, ?)`, rand.Text(), site, n.Day, n.Text)
	return err
}

var errGone = badInput("This is no longer there. Reload the page.")

func changed(r sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, errGone)
	}
	return nil
}

func (a *App) handleGoal(w http.ResponseWriter, r *http.Request) {
	own(a, w, r, func(site string, g Goal) error { return a.store.SaveGoal(r.Context(), site, g) })
}

func (a *App) handleNote(w http.ResponseWriter, r *http.Request) {
	own(a, w, r, func(site string, n Note) error { return a.store.SaveNote(r.Context(), site, n) })
}

func (a *App) handleDeleteGoal(w http.ResponseWriter, r *http.Request) {
	own(a, w, r, func(site string, g Goal) error {
		defer a.store.kept.forget()
		return changed(a.store.db.ExecContext(r.Context(), `delete from goals where site = ? and id = ?`, site, g.ID))
	})
}

func (a *App) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	own(a, w, r, func(site string, n Note) error {
		defer a.store.kept.forget()
		return changed(a.store.db.ExecContext(r.Context(), `delete from notes where site = ? and id = ?`, site, n.ID))
	})
}

// own reads what the owner sent about a site, saves it and answers.
func own[T any](a *App, w http.ResponseWriter, r *http.Request, save func(site string, v T) error) {
	site := r.URL.Query().Get("site")
	var v T
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&v); err != nil || !slices.Contains(a.sites, site) {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	err := a.auth.guard(r, func() error { return save(site, v) })
	var bad badInput
	switch {
	case answerIfRefusal(w, err):
	case errors.As(err, &bad):
		http.Error(w, string(bad), http.StatusBadRequest)
	case err != nil:
		slog.Error("save", "path", r.URL.Path, "err", err)
		http.Error(w, "The database reported an error, so nothing changed.", http.StatusInternalServerError)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
