package pg_test

import (
	"context"
	"testing"

	"gameshed/internal/gate"
	"gameshed/internal/gate/pg"
	"gameshed/internal/gate/storetest"
	"gameshed/internal/ids"
	"gameshed/internal/pgtest"
)

func open(t *testing.T) (*pgtest.DB, *pg.Store, func(bool) ids.UUID) {
	d, ctx := pgtest.New(t), context.Background()
	add := func() ids.UUID {
		id := ids.New()
		if _, err := d.Pool.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, 'Moth', tier_id FROM tier WHERE name = 'free'`, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	return d, pg.New(d.Pool), func(child bool) ids.UUID {
		id := add()
		if child {
			if _, err := d.Pool.Exec(ctx, `INSERT INTO guardianship (guardian_account_id, child_account_id, responsibility_confirmed_at) VALUES ($1, $2, now())`, add(), id); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (gate.Store, func(bool) ids.UUID) { _, s, a := open(t); return s, a })
}

// A family with a tier lifts everybody in it, which is what a paid plan would use.
func TestAFamilyTierLiftsItsMembers(t *testing.T) {
	d, s, account := open(t)
	ctx, a, family := context.Background(), account(false), ids.New()
	for _, q := range []string{`INSERT INTO player_group (player_group_id, kind, tier_id) SELECT $1, 'family', tier_id FROM tier WHERE name = 'family' AND $2::uuid IS NOT NULL`,
		`INSERT INTO player_group_membership (player_group_id, account_id, role) VALUES ($1, $2, 'owner')`} {
		if _, err := d.Pool.Exec(ctx, q, family, a); err != nil {
			t.Fatal(err)
		}
	}
	if v, err := s.Viewer(ctx, a); err != nil || v.Tier != 2 {
		t.Errorf("Viewer = %+v, %v", v, err)
	}
	if gs, _ := s.Groups(ctx); len(gs) != 0 {
		t.Error("a family is listed among the staff groups")
	}
}

// Every start declares the games again. That must not fill the log.
func TestDeclaringAgainWritesNothing(t *testing.T) {
	d, s, _ := open(t)
	ctx, ds := context.Background(), []gate.Declaration{{Key: "game.balloons", Title: "Balloons", Open: true}}
	count := func() (n int) {
		if err := d.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM `+d.Schema+`_log.game_log) + (SELECT count(*) FROM `+d.Schema+`_log.gate_log)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for i := range 3 {
		if err := s.Declare(ctx, ds); err != nil {
			t.Fatal(err)
		}
		if n := count(); n != 2 {
			t.Errorf("time %d: %d log rows", i, n)
		}
	}
}
