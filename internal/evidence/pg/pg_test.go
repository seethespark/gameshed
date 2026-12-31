package pg_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/db"
	"gameshed/internal/evidence"
	"gameshed/internal/evidence/pg"
	"gameshed/internal/evidence/storetest"
	"gameshed/internal/ids"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/tidy"
)

// open is a store as the site's own role, and the owner's connection for seeding.
func open(t *testing.T) (*pgtest.DB, *pg.Store, func(string) ids.UUID) {
	d, ctx := pgtest.New(t), context.Background()
	pgtest.EnsureRoles(t, d, migrations.Tables)
	pool, err := db.Open(ctx, pgtest.URLAs(t, d, pgtest.Roles.App), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return d, pg.New(pool), func(name string) ids.UUID {
		id := ids.New()
		if _, err := d.Pool.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, $2, tier_id FROM tier WHERE name = 'free'`, id, name); err != nil {
			t.Fatal(err)
		}
		return id
	}
}

func TestStore(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (evidence.Store, func(string) ids.UUID) {
		_, s, person := open(t)
		return s, person
	})
}

// The copy reaches two weeks back, has the fields that were decided and none of the secrets, and
// about anybody else only their number and their name in the room.
func TestPerson(t *testing.T) {
	d, s, person := open(t)
	ctx := context.Background()
	sam, kit := person("Sam Now"), person("Kit Now")
	at := time.Now().UTC().Truncate(time.Microsecond)
	old := at.Add(-evidence.Window - 48*time.Hour)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	method := `INSERT INTO sign_in_method (sign_in_method_id, account_id, kind, email, email_verified_at, google_subject, secret_hash) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	exec(method, ids.New(), sam, "password", "sam@example.com", at, nil, "SECRET-HASH")
	exec(method, ids.New(), sam, "google", "sam@gmail.example", at, "GOOGLE-SUBJECT", nil)
	exec(method, ids.New(), kit, "password", "kit@example.com", at, nil, "KIT-HASH")
	for _, when := range []time.Time{at.Add(-time.Hour), old, at.Add(time.Hour)} {
		exec(`INSERT INTO sign_in_event (account_id, kind, occurred_at) VALUES ($1, 'signed_in', $2), ($3, 'kit_signed_in', $2)`, sam, when, kit)
		exec(`INSERT INTO email_sent (account_id, template, provider_reference, sent_at) VALUES ($1, 'confirm', 'PROVIDER-REF', $2), ($3, 'kit_email', NULL, $2)`, sam, when, kit)
	}
	game := ids.New()
	exec(`INSERT INTO game (game_id, folder, title) VALUES ($1, 'golf', 'Golf')`, game)
	visit := `INSERT INTO play_visit (play_visit_id, game_id, build, audience, account_id, visited_on, active_seconds) VALUES ($1, $2, 'b', 'player', $3, $4, $5)`
	exec(visit, ids.New(), game, sam, at, 60)
	exec(visit, ids.New(), game, sam, old, 61)
	exec(visit, ids.New(), game, kit, at, 62)
	for i, when := range []time.Time{at.Add(-2 * time.Hour), old} {
		room := ids.New()
		exec(`INSERT INTO multiplayer_room (multiplayer_room_id, room_code, game_id, created_by_account_id, seats, expires_at, created_at) VALUES ($1, $2, $3, $4, 2, $5, $6)`,
			room, []string{"AAAAAAAA", "BBBBBBBB"}[i], game, sam, when.Add(time.Hour), when)
		seat := `INSERT INTO multiplayer_room_seat (multiplayer_room_seat_id, multiplayer_room_id, account_id, seat, asked_at, admitted_at, nickname) VALUES ($1, $2, $3, $4, $5, $5, $6)`
		exec(seat, ids.New(), room, sam, 0, when, "Sam Then")
		exec(seat, ids.New(), room, kit, 1, when, "Kit Then")
	}

	p, err := s.Person(ctx, sam, at.Add(-evidence.Window), at)
	if err != nil {
		t.Fatal(err)
	}
	if p.NicknameNow != "Sam Now" || p.Deleted || p.Joined.IsZero() || len(p.SignInWith) != 2 || len(p.SignIns) != 1 || len(p.Emails) != 1 || len(p.Visits) != 1 || len(p.Rooms) != 1 {
		t.Fatalf("Person = %+v", p)
	}
	if r := p.Rooms[0]; r.Game != "golf" || r.Name != "Sam Then" || r.Admitted == nil || len(r.Others) != 1 || r.Others[0] != (evidence.Other{Account: evidence.ID{UUID: kit}, Name: "Kit Then"}) {
		t.Errorf("room = %+v", r)
	}
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, not := range []string{"SECRET-HASH", "GOOGLE-SUBJECT", "PROVIDER-REF", "KIT-HASH", "kit@example.com", "kit_", "Kit Now"} {
		if strings.Contains(string(out), not) {
			t.Errorf("the copy has %q: %s", not, out)
		}
	}
	// Nothing for an account there isn't.
	if p, err := s.Person(ctx, ids.New(), old, at); err != nil || len(p.SignInWith) != 0 {
		t.Errorf("nobody = %+v, %v", p, err)
	}
}

// The daily job really deletes a hold when its year is up, whatever the settings say.
func TestTheJobDeletesAHoldAfterItsYear(t *testing.T) {
	d, s, person := open(t)
	ctx, boss := context.Background(), person("Boss")
	now := time.Now().UTC().Truncate(time.Microsecond)
	up := evidence.Hold{ID: ids.New(), Concern: ids.New(), TakenBy: boss, Taken: now.AddDate(-1, 0, -1), Expires: now.Add(-time.Hour), Last: evidence.Taken, Copy: []byte("x")}
	live := evidence.Hold{ID: ids.New(), Concern: ids.New(), TakenBy: boss, Taken: now, Expires: now.AddDate(1, 0, 0), Last: evidence.Taken, Copy: []byte("y")}
	for _, h := range []evidence.Hold{up, live} {
		if err := s.Add(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	people := account.New(accounts.New(s.Pool()), nil)
	people.Now = func() time.Time { return now }
	job := &tidy.Job{Pool: s.Pool(), Accounts: people, Tables: migrations.Tables, Collecting: func(context.Context) bool { return false }}
	if run, err := job.Run(ctx); err != nil || run.Counts["evidence_hold"] != 1 {
		t.Fatalf("the job: %+v, %v", run, err)
	}
	var left []ids.UUID
	rows, _ := d.Pool.Query(ctx, `SELECT evidence_hold_id FROM evidence_hold`)
	for rows.Next() {
		var id ids.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		left = append(left, id)
	}
	if len(left) != 1 || left[0] != live.ID {
		t.Errorf("left = %v", left)
	}
	history, err := s.History(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if steps := history[up.ID]; len(steps) != 2 || steps[1].Action != evidence.Expired {
		t.Errorf("history of the old one = %+v", steps)
	}
}
