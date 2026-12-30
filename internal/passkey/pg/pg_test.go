package pg_test

import (
	"context"
	"testing"

	"gameshed/internal/ids"
	"gameshed/internal/passkey"
	"gameshed/internal/passkey/pg"
	"gameshed/internal/passkey/storetest"
	"gameshed/internal/pgtest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (passkey.Store, func() (ids.UUID, [32]byte)) {
		d, ctx := pgtest.New(t), context.Background()
		return pg.New(d.Pool), func() (ids.UUID, [32]byte) {
			id, h := ids.New(), ids.HashToken(ids.Token())
			if _, err := d.Pool.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, 'Moth', tier_id FROM tier WHERE name = 'free'`, id); err != nil {
				t.Fatal(err)
			}
			if _, err := d.Pool.Exec(ctx, `INSERT INTO session (token_hash, account_id, expires_at) VALUES ($1, $2, now() + interval '1 hour')`, h[:], id); err != nil {
				t.Fatal(err)
			}
			return id, h
		}
	})
}
