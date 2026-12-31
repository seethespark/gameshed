package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/feedback"
	"gameshed/internal/feedback/pg"
	"gameshed/internal/feedback/storetest"
	"gameshed/internal/ids"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
)

var ctx = context.Background()

// open makes a database with two games, and a store running with only the site's own rights.
func open(t *testing.T) (*pgtest.DB, *pg.Store, func(string) ids.UUID) {
	d := pgtest.New(t)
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
	return d, pg.New(app), func(name string) ids.UUID {
		id := ids.New()
		if _, err := d.Pool.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, $2, tier_id FROM tier WHERE name = 'free'`, id, name); err != nil {
			t.Fatal(err)
		}
		return id
	}
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (feedback.Store, func(string) ids.UUID) { _, s, a := open(t); return s, a })
}

func TestTheDatabaseKeepsNoChildsComment(t *testing.T) {
	_, s, person := open(t)
	err := s.Add(ctx, feedback.Feedback{ID: ids.New(), Account: person("Kit"), Child: true, Comment: "I live at...", At: time.Now()})
	if err == nil {
		t.Error("a child's comment was kept")
	}
}

func TestDeletingAnAccountTakesItsWords(t *testing.T) {
	d, s, person := open(t)
	sam := person("Sam")
	if err := s.Add(ctx, feedback.Feedback{ID: ids.New(), Account: sam, Comment: "My words", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool.Exec(ctx, `UPDATE account SET deleted_at = now() WHERE account_id = $1`, sam); err != nil {
		t.Fatal(err)
	}
	all, err := s.List(ctx, "", 10)
	if err != nil || len(all) != 1 || all[0].Comment != "" || !all[0].Account.IsZero() {
		t.Errorf("List = %+v, %v", all, err)
	}
}
