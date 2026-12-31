package pg_test

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/actor"
	"gameshed/internal/evidence"
	"gameshed/internal/evidence/pg"
	"gameshed/internal/feedback"
	heard "gameshed/internal/feedback/pg"
	"gameshed/internal/ids"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/settings"
)

// canaries are recognisable details, put wherever something personal is kept.
var canaries = []string{"qzxthen", "Qzxnow", "qzx@example.com", "qzxroom", "qzxnote"}

type case_ struct {
	d            *pgtest.DB
	s            *pg.Store
	sam, concern ids.UUID
	service      *evidence.Service
}

// reported is a database with a player and a concern about them.
func reported(t *testing.T) case_ {
	t.Helper()
	d, s, person := open(t)
	ctx := context.Background()
	boss, sam := person("Boss"), person("Qzxnow")
	now := time.Now().UTC().Truncate(time.Microsecond)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO sign_in_method (sign_in_method_id, account_id, kind, email, email_verified_at, secret_hash) VALUES ($1, $2, 'password', 'qzx@example.com', now(), 'x')`, ids.New(), sam)
	exec(`INSERT INTO sign_in_event (account_id, kind, occurred_at) VALUES ($1, 'signed_in', $2)`, sam, now.Add(-time.Hour))
	exec(`INSERT INTO email_sent (account_id, template, sent_at) VALUES ($1, 'confirm', $2)`, sam, now.Add(-time.Hour))
	game, room := ids.New(), ids.New()
	exec(`INSERT INTO game (game_id, folder, title) VALUES ($1, 'golf', 'Golf')`, game)
	exec(`INSERT INTO multiplayer_room (multiplayer_room_id, room_code, game_id, created_by_account_id, seats, expires_at, created_at) VALUES ($1, 'QZXRQQQQ', $2, $3, 2, $4, $5)`,
		room, game, sam, now.Add(time.Hour), now.Add(-time.Hour))
	exec(`INSERT INTO multiplayer_room_seat (multiplayer_room_seat_id, multiplayer_room_id, account_id, seat, asked_at, admitted_at, nickname) VALUES ($1, $2, $3, 0, $4, $4, 'qzxroom')`,
		ids.New(), room, sam, now.Add(-time.Hour))
	concerns := heard.New(s.Pool())
	concern := ids.New()
	if err := concerns.Raise(ctx, feedback.Concern{ID: concern, By: sam, ByName: "qzxthen", Kind: feedback.BadName, At: now, Room: room, Game: "golf",
		Players: []feedback.Present{{Account: sam, Name: "qzxthen", Maker: true, Asked: now}}}); err != nil {
		t.Fatal(err)
	}
	if err := concerns.Resolve(ctx, concern, boss, now, "qzxnote"); err != nil {
		t.Fatal(err)
	}
	cipher, err := settings.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	return case_{d, s, sam, concern, &evidence.Service{Store: s, People: s, Concerns: concerns, Cipher: cipher, Now: time.Now}}
}

func (c case_) take(t *testing.T) ids.UUID {
	t.Helper()
	var boss ids.UUID
	if err := c.d.Pool.QueryRow(context.Background(), `SELECT account_id FROM account WHERE nickname = 'Boss'`).Scan(&boss); err != nil {
		t.Fatal(err)
	}
	id, err := c.service.Take(actor.With(context.Background(), boss), c.concern, boss, []ids.UUID{c.sam})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// dump is every row of a table, or of its log, as text.
func (c case_) dump(t *testing.T, schema, table string) []string {
	t.Helper()
	rows, _ := c.d.Pool.Query(context.Background(), `SELECT to_jsonb(r)::text FROM `+pgx.Identifier{schema, table}.Sanitize()+` AS r`)
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNothingIsInPlain(t *testing.T) {
	c := reported(t)
	ctx := context.Background()
	id := c.take(t)
	if _, err := c.service.Download(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := c.service.SetReference(ctx, id, "REF-1"); err != nil {
		t.Fatal(err)
	}
	logged := c.dump(t, c.d.Schema+"_log", "evidence_hold_log")
	if len(logged) != 3 {
		t.Fatalf("%d rows in the log", len(logged))
	}
	all := strings.ToLower(strings.Join(append(c.dump(t, c.d.Schema, "evidence_hold"), logged...), "\n"))
	for _, x := range append(canaries, c.sam.String()) {
		if strings.Contains(all, strings.ToLower(x)) {
			t.Errorf("%q is in plain in the hold or its log", x)
		}
	}
	for _, x := range []string{"ref-1", "copy_encrypted", "reference_number"} {
		if strings.Contains(strings.ToLower(strings.Join(logged, "\n")), x) {
			t.Errorf("the log has %q", x)
		}
	}
	// The row's own bytes, however they are written out.
	var sealed []byte
	if err := c.d.Pool.QueryRow(ctx, `SELECT copy_encrypted FROM evidence_hold`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	for _, x := range canaries {
		if strings.Contains(string(sealed), x) {
			t.Errorf("%q is in the stored copy", x)
		}
	}
	// And the copy does hold them, or finding nothing would prove nothing.
	plain, err := c.service.Download(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	var cp evidence.Copy
	if err := json.Unmarshal(plain, &cp); err != nil {
		t.Fatal(err)
	}
	for _, x := range canaries {
		if !strings.Contains(string(plain), x) {
			t.Errorf("the copy lacks %q: %s", x, plain)
		}
	}
	// A copy moved to another row can't be read there.
	other := c.take(t)
	if _, err := c.d.Pool.Exec(ctx, `UPDATE evidence_hold SET copy_encrypted = $2 WHERE evidence_hold_id = $1`, other, sealed); err != nil {
		t.Fatal(err)
	}
	if _, err := c.service.Download(ctx, other); err == nil {
		t.Error("a moved copy was read")
	}
}

var varying = regexp.MustCompile(`"txid": "\d+"|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|\d{4}-\d{2}-\d{2}T[0-9:.+]+`)

// Somebody in a copy can delete their account, and everything else is left exactly as it would
// have been with no copy.
func TestDeletingIsTheSameWithAndWithoutAHold(t *testing.T) {
	after := func(hold bool) map[string][]string {
		c := reported(t)
		ctx := context.Background()
		var id ids.UUID
		if hold {
			id = c.take(t)
		}
		people := account.New(accounts.New(c.s.Pool()), nil)
		people.Verify = func(string, string) (bool, error) { return true, nil }
		if err := people.Delete(actor.With(ctx, c.sam), c.sam, "password"); err != nil {
			t.Fatalf("with a hold %v: %v", hold, err)
		}
		out := map[string][]string{}
		for _, table := range migrations.Tables {
			if table.Name == "evidence_hold" {
				continue
			}
			schemas := map[string]string{c.d.Schema: table.Name}
			if table.Logged() {
				schemas[c.d.Schema+"_log"] = table.Name + "_log"
			}
			for schema, name := range schemas {
				rows := c.dump(t, schema, name)
				for i := range rows {
					rows[i] = varying.ReplaceAllString(rows[i], "-")
				}
				slices.Sort(rows)
				out[name] = rows
			}
		}
		if hold {
			plain, err := c.service.Download(ctx, id)
			if err != nil || !strings.Contains(string(plain), "qzx@example.com") {
				t.Errorf("the copy after deleting: %v %s", err, plain)
			}
		}
		return out
	}
	without, with := after(false), after(true)
	if len(without) < 40 {
		t.Fatalf("only %d tables looked at", len(without))
	}
	for name, rows := range without {
		if name == "schema_version" {
			continue
		}
		if !slices.Equal(rows, with[name]) {
			t.Errorf("%s differs:\n%v\n%v", name, rows, with[name])
		}
	}
}
