// Package limit slows down guessing and flooding. Counts are in the database, because on Vercel
// each request may meet a different copy of the server.
package limit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/code"
	"gameshed/internal/db"
)

// ErrTooMany is asking too often. It carries "minutes", roughly how long to wait.
var ErrTooMany = code.New("limit.too_many")

// Rule allows Max tries in each Window.
type Rule struct {
	Name   string
	Max    int
	Window time.Duration
}

// Counter counts tries. Hit adds one and says how many there have been in the current window and
// when it ends. Forget starts a bucket again.
type Counter interface {
	Hit(ctx context.Context, bucket [32]byte, window time.Duration, now time.Time) (tries int, ends time.Time, err error)
	Forget(ctx context.Context, bucket [32]byte) error
}

// Limiter applies rules.
type Limiter struct {
	Counter Counter
	Key     []byte // keeps the buckets from being worked back to an address
	Now     func() time.Time
}

func (l *Limiter) bucket(r Rule, who string) (b [32]byte) {
	m := hmac.New(sha256.New, l.Key)
	m.Write([]byte("limit\x00" + r.Name + "\x00" + who))
	copy(b[:], m.Sum(nil))
	return b
}

// Allow counts a try by who, and returns ErrTooMany if it is over the limit. If the count can't be
// kept it returns that error, and the caller must refuse: an attacker who could break the counter
// would otherwise have no limit.
func (l *Limiter) Allow(ctx context.Context, r Rule, who string) error {
	now := l.Now()
	n, ends, err := l.Counter.Hit(ctx, l.bucket(r, who), r.Window, now)
	if err != nil {
		return err
	}
	if n > r.Max {
		return ErrTooMany.With("minutes", minutes(ends.Sub(now)))
	}
	return nil
}

// Forget clears who's count, as after signing in successfully.
func (l *Limiter) Forget(ctx context.Context, r Rule, who string) error {
	return l.Counter.Forget(ctx, l.bucket(r, who))
}

// PG counts in the attempt_count table.
type PG struct{ Pool *pgxpool.Pool }

func (p PG) Hit(ctx context.Context, b [32]byte, window time.Duration, now time.Time) (n int, ends time.Time, err error) {
	err = db.Run(ctx, p.Pool, func(ctx context.Context, tx pgx.Tx) error {
		// One statement, so tries made at the same moment are all counted.
		if err := tx.QueryRow(ctx, `INSERT INTO attempt_count AS a (bucket, attempts, window_ends_at) VALUES ($1, 1, $2)
			ON CONFLICT (bucket) DO UPDATE SET
			  attempts = CASE WHEN a.window_ends_at <= $3 THEN 1 ELSE least(a.attempts, 1000000) + 1 END,
			  window_ends_at = CASE WHEN a.window_ends_at <= $3 THEN $2 ELSE a.window_ends_at END
			RETURNING attempts, window_ends_at`, b[:], now.Add(window), now).Scan(&n, &ends); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM attempt_count WHERE bucket IN (SELECT bucket FROM attempt_count WHERE window_ends_at < $1 LIMIT 20 FOR UPDATE SKIP LOCKED)`, now)
		return err
	})
	return n, ends, err
}

func (p PG) Forget(ctx context.Context, b [32]byte) error {
	return db.Run(ctx, p.Pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM attempt_count WHERE bucket = $1`, b[:])
		return err
	})
}
