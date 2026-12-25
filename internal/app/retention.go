package app

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"time"
)

// keepOnly deletes hits older than so many days, now and every hour, until ctx
// ends. A deletion drops the indexes, so it also builds them: after the first
// clean-up, not beside it, and after each later one that changed something.
func (s *Store) keepOnly(ctx context.Context, days int, sites []string) {
	for first := true; ; first = false {
		// Whole days, so that the oldest day shown is complete.
		before := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -days)
		hits, changed, err := s.DeleteBefore(ctx, before)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			slog.Error("delete old hits", "err", err)
		case hits > 0:
			slog.Info("deleted old hits", "before", before.Format(time.DateOnly), "hits", hits)
		}
		if first || changed {
			s.Warm(ctx, sites)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}

var errNoneOld = errors.New("nothing is old enough")

// DeleteBefore tells how many hits it deleted, and whether it changed anything:
// what was measured can go while its view stays. If nothing is old enough, the
// indexes stay as they are.
func (s *Store) DeleteBefore(ctx context.Context, before time.Time) (hits int64, changed bool, err error) {
	err = s.change(ctx, func(tx *sql.Tx, _ *sql.Conn) error {
		// Measurements arrive after their view, so some of a view just deleted
		// stay a little longer. Without the view they are not shown.
		var rows int64
		for _, table := range append(slices.Clone(measurements), "events") {
			r, err := tx.ExecContext(ctx, `delete from `+table+` where ts < ?`, before)
			if err != nil {
				return err
			}
			if hits, err = r.RowsAffected(); err != nil { // In the end, those of events.
				return err
			}
			rows += hits
		}
		if rows == 0 {
			return errNoneOld // So change does not drop the indexes.
		}
		return nil
	})
	switch {
	case errors.Is(err, errNoneOld):
		return 0, false, nil
	case err != nil:
		return 0, false, err // However far it came, all of it is still there.
	}
	return hits, true, nil
}
