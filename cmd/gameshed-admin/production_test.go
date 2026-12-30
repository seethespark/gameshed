package main

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"gameshed/internal/account"
	"gameshed/internal/messages"
	"gameshed/internal/setup"
)

func inFolder(t *testing.T, file, body string) {
	t.Helper()
	dir := t.TempDir()
	for name, b := range map[string]string{"go.mod": "module x\n", file: body} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	for _, n := range []string{"APP_ENV", "DATABASE_URL", "ENCRYPTION_KEY"} {
		t.Setenv(n, "") // so that it is put back afterwards
		os.Unsetenv(n)
	}
}

// Development and the live site are kept apart whichever way round they are muddled.
func TestTheTwoFilesAreKeptApart(t *testing.T) {
	const live, here = "DATABASE_URL=postgres://a:b@db.example.com/c\n", "DATABASE_URL=postgres://a:b@localhost:5434/c\n"
	for name, c := range map[string]struct {
		file, body string
		read       func() (setup.Env, error)
		want       error
	}{
		"development here":                 {".env", "APP_ENV=development\n" + here, setup.FromEnviron, nil},
		"development, the live database":   {".env", "APP_ENV=development\n" + live, setup.FromEnviron, setup.ErrNotLocal},
		"production":                       {".env.production", "APP_ENV=production\nENCRYPTION_KEY=k\n" + live, setup.ForProduction, nil},
		"production with no key":           {".env.production", "APP_ENV=production\n" + live, setup.ForProduction, setup.ErrNoProductionFile},
		"production that says development": {".env.production", "APP_ENV=development\nENCRYPTION_KEY=k\n" + live, setup.ForProduction, setup.ErrNoProductionFile},
		"production with only a .env":      {".env", "APP_ENV=production\nENCRYPTION_KEY=k\n" + live, setup.ForProduction, setup.ErrNoProductionFile},
	} {
		t.Run(name, func(t *testing.T) {
			inFolder(t, c.file, c.body)
			if _, err := c.read(); !errors.Is(err, c.want) {
				t.Errorf("%v, want %v", err, c.want)
			}
		})
	}
	t.Run("a variable already set", func(t *testing.T) {
		inFolder(t, ".env.production", "APP_ENV=production\nENCRYPTION_KEY=k\n"+live)
		t.Setenv("DATABASE_URL", "postgres://elsewhere/x")
		if _, err := setup.ForProduction(); !errors.Is(err, setup.ErrAlreadySet) {
			t.Error(err)
		}
	})
}

// The live database's login is no superuser. Everything must work for one that may only make roles.
func TestAnOrdinaryLoginCanDoIt(t *testing.T) {
	env, ctx := newEnv(t), context.Background()
	u, err := url.Parse(env.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	database := strings.TrimPrefix(u.Path, "/")
	login := database + "_login"
	admin, err := pgx.Connect(ctx, env.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	// The roles belong to the whole server and may be there already, so it is given what making them gives.
	exec(`DO $$ BEGIN
	   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '` + setup.Owner + `') THEN CREATE ROLE ` + setup.Owner + ` NOLOGIN; END IF;
	   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '` + setup.App + `') THEN CREATE ROLE ` + setup.App + ` NOLOGIN; END IF; END $$`)
	exec("CREATE ROLE " + login + " LOGIN PASSWORD 'x' CREATEROLE")
	exec("GRANT " + setup.Owner + ", " + setup.App + " TO " + login + " WITH ADMIN TRUE, INHERIT FALSE, SET FALSE")
	exec("ALTER DATABASE " + database + " OWNER TO " + login)
	t.Cleanup(func() {
		exec("REASSIGN OWNED BY " + login + " TO CURRENT_USER")
		exec("DROP OWNED BY " + login)
		exec("DROP ROLE " + login)
		admin.Close(ctx)
	})
	u.User = url.UserPassword(login, "x")
	env.DatabaseURL = u.String()
	for range 2 {
		if out, err := do(t, env, "migrate"); err != nil {
			t.Fatalf("migrate = %q, %v", out, err)
		}
	}
	env.Name = "production"
	if out, err := do(t, env, "collect", "status"); err != nil || strings.TrimSpace(out) != messages.Text("admin.not_collecting", nil) {
		t.Errorf("collect status = %q, %v", out, err)
	}
	if out, err := do(t, env, "set", "postmark_token"); err != nil {
		t.Errorf("set = %q, %v", out, err)
	}
	var out bytes.Buffer
	if err := run(ctx, env, strings.NewReader("nobody@example.com"), &out, "make-admin"); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("make-admin = %v", err)
	}
}

func TestSiteLogin(t *testing.T) {
	env, ctx := newEnv(t), context.Background()
	do(t, env, "migrate")
	// The role belongs to the whole server, which may be the one make db made: put its password back.
	t.Cleanup(func() {
		if c, err := pgx.Connect(ctx, env.DatabaseURL); err == nil {
			_, _ = c.Exec(ctx, "ALTER ROLE "+setup.App+" LOGIN PASSWORD 'gameshed'")
			c.Close(ctx)
		}
	})
	file := filepath.Join(t.TempDir(), "vercel")
	out, err := do(t, env, "site-login", file)
	if err != nil {
		t.Fatalf("site-login = %q, %v", out, err)
	}
	b, _ := os.ReadFile(file)
	_, rest, _ := strings.Cut(string(b), "DATABASE_URL=")
	address, _, _ := strings.Cut(rest, "\n")
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 || !strings.Contains(string(b), "ENCRYPTION_KEY="+env.EncryptionKey) || strings.Contains(out, address) {
		t.Errorf("the file, %v, or what was said, %q", info.Mode(), out)
	}
	c, err := pgx.Connect(ctx, address)
	if err != nil {
		t.Fatal("the new login doesn't work")
	}
	defer c.Close(ctx)
	var who string
	if err := c.QueryRow(ctx, `SELECT current_user FROM gameshed.setting LIMIT 1`).Scan(&who); err != nil || who != setup.App {
		t.Errorf("signed in as %q, %v", who, err)
	}
	if _, err := do(t, env, "site-login", file); !errors.Is(err, errFileExists) {
		t.Errorf("again = %v, want the file left alone", err)
	}
}
