// Package pg is the Postgres evidence.Store, and reads what goes into a copy.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/evidence"
	"gameshed/internal/ids"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var (
	_ evidence.Store  = (*Store)(nil)
	_ evidence.Source = (*Store)(nil)
)

const none = `'00000000-0000-0000-0000-000000000000'`

// one runs a statement in a transaction, so that the log says who, and is ErrNotFound if it
// changed nothing.
func (s *Store) one(ctx context.Context, q string, args ...any) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, q, args...)
		if err == nil && tag.RowsAffected() == 0 {
			return evidence.ErrNotFound
		}
		return err
	})
}

func (s *Store) Add(ctx context.Context, h evidence.Hold) error {
	return s.one(ctx, `INSERT INTO evidence_hold (evidence_hold_id, concern_id, taken_by_account_id, taken_at, expires_at, last_action, copy_encrypted)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, h.ID, h.Concern, h.TakenBy, h.Taken, h.Expires, h.Last, h.Copy)
}

const fields = `SELECT h.evidence_hold_id, h.concern_id, h.taken_by_account_id, coalesce(a.nickname, ''), h.taken_at, h.expires_at,
	coalesce(h.reference_number, ''), h.last_action, coalesce(h.extension_reason, '')`

func scan(r pgx.CollectableRow, h *evidence.Hold, more ...any) error {
	return r.Scan(append([]any{&h.ID, &h.Concern, &h.TakenBy, &h.TakenByName, &h.Taken, &h.Expires, &h.Reference, &h.Last, &h.Reason}, more...)...)
}

const from = ` FROM evidence_hold AS h LEFT JOIN account AS a ON a.account_id = h.taken_by_account_id `

func (s *Store) Hold(ctx context.Context, id ids.UUID, now time.Time) (evidence.Hold, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, fields+`, h.copy_encrypted`+from+`WHERE h.evidence_hold_id = $1 AND h.expires_at > $2`, id, now)
	h, err := pgx.CollectExactlyOneRow(rows, func(r pgx.CollectableRow) (h evidence.Hold, err error) {
		return h, scan(r, &h, &h.Copy)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = evidence.ErrNotFound
	}
	return h, err
}

func (s *Store) List(ctx context.Context, now time.Time) ([]evidence.Hold, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, fields+from+`WHERE h.expires_at > $1 ORDER BY h.taken_at DESC, h.evidence_hold_id DESC`, now)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (h evidence.Hold, err error) {
		return h, scan(r, &h)
	})
}

func (s *Store) Opened(ctx context.Context, id ids.UUID, now time.Time) error {
	return s.one(ctx, `UPDATE evidence_hold SET last_action = 'opened', updated_at = now() WHERE evidence_hold_id = $1 AND expires_at > $2`, id, now)
}

func (s *Store) SetReference(ctx context.Context, id ids.UUID, reference string, now time.Time) error {
	return s.one(ctx, `UPDATE evidence_hold SET last_action = 'referenced', reference_number = $3, updated_at = now() WHERE evidence_hold_id = $1 AND expires_at > $2`, id, now, reference)
}

func (s *Store) Extend(ctx context.Context, id ids.UUID, reason string, was, to, now time.Time) error {
	err := s.one(ctx, `UPDATE evidence_hold SET last_action = 'extended', extension_reason = $3, expires_at = $4, updated_at = now()
		WHERE evidence_hold_id = $1 AND expires_at > $2 AND expires_at = $5`, id, now, reason, to, was)
	if errors.Is(err, evidence.ErrNotFound) {
		if _, missing := s.Hold(ctx, id, now); missing == nil {
			return evidence.ErrChanged
		}
	}
	return err
}

func (s *Store) End(ctx context.Context, id ids.UUID, now time.Time) error {
	return s.one(ctx, `DELETE FROM evidence_hold WHERE evidence_hold_id = $1 AND expires_at > $2`, id, now)
}

// History is read from the log, which has who and when and never the copy.
func (s *Store) History(ctx context.Context) (map[ids.UUID][]evidence.Step, error) {
	q := db.Q(ctx, s.pool)
	var schema string
	if err := q.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		return nil, err
	}
	rows, _ := q.Query(ctx, `SELECT l.evidence_hold_id, l.op, coalesce(l.last_action, ''), coalesce(l.extension_reason, ''),
		  coalesce(l.modified_by, `+none+`), coalesce(a.nickname, ''), l.logged_at
		FROM `+pgx.Identifier{schema + "_log", "evidence_hold_log"}.Sanitize()+` AS l LEFT JOIN account AS a ON a.account_id = l.modified_by
		ORDER BY l.log_id`)
	out := map[ids.UUID][]evidence.Step{}
	var id ids.UUID
	var op string
	var step evidence.Step
	_, err := pgx.ForEachRow(rows, []any{&id, &op, &step.Action, &step.Reason, &step.By, &step.ByName, &step.At}, func() error {
		x := step
		switch op {
		case "I":
			x.Action = evidence.Taken
		case "D":
			x.Action = evidence.Ended
			if x.By.IsZero() {
				x.Action = evidence.Expired
			}
		}
		if x.Action != evidence.Extended {
			x.Reason = ""
		}
		out[id] = append(out[id], x)
		return nil
	})
	return out, err
}
