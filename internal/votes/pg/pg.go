// Package pg is the Postgres votes.Store.
package pg

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/votes"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ votes.Store = (*Store)(nil)

func (s *Store) Set(ctx context.Context, account ids.UUID, game string, on bool) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var id ids.UUID
		err := tx.QueryRow(ctx, `SELECT game_id FROM game WHERE folder = $1`, game).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return votes.ErrNotFound
		} else if err != nil {
			return err
		}
		if !on {
			_, err = tx.Exec(ctx, `UPDATE game_vote SET deleted_at = now() WHERE account_id = $1 AND game_id = $2 AND deleted_at IS NULL`, account, id)
			return err
		}
		// One row for each account and game: a star given again brings it back.
		_, err = tx.Exec(ctx, `INSERT INTO game_vote (account_id, game_id) VALUES ($1, $2)
			ON CONFLICT (account_id, game_id) DO UPDATE SET deleted_at = NULL WHERE game_vote.deleted_at IS NOT NULL`, account, id)
		return err
	})
}

func (s *Store) Of(ctx context.Context, account ids.UUID) ([]votes.Star, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT g.folder, v.updated_at FROM game_vote AS v JOIN game AS g USING (game_id)
		WHERE v.account_id = $1 AND v.deleted_at IS NULL ORDER BY g.folder`, account)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (x votes.Star, err error) {
		return x, r.Scan(&x.Game, &x.At)
	})
}

func (s *Store) Standings(ctx context.Context) ([]votes.Standing, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT g.folder, count(v.game_vote_id), g.released_at
		  FROM game AS g LEFT JOIN game_vote AS v ON v.game_id = g.game_id AND v.deleted_at IS NULL
		 GROUP BY g.game_id ORDER BY g.folder`)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (x votes.Standing, err error) {
		return x, r.Scan(&x.Game, &x.Stars, &x.Released)
	})
}
