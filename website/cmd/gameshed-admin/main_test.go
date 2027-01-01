package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/actor"
	"gameshed/internal/admin"
	"gameshed/internal/audit"
	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/rbac"
	roles "gameshed/internal/rbac/pg"
	"gameshed/internal/rooms"
	"gameshed/internal/settings"
	settingspg "gameshed/internal/settings/pg"
	"gameshed/internal/setup"
)

// newEnv gives the test a database of its own, as the command always uses the real schema name.
func newEnv(t *testing.T) setup.Env {
	t.Helper()
	ctx, admin := context.Background(), pgtest.URL(t)
	b := make([]byte, 32)
	rand.Read(b)
	name := "gameshed_test_" + hex.EncodeToString(b[:6])
	exec := func(q string) {
		c, err := pgx.Connect(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close(ctx)
		if _, err := c.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE DATABASE " + name)
	t.Cleanup(func() { exec("DROP DATABASE " + name + " WITH (FORCE)") })
	u, err := url.Parse(admin)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return setup.Env{Name: "development", DatabaseURL: u.String(), EncryptionKey: base64.StdEncoding.EncodeToString(b)}
}

func do(t *testing.T, env setup.Env, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(context.Background(), env, strings.NewReader("  a-made-up-token-4c1d\n"), &out, args...)
	return out.String(), err
}

func TestMigrateAndCollect(t *testing.T) {
	env := newEnv(t)
	if out, err := do(t, env, "collect", "status"); err == nil {
		t.Errorf("status before setting up = %q; want an error", out)
	}
	out, err := do(t, env, "migrate")
	if err != nil || !strings.Contains(out, "0002_setting") {
		t.Fatalf("migrate = %q, %v", out, err)
	}
	if out, err := do(t, env, "migrate"); err != nil || strings.Contains(out, "0002_setting") {
		t.Fatalf("migrate again = %q, %v", out, err)
	}

	off, on := messages.Text("admin.not_collecting", nil), messages.Text("admin.collecting", nil)
	for _, step := range []struct{ do, want string }{{"status", off}, {"on", on}, {"status", on}, {"off", off}, {"status", off}} {
		if out, err := do(t, env, "collect", step.do); err != nil || strings.TrimSpace(out) != step.want {
			t.Errorf("collect %s = %q, %v; want %q", step.do, out, err, step.want)
		}
	}
	// Running migrate again, as every deployment does, never undoes a choice.
	do(t, env, "collect", "on")
	do(t, env, "migrate")
	if out, _ := do(t, env, "collect", "status"); strings.TrimSpace(out) != on {
		t.Errorf("migrate turned collecting off: %q", out)
	}
}

func TestSet(t *testing.T) {
	env := newEnv(t)
	do(t, env, "migrate")
	out, err := do(t, env, "set", "postmark_token")
	if err != nil || !strings.Contains(out, "4c1d") || strings.Contains(out, "made-up") {
		t.Errorf("set = %q, %v; want only the ending shown", out, err)
	}
	if _, err := do(t, env, "set", "nonsense"); !errors.Is(err, settings.ErrUnknownKey) {
		t.Errorf("an unknown setting = %v", err)
	}
	if _, err := do(t, env, "set", "collect_data"); !errors.Is(err, errUsage) {
		t.Errorf("collect_data went round its own checks: %v", err)
	}
}

// The public key that is printed must be the pair of the one that is kept.
func TestMultiplayerKeys(t *testing.T) {
	env := newEnv(t)
	do(t, env, "migrate")
	out, err := do(t, env, "multiplayer-keys")
	if err != nil {
		t.Fatal(err)
	}
	pool, live, err := env.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := live.Set(t.Context(), rooms.KeyAddress, "wss://play.example/v1"); err != nil {
		t.Fatal(err)
	}
	snap, err := live.Snapshot(t.Context())
	s, ok := rooms.FromSettings(snap)
	if err != nil || !ok {
		t.Fatalf("no key was kept: %v", err)
	}
	public := base64.RawURLEncoding.EncodeToString(s.Key.Public().(ed25519.PublicKey))
	if !strings.Contains(out, public) || strings.Contains(out, base64.RawURLEncoding.EncodeToString(s.Key.Seed())) {
		t.Errorf("printed %q; want the public key alone", out)
	}
}

// The whole way in for the first administrator, short of the browser.
func TestMakeAdmin(t *testing.T) {
	env, ctx := newEnv(t), context.Background()
	do(t, env, "migrate")
	makeAdmin := func(address string) (string, error) {
		var out bytes.Buffer
		err := run(ctx, env, strings.NewReader(address+"\n"), &out, "make-admin")
		return out.String(), err
	}
	if _, err := makeAdmin("sam@example.com"); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("somebody who hasn't joined = %v", err)
	}
	pool, _, err := env.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	people, now := accounts.New(pool), time.Now()
	sam := account.Account{ID: ids.New(), Nickname: "Sam", Active: true, LastUsedOn: now}
	m := account.Method{ID: ids.New(), AccountID: sam.ID, Email: "sam@example.com", SecretHash: "hash"}
	if err := people.Create(ctx, sam, m); err != nil {
		t.Fatal(err)
	}
	if _, err := makeAdmin("sam@example.com"); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("somebody who hasn't confirmed their address = %v", err)
	}
	if err := people.SetVerified(ctx, m.ID, now); err != nil {
		t.Fatal(err)
	}
	out, err := makeAdmin(" Sam@Example.com ")
	if err != nil || !regexp.MustCompile(`(?m)^    [a-z2-7]{4}(-[a-z2-7]{4}){3}$`).MatchString(out) {
		t.Errorf("make-admin = %q, %v", out, err)
	}
	may, err := rbac.NewService(admin.Roles(), roles.New(pool)).Permissions(ctx, sam.ID)
	if err != nil || len(may) != len(admin.Roles().Declared()) {
		t.Errorf("permissions = %v, %v", may, err)
	}
	if err := people.SetActive(ctx, sam.ID, false); !errors.Is(err, account.ErrLastAdmin) {
		t.Errorf("stopping the only administrator = %v", err)
	}
	if err := people.Erase(ctx, sam.ID, now); !errors.Is(err, account.ErrLastAdmin) {
		t.Errorf("deleting the only administrator = %v", err)
	}
	changes, err := audit.Log{Pool: pool, Tables: migrations.Tables}.Recent(ctx, false, ids.UUID{}, 10)
	if err != nil || len(changes) != 10 || changes[0].Table != "account_role" || changes[0].Name != "Sam" || changes[0].By != nil {
		t.Errorf("the log = %+v, %v", changes, err)
	}
	// What an administrator does is there. What a player does to somebody, such as a parent, isn't.
	moth := account.Account{ID: ids.New(), Nickname: "Moth", Active: true, LastUsedOn: now}
	if err := people.Create(ctx, moth, account.Method{ID: ids.New(), AccountID: moth.ID, Email: "moth@example.com", SecretHash: "hash"}); err != nil {
		t.Fatal(err)
	}
	for by, want := range map[ids.UUID]bool{sam.ID: true, moth.ID: false} {
		about := moth.ID
		if by == moth.ID {
			about = sam.ID
		}
		if err := people.SetNickname(actor.With(ctx, by), about, "Renamed"); err != nil {
			t.Fatal(err)
		}
		last, err := audit.Log{Pool: pool, Tables: migrations.Tables}.Recent(ctx, false, ids.UUID{}, 1)
		if err != nil || (last[0].By != nil && *last[0].By == by) != want {
			t.Errorf("a change by an administrator %v: %+v, %v", want, last, err)
		}
	}
	older, err := audit.Log{Pool: pool, Tables: migrations.Tables}.Recent(ctx, true, changes[9].ID, 5)
	if err != nil || len(older) != 5 || older[0].At.After(changes[9].At) {
		t.Errorf("older changes = %+v, %v", older, err)
	}
}

