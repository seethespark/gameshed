// Package setup turns the environment into the parts the server and the admin command share.
package setup

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/code"
	"gameshed/internal/collect"
	"gameshed/internal/db"
	"gameshed/internal/env"
	"gameshed/internal/google"
	"gameshed/internal/mail"
	"gameshed/internal/migrations"
	"gameshed/internal/settings"
	"gameshed/internal/settings/pg"
	"gameshed/internal/shadowlog"
	"gameshed/internal/tidy"
)

// Owner owns the tables; App is the role the server runs as. See docs/data-design.md.
const (
	Owner = "gameshed_owner"
	App   = "gameshed_app"
)

var (
	// ErrNoDatabase is a command that needs a database without one.
	ErrNoDatabase = code.New("setup.no_database")
	// ErrEnvironment is an APP_ENV that isn't one of the three.
	ErrEnvironment = code.New("setup.environment")
)

// Env is every environment variable Game Shed reads, but for the PORT a host sets. All other
// configuration is a setting in the database (standards.md §3).
type Env struct {
	Name          string // APP_ENV: development, preview or production
	DatabaseURL   string
	EncryptionKey string
}

// Production reports whether to take no chances. Saying nothing counts as production.
func (e Env) Production() bool { return e.Name == "production" }

// FromEnviron reads the environment, filled in from a .env file beside go.mod if there is one.
func FromEnviron() (Env, error) {
	if _, err := env.Load("APP_ENV", "DATABASE_URL", "ENCRYPTION_KEY"); err != nil {
		return Env{}, err
	}
	e := Env{Name: os.Getenv("APP_ENV"), DatabaseURL: os.Getenv("DATABASE_URL"), EncryptionKey: os.Getenv("ENCRYPTION_KEY")}
	switch e.Name {
	case "":
		e.Name = "production"
	case "development", "preview", "production":
	default:
		return Env{}, ErrEnvironment.With("value", e.Name)
	}
	return e, nil
}

// Registry is every setting Game Shed has.
func Registry() *settings.Registry {
	return settings.NewRegistry().Declare(collect.Declaration).Declare(mail.Declarations...).Declare(google.Declarations...).Declare(tidy.Declaration)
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
	role, err := shadowlog.Check(ctx, q, Owner)
	if err != nil {
		return err
	}
	if e.Development() {
		return status.Err()
	}
	return errors.Join(role.Err(), status.Err())
}
