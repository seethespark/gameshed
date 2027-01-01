// Command gameshed-admin does what can't be done from the site, with deployment credentials.
//
//	go -C website run ./cmd/gameshed-admin migrate          # set up or update the database
//	go -C website run ./cmd/gameshed-admin collect status   # is anything about people collected?
//	go -C website run ./cmd/gameshed-admin collect on|off
//	go -C website run ./cmd/gameshed-admin set postmark_token   # asks for the value
//	go -C website run ./cmd/gameshed-admin site-login .env.vercel   # a new password for the site's own login
//	go -C website run ./cmd/gameshed-admin make-admin           # asks for the address they sign in with
//	go -C website run ./cmd/gameshed-admin multiplayer-keys     # new keys for the multiplayer service
//	go -C website run ./cmd/gameshed-admin multiplayer-key      # just the public one, made if there is none
//	go -C website run ./cmd/gameshed-admin tidy-secret          # what the daily timer sends to start that, made if there is none
//	go -C website run ./cmd/gameshed-admin tidy                 # delete what has had its time (specs/deletion.md)
//	go -C website run ./cmd/gameshed-admin bind-settings        # bind older stored settings to their names
//
// With -production or -preview first, it reads .env.production or .env.preview and nothing else.
// Those files, and a relative name given to site-login, are in the top folder, beside the Makefile.
//
// migrate needs a DATABASE_URL that may create roles and schemas. The site itself runs as
// gameshed_app, which may not.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/term"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/admin"
	"gameshed/internal/code"
	"gameshed/internal/collect"
	"gameshed/internal/db"
	dotenv "gameshed/internal/env"
	"gameshed/internal/feedback"
	heard "gameshed/internal/feedback/pg"
	"gameshed/internal/ids"
	"gameshed/internal/mail"
	"gameshed/internal/messages"
	"gameshed/internal/migrations"
	"gameshed/internal/passkey"
	passkeys "gameshed/internal/passkey/pg"
	"gameshed/internal/rbac"
	roles "gameshed/internal/rbac/pg"
	"gameshed/internal/rooms"
	"gameshed/internal/settings"
	"gameshed/internal/setup"
	"gameshed/internal/tidy"
	"gameshed/internal/usage"
	played "gameshed/internal/usage/pg"
)

var (
	errUsage = code.New("admin.usage")
	// errNotReady stops collecting for real while the live privacy page still says we don't. It
	// goes when GS4 is signed off and GS6 adds the page that says what is collected.
	errNotReady = code.New("admin.collect_not_ready")
	errManifest = code.New("admin.manifest")
	errBusy     = code.New("admin.tidy_busy")
	// errFileExists protects a password that may be in use.
	errFileExists = code.New("admin.file_exists")
)

