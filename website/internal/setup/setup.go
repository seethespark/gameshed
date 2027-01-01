// Package setup turns the environment into the parts the server and the admin command share.
package setup

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/code"
	"gameshed/internal/collect"
	"gameshed/internal/db"
	"gameshed/internal/env"
	"gameshed/internal/google"
	"gameshed/internal/mail"
	"gameshed/internal/messages"
	"gameshed/internal/migrations"
	"gameshed/internal/rooms"
	"gameshed/internal/settings"
	"gameshed/internal/settings/pg"
	"gameshed/internal/shadowlog"
	"gameshed/internal/tidy"
)

// owner owns the tables; app is the role the server runs as. See docs/data-design.md.
const (
	owner = "gameshed_owner"
	app   = "gameshed_app"
)

var (
	// ErrNoDatabase is a command that needs a database without one.
	ErrNoDatabase = code.New("setup.no_database")
	// ErrEnvironment is an APP_ENV that isn't one of the three.
	ErrEnvironment = code.New("setup.environment")
	// ErrNotLocal is development pointed at a database somewhere else.
	ErrNotLocal = code.New("setup.not_local")
	// ErrNoFile is a missing File.
	ErrNoFile = code.New("setup.no_file")
	// ErrNoLine is a File without one of the variables, or with nothing after its =.
	ErrNoLine = code.New("setup.no_line")
	// ErrMisnamed is a File whose variable has a longer name, such as DATABASE_URL_PREVIEW.
	ErrMisnamed = code.New("setup.misnamed")
	// ErrWrongFile is a File that says it is for another environment.
	ErrWrongFile = code.New("setup.wrong_file")
	// ErrAlreadySet is a variable that would win over a File.
	ErrAlreadySet = code.New("setup.already_set")
	// ErrOtherEnvironment is a database that was set up for another environment.
	ErrOtherEnvironment = code.New("setup.other_environment")
)

// Env is every environment variable Game Shed reads, but for the PORT a host sets. All other
// configuration is a setting in the database (standards.md §3).
type Env struct {
	Name          string // APP_ENV: development, preview or production
	DatabaseURL   string
	EncryptionKey string
}

var names = []string{"APP_ENV", "DATABASE_URL", "ENCRYPTION_KEY"}

// File holds an environment's variables on the machine that sets up its database. It is kept apart
// from .env so that nothing run for development can touch real people's records by accident.
func File(name string) string { return ".env." + name }

// ForHosted reads only the File of "production" or "preview". A variable already set is refused, as
// it would quietly win over the file, and so is a file that says it is for anything else.
func ForHosted(name string) (Env, error) {
	file := File(name)
	for _, n := range names {
		if _, set := os.LookupEnv(n); set {
			return Env{}, ErrAlreadySet.With("name", n).With("file", file)
		}
	}
	read, err := env.LoadFile(file, names...)
	sayShadowed(read)
	if err != nil {
		return Env{}, err
	}
	if read.Path == "" {
		return Env{}, ErrNoFile.With("environment", name).With("file", file)
	}
	e := Env{Name: os.Getenv("APP_ENV"), DatabaseURL: os.Getenv("DATABASE_URL"), EncryptionKey: os.Getenv("ENCRYPTION_KEY")}
	// Names only: a value may be a secret.
	for _, n := range names {
		if os.Getenv(n) != "" {
			continue
		}
		for _, other := range read.Ignored {
			if strings.HasPrefix(other, n+"_") {
				return Env{}, ErrMisnamed.With("name", n).With("found", other).With("file", file)
			}
		}
		return Env{}, ErrNoLine.With("name", n).With("file", file)
	}
	if e.Name != name {
		return Env{}, ErrWrongFile.With("environment", name).With("file", file)
	}
	return e, nil
}

// Owner and App are the environment's own database roles. PostgreSQL's roles belong to the whole server,
// so a preview has others: with the same ones, a preview on the live database's server could read
// real people's records, and giving it a new password would lock the live site out.
func (e Env) Owner() string { return e.role(owner) }
func (e Env) App() string   { return e.role(app) }

func (e Env) role(name string) string {
	if e.Name == "preview" {
		return name + "_preview"
	}
	return name
}

// Production reports whether to take no chances. Saying nothing counts as production.
func (e Env) Production() bool { return e.Name == "production" }

