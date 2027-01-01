package pg_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/ids"
	"gameshed/internal/insights"
	"gameshed/internal/insights/pg"
	"gameshed/internal/insights/storetest"
	"gameshed/internal/limit"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	rooms "gameshed/internal/rooms/pg"
	"gameshed/internal/tidy"
	"gameshed/internal/usage"
)

var ctx = context.Background()

// open makes a database, and a store running with only the site's own rights.
func open(t *testing.T) (*pgtest.DB, *pg.Store, *pgxpool.Pool) {
	d := pgtest.New(t)
	pgtest.EnsureRoles(t, d, migrations.Tables)
	app, err := pgxpool.New(ctx, pgtest.URLAs(t, d, pgtest.Roles.App))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	return d, pg.New(app), app
}

func person(t *testing.T, d *pgtest.DB, name string) ids.UUID {
	t.Helper()
	id := ids.New()
	if _, err := d.Pool.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, $2, tier_id FROM tier WHERE name = 'free'`, id, name); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (insights.Store, func(string) ids.UUID) {
		d, s, _ := open(t)
		return s, func(name string) ids.UUID { return person(t, d, name) }
	})
}

// Every one of these is something that could point to a person. Each goes into the database, and
// none may come out. They all hold "qzx", which nothing of ours does.
const (
	email   = "qzx.person@example.com"
	code    = "QZXQZXQZ"
	words   = "Qzxandra Qzxwell of 12 Qzx Lane, Qzxton QZ1 2XQ, 07700 900123"
	comment = "I am Qzxandra and I love this game. Email " + email + ", ring 07700 900123, 12 Qzx Lane, room " + code + ", qzxfriend is fun"
)

// seed puts recognisable details into every table, with enough people that figures are shown.
func seed(t *testing.T, d *pgtest.DB) []ids.UUID {
	t.Helper()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	var people []ids.UUID
	for i := range 6 {
		people = append(people, person(t, d, "Qzxnick"+string(rune('a'+i))))
	}
	hash := func(s string, i int) []byte {
		b := make([]byte, 32)
		copy(b, s+string(rune('a'+i)))
		return b
	}
	monday := usage.Start(usage.Week, usage.UKDay(time.Now()))
	lastWeek := monday.AddDate(0, 0, -5).Add(12 * time.Hour)
	yesterday := time.Now().Add(-24 * time.Hour)

	exec(`INSERT INTO game (folder, title) VALUES ('moth', $1)`, words)
	exec(`INSERT INTO setting (setting_key, value_encrypted, value_ending, is_secret) VALUES ('qzx_setting', $1, 'qzxq', true)`, []byte(words))
	exec(`INSERT INTO tier (name, position) VALUES ('qzxtier', 99)`)
	exec(`INSERT INTO permission (permission_code) VALUES ('qzx.read') ON CONFLICT DO NOTHING`)
	role := ids.New()
	exec(`INSERT INTO role (role_id, name) VALUES ($1, 'Qzx role')`, role)
	exec(`INSERT INTO role_permission (role_id, permission_code) VALUES ($1, 'qzx.read')`, role)
	exec(`INSERT INTO gate (gate_key) VALUES ('feature.qzxgate')`)
	staff := ids.New()
	exec(`INSERT INTO player_group (player_group_id, kind, name) VALUES ($1, 'staff', 'Qzx staff')`, staff)
	exec(`INSERT INTO gate_group_grant (gate_id, player_group_id) SELECT gate_id, $1 FROM gate`, staff)

	for i, p := range people {
		child := person(t, d, "Qzxkid"+string(rune('a'+i)))
		method := ids.New()
		exec(`INSERT INTO sign_in_method (sign_in_method_id, account_id, kind, email, secret_hash) VALUES ($1, $2, 'password', $3, 'qzxhash')`,
			method, p, string(rune('a'+i))+email)
		exec(`INSERT INTO session (token_hash, account_id, expires_at) VALUES ($1, $2, now() + interval '90 days')`, hash("qzxs", i), p)
		exec(`INSERT INTO sign_in_token (token_hash, sign_in_method_id, purpose, expires_at) VALUES ($1, $2, 'verify', now())`, hash("qzxt", i), method)
		for _, kind := range []string{"joined", "signed_in", "qzx_kind"} {
			exec(`INSERT INTO sign_in_event (account_id, kind, occurred_at) VALUES ($1, $2, $3)`, p, kind, yesterday)
		}
		exec(`INSERT INTO attempt_count (bucket, attempts, window_ends_at) VALUES ($1, 1, now())`, hash("qzxa", i))
		exec(`INSERT INTO email_sent (account_id, template, provider_reference) VALUES ($1, 'qzx_template', $2)`, p, email)
		exec(`INSERT INTO guardianship (guardian_account_id, child_account_id, responsibility_confirmed_at) VALUES ($1, $2, now())`, p, child)
		family := ids.New()
		exec(`INSERT INTO player_group (player_group_id, kind, created_at) VALUES ($1, 'family', $2)`, family, yesterday)
		exec(`INSERT INTO player_group_membership (player_group_id, account_id, role) VALUES ($1, $2, 'owner')`, family, p)
		exec(`INSERT INTO player_group_invitation (player_group_id, invited_by_account_id, token_hash, expires_at) VALUES ($1, $2, $3, now())`, family, p, hash("qzxi", i))
		exec(`INSERT INTO account_role (account_id, role_id) VALUES ($1, $2)`, p, role)
		exec(`INSERT INTO passkey (passkey_id, account_id, label, credential_id, public_key) VALUES ($1, $2, 'Qzx phone', $3, $3)`, ids.New(), p, hash("qzxc", i))
		exec(`INSERT INTO recovery_code (account_id, code_hash) VALUES ($1, $2)`, p, hash("qzxr", i))
		exec(`INSERT INTO gate_account_exception (gate_id, account_id, is_allowed) SELECT gate_id, $1, true FROM gate`, p)
		exec(`INSERT INTO deletion_warning (account_id, sent_at) VALUES ($1, now())`, p)
		exec(`INSERT INTO game_vote (account_id, game_id) SELECT $1, game_id FROM game WHERE folder = 'moth'`, p)
		exec(`INSERT INTO login_handover (token_hash, account_id, asked_by_account_id, email, created_at, expires_at) VALUES ($1, $2, $3, $4, now(), now())`,
			hash("qzxh", i), child, p, email)
		room := ids.New()
		exec(`INSERT INTO multiplayer_room (multiplayer_room_id, room_code, game_id, created_by_account_id, seats, expires_at, finished_at, created_at)
			SELECT $1, $2, game_id, $3, 2, now() + interval '1 day', $4, $4 FROM game`, room, code[:7]+string(rune('A'+i)), p, yesterday)
		exec(`INSERT INTO multiplayer_room_seat (multiplayer_room_seat_id, multiplayer_room_id, account_id, nickname, asked_at) VALUES ($1, $2, $3, 'Qzxnick', now())`, ids.New(), room, p)
		exec(`INSERT INTO room_invitation (multiplayer_room_id, account_id, expires_at) VALUES ($1, $2, now())`, room, p)
		exec(`INSERT INTO play_visit (play_visit_id, game_id, build, audience, account_id, visited_on, ready_milliseconds)
			SELECT $1, game_id, 'qzxbuild', 'player', $2, $3, 100 FROM game`, ids.New(), p, usage.UKDay(yesterday))
		exec(`INSERT INTO game_feedback (game_feedback_id, account_id, is_child, game_id, score, comment, page_path, build, given_at)
			SELECT $1, $2, false, game_id, 4, $3, '/qzx/', 'abc123', $4 FROM game`, ids.New(), p, comment, lastWeek)
		exec(`INSERT INTO game_feedback (game_feedback_id, account_id, is_child, score, page_path, build, given_at)
			VALUES ($1, $2, true, 5, '/', 'qzxbuild', $3)`, ids.New(), p, lastWeek)
		concern := ids.New()
		exec(`INSERT INTO concern (concern_id, raised_by_account_id, raised_by_nickname, is_child, kind, raised_at, resolved_at, resolved_by_account_id, resolution_note, game_id, room_made_at)
			SELECT $1, $2, 'Qzxnick', true, 'bad_name', $3, $3, $2, $4, game_id, now() FROM game`, concern, p, yesterday, words)
		exec(`INSERT INTO concern_player (concern_id, position, account_id, nickname, is_maker, asked_at) VALUES ($1, 0, $2, 'Qzxnick', true, now())`, concern, p)
		exec(`INSERT INTO client_error (fingerprint, game_id, message, position, browser_family, build, occurrence_count, first_seen_at, last_seen_at)
			SELECT $1, game_id, $2, $3, 'qzxbrowser', 'qzxbuild', 9, now(), now() FROM game`,
			"abc"+string(rune('a'+i)), "TypeError: "+words, []string{"index.html:1:1", "qzx:1", words, "internal/qzx qzx.go:1", "../qzx.go:1", ""}[i])
	}
	exec(`INSERT INTO client_error (fingerprint, message, position, browser_family, build, occurrence_count, first_seen_at, last_seen_at)
		VALUES ($1, $2, '', 'server', '', 9, now(), now())`, "fff0", words)
	exec(`INSERT INTO game_usage (game_id, period, period_start, audience, visit_count) SELECT game_id, 'day', current_date, 'all', 6 FROM game`)
	exec(`INSERT INTO tidy_run (tidy_run_id, started_at, finished_at, counts) VALUES ($1, now(), now(), '{"accounts_unused": 1, "qzx": 2, "warnings_failed": 6}')`, ids.New())
	low, high := people[0], people[1]
	if high.String() < low.String() {
		low, high = high, low
	}
	exec(`INSERT INTO friendship (friendship_id, lower_account_id, higher_account_id, became_by) VALUES ($1, $2, $3, 'link')`, ids.New(), low, high)
	exec(`INSERT INTO friend_link (friend_link_id, account_id, code_hash, expires_at) VALUES ($1, $2, $3, now() + interval '7 days')`, ids.New(), people[0], hash("qzxf", 0))
	exec(`INSERT INTO friend_refusal (friend_refusal_id, account_id, refused_account_id) VALUES ($1, $2, $3)`, ids.New(), people[2], people[3])
	exec(`INSERT INTO event_count (event_name, counted_on, occurrence_count) VALUES ('friends_made_game', $1, 8)`, usage.UKDay(yesterday))
	exec(`INSERT INTO event_count (event_name, counted_on, occurrence_count) VALUES ('invitations_sent', $1, 9)`, usage.UKDay(yesterday))
	exec(`INSERT INTO evidence_hold (evidence_hold_id, concern_id, taken_by_account_id, taken_at, expires_at, reference_number, last_action, copy_encrypted)
		VALUES ($1, $1, $2, now(), now() + interval '1 year', 'qzx-reference', 'taken', $3)`, ids.New(), people[0], []byte(words))
	exec(`INSERT INTO kept_out_identity (identity_hash, address_hash) VALUES ($1, $1)`, hash("qzxk", 0))
	exec(`INSERT INTO deployment (build, first_seen_at) VALUES ('0123456789ab', now())`)
	exec(`INSERT INTO event_count (event_name, counted_on, occurrence_count) VALUES ('rooms_reconnected', $1, 7)`, usage.UKDay(yesterday))
	return people
}

var uuid = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-`)

