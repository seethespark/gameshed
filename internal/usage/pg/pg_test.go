package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/ids"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/usage"
	"gameshed/internal/usage/pg"
	"gameshed/internal/usage/storetest"
)

// open makes a database with two games, and a store running with only the site's own rights.
func open(t *testing.T) (*pgtest.DB, *pg.Store, func() ids.UUID) {
	d, ctx := pgtest.New(t), context.Background()
	for _, g := range []string{"moth", "golf"} {
		if _, err := d.Pool.Exec(ctx, `INSERT INTO game (folder, title) VALUES ($1, $1)`, g); err != nil {
			t.Fatal(err)
		}
	}
	pgtest.EnsureRoles(t, d, migrations.Tables)
	app, err := pgxpool.New(ctx, pgtest.URLAs(t, d, pgtest.Roles.App))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return d, pg.New(app), func() ids.UUID {
		id := ids.New()
		if _, err := d.Pool.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, 'Moth', tier_id FROM tier WHERE name = 'free'`, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (usage.Store, func() ids.UUID) { _, s, a := open(t); return s, a })
}

var today = usage.UKDay(time.Now())

// Nothing finer than the day is kept, or a child's visit could be matched against their session.
func TestOnlyTheDayIsKept(t *testing.T) {
	d, s, _ := open(t)
	ctx, id := context.Background(), ids.New()
	v := usage.Visit{ID: id, Game: "moth", Audience: usage.Child, Day: today}
	if err := s.Add(ctx, v); err != nil {
		t.Fatal(err)
	}
	v.ActiveSeconds = 30
	if err := s.Update(ctx, v); err != nil {
		t.Fatal(err)
	}
	if err := s.Break(ctx, usage.Fault{Game: "moth", Message: "broke"}, "f", today); err != nil {
		t.Fatal(err)
	}
	var fine, all int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE at <> date_trunc('day', at, 'Europe/London')), count(*) FROM (
		  SELECT unnest(ARRAY[created_at, updated_at]) AS at FROM play_visit
		  UNION ALL SELECT unnest(ARRAY[created_at, updated_at]) FROM client_error
		) AS x`).Scan(&fine, &all); err != nil {
		t.Fatal(err)
	}
	if fine != 0 || all != 4 {
		t.Errorf("%d of %d times say when in the day", fine, all)
	}
}

func TestOnlyAPlayersVisitHasAnAccount(t *testing.T) {
	_, s, account := open(t)
	a := account()
	for _, audience := range []string{usage.Child, usage.Visitor} {
		if err := s.Add(context.Background(), usage.Visit{ID: ids.New(), Game: "moth", Audience: audience, Account: a, Day: today}); err == nil {
			t.Errorf("a %s's visit was linked to an account", audience)
		}
	}
}

func TestDeletingAnAccountUnlinksItsVisits(t *testing.T) {
	d, s, account := open(t)
	ctx, a := context.Background(), account()
	if err := s.Add(ctx, usage.Visit{ID: ids.New(), Game: "moth", Audience: usage.Player, Account: a, Day: today}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(ctx, `UPDATE account SET deleted_at = now(), nickname = '-' WHERE account_id = $1`, a); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Visits(ctx, today, today.AddDate(0, 0, 1)); err != nil || len(got) != 1 || !got[0].Account.IsZero() {
		t.Errorf("Visits = %+v, %v", got, err)
	}
}
