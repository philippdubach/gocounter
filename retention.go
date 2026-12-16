package main

import (
	"context"
	"database/sql"
	"log/slog"
	"time"
)

// keepOnly deletes hits older than so many days, now and every hour, until ctx
// ends.
func (s *Store) keepOnly(ctx context.Context, days int) {
	for {
		// Whole days, so that the oldest day shown is complete.
		before := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -days)
		n, err := s.DeleteBefore(ctx, before)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			slog.Error("delete old hits", "err", err)
		case n > 0:
			slog.Info("deleted old hits", "before", before.Format(time.DateOnly), "hits", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

func (s *Store) DeleteBefore(ctx context.Context, before time.Time) (n int64, err error) {
	err = s.change(ctx, func(tx *sql.Tx, _ *sql.Conn) error {
		// Measurements arrive after their view, so some of a view just deleted
		// stay a little longer. Without the view they are not shown.
		for _, table := range measurements {
			if _, err := tx.ExecContext(ctx, `delete from `+table+` where ts < ?`, before); err != nil {
				return err
			}
		}
		r, err := tx.ExecContext(ctx, `delete from events where ts < ?`, before)
		if err != nil {
			return err
		}
		n, err = r.RowsAffected()
		return err
	})
	return n, err
}
