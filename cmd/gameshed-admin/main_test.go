package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"gameshed/internal/code"
	"gameshed/internal/messages"
	"gameshed/internal/pgtest"
	"gameshed/internal/settings"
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