func TestProductionCannotTurnCollectingOnYet(t *testing.T) {
	if _, err := do(t, setup.Env{Name: "production"}, "collect", "on"); !errors.Is(err, errNotReady) {
		t.Errorf("err = %v", err)
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"collect"}, {"nonsense"}, {"migrate", "now"}} {
		if _, err := do(t, setup.Env{}, args...); !errors.Is(err, errUsage) {
			t.Errorf("%v = %v", args, err)
		}
	}
	for _, c := range code.Registered() {
		if strings.HasPrefix(c, "admin.") && !messages.Has(c) {
			t.Errorf("no words for %s", c)
		}
	}
}

// tidy does the daily deleting by hand, and works while collecting is off.
func TestTidy(t *testing.T) {
	env := newEnv(t)
	if _, err := do(t, env, "migrate"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	c, err := pgx.Connect(ctx, env.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	if _, err := c.Exec(ctx, `INSERT INTO gameshed.sign_in_event (kind, occurred_at) VALUES ('signed_in', now() - interval '91 days')`); err != nil {
		t.Fatal(err)
	}
	out, err := do(t, env, "tidy")
	want := messages.Text("admin.tidied", map[string]string{"what": "sign_in_event", "count": "1"})
	if err != nil || !strings.Contains(out, want) || !strings.Contains(out, messages.Text("admin.tidy_done", nil)) {
		t.Errorf("tidy = %q, %v", out, err)
	}
}

// The secret stays the same, so running deploy.sh again doesn't stop the timer that has it.
func TestTidySecret(t *testing.T) {
	env := newEnv(t)
	do(t, env, "migrate")
	first, err := do(t, env, "tidy-secret")
	if err != nil || len(strings.TrimSpace(first)) < 32 {
		t.Fatalf("printed %d characters, %v", len(first), err)
	}
	if again, err := do(t, env, "tidy-secret"); err != nil || again != first {
		t.Errorf("another secret the second time, %v", err)
	}
}

// A database as the code before GS48 left it is bound without anybody typing a value again.
func TestBindSettings(t *testing.T) {
	env, ctx := newEnv(t), context.Background()
	if _, err := do(t, env, "migrate"); err != nil {
		t.Fatal(err)
	}
	c, err := env.Cipher()
	if err != nil {
		t.Fatal(err)
	}
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := settingspg.New(pool)
	// As the old code saved them: every value with nothing to say whose it is.
	n, err := store.Rewrite(ctx, func(r settings.Row) ([]byte, error) {
		v, err := c.DecryptFor(settings.Bound(r.Key), r.Value)
		if err != nil {
			return nil, err
		}
		if r.Key == "site_address" {
			v = "https://gameshed.example"
		}
		return c.Encrypt(v)
	})
	if err != nil || n == 0 {
		t.Fatalf("rewritten %d, %v", n, err)
	}
	out, err := do(t, env, "bind-settings")
	if want := messages.Text("admin.settings_bound", map[string]string{"count": strconv.Itoa(n)}); err != nil || strings.TrimSpace(out) != want {
		t.Fatalf("bind-settings = %q, %v, want %q", out, err, want)
	}
	rows, err := store.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if _, err := c.DecryptFor(settings.Bound(r.Key), r.Value); err != nil {
			t.Errorf("%s isn't bound: %v", r.Key, err)
		}
	}
	if s, err := live.Snapshot(ctx); err != nil || s.String("site_address") != "https://gameshed.example" {
		t.Errorf("site_address = %q, %v", s.String("site_address"), err)
	}
}
