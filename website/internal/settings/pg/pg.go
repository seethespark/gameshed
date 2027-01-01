// Package pg is the Postgres settings.Store, on the setting table.
package pg

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/settings"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ settings.Store = (*Store)(nil)

func (s *Store) Settings(ctx context.Context) ([]settings.Row, error) {
	rows, err := db.Q(ctx, s.pool).Query(ctx, `SELECT setting_key, value_encrypted, coalesce(value_ending, ''), is_secret FROM setting WHERE deleted_at IS NULL ORDER BY setting_key`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[settings.Row])
}

func (s *Store) InsertSetting(ctx context.Context, r settings.Row) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO setting (setting_key, value_encrypted, value_ending, is_secret) VALUES ($1, $2, nullif($3, ''), $4) ON CONFLICT (setting_key) DO NOTHING`,
			r.Key, r.Value, r.Ending, r.Secret)
		return err
	})
}

func (s *Store) SetSetting(ctx context.Context, key string, value []byte, ending string) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE setting SET value_encrypted = $2, value_ending = nullif($3, '') WHERE setting_key = $1 AND deleted_at IS NULL`, key, value, ending)
		if err == nil && tag.RowsAffected() == 0 {
			return settings.ErrNotFound.With("key", key)
		}
		return err
	})
}

// Rewrite locks the rows, so that a value set meanwhile isn't written over with the one before.
func (s *Store) Rewrite(ctx context.Context, f func(settings.Row) ([]byte, error)) (int, error) {
	n := 0
	err := db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		found, err := tx.Query(ctx, `SELECT setting_key, value_encrypted, coalesce(value_ending, ''), is_secret FROM setting WHERE deleted_at IS NULL ORDER BY setting_key FOR UPDATE`)
		if err != nil {
			return err
		}
		rows, err := pgx.CollectRows(found, pgx.RowToStructByPos[settings.Row])
		if err != nil {
			return err
		}
		for _, r := range rows {
			value, err := f(r)
			if err != nil {
				return err
			}
			if value == nil {
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE setting SET value_encrypted = $2 WHERE setting_key = $1`, r.Key, value); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}
