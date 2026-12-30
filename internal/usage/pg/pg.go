// Package pg is the Postgres usage.Store.
package pg

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/usage"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ usage.Store = (*Store)(nil)

func (s *Store) tx(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	return db.Run(ctx, s.pool, fn)
}

func (s *Store) Add(ctx context.Context, v usage.Visit) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var game ids.UUID
		err := tx.QueryRow(ctx, `SELECT game_id FROM game WHERE folder = $1`, v.Game).Scan(&game)
		if err == pgx.ErrNoRows {
			return usage.ErrNotFound
		} else if err != nil {
			return err
		}
		var account *ids.UUID
		if !v.Account.IsZero() {
			account = &v.Account
		}
		_, err = tx.Exec(ctx, `INSERT INTO play_visit (play_visit_id, game_id, build, audience, account_id, visited_on, active_seconds, ready_milliseconds, had_error)
			VALUES ($1, $2, $3, $4, $5, $6, $7, nullif($8::integer, 0), $9) ON CONFLICT (play_visit_id) DO NOTHING`,
			v.ID, game, v.Build, v.Audience, account, v.Day, v.ActiveSeconds, v.ReadyMS, v.HadError)
		return err
	})
}

func (s *Store) Update(ctx context.Context, v usage.Visit) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE play_visit AS p SET
			  active_seconds = greatest(p.active_seconds, least($3::integer, p.active_seconds + $6::integer)),
			  ready_milliseconds = coalesce(p.ready_milliseconds, nullif($4::integer, 0)),
			  had_error = p.had_error OR $5
			FROM game AS g WHERE g.game_id = p.game_id AND p.play_visit_id = $1 AND g.folder = $2`,
			v.ID, v.Game, v.ActiveSeconds, v.ReadyMS, v.HadError, usage.MaxRise)
		if err == nil && tag.RowsAffected() == 0 {
			return usage.ErrNotFound
		}
		return err
	})
}

const visit = `SELECT p.play_visit_id, g.folder, p.build, p.audience, p.account_id, p.visited_on, p.active_seconds,
	coalesce(p.ready_milliseconds, 0), p.had_error FROM play_visit AS p JOIN game AS g USING (game_id)`

func (s *Store) visits(ctx context.Context, where string, args ...any) ([]usage.Visit, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, visit+where, args...)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (v usage.Visit, err error) {
		var account *ids.UUID
		err = r.Scan(&v.ID, &v.Game, &v.Build, &v.Audience, &account, &v.Day, &v.ActiveSeconds, &v.ReadyMS, &v.HadError)
		if account != nil {
			v.Account = *account
		}
		return v, err
	})
}

func (s *Store) Visits(ctx context.Context, from, to time.Time) ([]usage.Visit, error) {
	return s.visits(ctx, ` WHERE p.visited_on >= $1 AND p.visited_on < $2`, from, to)
}

func (s *Store) Of(ctx context.Context, account ids.UUID) ([]usage.Visit, error) {
	return s.visits(ctx, ` WHERE p.account_id = $1 ORDER BY p.visited_on, g.folder`, account)
}

// A Hidden figure is null in the database.
func null(n int) *int {
	if n == usage.Hidden {
		return nil
	}
	return &n
}

func said(n *int) int {
	if n == nil {
		return usage.Hidden
	}
	return *n
}

func (s *Store) Keep(ctx context.Context, totals []usage.Total) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		// One at a time, or two at once would each add the same rows.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext(current_schema() || '.game_usage'))`); err != nil {
			return err
		}
		b := &pgx.Batch{}
		for _, t := range totals {
			b.Queue(`DELETE FROM game_usage WHERE period = $1 AND period_start = $2 AND game_id = (SELECT game_id FROM game WHERE folder = $3)`,
				t.Period, t.Start, t.Game)
		}
		for _, t := range totals {
			b.Queue(`INSERT INTO game_usage (game_id, period, period_start, audience, visit_count, player_count, returning_count,
				  total_seconds, median_seconds, median_ready_milliseconds, p95_ready_milliseconds, error_visit_count)
				SELECT game_id, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12 FROM game WHERE folder = $1`,
				t.Game, t.Period, t.Start, t.Audience, t.Visits, null(t.Players), null(t.Returning),
				null(t.TotalSeconds), null(t.MedianSeconds), null(t.MedianReadyMS), null(t.P95ReadyMS), null(t.ErrorVisits))
		}
		return tx.SendBatch(ctx, b).Close()
	})
}

func (s *Store) Totals(ctx context.Context, period string, from, to time.Time) ([]usage.Total, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT g.folder, u.period, u.period_start, u.audience, u.visit_count, u.player_count, u.returning_count,
		  u.total_seconds, u.median_seconds, u.median_ready_milliseconds, u.p95_ready_milliseconds, u.error_visit_count
		FROM game_usage AS u JOIN game AS g USING (game_id)
		WHERE u.period = $1 AND u.period_start >= $2 AND u.period_start < $3
		ORDER BY u.period_start, g.folder, u.audience`, period, from, to)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (t usage.Total, err error) {
		var n [7]*int
		err = r.Scan(&t.Game, &t.Period, &t.Start, &t.Audience, &t.Visits, &n[0], &n[1], &n[2], &n[3], &n[4], &n[5], &n[6])
		t.Players, t.Returning, t.TotalSeconds, t.MedianSeconds = said(n[0]), said(n[1]), said(n[2]), said(n[3])
		t.MedianReadyMS, t.P95ReadyMS, t.ErrorVisits = said(n[4]), said(n[5]), said(n[6])
		return t, err
	})
}

func (s *Store) Break(ctx context.Context, f usage.Fault, fingerprint string, day time.Time) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO client_error AS e (fingerprint, game_id, message, position, browser_family, build, first_seen_at, last_seen_at)
			SELECT $1, (SELECT game_id FROM game WHERE folder = $2), $3, $4, $5, $6, $7, $7
			 WHERE (SELECT count(*) FROM client_error) < $8 OR EXISTS (SELECT 1 FROM client_error WHERE fingerprint = $1)
			ON CONFLICT (fingerprint) DO UPDATE SET occurrence_count = e.occurrence_count + 1, last_seen_at = EXCLUDED.last_seen_at,
			  browser_family = EXCLUDED.browser_family, build = EXCLUDED.build`,
			fingerprint, f.Game, f.Message, f.Position, f.Browser, f.Build, day, usage.MaxFaults)
		return err
	})
}

func (s *Store) Faults(ctx context.Context) ([]usage.Known, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT coalesce(g.folder, ''), e.message, e.position, e.browser_family, e.build,
		  e.occurrence_count, e.first_seen_at, e.last_seen_at
		FROM client_error AS e LEFT JOIN game AS g USING (game_id)
		ORDER BY e.last_seen_at DESC, e.occurrence_count DESC, e.message`)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (k usage.Known, err error) {
		err = r.Scan(&k.Game, &k.Message, &k.Position, &k.Browser, &k.Build, &k.Count, &k.First, &k.Last)
		k.First, k.Last = k.First.UTC(), k.Last.UTC()
		return k, err
	})
}

func (s *Store) Forget(ctx context.Context, visitsBefore, faultsBefore time.Time) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM play_visit WHERE visited_on < $1`, visitsBefore); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM client_error WHERE last_seen_at < $1`, faultsBefore)
		return err
	})
}
