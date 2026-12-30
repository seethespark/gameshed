package tidy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/db"
	"gameshed/internal/feedback"
	heard "gameshed/internal/feedback/pg"
	"gameshed/internal/ids"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/usage"
	played "gameshed/internal/usage/pg"
)

var ctx = context.Background()

type post []string

func (p *post) Send(_ context.Context, template, _ string, _ ids.UUID, _ string) error {
	*p = append(*p, template)
	return nil
}

type world struct {
	t           *testing.T
	owner       *pgxpool.Pool // for putting old things in
	job         *Job
	store       account.Store
	loud, quiet post
	collecting  bool
	now         time.Time
	schema      string
}

// newWorld runs the job as the site's own role, so it shows the rights are enough.
func newWorld(t *testing.T) *world {
	d := pgtest.New(t)
	pgtest.EnsureRoles(t, d, migrations.Tables)
	pool, err := db.Open(ctx, pgtest.URLAs(t, d, pgtest.Roles.App), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	w := &world{t: t, owner: d.Pool, store: accounts.New(pool), collecting: true, now: time.Now(), schema: d.Schema}
	people := account.New(w.store, &w.loud)
	people.Now = func() time.Time { return w.now }
	w.job = &Job{Pool: pool, Accounts: people, Tables: migrations.Tables, Quiet: &w.quiet,
		Collecting: func(context.Context) bool { return w.collecting }}
	return w
}

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.owner.Exec(ctx, q, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) count(table string) (n int) {
	w.t.Helper()
	if err := w.owner.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) run() Run {
	w.t.Helper()
	run, err := w.job.Run(ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	return run
}

// person is a confirmed account last used so many days ago.
func (w *world) person(email string, daysAgo int) ids.UUID {
	w.t.Helper()
	a := account.Account{ID: ids.New(), Nickname: "Moth", Active: true, LastUsedOn: w.now.AddDate(0, 0, -daysAgo)}
	at := w.now
	if err := w.store.Create(ctx, a, account.Method{ID: ids.New(), AccountID: a.ID, Email: email, SecretHash: "h", VerifiedAt: &at}); err != nil {
		w.t.Fatal(err)
	}
	if err := w.store.SetVerified(ctx, w.method(a.ID), at); err != nil {
		w.t.Fatal(err)
	}
	return a.ID
}

func (w *world) method(id ids.UUID) ids.UUID {
	w.t.Helper()
	m, err := w.store.MethodOf(ctx, id)
	if err != nil {
		w.t.Fatal(err)
	}
	return m.ID
}

// old puts in, for each rule, one row whose time is up and one whose time isn't.
func (w *world) old() {
	sam := w.person("sam@example.com", 0)
	method := w.method(sam)
	day := 24 * time.Hour
	for i, ago := range []time.Duration{-day, 100 * day} { // still good, then long gone
		n := byte(i + 1)
		hash := make([]byte, 32)
		hash[0] = n
		then := w.now.Add(-ago)
		w.exec(`INSERT INTO session (token_hash, account_id, created_at, last_seen_at, expires_at) VALUES ($1, $2, $3, $3, $4)`, hash, sam, then.Add(-2*day), then)
		w.exec(`INSERT INTO sign_in_token (token_hash, sign_in_method_id, purpose, expires_at) VALUES ($1, $2, 'verify', $3)`, hash, method, then)
		w.exec(`INSERT INTO sign_in_event (account_id, kind, occurred_at) VALUES ($1, 'signed_in', $2)`, sam, then)
		w.exec(`INSERT INTO attempt_count (bucket, attempts, window_ends_at) VALUES ($1, 1, $2)`, hash, then)
		w.exec(`INSERT INTO email_sent (account_id, template, sent_at) VALUES ($1, 'confirm_address', $2)`, sam, then)
		group := ids.New()
		w.exec(`INSERT INTO player_group (player_group_id, kind) VALUES ($1, 'family')`, group)
		w.exec(`INSERT INTO player_group_invitation (player_group_id, invited_by_account_id, token_hash, expires_at) VALUES ($1, $2, $3, $4)`, group, sam, hash, then)
		child := w.person("child"+string('a'+rune(i))+"@example.com", 0)
		w.exec(`INSERT INTO login_handover (token_hash, account_id, asked_by_account_id, email, created_at, expires_at) VALUES ($1, $2, $3, 'x@example.com', $4, $4)`, hash, child, sam, then)
		w.exec(`INSERT INTO tidy_run (tidy_run_id, started_at) VALUES ($1, $2)`, ids.New(), w.now.Add(-max(ago, time.Hour)*8))
	}
}

var timed = []string{"session", "sign_in_token", "sign_in_event", "attempt_count", "email_sent", "player_group_invitation", "login_handover", "tidy_run"}

func TestWhatHasHadItsTimeGoesAndNothingElse(t *testing.T) {
	w := newWorld(t)
	w.old()
	before := map[string]int{}
	for _, table := range timed {
		before[table] = w.count(table)
	}
	run := w.run()
	for _, table := range timed {
		if run.Counts[table] != 1 {
			t.Errorf("%s: deleted %d, want the one old row", table, run.Counts[table])
		}
		want := before[table] - 1
		if table == "tidy_run" {
			want++ // this run
		}
		if got := w.count(table); got != want {
			t.Errorf("%s has %d rows, want %d", table, got, want)
		}
	}
	if run.Finished == nil {
		t.Error("it didn't finish")
	}
	w.now = w.now.Add(time.Second)
	again := w.run()
	for _, table := range timed {
		if again.Counts[table] != 0 {
			t.Errorf("a second run deleted from %s", table)
		}
	}
	kept, err := Runs{w.job.Pool}.Recent(ctx, 5)
	if err != nil || len(kept) != 3 || kept[1].Counts["session"] != 1 || kept[1].Finished == nil {
		t.Errorf("Recent = %+v, %v", kept, err)
	}
}

// Old visits and errors go with the daily job, after the totals are kept, whether or not
// collecting is on.
func TestOldPlayGoesAndItsTotalsStay(t *testing.T) {
	w := newWorld(t)
	w.collecting = false
	counted := &usage.Service{Store: played.New(w.job.Pool), Now: func() time.Time { return w.now }}
	w.job.Usage = counted.Tidy
	game := ids.New()
	w.exec(`INSERT INTO game (game_id, folder, title) VALUES ($1, 'moth', 'Moth')`, game)
	old := usage.UKDay(w.now).AddDate(0, 0, -200)
	w.exec(`INSERT INTO play_visit (play_visit_id, game_id, build, audience, visited_on, active_seconds) VALUES ($1, $2, 'b', 'visitor', $3, 5)`, ids.New(), game, old)
	w.exec(`INSERT INTO client_error (client_error_id, fingerprint, message, position, browser_family, build, first_seen_at, last_seen_at)
		VALUES ($1, 'f', 'broke', 'moth:1:1', 'other', 'b', $2, $2)`, ids.New(), old)
	w.run()
	if w.count("play_visit") != 0 || w.count("client_error") != 0 {
		t.Error("what was old is still there")
	}
}

// Comments go after two years and the face stays. A concern goes two years after it is resolved,
// with who was there, and one nobody has resolved stays.
func TestOldCommentsAndConcernsGo(t *testing.T) {
	w := newWorld(t)
	w.collecting = false
	said := &feedback.Service{Store: heard.New(w.job.Pool), Now: func() time.Time { return w.now }}
	w.job.Feedback = said.Scrub
	sam := w.person("sam@example.com", 0)
	for _, years := range []int{3, 1} {
		at := w.now.AddDate(-years, 0, 0)
		w.exec(`INSERT INTO game_feedback (game_feedback_id, account_id, is_child, score, comment, page_path, build, given_at) VALUES ($1, $2, false, 4, 'words', '/', '', $3)`, ids.New(), sam, at)
		id := ids.New()
		w.exec(`INSERT INTO concern (concern_id, raised_by_account_id, raised_by_nickname, is_child, kind, raised_at, resolved_at, resolution_note) VALUES ($1, $2, 'Moth', false, 'bad_name', $3, $3, 'done')`, id, sam, at)
		w.exec(`INSERT INTO concern_player (concern_id, position, nickname, is_maker, asked_at) VALUES ($1, 0, 'Moth', true, $2)`, id, at)
	}
	w.exec(`INSERT INTO concern (concern_id, raised_by_account_id, raised_by_nickname, is_child, kind, raised_at) VALUES ($1, $2, 'Moth', false, 'bad_name', $3)`, ids.New(), sam, w.now.AddDate(-5, 0, 0))
	w.run()
	if w.count("concern") != 2 || w.count("concern_player") != 1 {
		t.Errorf("concerns %d, players %d", w.count("concern"), w.count("concern_player"))
	}
	if w.count("game_feedback") != 2 || w.count("game_feedback WHERE comment IS NOT NULL") != 1 || w.count("game_feedback WHERE score = 4") != 2 {
		t.Error("the old comment should go, and only it")
	}
}

func TestItWorksInBatchesAndCanBeStoppedHalfWay(t *testing.T) {
	w := newWorld(t)
	for range 7 {
		w.exec(`INSERT INTO sign_in_event (kind, occurred_at) VALUES ('signed_in', $1)`, w.now.AddDate(0, -6, 0))
	}
	w.job.budget = time.Nanosecond // no time at all
	if run := w.run(); run.Finished != nil || run.Counts["sign_in_event"] != 0 {
		t.Errorf("out of time: %+v", run)
	}
	w.job.budget, w.job.rows = 0, 2
	if run := w.run(); run.Finished == nil || run.Counts["sign_in_event"] != 7 || w.count("sign_in_event") != 0 {
		t.Errorf("in batches of two: %+v", run)
	}
}

func TestOneRunAtATime(t *testing.T) {
	w := newWorld(t)
	tx, err := w.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// The lock is the database's, so another test's run would hold it too: wait for them.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(lockKey)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.job.Run(ctx); !errors.Is(err, ErrBusy) {
		t.Errorf("while another runs: %v", err)
	}
	if w.count("tidy_run") != 0 {
		t.Error("a refused run was recorded")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	w.run()
}

func TestAccountsAreWarnedAndDeleted(t *testing.T) {
	for name, open := range map[string]bool{"open": true, "closed": false} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.collecting = open
			w.person("sam@example.com", 400)
			run := w.run()
			sent, want := w.loud, account.MailUnused
			if !open {
				sent, want = w.quiet, account.MailUnusedClosed
			}
			if run.Counts[Warned] != 1 || len(w.loud)+len(w.quiet) != 1 || len(sent) != 1 || sent[0] != want {
				t.Fatalf("counts %v, sent %v and quietly %v", run.Counts, w.loud, w.quiet)
			}
			w.now = w.now.Add(15 * 24 * time.Hour)
			if run := w.run(); run.Counts[Unused] != 1 || w.count("account WHERE deleted_at IS NULL") != 0 || w.count("deletion_warning") != 0 {
				t.Errorf("counts %v", run.Counts)
			}
		})
	}
}