func main() {
	args, from := os.Args[1:], setup.FromEnviron
	if len(args) > 0 && (args[0] == "-production" || args[0] == "-preview") {
		name := args[0][1:]
		args, from = args[1:], func() (setup.Env, error) { return setup.ForHosted(name) }
	}
	env, err := from()
	if err == nil {
		err = run(context.Background(), env, os.Stdin, os.Stdout, args...)
	}
	if err != nil {
		var coded *code.Error
		if !errors.As(err, &coded) {
			fmt.Fprintln(os.Stderr, err) // for whoever holds the credentials: the database's own words
		} else {
			fmt.Fprintln(os.Stderr, messages.ForError(err))
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, env setup.Env, in io.Reader, out io.Writer, args ...string) error {
	say := func(id string, kv ...string) {
		p := map[string]string{}
		for i := 0; i+1 < len(kv); i += 2 {
			p[kv[i]] = kv[i+1]
		}
		fmt.Fprintln(out, messages.Text(id, p))
	}
	switch {
	case len(args) == 1 && args[0] == "migrate":
		return migrate(ctx, env, say)
	case len(args) == 2 && args[0] == "collect":
		return setCollect(ctx, env, args[1], say)
	case len(args) == 1 && args[0] == "tidy":
		return tidyUp(ctx, env, say)
	case len(args) == 1 && args[0] == "bind-settings":
		return bindSettings(ctx, env, say)
	case len(args) == 1 && args[0] == "tidy-secret":
		return tidySecret(ctx, env, out)
	case len(args) == 1 && args[0] == "multiplayer-keys":
		return multiplayerKeys(ctx, env, say)
	case len(args) == 1 && args[0] == "multiplayer-key":
		return multiplayerKey(ctx, env, out)
	case len(args) == 2 && args[0] == "site-login":
		return siteLogin(ctx, env, dotenv.Place(args[1]), say)
	case len(args) == 1 && args[0] == "make-admin":
		return makeAdmin(ctx, env, in, say)
	case len(args) == 2 && args[0] == "set" && args[1] != collect.Key: // that one has its own checks
		return set(ctx, env, args[1], in, say)
	}
	return errUsage
}

// Every command but migrate and site-login acts as the site's own role, so none can do what the site
// may not.
func setCollect(ctx context.Context, env setup.Env, to string, say func(string, ...string)) error {
	if to == "on" && env.Production() {
		return errNotReady
	}
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		return err
	}
	defer pool.Close()
	switch to {
	case "on":
		if err := env.Ready(ctx, pool); err != nil {
			return err
		}
		_, err = live.Set(ctx, collect.Key, "true")
	case "off":
		_, err = live.Set(ctx, collect.Key, "false")
	case "status":
		_, err = live.Snapshot(ctx) // "off" must mean off, not "couldn't tell"
	default:
		return errUsage
	}
	if err != nil {
		return err
	}
	if collect.NewGate(live, func(ctx context.Context) error { return env.Ready(ctx, pool) }).Allowed(ctx) {
		say("admin.collecting")
	} else {
		say("admin.not_collecting")
	}
	return nil
}

// set changes any other setting. The value is typed or piped in, never an argument: those are kept
// in the shell's history and shown to everyone on the machine.
func set(ctx context.Context, env setup.Env, key string, in io.Reader, say func(string, ...string)) error {
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		return err
	}
	defer pool.Close()
	if _, ok := setup.Registry().Lookup(key); !ok {
		return settings.ErrUnknownKey.With("key", key)
	}
	var value []byte
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		say("admin.setting_prompt", "key", key)
		value, err = term.ReadPassword(int(f.Fd()))
	} else {
		value, err = io.ReadAll(io.LimitReader(in, 64<<10))
	}
	if err != nil {
		return err
	}
	v := strings.TrimSpace(string(value))
	if _, err := live.Set(ctx, key, v); err != nil {
		return err
	}
	if e := settings.Ending(v); e != "" {
		say("admin.setting_saved_ending", "key", key, "ending", e)
	} else {
		say("admin.setting_saved", "key", key)
	}
	return nil
}

// bindSettings resaves the settings that were stored before each was bound to its name, without
// anybody typing them again. It is not part of migrate: the site from before GS48 can't read a
// bound value, so somebody chooses when (docs/data-design.md).
func bindSettings(ctx context.Context, env setup.Env, say func(string, ...string)) error {
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		return err
	}
	defer pool.Close()
	n, err := live.Bind(ctx)
	if err != nil {
		return err
	}
	say("admin.settings_bound", "count", strconv.Itoa(n))
	return nil
}

// multiplayerKeys makes the pair that tickets are signed with. The private half goes straight into the
// settings, and the public half is printed for the multiplayer service. Until the service has it,
// nobody can join a room.
func multiplayerKeys(ctx context.Context, env setup.Env, say func(string, ...string)) error {
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		return err
	}
	defer pool.Close()
	private, public, err := rooms.NewKeys()
	if err != nil {
		return err
	}
	if _, err := live.Set(ctx, rooms.KeyTickets, private); err != nil {
		return err
	}
	say("admin.multiplayer_keys", "key", public)
	return nil
}

// multiplayerKey prints the public half of the pair in use, and nothing else, for a script to give to the
// multiplayer service. It makes a pair only if there is none, so running it again changes nothing.
func multiplayerKey(ctx context.Context, env setup.Env, out io.Writer) error {
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		return err
	}
	defer pool.Close()
	snap, err := live.Snapshot(ctx)
	if err != nil {
		return err
	}
	public, ok := rooms.PublicKey(snap)
	if !ok {
		var private string
		if private, public, err = rooms.NewKeys(); err != nil {
			return err
		}
		if _, err := live.Set(ctx, rooms.KeyTickets, private); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintln(out, public)
	return err
}

