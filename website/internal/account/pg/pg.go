// Package pg is the Postgres account.Store.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/account"
	"gameshed/internal/db"
	"gameshed/internal/ids"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ account.Store = (*Store)(nil)

func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	return lastAdmin(db.Run(ctx, s.pool, func(ctx context.Context, _ pgx.Tx) error { return fn(ctx) }))
}

// exec runs one change, and is ErrNotFound if it had to touch a row and didn't.
func (s *Store) exec(ctx context.Context, must bool, q string, args ...any) error {
	return lastAdmin(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, q, args...)
		if err == nil && must && tag.RowsAffected() == 0 {
			return account.ErrNotFound
		}
		return err
	}))
}

// lastAdmin words the database's refusal, which comes when the transaction ends.
func lastAdmin(err error) error {
	if db.Constraint(err) == "role_last_holder_ck" {
		return account.ErrLastAdmin
	}
	return err
}

func found(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return account.ErrNotFound
	}
	return err
}

func (s *Store) Create(ctx context.Context, a account.Account, m account.Method) error {
	err := db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id, is_active, last_used_on)
			VALUES ($1, $2, (SELECT tier_id FROM tier WHERE name = 'free'), $3, $4)`, a.ID, a.Nickname, a.Active, a.LastUsedOn); err != nil {
			return err
		}
		return insert(ctx, tx, m)
	})
	return taken(err)
}

func insert(ctx context.Context, tx pgx.Tx, m account.Method) error {
	_, err := tx.Exec(ctx, `INSERT INTO sign_in_method (sign_in_method_id, account_id, kind, email, username, email_verified_at, secret_hash, google_subject)
		VALUES ($1, $2, CASE WHEN $7 <> '' THEN 'google' WHEN $4 <> '' THEN 'child' ELSE 'password' END,
		        nullif($3, ''), nullif($4, ''), $5, nullif($6, ''), nullif($7, ''))`,
		m.ID, m.AccountID, m.Email, m.Username, m.VerifiedAt, m.SecretHash, m.Subject)
	return err
}

// taken turns a broken unique index into ErrTaken.
func taken(err error) error {
	switch db.Constraint(err) {
	case "sign_in_method_email_uq", "sign_in_method_username_uq", "sign_in_method_google_subject_uq":
		return account.ErrTaken
	}
	return err
}

func (s *Store) AddMethod(ctx context.Context, m account.Method) error {
	return taken(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error { return insert(ctx, tx, m) }))
}

const google = `SELECT sign_in_method_id, account_id, email, email_verified_at, google_subject
	FROM sign_in_method WHERE kind = 'google' AND deleted_at IS NULL AND `

func (s *Store) google(ctx context.Context, where string, arg any) (m account.Method, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, google+where+` ORDER BY sign_in_method_id DESC LIMIT 1`, arg).Scan(&m.ID, &m.AccountID, &m.Email, &m.VerifiedAt, &m.Subject)
	return m, found(err)
}

func (s *Store) MethodByGoogle(ctx context.Context, subject string) (account.Method, error) {
	return s.google(ctx, `google_subject = $1`, subject)
}
func (s *Store) GoogleOf(ctx context.Context, id ids.UUID) (account.Method, error) {
	return s.google(ctx, `account_id = $1`, id)
}
func (s *Store) GoogleByEmail(ctx context.Context, email string) (account.Method, error) {
	return s.google(ctx, `email = $1`, email)
}
func (s *Store) EndGoogle(ctx context.Context, id ids.UUID) error {
	return s.exec(ctx, true, `UPDATE sign_in_method SET email = NULL, email_verified_at = NULL, google_subject = NULL, deleted_at = now()
		WHERE account_id = $1 AND kind = 'google' AND deleted_at IS NULL`, id)
}

func (s *Store) Account(ctx context.Context, id ids.UUID) (a account.Account, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT account_id, nickname, is_active, is_nickname_locked, last_used_on,
		EXISTS (SELECT 1 FROM guardianship WHERE child_account_id = $1 AND deleted_at IS NULL) FROM account WHERE account_id = $1 AND deleted_at IS NULL`, id).
		Scan(&a.ID, &a.Nickname, &a.Active, &a.NicknameLocked, &a.LastUsedOn, &a.Child)
	return a, found(err)
}

func (s *Store) SetNickname(ctx context.Context, id ids.UUID, n string) error {
	return s.exec(ctx, true, `UPDATE account SET nickname = $2 WHERE account_id = $1 AND deleted_at IS NULL`, id, n)
}

