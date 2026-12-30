// Package pg is the Postgres passkey.Store.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/passkey"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ passkey.Store = (*Store)(nil)

func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, _ pgx.Tx) error { return fn(ctx) })
}

func (s *Store) exec(ctx context.Context, must bool, q string, args ...any) error {
	err := db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, q, args...)
		if err == nil && must && tag.RowsAffected() == 0 {
			return passkey.ErrNotFound
		}
		return err
	})
	if db.Constraint(err) == "passkey_credential_uq" {
		return passkey.ErrTaken
	}
	return err
}

func found(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return passkey.ErrNotFound
	}
	return err
}

func (s *Store) List(ctx context.Context, account ids.UUID) ([]passkey.Passkey, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT passkey_id, account_id, label, credential_id, public_key, sign_count, is_backup_eligible, is_backed_up, created_at
		FROM passkey WHERE account_id = $1 AND deleted_at IS NULL ORDER BY passkey_id`, account)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p passkey.Passkey, err error) {
		var n int64
		err = r.Scan(&p.ID, &p.Account, &p.Label, &p.CredentialID, &p.PublicKey, &n, &p.BackupEligible, &p.BackedUp, &p.CreatedAt)
		p.SignCount = uint32(n)
		return p, err
	})
}
func (s *Store) Add(ctx context.Context, p passkey.Passkey) error {
	return s.exec(ctx, false, `INSERT INTO passkey (passkey_id, account_id, label, credential_id, public_key, sign_count, is_backup_eligible, is_backed_up)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, p.ID, p.Account, p.Label, p.CredentialID, p.PublicKey, int64(p.SignCount), p.BackupEligible, p.BackedUp)
}
func (s *Store) SetUsed(ctx context.Context, id ids.UUID, count uint32, backedUp bool) error {
	return s.exec(ctx, true, `UPDATE passkey SET sign_count = $2, is_backed_up = $3 WHERE passkey_id = $1 AND deleted_at IS NULL`, id, int64(count), backedUp)
}
func (s *Store) Remove(ctx context.Context, account, id ids.UUID) error {
	return s.exec(ctx, true, `UPDATE passkey SET deleted_at = now(), credential_id = NULL, public_key = NULL WHERE passkey_id = $1 AND account_id = $2 AND deleted_at IS NULL`, id, account)
}

func (s *Store) SetChallenge(ctx context.Context, session, challenge [32]byte, expires time.Time) error {
	return s.exec(ctx, true, `UPDATE session SET passkey_challenge = $2, passkey_challenge_expires_at = $3 WHERE token_hash = $1`, session[:], challenge[:], expires)
}
func (s *Store) TakeChallenge(ctx context.Context, session [32]byte, now time.Time) (c [32]byte, err error) {
	var b []byte
	err = db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `UPDATE session SET passkey_challenge = NULL, passkey_challenge_expires_at = NULL
			WHERE token_hash = $1 AND passkey_challenge_expires_at > $2 RETURNING old.passkey_challenge`, session[:], now).Scan(&b)
	})
	copy(c[:], b)
	return c, found(err)
}
func (s *Store) SetConfirmed(ctx context.Context, session [32]byte, at time.Time) error {
	return s.exec(ctx, true, `UPDATE session SET passkey_confirmed_at = $2 WHERE token_hash = $1`, session[:], at)
}
func (s *Store) Confirmed(ctx context.Context, session [32]byte) (time.Time, error) {
	var at *time.Time
	err := db.Q(ctx, s.pool).QueryRow(ctx, `SELECT passkey_confirmed_at FROM session WHERE token_hash = $1`, session[:]).Scan(&at)
	if at == nil {
		return time.Time{}, found(err)
	}
	return *at, err
}

func (s *Store) SetCodes(ctx context.Context, account ids.UUID, hashes [][32]byte) error {
	return s.InTx(ctx, func(ctx context.Context) error {
		if err := s.exec(ctx, false, `DELETE FROM recovery_code WHERE account_id = $1`, account); err != nil {
			return err
		}
		for _, h := range hashes {
			if err := s.exec(ctx, false, `INSERT INTO recovery_code (account_id, code_hash) VALUES ($1, $2)`, account, h[:]); err != nil {
				return err
			}
		}
		return nil
	})
}
func (s *Store) UseCode(ctx context.Context, account ids.UUID, h [32]byte, at time.Time) error {
	return s.exec(ctx, true, `UPDATE recovery_code SET used_at = $3 WHERE account_id = $1 AND code_hash = $2 AND used_at IS NULL`, account, h[:], at)
}
func (s *Store) CodesLeft(ctx context.Context, account ids.UUID) (n int, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT count(*) FROM recovery_code WHERE account_id = $1 AND used_at IS NULL`, account).Scan(&n)
	return n, err
}

func (s *Store) Record(ctx context.Context, kind string, account ids.UUID, at time.Time) error {
	return s.exec(ctx, false, `INSERT INTO sign_in_event (account_id, kind, occurred_at) VALUES ($1, $2, $3)`, account, kind, at)
}