// sayShadowed says which of two files of the same name was used. It goes to standard error, as a
// script may be reading what a command prints.
func sayShadowed(read env.Result) {
	if read.Shadowed != "" {
		fmt.Fprintln(os.Stderr, messages.Text("setup.two_files", map[string]string{"used": read.Path, "unused": read.Shadowed}))
	}
}

// FromEnviron reads the environment, filled in from a .env file beside the Makefile or go.mod if
// there is one (internal/env).
func FromEnviron() (Env, error) {
	read, err := env.Load(names...)
	sayShadowed(read)
	if err != nil {
		return Env{}, err
	}
	e := Env{Name: os.Getenv("APP_ENV"), DatabaseURL: os.Getenv("DATABASE_URL"), EncryptionKey: os.Getenv("ENCRYPTION_KEY")}
	switch e.Name {
	case "":
		e.Name = "production"
	case "development":
		if !local(e.DatabaseURL) {
			return Env{}, ErrNotLocal
		}
	case "preview", "production":
	default:
		return Env{}, ErrEnvironment.With("value", e.Name)
	}
	return e, nil
}

// local reports whether a database is on this machine, or there is none. In development anything may
// be collected, so it must never be pointed at the live database.
func local(databaseURL string) bool {
	if databaseURL == "" {
		return true
	}
	c, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return true // refused with a better message when it is opened
	}
	ip := net.ParseIP(c.Host)
	return c.Host == "localhost" || strings.HasPrefix(c.Host, "/") || ip != nil && ip.IsLoopback()
}

// Registry is every setting Game Shed has.
func Registry() *settings.Registry {
	return settings.NewRegistry().Declare(collect.Declaration).Declare(mail.Declarations...).Declare(google.Declarations...).Declare(tidy.Declaration).Declare(rooms.Declarations...)
}

// Open makes the pool and the settings. It doesn't connect.
func (e Env) Open(ctx context.Context) (*pgxpool.Pool, *settings.Live, error) {
	return e.OpenAs(ctx, "")
}

// OpenAs is Open, acting as a role the login belongs to.
func (e Env) OpenAs(ctx context.Context, role string) (*pgxpool.Pool, *settings.Live, error) {
	if e.DatabaseURL == "" {
		return nil, nil, ErrNoDatabase
	}
	key, err := settings.DecodeKey(e.EncryptionKey)
	if err != nil {
		return nil, nil, err
	}
	cipher, err := settings.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	pool, err := db.Open(ctx, e.DatabaseURL, role)
	if err != nil {
		return nil, nil, err
	}
	return pool, settings.NewLive(Registry(), pg.New(pool), cipher, time.Now), nil
}

// LimitKey keys the hashes that attempts are counted under. It comes from the encryption key, so
// there is no other secret to look after.
func (e Env) LimitKey() ([]byte, error) { return e.derive("gameshed attempt limits") }

// FlowKey encrypts the cookie used while signing in with Google. It comes from the encryption key
// too.
func (e Env) FlowKey() ([]byte, error) { return e.derive("gameshed google flow") }

// OutKey keys the hashes of the addresses that are kept out. It comes from the encryption key,
// and is for that alone.
func (e Env) OutKey() ([]byte, error) { return e.derive("gameshed kept out") }

// FriendKey keys the hashes of the codes in friends' links. It comes from the encryption key, and
// is for that and naming family in the friends pages.
func (e Env) FriendKey() ([]byte, error) { return e.derive("gameshed friends") }

// Cipher encrypts with the encryption key, for what is kept encrypted outside the settings.
func (e Env) Cipher() (*settings.Cipher, error) {
	key, err := settings.DecodeKey(e.EncryptionKey)
	if err != nil {
		return nil, err
	}
	return settings.NewCipher(key)
}

func (e Env) derive(use string) ([]byte, error) {
	key, err := settings.DecodeKey(e.EncryptionKey)
	if err != nil {
		return nil, err
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte(use))
	return m.Sum(nil), nil
}

// Development reports whether this is somebody's own machine.
func (e Env) Development() bool { return e.Name == "development" }

// Ready reports whether the database is fit to hold anything about people: every migration is
// applied, and, outside development, the server's role can't rewrite the log.
func (e Env) Ready(ctx context.Context, q db.Querier) error {
	status, err := db.Pending(ctx, q, migrations.GameShed)
	if err != nil {
		return err
	}
	role, err := shadowlog.Check(ctx, q, e.Owner())
	if err != nil {
		return err
	}
	if e.Development() {
		return status.Err()
	}
	return errors.Join(role.Err(), status.Err())
}