// tidySecret prints the secret that starts the daily deleting over the web, and makes one the first time.
// All it can do is start a run that is due anyway. deploy.sh reads it.
func tidySecret(ctx context.Context, env setup.Env, out io.Writer) error {
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		return err
	}
	defer pool.Close()
	snap, err := live.Snapshot(ctx)
	if err != nil {
		return err
	}
	secret := snap.String(tidy.KeySecret)
	if secret == "" {
		secret = rand.Text() + rand.Text()
		if _, err := live.Set(ctx, tidy.KeySecret, secret); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintln(out, secret)
	return err
}

// tidyUp deletes what has had its time, as the daily job does.
func tidyUp(ctx context.Context, env setup.Env, say func(string, ...string)) error {
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		return err
	}
	defer pool.Close()
	counted := &usage.Service{Store: played.New(pool), Now: time.Now}
	told := &feedback.Service{Store: heard.New(pool), Now: time.Now}
	job := &tidy.Job{Pool: pool, Usage: counted.Tidy, Feedback: told.Scrub, Accounts: account.New(accounts.New(pool), sender(env, pool, live)), Tables: migrations.Tables,
		Collecting: collect.NewGate(live, func(ctx context.Context) error { return env.Ready(ctx, pool) }).Allowed,
		Quiet:      &mail.Sender{Settings: live, Development: env.Development()}}
	run, err := job.Run(ctx)
	if errors.Is(err, tidy.ErrBusy) {
		return errBusy
	}
	for _, name := range slices.Sorted(maps.Keys(run.Counts)) {
		say("admin.tidied", "what", name, "count", strconv.Itoa(run.Counts[name]))
	}
	if err != nil {
		return err
	}
	if run.Finished == nil {
		say("admin.tidy_more")
	} else {
		say("admin.tidy_done")
	}
	return nil
}

func sender(env setup.Env, pool *pgxpool.Pool, live *settings.Live) *mail.Sender {
	return &mail.Sender{Settings: live, Record: mail.Recorder(pool), Development: env.Development()}
}

// siteLogin gives the site's own role a new random password, and writes the variables the site's
// host needs to a file only its owner can read. The old password stops working at once, so an existing
// file is never replaced: somebody has to mean it.
func siteLogin(ctx context.Context, env setup.Env, file string, say func(string, ...string)) error {
	pool, _, err := env.Open(ctx) // checks the key too
	if err != nil {
		return err
	}
	defer pool.Close()
	u, err := url.Parse(env.DatabaseURL)
	if err != nil || u.Host == "" {
		return setup.ErrNoDatabase
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return errFileExists.With("file", file)
	} else if err != nil {
		return err
	}
	defer f.Close()
	pass := ids.Token() // letters, digits, - and _, so it needs no quoting
	if _, err := pool.Exec(ctx, "ALTER ROLE "+pgx.Identifier{env.App()}.Sanitize()+" LOGIN PASSWORD '"+pass+"'"); err != nil {
		return errors.Join(err, os.Remove(file))
	}
	u.User = url.UserPassword(env.App(), pass)
	if _, err := fmt.Fprintf(f, "APP_ENV=%s\nDATABASE_URL=%s\nENCRYPTION_KEY=%s\n", env.Name, u, env.EncryptionKey); err != nil {
		return err
	}
	say("admin.site_login", "file", file)
	return nil
}

