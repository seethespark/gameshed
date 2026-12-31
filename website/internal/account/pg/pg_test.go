package pg_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/account/pg"
	"gameshed/internal/account/storetest"
	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
)

func TestStore(t *testing.T) {
	storetest.Run(t, func(t *testing.T) account.Store { return pg.New(pgtest.New(t).Pool) })
}

// Deleting an account leaves nothing personal anywhere, the log included, and the site's own role
// has the rights to do it, but not to scrub anybody who hasn't been deleted.
func TestNothingPersonalIsLeft(t *testing.T) {
	d, ctx := pgtest.New(t), context.Background()
	pgtest.EnsureRoles(t, d, migrations.Tables)
	pool, err := db.Open(ctx, pgtest.URLAs(t, d, pgtest.Roles.App), "")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := pg.New(pool)
	a := account.Account{ID: ids.New(), Nickname: "Unusual Heron", Active: true, LastUsedOn: time.Now()}
	if err := s.Create(ctx, a, account.Method{ID: ids.New(), AccountID: a.ID, Email: "heron@example.com", SecretHash: "secret-hash"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetNickname(ctx, a.ID, "Unusual Egret"); err != nil {
		t.Fatal(err)
	}
	// Google, connected, disconnected and connected again, by the site's own role.
	now := time.Now()
	for range 2 {
		if err := s.EndGoogle(ctx, a.ID); err != nil && !errors.Is(err, account.ErrNotFound) {
			t.Fatal(err)
		}
		if err := s.AddMethod(ctx, account.Method{ID: ids.New(), AccountID: a.ID, Email: "heron@gmail.example", Subject: "heron-subject", VerifiedAt: &now}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `SELECT scrub_account_log($1)`, a.ID); db.SQLState(err) != "55000" {
		t.Errorf("scrubbing the log of a live account = %v, want a refusal", err)
	}
	// Named at a gate, as an administrator may name anybody.
	if _, err := d.Pool.Exec(ctx, `WITH g AS (INSERT INTO gate (gate_id, gate_key, is_open) VALUES ($2, 'game.test', false) RETURNING gate_id)
		INSERT INTO gate_account_exception (gate_id, account_id, is_allowed) SELECT gate_id, $1, true FROM g`, a.ID, ids.New()); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, a.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	var named int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM gate_account_exception WHERE account_id = $1`, a.ID).Scan(&named); err != nil || named != 0 {
		t.Errorf("still named at %d gates (%v)", named, err)
	}
	rows, err := d.Pool.Query(ctx, `SELECT schemaname, relname FROM pg_stat_user_tables WHERE schemaname IN ($1, $2)`, d.Schema, d.Schema+"_log")
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var schema, name string
		if err := rows.Scan(&schema, &name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, `"`+schema+`"."`+name+`"`)
	}
	if len(tables) < 12 {
		t.Fatalf("only found %v", tables)
	}
	for _, table := range tables {
		var n int
		if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM `+table+` x WHERE x::text ~* 'heron|egret|secret-hash'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s still has %d rows about them (%v)", table, n, err)
		}
	}
}