func TestNothingAboutAPersonComesOut(t *testing.T) {
	d, s, app := open(t)
	people := seed(t, d)
	tokens := &insights.Tokens{Store: s, Now: time.Now}
	token, err := tokens.Make(ctx, "agent.claude.sonnet", people[0])
	if err != nil {
		t.Fatal(err)
	}
	api := &insights.API{Store: s, Source: s, Runs: tidy.Runs{Pool: app}, Now: time.Now, Build: "0123456789ab",
		Limits: &limit.Limiter{Counter: limit.PG{Pool: app}, Key: []byte("k"), Now: time.Now},
		From:   func(*http.Request) string { return "192.0.2.1" }}

	// Something that must be there, or finding nothing would prove nothing.
	shows := map[string][]string{
		"events": {`"event":"joined","since":`, `"count":6`, `"event":"rooms_made"`, `"event":"rooms_reconnected"`, `"count":7`, `"event":"friends_made_game"`, `"event":"invitations_sent"`,
			`"event":"concern_raised"`, `"event":"family_made"`, `"game":"moth"`, `"visits":6`, `"median_ready_ms":100`},
		"feedback": {`"page":"moth"`, `"ratings":6`, `love this game`, `"page":"shed"`},
		"errors":   {`"route":"/moth/"`, `"kind":"TypeError"`, `"position":"index.html:1:1"`, `"route":"server"`},
		"jobs":     {`"overdue":false`, `"warning_failures":6`},
		"deploys":  {`"build":"0123456789ab"`, `"first_seen_at"`},
	}
	for name, want := range shows {
		r := httptest.NewRequest("GET", "/insights/v1/"+name, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", name, w.Code, body)
		}
		for _, x := range want {
			if !strings.Contains(body, x) {
				t.Errorf("%s doesn't hold %s: %s", name, x, body)
			}
		}
		lower := strings.ToLower(body)
		for _, x := range []string{"qzx", "@", "07700", "900123", "accounts_unused", "bad_name", "account_id", "nickname", strings.ToLower(token)} {
			if strings.Contains(lower, x) {
				t.Errorf("%s holds %q: %s", name, x, body)
			}
		}
		if uuid.MatchString(body) {
			t.Errorf("%s holds an id: %s", name, body)
		}
		if !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s isn't JSON", name)
		}
		if testing.Verbose() {
			t.Logf("%s: %s", name, body)
		}
	}

	// A new table must be put in the seed, so that this goes on meaning something.
	for _, table := range migrations.Tables {
		var rows int
		if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM `+pgx.Identifier{table.Name}.Sanitize()).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if rows == 0 {
			t.Errorf("nothing is put in %s", table.Name)
		}
	}
}

// The change log must not hold what a token is checked against.
func TestTheHashIsNotLogged(t *testing.T) {
	d, s, _ := open(t)
	if _, err := (&insights.Tokens{Store: s, Now: time.Now}).Make(ctx, "agent.claude.sonnet", person(t, d, "Sam")); err != nil {
		t.Fatal(err)
	}
	var columns int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema = $1 AND column_name = 'token_hash' AND table_name = 'insights_token_log'`,
		d.Schema+"_log").Scan(&columns); err != nil || columns != 0 {
		t.Errorf("columns = %d, %v", columns, err)
	}
}

func TestComingBackIsCountedByTheDay(t *testing.T) {
	d, s, app := open(t)
	day := usage.UKDay(time.Now())
	for range 2 {
		if err := rooms.New(app).CameBack(ctx, day); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Events(ctx, day, day.AddDate(0, 0, 1))
	if err != nil || len(got) != 1 || got[0].Event != "rooms_reconnected" || got[0].Count != 2 {
		t.Fatalf("Events = %+v, %v", got, err)
	}
	var fine int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM event_count WHERE created_at <> date_trunc('day', created_at, 'Europe/London')
		OR updated_at <> date_trunc('day', updated_at, 'Europe/London')`).Scan(&fine); err != nil || fine != 0 {
		t.Errorf("%d say when in the day, %v", fine, err)
	}
}
