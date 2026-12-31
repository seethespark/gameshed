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

func hosted(name string) func() (setup.Env, error) {
	return func() (setup.Env, error) { return setup.ForHosted(name) }
}

// Development and the live site are kept apart whichever way round they are muddled.
func TestTheFilesAreKeptApart(t *testing.T) {
	const live, here = "DATABASE_URL=postgres://a:b@db.example.com/c\n", "DATABASE_URL=postgres://a:b@localhost:5434/c\n"
	for name, c := range map[string]struct {
		file, body string
		read       func() (setup.Env, error)
		want       error
	}{
		"development here":                 {".env", "APP_ENV=development\n" + here, setup.FromEnviron, nil},
		"development, the live database":   {".env", "APP_ENV=development\n" + live, setup.FromEnviron, setup.ErrNotLocal},
		"production":                       {".env.production", "APP_ENV=production\nENCRYPTION_KEY=k\n" + live, hosted("production"), nil},
		"production with no key":           {".env.production", "APP_ENV=production\n" + live, hosted("production"), setup.ErrNoLine},
		"production that says development": {".env.production", "APP_ENV=development\nENCRYPTION_KEY=k\n" + live, hosted("production"), setup.ErrWrongFile},
		"preview":                          {".env.preview", "APP_ENV=preview\nENCRYPTION_KEY=k\n" + live, hosted("preview"), nil},
		"preview that says production":     {".env.preview", "APP_ENV=production\nENCRYPTION_KEY=k\n" + live, hosted("preview"), setup.ErrWrongFile},
		"preview with a longer name":       {".env.preview", "APP_ENV=preview\nENCRYPTION_KEY=k\nDATABASE_URL_PREVIEW=postgres://a:b@db.example.com/c\n", hosted("preview"), setup.ErrMisnamed},
		"preview with an empty line":       {".env.preview", "APP_ENV=preview\nENCRYPTION_KEY=k\nDATABASE_URL=\n", hosted("preview"), setup.ErrNoLine},
		"production with only a .env":      {".env", "APP_ENV=production\nENCRYPTION_KEY=k\n" + live, hosted("production"), setup.ErrNoFile},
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
		if _, err := setup.ForHosted("production"); !errors.Is(err, setup.ErrAlreadySet) {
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
	   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '` + env.Owner() + `') THEN CREATE ROLE ` + env.Owner() + ` NOLOGIN; END IF;
	   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '` + env.App() + `') THEN CREATE ROLE ` + env.App() + ` NOLOGIN; END IF; END $$`)
	exec("CREATE ROLE " + login + " LOGIN PASSWORD 'x' CREATEROLE")
	exec("GRANT " + env.Owner() + ", " + env.App() + " TO " + login + " WITH ADMIN TRUE, INHERIT FALSE, SET FALSE")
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
			_, _ = c.Exec(ctx, "ALTER ROLE "+env.App()+" LOGIN PASSWORD 'gameshed'")
			c.Close(ctx)
		}
	})
	// Named as the documents name it, while running in website/: it lands beside the Makefile.
	top := t.TempDir()
	module := filepath.Join(top, "website")
	if err := os.Mkdir(module, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Makefile", "website/go.mod"} {
		if err := os.WriteFile(filepath.Join(top, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(module)
	file := filepath.Join(top, ".env.vercel-preview")
	out, err := do(t, env, "site-login", ".env.vercel-preview")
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
	if err := c.QueryRow(ctx, `SELECT current_user FROM gameshed.setting LIMIT 1`).Scan(&who); err != nil || who != env.App() {
		t.Errorf("signed in as %q, %v", who, err)
	}
	if _, err := do(t, env, "site-login", file); !errors.Is(err, errFileExists) {
		t.Errorf("again = %v, want the file left alone", err)
	}
}

// Preview and live may be two databases on one server, where roles are shared.
func TestAPreviewHasItsOwnRoles(t *testing.T) {
	env, ctx := newEnv(t), context.Background()
	env.Name = "preview"
	if out, err := do(t, env, "migrate"); err != nil {
		t.Fatalf("migrate = %q, %v", out, err)
	}
	live := env
	live.Name = "production"
	if live.App() == env.App() || live.Owner() == env.Owner() {
		t.Fatal("the roles are shared")
	}
	if _, err := do(t, live, "migrate"); !errors.Is(err, setup.ErrOtherEnvironment) {
		t.Errorf("setting up the preview's database as the live one: %v", err)
	}
	c, err := pgx.Connect(ctx, env.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	// The live role may be on the server already, or not.
	if _, err := c.Exec(ctx, `DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '`+live.App()+`') THEN CREATE ROLE `+live.App()+` NOLOGIN; END IF; END $$`); err != nil {
		t.Fatal(err)
	}
	var ours, theirs bool
	if err := c.QueryRow(ctx, `SELECT has_schema_privilege($1, 'gameshed', 'USAGE'), has_schema_privilege($2, 'gameshed', 'USAGE')`, env.App(), live.App()).Scan(&ours, &theirs); err != nil || !ours || theirs {
		t.Errorf("the preview's role may use it: %v; the live one may: %v; %v", ours, theirs, err)
	}
	if out, err := do(t, env, "collect", "status"); err != nil {
		t.Errorf("collect status = %q, %v", out, err)
	}
	out, err := do(t, env, "site-login", filepath.Join(t.TempDir(), "vercel"))
	if err != nil {
		t.Errorf("site-login = %q, %v", out, err)
	}
}

// A script asks for the public key each time it deploys, which mustn't change it.
func TestMultiplayerKeyIsMadeOnce(t *testing.T) {
	env := newEnv(t)
	do(t, env, "migrate")
	first, err := do(t, env, "multiplayer-key")
	if err != nil || len(strings.TrimSpace(first)) != 43 {
		t.Fatalf("multiplayer-key = %q, %v", first, err)
	}
	if again, _ := do(t, env, "multiplayer-key"); again != first {
		t.Error("the key changed")
	}
	all, _ := do(t, env, "multiplayer-keys")
	if now, _ := do(t, env, "multiplayer-key"); now == first || !strings.Contains(all, strings.TrimSpace(now)) {
		t.Error("multiplayer-keys didn't replace it")
	}
}

// The files are kept beside the Makefile, the program runs in website/, and a second copy there is
// passed over out loud.
func TestTheTopFoldersFileWins(t *testing.T) {
	top := t.TempDir()
	module := filepath.Join(top, "website")
	if err := os.Mkdir(module, 0o755); err != nil {
		t.Fatal(err)
	}
	const file = "APP_ENV=preview\nENCRYPTION_KEY=k\nDATABASE_URL=postgres://a:b@db.example.com/"
	for name, body := range map[string]string{
		"Makefile": "", "website/go.mod": "module x\n", ".env.preview": file + "top\n", "website/.env.preview": file + "module\n",
	} {
		if err := os.WriteFile(filepath.Join(top, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(module)
	for _, n := range []string{"APP_ENV", "DATABASE_URL", "ENCRYPTION_KEY"} {
		t.Setenv(n, "")
		os.Unsetenv(n)
	}
	said, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	was := os.Stderr
	os.Stderr = said
	env, err := setup.ForHosted("preview")
	os.Stderr = was
	if err != nil || !strings.HasSuffix(env.DatabaseURL, "/top") {
		t.Fatalf("%q, %v", env.DatabaseURL, err)
	}
	out, _ := os.ReadFile(said.Name())
	if !strings.Contains(string(out), filepath.Join("website", ".env.preview")) || strings.Contains(string(out), "postgres://") {
		t.Errorf("said %q", out)
	}
}
