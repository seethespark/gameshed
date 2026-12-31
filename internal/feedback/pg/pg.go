// Package pg is the Postgres feedback.Store.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/feedback"
	"gameshed/internal/ids"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ feedback.Store = (*Store)(nil)

func (s *Store) tx(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	return db.Run(ctx, s.pool, fn)
}

func (s *Store) exec(ctx context.Context, q string, args ...any) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, q, args...)
		return err
	})
}

func maybe(id ids.UUID) *ids.UUID {
	if id.IsZero() {
		return nil
	}
	return &id
}

const none = `'00000000-0000-0000-0000-000000000000'`

func (s *Store) Add(ctx context.Context, f feedback.Feedback) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var game *ids.UUID
		if f.Game != "" {
			err := tx.QueryRow(ctx, `SELECT game_id FROM game WHERE folder = $1`, f.Game).Scan(&game)
			if errors.Is(err, pgx.ErrNoRows) {
				return feedback.ErrNotFound
			} else if err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO game_feedback (game_feedback_id, account_id, is_child, game_id, score, comment, page_path, build, given_at)
			VALUES ($1, $2, $3, $4, nullif($5::integer, 0), nullif($6, ''), $7, $8, $9)`,
			f.ID, f.Account, f.Child, game, f.Score, f.Comment, f.Path, f.Build, f.At)
		return err
	})
}

const fields = `f.game_feedback_id, coalesce(f.account_id, ` + none + `), f.is_child, coalesce(g.folder, ''), coalesce(f.score, 0), coalesce(f.comment, ''), f.page_path, f.build, f.given_at`

func (s *Store) feedback(ctx context.Context, q string, args ...any) ([]feedback.Feedback, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, q, args...)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (f feedback.Feedback, err error) {
		return f, r.Scan(&f.ID, &f.Account, &f.Child, &f.Game, &f.Score, &f.Comment, &f.Path, &f.Build, &f.At, &f.Nickname)
	})
}

func (s *Store) List(ctx context.Context, game string, limit int) ([]feedback.Feedback, error) {
	// A child's name is never read, so no page can show it.
	return s.feedback(ctx, `SELECT `+fields+`, coalesce(CASE WHEN NOT f.is_child THEN a.nickname END, '')
		  FROM game_feedback AS f LEFT JOIN game AS g USING (game_id) LEFT JOIN account AS a ON a.account_id = f.account_id
		 WHERE CASE $1 WHEN '' THEN true WHEN '-' THEN f.game_id IS NULL ELSE g.folder = $1 END
		 ORDER BY f.given_at DESC, f.game_feedback_id DESC LIMIT $2`, game, limit)
}

func (s *Store) Of(ctx context.Context, account ids.UUID) ([]feedback.Feedback, error) {
	return s.feedback(ctx, `SELECT `+fields+`, '' FROM game_feedback AS f LEFT JOIN game AS g USING (game_id)
		 WHERE f.account_id = $1 ORDER BY f.given_at, f.game_feedback_id`, account)
}

func (s *Store) Months(ctx context.Context, since time.Time) ([]feedback.Month, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT coalesce(g.folder, ''), date_trunc('month', f.given_at AT TIME ZONE 'Europe/London')::date, count(*), sum(f.score)
		  FROM game_feedback AS f LEFT JOIN game AS g USING (game_id)
		 WHERE f.score IS NOT NULL AND f.given_at >= $1 GROUP BY 1, 2 ORDER BY 1, 2`, since)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (m feedback.Month, err error) {
		return m, r.Scan(&m.Game, &m.Month, &m.Count, &m.Sum)
	})
}

func (s *Store) Scrub(ctx context.Context, before time.Time) error {
	return s.exec(ctx, `UPDATE game_feedback SET comment = NULL, scrubbed_at = now() WHERE comment IS NOT NULL AND given_at < $1`, before)
}