// Old history goes, and the site's own role can't remove anything newer, by this or any other way.
func TestOldChangesGoAndNewOnesCannot(t *testing.T) {
	w := newWorld(t)
	sam := w.person("sam@example.com", 0)
	log := w.schema + "_log.account_log"
	w.exec(`INSERT INTO `+log+` (account_id, nickname, op, logged_at) VALUES ($1, 'ancient', 'U', now() - interval '2 years 1 day')`, sam)
	w.exec(`INSERT INTO `+log+` (account_id, nickname, op, logged_at) VALUES ($1, 'nearly', 'U', now() - interval '2 years' + interval '1 day')`, sam)
	all := w.count(log)
	pool := w.job.Pool
	if _, err := pool.Exec(ctx, `DELETE FROM `+log); db.SQLState(err) != "42501" {
		t.Errorf("deleting from the log directly = %v, want a refusal", err)
	}
	// However far the site's clock is moved, the database's own decides.
	w.now = w.now.AddDate(10, 0, 0)
	var n int
	if err := pool.QueryRow(ctx, `SELECT trim_log('account', 1000)`).Scan(&n); err != nil || n != 1 || w.count(log) != all-1 {
		t.Errorf("trim_log removed %d of %d (%v), want only the one over two years old", n, all, err)
	}
	if w.count(log+" WHERE nickname = 'ancient'") != 0 || w.count(log+" WHERE nickname = 'nearly'") != 1 {
		t.Error("the wrong row went")
	}
	for _, name := range []string{"log_exclusion", "account_log", "nothing", `account_log" WHERE true; --`} {
		if _, err := pool.Exec(ctx, `SELECT trim_log($1, 1000)`, name); err == nil {
			t.Errorf("trim_log(%q) was accepted", name)
		}
	}
}

// Every table says how long it is kept, so a new one can't be forgotten. And one that holds
// anything about a person can't be passed off as holding nothing.
func TestEveryTableHasARule(t *testing.T) {
	d := pgtest.New(t)
	personal := map[string]bool{}
	rows, err := d.Pool.Query(ctx, `SELECT DISTINCT table_name FROM information_schema.columns
		WHERE table_schema = $1 AND (column_name LIKE '%account_id' OR column_name IN ('email', 'username', 'nickname'))`, d.Schema)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		personal[name] = true
	}
	if len(personal) < 8 {
		t.Fatalf("only found %v", personal)
	}
	for _, table := range migrations.Tables {
		if (table.Gone == "") == (table.Kept == "") {
			t.Errorf("%s must say exactly one of when its rows go (Gone) and why the job needn't (Kept)", table.Name)
		}
		if personal[table.Name] && table.Kept == "nothing about a person" {
			t.Errorf("%s holds something about a person, and has no rule", table.Name)
		}
		if table.Gone != "" && !table.Deletable() {
			t.Errorf("%s has rows that go, but the site may not delete from it", table.Name)
		}
	}
}