// makeAdmin gives somebody who has joined the administrator's role, and a code for adding their
// first passkey. It is how the first administrator is made, and the way back in for one who has lost
// their passkeys and codes.
func makeAdmin(ctx context.Context, env setup.Env, in io.Reader, say func(string, ...string)) error {
	pool, live, err := env.OpenAs(ctx, env.App())
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := env.Ready(ctx, pool); err != nil {
		return err
	}
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		say("admin.address_prompt")
	}
	line, err := bufio.NewReader(io.LimitReader(in, 1<<10)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	a, err := account.New(accounts.New(pool), nil).Named(ctx, strings.TrimSpace(line))
	if err != nil {
		return err
	}
	if err := rbac.NewService(admin.Roles(), roles.New(pool)).Bootstrap(ctx, a.ID, admin.Administrator); err != nil {
		return err
	}
	c, err := (&passkey.Service{Store: passkeys.New(pool), Now: time.Now,
		Tell: account.New(accounts.New(pool), sender(env, pool, live)).Notify}).RescueCode(ctx, a.ID)
	if err != nil {
		return err
	}
	say("admin.promoted", "code", c)
	return nil
}

// migrate makes the roles and schemas if they are missing, applies new migrations as the owner,
// gives each role its rights, and stores any new settings at their defaults. It can be run again
// at any time.
func migrate(ctx context.Context, env setup.Env, say func(string, ...string)) error {
	pool, live, err := env.OpenAs(ctx, env.Owner()) // checks the key before anything is changed
	if err != nil {
		return err
	}
	defer pool.Close()
	cfg, err := pgx.ParseConfig(env.DatabaseURL)
	if err != nil {
		return setup.ErrNoDatabase
	}
	cfg.RuntimeParams["search_path"] = db.Schema
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	// Whoever owns the schema says whose database it is. A muddled address must never put a preview's
	// tables in the live database, or the other way round.
	var other bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1 AND pg_get_userbyid(nspowner) <> $2)`, db.Schema, env.Owner()).Scan(&other); err != nil {
		return err
	} else if other {
		return setup.ErrOtherEnvironment
	}

	owner, app := pgx.Identifier{env.Owner()}.Sanitize(), pgx.Identifier{env.App()}.Sanitize()
	schema, logs := pgx.Identifier{db.Schema}.Sanitize(), pgx.Identifier{db.Schema + "_log"}.Sanitize()
	for _, q := range []string{
		`DO $$ BEGIN
		   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '` + env.Owner() + `') THEN CREATE ROLE ` + owner + ` NOLOGIN; END IF;
		   IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '` + env.App() + `') THEN CREATE ROLE ` + app + ` NOLOGIN; END IF;
		 END $$`,
		`DO $$ BEGIN
		   IF NOT pg_has_role(current_user, '` + env.Owner() + `', 'SET') THEN GRANT ` + owner + ` TO CURRENT_USER WITH INHERIT FALSE, SET TRUE; END IF;
		   IF NOT pg_has_role(current_user, '` + env.App() + `', 'SET') THEN GRANT ` + app + ` TO CURRENT_USER WITH INHERIT FALSE, SET TRUE; END IF;
		 END $$`,
		`CREATE SCHEMA IF NOT EXISTS ` + schema + ` AUTHORIZATION ` + owner,
		`CREATE SCHEMA IF NOT EXISTS ` + logs + ` AUTHORIZATION ` + owner,
		`SET ROLE ` + owner, // from here on, as on a hosted database the caller is no superuser
		// The trigger that writes the log runs with the owner's rights, so nobody may call
		// functions by default.
		`ALTER DEFAULT PRIVILEGES REVOKE EXECUTE ON FUNCTIONS FROM PUBLIC`,
	} {
		if _, err := conn.Exec(ctx, q); err != nil {
			return fmt.Errorf("setting up: %w", err)
		}
	}

	applied, err := db.Migrate(ctx, conn, env.Owner(), migrations.GameShed)
	for _, m := range applied {
		say("admin.applied", "migration", m)
	}
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx) // still acting as the owner
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := db.Grant(ctx, tx, db.Roles{App: env.App()}, migrations.Tables, migrations.Functions); err != nil {
		return err
	}
	problems, err := db.CheckManifest(ctx, tx, migrations.Tables)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return errManifest.With("problem", problems[0])
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if _, err := live.Reconcile(ctx); err != nil {
		return err
	}
	if err := rbac.NewService(admin.Roles(), roles.New(pool)).Reconcile(ctx); err != nil {
		return err
	}
	say("admin.up_to_date")
	return nil
}
