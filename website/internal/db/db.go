// Package db is the Postgres layer: opening a pool, running work in a transaction that says who
// did it, the forward-only migration runner, and the table manifest that decides each role's
// rights. Copied from plinth v0.6.0.
package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/actor"
)

// Schema is where the tables live; their logs are in Schema_log.
const Schema = "gameshed"

// Open returns a pool for the runtime role. It does not connect, so a database that is down
// doesn't stop the games: the first query finds out. A role other than "" is taken on by every
// connection, which is how the admin command acts as the tables' owner.
func Open(ctx context.Context, url, role string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("db: DATABASE_URL is not a valid address") // never the address: it holds a password
	}
	if _, ok := cfg.ConnConfig.RuntimeParams["search_path"]; !ok {
		cfg.ConnConfig.RuntimeParams["search_path"] = Schema
	}
	if role != "" {
		cfg.ConnConfig.RuntimeParams["role"] = role
	}
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	cfg.MaxConns = 2 // many small instances on Vercel share one database
	cfg.MaxConnIdleTime = 2 * time.Minute
	cfg.MaxConnLifetime = time.Hour
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Beginner is what a store needs: a pool, or anything that can begin a transaction.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type txKey struct{}

// Run runs fn in a transaction. If ctx already carries one (an outer Run), fn joins it, so a
// caller's several writes commit or roll back together. A new transaction first sets
// app.modified_by from actor.From(ctx), so the shadow log attributes every write in it.
//
// fn receives a context carrying the transaction; nested calls must use it.
func Run(ctx context.Context, b Beginner, fn func(ctx context.Context, tx pgx.Tx) error) error {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return fn(ctx, tx)
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	by := ""
	if a, ok := actor.From(ctx); ok {
		by = a.String()
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.modified_by', $1, true)", by); err != nil {
		return err
	}
	if err := fn(context.WithValue(ctx, txKey{}, tx), tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Try is Run, but where ctx already carries a transaction fn has a savepoint inside it: if fn
// fails only its own writes are undone, and the transaction can still be committed. It is for what
// must never stop the thing it follows from.
func Try(ctx context.Context, b Beginner, fn func(ctx context.Context, tx pgx.Tx) error) error {
	outer, ok := ctx.Value(txKey{}).(pgx.Tx)
	if !ok {
		return Run(ctx, b, fn)
	}
	tx, err := outer.Begin(ctx) // a savepoint
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(context.WithValue(ctx, txKey{}, tx), tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Querier runs statements: a pool, or a transaction.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Q returns the transaction ctx carries, so a read inside Run sees its writes, or q otherwise.
func Q(ctx context.Context, q Querier) Querier {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return tx
	}
	return q
}

// Constraint returns the name of the constraint a write violated, or "" for any other error. The
// constraint names are part of the contract, so stores map them
// to codes.
func Constraint(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.ConstraintName
	}
	return ""
}

// SQLState returns the SQLSTATE of a Postgres error, or "".
func SQLState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}
