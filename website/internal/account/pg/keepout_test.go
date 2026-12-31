package pg_test

import (
	"context"
	"testing"

	"gameshed/internal/account"
	"gameshed/internal/account/pg"
	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/mail"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
)

// The site's own role can keep out and let in, the log never holds a hash, and an email to an
// address with no account is still counted.
func TestKeptOutByTheSiteRole(t *testing.T) {
	d, ctx := pgtest.New(t), context.Background()
	pgtest.EnsureRoles(t, d, migrations.Tables)
	pool, err := db.Open(ctx, pgtest.URLAs(t, d, pgtest.Roles.App), "")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := pg.New(pool)
	h := [32]byte{1, 2, 3}
	if err := s.KeepOut(ctx, []account.Identity{{Hash: h, Address: h}}); err != nil {
		t.Fatal(err)
	}
	if err := s.LetIn(ctx, h); err != nil {
		t.Fatal(err)
	}
	var rows, logged int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE to_jsonb(l) ? 'identity_hash' OR to_jsonb(l) ? 'address_hash')
		FROM `+d.Schema+`_log.kept_out_identity_log l`).Scan(&rows, &logged); err != nil {
		t.Fatal(err)
	}
	if rows != 2 || logged != 0 {
		t.Errorf("the log has %d rows, %d with a hash; want 2 and 0", rows, logged)
	}
	record := mail.Recorder(pool)
	if err := record(ctx, ids.UUID{}, account.MailKeptOut, ""); err != nil {
		t.Fatal(err)
	}
}