func (s *Store) LockNickname(ctx context.Context, id ids.UUID, n string) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := s.exec(ctx, true, `UPDATE account SET nickname = $2, is_nickname_locked = true WHERE account_id = $1 AND deleted_at IS NULL`, id, n); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE multiplayer_room_seat SET nickname = $2 WHERE account_id = $1`, id, n)
		return err
	})
}

func (s *Store) UnlockNickname(ctx context.Context, id ids.UUID) error {
	return s.exec(ctx, true, `UPDATE account SET is_nickname_locked = false WHERE account_id = $1 AND deleted_at IS NULL`, id)
}

func (s *Store) SetActive(ctx context.Context, id ids.UUID, active bool) error {
	return s.exec(ctx, true, `UPDATE account SET is_active = $2 WHERE account_id = $1 AND deleted_at IS NULL`, id, active)
}

const people = `SELECT a.account_id, a.nickname, a.is_active, a.is_nickname_locked, a.last_used_on, a.created_at,
	       EXISTS (SELECT 1 FROM guardianship AS g WHERE g.child_account_id = a.account_id AND g.deleted_at IS NULL),
	       coalesce((SELECT max(m.username) FROM sign_in_method AS m WHERE m.account_id = a.account_id AND m.deleted_at IS NULL), '')
	  FROM account AS a
	 WHERE a.deleted_at IS NULL AND `

func person(r pgx.CollectableRow) (p account.Person, err error) {
	return p, r.Scan(&p.ID, &p.Nickname, &p.Active, &p.NicknameLocked, &p.LastUsedOn, &p.JoinedAt, &p.Child, &p.Username)
}

func (s *Store) People(ctx context.Context, name string, limit int) ([]account.Person, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, people+`(strpos(lower(a.nickname), lower($1)) > 0 OR EXISTS
		  (SELECT 1 FROM sign_in_method AS m WHERE m.account_id = a.account_id AND m.deleted_at IS NULL AND lower($1) IN (m.email, m.username)))
		 ORDER BY a.account_id DESC LIMIT $2`, name, limit)
	return pgx.CollectRows(rows, person)
}

func (s *Store) Person(ctx context.Context, id ids.UUID) (account.Person, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, people+`a.account_id = $1`, id)
	p, err := pgx.CollectExactlyOneRow(rows, person)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, account.ErrNotFound
	}
	return p, err
}

func (s *Store) SetUsed(ctx context.Context, id ids.UUID, day time.Time) error {
	return s.exec(ctx, true, `UPDATE account SET last_used_on = $2 WHERE account_id = $1 AND deleted_at IS NULL`, id, day)
}

func (s *Store) Erase(ctx context.Context, id ids.UUID, at time.Time) error {
	return lastAdmin(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		if err := s.exec(ctx, true, `UPDATE account SET nickname = '-', is_active = false, deleted_at = $2 WHERE account_id = $1 AND deleted_at IS NULL`, id, at); err != nil {
			return err
		}
		for _, q := range []string{
			`DELETE FROM sign_in_token WHERE sign_in_method_id IN (SELECT sign_in_method_id FROM sign_in_method WHERE account_id = $1)`,
			`UPDATE sign_in_method SET email = NULL, email_verified_at = NULL, username = NULL, google_subject = NULL, secret_hash = NULL, deleted_at = now()
			  WHERE account_id = $1 AND deleted_at IS NULL`,
			`DELETE FROM session WHERE account_id = $1`,
			`UPDATE guardianship SET deleted_at = now() WHERE (guardian_account_id = $1 OR child_account_id = $1) AND deleted_at IS NULL`,
			`UPDATE player_group_membership SET deleted_at = now() WHERE account_id = $1 AND deleted_at IS NULL`,
			`DELETE FROM player_group_invitation WHERE invited_by_account_id = $1 AND accepted_by_account_id IS NULL`,
			`DELETE FROM account_role WHERE account_id = $1`,
			`UPDATE passkey SET deleted_at = now(), credential_id = NULL, public_key = NULL WHERE account_id = $1 AND deleted_at IS NULL`,
			`DELETE FROM recovery_code WHERE account_id = $1`,
			`DELETE FROM gate_account_exception WHERE account_id = $1`,
			`DELETE FROM deletion_warning WHERE account_id = $1`,
			`DELETE FROM login_handover WHERE account_id = $1 OR asked_by_account_id = $1`,
			`UPDATE multiplayer_room_seat SET account_id = NULL, nickname = '-', left_at = coalesce(left_at, now()) WHERE account_id = $1`,
			`UPDATE multiplayer_room SET created_by_account_id = NULL WHERE created_by_account_id = $1`,
			`UPDATE room_invitation SET account_id = NULL WHERE account_id = $1`,
			`SELECT scrub_account_log($1)`,
		} {
			if _, err := tx.Exec(ctx, q, id); err != nil {
				return err
			}
		}
		return nil
	}))
}

const method = `SELECT sign_in_method_id, account_id, coalesce(email, ''), coalesce(username, ''), email_verified_at, secret_hash
	FROM sign_in_method WHERE kind IN ('password', 'child') AND deleted_at IS NULL AND `

func (s *Store) method(ctx context.Context, where string, arg any) (m account.Method, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, method+where, arg).Scan(&m.ID, &m.AccountID, &m.Email, &m.Username, &m.VerifiedAt, &m.SecretHash)
	return m, found(err)
}

func (s *Store) MethodByEmail(ctx context.Context, email string) (account.Method, error) {
	return s.method(ctx, `kind = 'password' AND email = $1`, email)
}
func (s *Store) MethodByUsername(ctx context.Context, name string) (account.Method, error) {
	return s.method(ctx, `username = $1`, name)
}
func (s *Store) MethodOf(ctx context.Context, id ids.UUID) (account.Method, error) {
	return s.method(ctx, `account_id = $1`, id)
}
func (s *Store) Method(ctx context.Context, id ids.UUID) (account.Method, error) {
	return s.method(ctx, `sign_in_method_id = $1`, id)
}

func (s *Store) SetSecret(ctx context.Context, id ids.UUID, hash string) error {
	return s.exec(ctx, true, `UPDATE sign_in_method SET secret_hash = $2 WHERE sign_in_method_id = $1 AND deleted_at IS NULL`, id, hash)
}
func (s *Store) SetVerified(ctx context.Context, id ids.UUID, at time.Time) error {
	return s.exec(ctx, true, `UPDATE sign_in_method SET email_verified_at = $2 WHERE sign_in_method_id = $1 AND deleted_at IS NULL`, id, at)
}

func (s *Store) AddSession(ctx context.Context, x account.Session) error {
	return s.exec(ctx, false, `INSERT INTO session (token_hash, account_id, created_at, last_seen_at, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		x.TokenHash[:], x.AccountID, x.CreatedAt, x.LastSeenAt, x.ExpiresAt)
}
func (s *Store) Session(ctx context.Context, h [32]byte) (x account.Session, err error) {
	x.TokenHash = h
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT account_id, created_at, last_seen_at, expires_at FROM session WHERE token_hash = $1`, h[:]).
		Scan(&x.AccountID, &x.CreatedAt, &x.LastSeenAt, &x.ExpiresAt)
	return x, found(err)
}
func (s *Store) TouchSession(ctx context.Context, h [32]byte, seen, expires time.Time) error {
	return s.exec(ctx, true, `UPDATE session SET last_seen_at = $2, expires_at = $3 WHERE token_hash = $1`, h[:], seen, expires)
}
func (s *Store) EndSession(ctx context.Context, h [32]byte) error {
	return s.exec(ctx, false, `DELETE FROM session WHERE token_hash = $1`, h[:])
}
func (s *Store) EndSessions(ctx context.Context, id ids.UUID) error {
	return s.exec(ctx, false, `DELETE FROM session WHERE account_id = $1`, id)
}

func (s *Store) AddLink(ctx context.Context, l account.Link) error {
	return s.exec(ctx, false, `INSERT INTO sign_in_token (token_hash, sign_in_method_id, purpose, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		l.TokenHash[:], l.MethodID, string(l.Purpose), l.CreatedAt, l.ExpiresAt)
}
func (s *Store) Link(ctx context.Context, h [32]byte, p account.Purpose, now time.Time) (account.Link, error) {
	l := account.Link{TokenHash: h, Purpose: p}
	err := db.Q(ctx, s.pool).QueryRow(ctx, `SELECT sign_in_method_id, created_at, expires_at FROM sign_in_token
		WHERE token_hash = $1 AND purpose = $2 AND used_at IS NULL AND expires_at > $3`, h[:], string(p), now).Scan(&l.MethodID, &l.CreatedAt, &l.ExpiresAt)
	return l, found(err)
}
func (s *Store) UseLink(ctx context.Context, h [32]byte, at time.Time) error {
	return s.exec(ctx, true, `UPDATE sign_in_token SET used_at = $2 WHERE token_hash = $1 AND used_at IS NULL`, h[:], at)
}
func (s *Store) EndLinks(ctx context.Context, m ids.UUID, p account.Purpose, at time.Time) error {
	return s.exec(ctx, false, `UPDATE sign_in_token SET used_at = $3 WHERE sign_in_method_id = $1 AND purpose = $2 AND used_at IS NULL`, m, string(p), at)
}

func (s *Store) Record(ctx context.Context, kind string, id *ids.UUID, at time.Time) error {
	var who any
	if id != nil {
		who = *id
	}
	return s.exec(ctx, false, `INSERT INTO sign_in_event (account_id, kind, occurred_at) VALUES ($1, $2, $3)`, who, kind, at)
}
func (s *Store) Tidy(ctx context.Context, now time.Time) error {
	return db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM session WHERE expires_at <= $1`, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sign_in_token WHERE expires_at < $1`, now.Add(-account.KeepLinks)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM player_group_invitation WHERE expires_at < $1`, now.Add(-account.KeepLinks))
		return err
	})
}
