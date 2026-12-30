package db_test

import (
	"testing"

	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
)

// extra adds one table of each kind the real schema doesn't have yet, so the roles and the log
// are tested before the first real one arrives.
var extra = db.Stream{Name: "extra", Table: "extra_schema_version", FS: fsOf(map[string]string{"0001_things.sql": `
CREATE TABLE thing (thing_id uuid CONSTRAINT thing_pk PRIMARY KEY, email text, password_hash text, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now());
CALL exclude_from_log('thing', 'password_hash', 'a secret');
CALL shadow('thing');
CREATE TABLE thing_session (token_hash text CONSTRAINT thing_session_pk PRIMARY KEY, thing_id uuid);
`})}

var extraTables = append(append([]db.Table{}, migrations.Tables...),
	db.Table{Name: "extra_schema_version", Class: db.Internal},
	db.Table{Name: "thing", Class: db.Entity, Secrets: []string{"password_hash"}},
	db.Table{Name: "thing_session", Class: db.Ephemeral, Secrets: []string{"token_hash"}})

func addThing(t *testing.T, d *pgtest.DB) ids.UUID {
	t.Helper()
	id := ids.New()
	if _, err := d.Pool.Exec(ctx, `INSERT INTO thing (thing_id, email, password_hash) VALUES ($1, 'a@example.com', 'x')`, id.String()); err != nil {
		t.Fatal(err)
	}
	return id
}