func (s *Store) Raise(ctx context.Context, c feedback.Concern) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var game *ids.UUID
		if c.Game != "" {
			err := tx.QueryRow(ctx, `SELECT game_id FROM game WHERE folder = $1`, c.Game).Scan(&game)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO concern (concern_id, raised_by_account_id, raised_by_nickname, is_child, kind, raised_at, multiplayer_room_id, game_id, room_made_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, c.ID, c.By, c.ByName, c.ByChild, c.Kind, c.At, maybe(c.Room), game, c.RoomMade); err != nil {
			return err
		}
		for i, p := range c.Players {
			var seat *int
			if p.Seat >= 0 {
				seat = &p.Seat
			}
			if _, err := tx.Exec(ctx, `INSERT INTO concern_player (concern_id, position, account_id, nickname, seat, is_maker, asked_at, admitted_at, left_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, c.ID, i, maybe(p.Account), p.Name, seat, p.Maker, p.Asked, p.Admitted, p.Left); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Told(ctx context.Context, id ids.UUID, parents, admins *time.Time) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE concern SET parent_told_at = coalesce($2, parent_told_at), admin_told_at = coalesce($3, admin_told_at)
			WHERE concern_id = $1`, id, parents, admins)
		if err == nil && tag.RowsAffected() == 0 {
			return feedback.ErrNotFound
		}
		return err
	})
}

func (s *Store) concerns(ctx context.Context, rest string, args ...any) ([]feedback.Concern, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT c.concern_id, coalesce(c.raised_by_account_id, `+none+`), c.raised_by_nickname, c.is_child, c.kind, c.raised_at,
		  coalesce(c.multiplayer_room_id, `+none+`), coalesce(g.folder, ''), c.room_made_at, c.parent_told_at, c.admin_told_at, c.resolved_at,
		  coalesce(c.resolved_by_account_id, `+none+`), coalesce(c.resolution_note, '')
		  FROM concern AS c LEFT JOIN game AS g USING (game_id) `+rest, args...)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (c feedback.Concern, err error) {
		return c, r.Scan(&c.ID, &c.By, &c.ByName, &c.ByChild, &c.Kind, &c.At, &c.Room, &c.Game, &c.RoomMade, &c.ParentsTold, &c.AdminsTold, &c.Resolved, &c.ResolvedBy, &c.Note)
	})
}

func (s *Store) Concerns(ctx context.Context, limit int) ([]feedback.Concern, error) {
	all, err := s.concerns(ctx, `ORDER BY c.resolved_at IS NOT NULL, CASE WHEN c.resolved_at IS NULL THEN c.raised_at END, c.raised_at DESC, c.concern_id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return all, s.present(ctx, all)
}

func (s *Store) Concern(ctx context.Context, id ids.UUID) (feedback.Concern, error) {
	all, err := s.concerns(ctx, `WHERE c.concern_id = $1`, id)
	if err != nil {
		return feedback.Concern{}, err
	}
	if len(all) == 0 {
		return feedback.Concern{}, feedback.ErrNotFound
	}
	return all[0], s.present(ctx, all)
}

// present fills in who was there.
func (s *Store) present(ctx context.Context, all []feedback.Concern) error {
	at, list := map[ids.UUID]*feedback.Concern{}, make([]ids.UUID, len(all))
	for i := range all {
		at[all[i].ID], list[i] = &all[i], all[i].ID
	}
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT concern_id, coalesce(account_id, `+none+`), nickname, coalesce(seat, -1), is_maker, asked_at, admitted_at, left_at
		FROM concern_player WHERE concern_id = ANY ($1) ORDER BY concern_id, position`, list)
	var id ids.UUID
	var p feedback.Present
	_, err := pgx.ForEachRow(rows, []any{&id, &p.Account, &p.Name, &p.Seat, &p.Maker, &p.Asked, &p.Admitted, &p.Left}, func() error {
		at[id].Players = append(at[id].Players, p)
		p = feedback.Present{} // or the next row would write through its pointers
		return nil
	})
	return err
}

func (s *Store) Resolve(ctx context.Context, id, by ids.UUID, at time.Time, note string) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE concern SET resolved_at = $2, resolved_by_account_id = $3, resolution_note = $4
			WHERE concern_id = $1 AND resolved_at IS NULL`, id, at, by, note)
		if err == nil && tag.RowsAffected() == 0 {
			return feedback.ErrNotFound
		}
		return err
	})
}

func (s *Store) RaisedBy(ctx context.Context, accounts []ids.UUID) ([]feedback.Concern, error) {
	return s.concerns(ctx, `WHERE c.raised_by_account_id = ANY ($1) ORDER BY c.raised_at DESC, c.concern_id DESC`, accounts)
}
