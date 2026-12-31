// Package tidy deletes old records on time (specs/deletion.md). It runs once a day, in small
// batches, one run at a time, and can be stopped half way or run twice.
//
// It runs whether or not collecting is on: what is already held must still go.
package tidy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/account"
	"gameshed/internal/db"
	"gameshed/internal/ids"
)

const (
	// rows and households are how much one transaction, and one run, take on.
	rows       = 500
	households = 50
	// budget is how long a run goes on starting new work, well inside what a host allows a request.
	budget = 40 * time.Second
	// lockKey is the advisory lock that lets one run at a time. Any number nothing else uses.
	lockKey = 0x67616d6573686564
)

// ErrBusy is a run while another is going.
var ErrBusy = errors.New("tidy: already running")

// Job is the daily deleting.
type Job struct {
	Pool     *pgxpool.Pool
	Accounts *account.Service
	Tables   []db.Table
	// Collecting reports whether accounts are open. While they aren't, the warning says so, and
	// is sent with Quiet, which keeps no record of it.
	Collecting func(context.Context) bool
	Quiet      account.Mailer
	// Usage keeps the totals of what was played, then deletes the visits and errors whose time is
	// up (specs/usage.md). Optional.
	Usage func(context.Context) error
	// Feedback removes the comments whose time is up (specs/feedback.md). Optional.
	Feedback func(context.Context) error

	rows   int           // for tests
	budget time.Duration // for tests
}

// The names things are counted under. A table's rows are counted under its own name.
const (
	Unconfirmed    = "accounts_unconfirmed"
	Unused         = "accounts_unused"
	Warned         = "warnings"
	WarningsFailed = "warnings_failed"
	Changes        = "changes"
)

// Run is what one run did.
type Run struct {
	Started  time.Time
	Finished *time.Time // nil if it ran out of time or was stopped, so there is more to do
	Counts   map[string]int
}

// Run does what is due. A fault in one part doesn't stop the others.
func (j *Job) Run(ctx context.Context) (Run, error) {
	now := j.Accounts.Now()
	run := Run{Started: now, Counts: map[string]int{}}
	unlock, err := j.lock(ctx)
	if err != nil {
		return run, err
	}
	defer unlock()

	id := ids.New()
	if _, err := j.Pool.Exec(ctx, `INSERT INTO tidy_run (tidy_run_id, started_at) VALUES ($1, $2)`, id, now); err != nil {
		return run, err
	}
	most, long := j.rows, j.budget
	if most == 0 {
		most = rows
	}
	if long == 0 {
		long = budget
	}
	end := time.Now().Add(long)
	short := false // ran out of time
	stop := func() bool {
		short = short || ctx.Err() != nil || !time.Now().Before(end)
		return short
	}
	count := func(name string, n int) {
		if n > 0 {
			run.Counts[name] += n
		}
	}
	var failed []error
	step := func(what string, do func() error) {
		if stop() {
			return
		}
		if err := do(); err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", what, err))
		}
		// Kept as it goes, so a run that is cut off still shows what it did.
		if _, err := j.Pool.Exec(ctx, `UPDATE tidy_run SET counts = $2 WHERE tidy_run_id = $1`, id, run.Counts); err != nil {
			failed = append(failed, err)
		}
	}

	step("unconfirmed accounts", func() error {
		n, err := j.Accounts.DeleteUnconfirmed(ctx, households, stop)
		count(Unconfirmed, n)
		return err
	})
	step("unused accounts", func() error {
		n, err := j.Accounts.DeleteUnused(ctx, households, stop)
		count(Unused, n)
		return err
	})
	step("warnings", func() error {
		people, template := *j.Accounts, account.MailUnused
		if j.Collecting != nil && !j.Collecting(ctx) {
			people.Mail, template = j.Quiet, account.MailUnusedClosed
		}
		n, bad, err := people.WarnUnused(ctx, template, households, stop)
		count(Warned, n)
		count(WarningsFailed, bad)
		return err
	})
	if j.Usage != nil {
		step("usage and errors", func() error { return j.Usage(ctx) })
	}
	if j.Feedback != nil {
		step("old comments", func() error { return j.Feedback(ctx) })
	}
	for _, t := range j.Tables {
		if t.Gone == "" {
			continue
		}
		name := pgx.Identifier{t.Name}.Sanitize()
		q := fmt.Sprintf(`DELETE FROM %[1]s WHERE ctid IN (SELECT ctid FROM %[1]s WHERE %[2]s LIMIT %[3]d)`, name, t.Gone, most)
		step(t.Name, func() error {
			for {
				tag, err := j.Pool.Exec(ctx, q, now)
				if err != nil {
					return err
				}
				count(t.Name, int(tag.RowsAffected()))
				if tag.RowsAffected() < int64(most) || stop() {
					return nil
				}
			}
		})
	}
	for _, t := range j.Tables {
		if !t.Logged() {
			continue
		}
		step("the log of "+t.Name, func() error {
			for {
				var n int
				if err := j.Pool.QueryRow(ctx, `SELECT trim_log($1, $2)`, t.Name, most).Scan(&n); err != nil {
					return err
				}
				count(Changes, n)
				if n < most || stop() {
					return nil
				}
			}
		})
	}
	if !short && len(failed) == 0 {
		at := j.Accounts.Now()
		if _, err := j.Pool.Exec(ctx, `UPDATE tidy_run SET finished_at = $2 WHERE tidy_run_id = $1`, id, at); err != nil {
			failed = append(failed, err)
		} else {
			run.Finished = &at
		}
	}
	return run, errors.Join(failed...)
}

// lock takes the advisory lock on a connection of its own, so the work still has the pool's two. It
// is a transaction's lock, which also holds through a pooler that shares connections, and goes if
// the run dies.
func (j *Job) lock(ctx context.Context) (unlock func(), err error) {
	conn, err := pgx.ConnectConfig(ctx, j.Pool.Config().ConnConfig.Copy())
	if err != nil {
		return nil, err
	}
	closed := func() { _ = conn.Close(context.WithoutCancel(ctx)) } // which ends the transaction
	var got bool
	tx, err := conn.Begin(ctx)
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, int64(lockKey)).Scan(&got)
	}
	if err == nil && !got {
		err = ErrBusy
	}
	if err != nil {
		closed()
		return nil, err
	}
	return closed, nil
}

// Runs reads what past runs did.
type Runs struct{ Pool *pgxpool.Pool }

// Recent is the newest runs.
func (r Runs) Recent(ctx context.Context, limit int) ([]Run, error) {
	found, _ := db.Q(ctx, r.Pool).Query(ctx, `SELECT started_at, finished_at, counts FROM tidy_run ORDER BY started_at DESC, tidy_run_id DESC LIMIT $1`, limit)
	return pgx.CollectRows(found, func(row pgx.CollectableRow) (run Run, err error) {
		return run, row.Scan(&run.Started, &run.Finished, &run.Counts)
	})
}

// Overdue reports whether none of these runs finished in the last two days. A missed night is made up
// the next one; two mean that something is wrong.
func Overdue(runs []Run, now time.Time) bool {
	for _, r := range runs {
		if r.Finished != nil && now.Sub(*r.Finished) < 48*time.Hour {
			return false
		}
	}
	return true
}
