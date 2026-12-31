package db_test

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"gameshed/internal/db"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/shadowlog"
)

var roles = pgtest.Roles

// as runs fn logged in as role.
func as(t *testing.T, d *pgtest.DB, role string, fn func(c *pgx.Conn)) {
	t.Helper()
	fn(pgtest.ConnectAs(t, d, role))
}

func denied(t *testing.T, c *pgx.Conn, what, q string, args ...any) {
	t.Helper()
	_, err := c.Exec(ctx, q, args...)
	if s := db.SQLState(err); s != "42501" {
		t.Errorf("%s: %v, want permission denied (42501)", what, err)
	}
}

func allowed(t *testing.T, c *pgx.Conn, what, q string, args ...any) {
	t.Helper()
	if _, err := c.Exec(ctx, q, args...); err != nil {
		t.Errorf("%s: %v", what, err)
	}
}

func TestManifestMatchesTheCatalogue(t *testing.T) {
	d := pgtest.New(t)
	problems, err := db.CheckManifest(ctx, d.Pool, migrations.Tables)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		t.Error(p)
	}
	// And it notices a table nobody listed.
	if _, err := d.Pool.Exec(ctx, `CREATE TABLE stray (id int CONSTRAINT stray_pk PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	if problems, _ := db.CheckManifest(ctx, d.Pool, migrations.Tables); len(problems) != 1 {
		t.Errorf("an unlisted table: %v", problems)
	}
}

func TestRoleSeparation(t *testing.T) {
	d := pgtest.New(t, extra)
	thing := addThing(t, d)
	setup := conn(t, d)
	pgtest.EnsureRoles(t, d, extraTables)
	logs := pgx.Identifier{d.Schema + "_log"}.Sanitize()

	as(t, d, roles.App, func(c *pgx.Conn) {
		allowed(t, c, "the app reads and writes an entity", `UPDATE thing SET email = 'b@example.com' WHERE thing_id = $1`, thing)
		allowed(t, c, "the app reads the log", `SELECT count(*) FROM `+logs+`.thing_log`)
		allowed(t, c, "the app deletes a session", `DELETE FROM thing_session WHERE thing_id = $1`, thing)
		denied(t, c, "the app deletes an entity", `DELETE FROM thing WHERE thing_id = $1`, thing)
		denied(t, c, "the app writes the log", `INSERT INTO `+logs+`.thing_log (op) VALUES ('I')`)
		denied(t, c, "the app rewrites the log", `UPDATE `+logs+`.thing_log SET modified_by = NULL`)
		denied(t, c, "the app deletes from the log", `DELETE FROM `+logs+`.thing_log`)
		denied(t, c, "the app edits the exclusions", `DELETE FROM `+logs+`.log_exclusion`)
		denied(t, c, "the app truncates", `TRUNCATE thing_session`)
		denied(t, c, "the app creates a table", `CREATE TABLE sneaky (id int)`)
		denied(t, c, "the app disables a trigger", `ALTER TABLE thing DISABLE TRIGGER thing_20_log_u`)
		denied(t, c, "the app deletes a setting", `DELETE FROM setting`)
		allowed(t, c, "the app reads the version table, to know what is pending", `SELECT count(*) FROM schema_version`)
		denied(t, c, "the app writes the version table", `DELETE FROM schema_version`)
		denied(t, c, "the app becomes the owner", `SET ROLE gameshed_t_owner`)
		r, err := shadowlog.Check(ctx, c, "gameshed_t_owner")
		if err != nil || !r.OK() || r.Err() != nil {
			t.Errorf("the app's boot check: %+v, %v", r, err)
		}
	})
	// The app's write through the trigger is still logged.
	var n int
	if err := setup.QueryRow(ctx, `SELECT count(*) FROM `+logs+`.thing_log WHERE op = 'U'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("the app's update logged %d rows, %v", n, err)
	}

	as(t, d, roles.Extract, func(c *pgx.Conn) {
		allowed(t, c, "extract reads the log", `SELECT count(*) FROM `+logs+`.thing_log`)
		denied(t, c, "extract reads the app schema", `SELECT count(*) FROM `+pgx.Identifier{d.Schema}.Sanitize()+`.thing`)
	})

	as(t, d, roles.Readonly, func(c *pgx.Conn) {
		allowed(t, c, "readonly reads an address", `SELECT email FROM thing`)
		denied(t, c, "readonly reads a password hash", `SELECT password_hash FROM thing`)
		denied(t, c, "readonly reads a token hash", `SELECT token_hash FROM thing_session`)
		denied(t, c, "readonly reads a setting's value", `SELECT value_encrypted FROM setting`)
		denied(t, c, "readonly writes", `UPDATE thing SET email = NULL`)
	})

	// The boot check catches the roles that void the guarantee.
	as(t, d, "gameshed_t_migrate", func(c *pgx.Conn) {
		r, err := shadowlog.Check(ctx, c, "gameshed_t_owner")
		if err != nil || !r.CanBecomeOwner || !errors.Is(r.Err(), shadowlog.ErrUnsafeRole) {
			t.Errorf("a role that can become the owner: %+v, %v", r, err)
		}
	})
	if r, err := shadowlog.Check(ctx, setup, "gameshed_t_owner"); err != nil || !r.DangerousAttribute || r.OK() {
		t.Errorf("a superuser: %+v, %v", r, err)
	}
}

// A journal is its own history: the runtime role appends to it and reads it, never rewrites or
// deletes it, and it has no log twin.
func TestJournalClass(t *testing.T) {
	d := pgtest.New(t)
	if _, err := d.Pool.Exec(ctx, `CREATE TABLE journal_t (id int CONSTRAINT journal_t_pk PRIMARY KEY, note text)`); err != nil {
		t.Fatal(err)
	}
	tables := append(append([]db.Table{}, migrations.Tables...), db.Table{Name: "journal_t", Class: db.Journal})
	if problems, err := db.CheckManifest(ctx, d.Pool, tables); err != nil || len(problems) != 0 {
		t.Errorf("a journal without a log twin: %v, %v", problems, err)
	}
	pgtest.EnsureRoles(t, d, tables)
	as(t, d, roles.App, func(c *pgx.Conn) {
		allowed(t, c, "the app appends to a journal", `INSERT INTO journal_t VALUES (1, 'a')`)
		allowed(t, c, "the app reads a journal", `SELECT count(*) FROM journal_t`)
		denied(t, c, "the app rewrites a journal", `UPDATE journal_t SET note = 'b'`)
		denied(t, c, "the app deletes from a journal", `DELETE FROM journal_t`)
	})
	as(t, d, roles.Readonly, func(c *pgx.Conn) {
		allowed(t, c, "readonly reads a journal", `SELECT note FROM journal_t`)
	})
}
