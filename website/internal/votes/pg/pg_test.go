package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	accounts "gameshed/internal/account/pg"
	"gameshed/internal/ids"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/votes"
	"gameshed/internal/votes/pg"
	"gameshed/internal/votes/storetest"
)

var ctx = context.Background()

// open makes a database with two games, and a store running with only the site's own rights.
func open(t *testing.T) (*pgtest.DB, *pgxpool.Pool, *pg.Store, func(string) ids.UUID) {
	d := pgtest.New(t)
	if _, err := d.Pool.Exec(ctx, `INSERT INTO game (folder, title, released_at) VALUES ('golf', 'Golf', NULL), ('moth', 'Moth', now())`); err != nil {
		t.Fatal(err)
	}
	pgtest.EnsureRoles(t, d, migrations.Tables)
	app, err := pgxpool.New(ctx, pgtest.URLAs(t, d, pgtest.Roles.App))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return d, app, pg.New(app), func(name string) ids.UUID {
		id := ids.New()
		if _, err := d.Pool.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, $2, tier_id FROM tier WHERE name = 'free'`, id, name); err != nil {
			t.Fatal(err)
		}
		return id
	}
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (votes.Store, func(string) ids.UUID) {
		_, _, s, person := open(t)
		return s, person
	})
}

func TestStarsGoWithTheAccount(t *testing.T) {
	_, app, s, person := open(t)
	sam, kit := person("Sam"), person("Kit")
	for _, who := range []ids.UUID{sam, kit} {
		if err := s.Set(ctx, who, "moth", true); err != nil {
			t.Fatal(err)
		}
	}
	// Erased as the site erases anybody, with the site's own rights.
	if err := accounts.New(app).Erase(ctx, sam, time.Now()); err != nil {
		t.Fatal(err)
	}
	all, err := s.Standings(ctx)
	if err != nil || all[1].Stars != 1 {
		t.Fatalf("Standings = %+v, %v", all, err)
	}
	if mine, err := s.Of(ctx, sam); err != nil || len(mine) != 0 {
		t.Errorf("Of the erased account = %v, %v", mine, err)
	}
}
