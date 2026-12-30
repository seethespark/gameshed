package pg

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"gameshed/internal/account"
	"gameshed/internal/db"
	"gameshed/internal/ids"
)

func (s *Store) list(ctx context.Context, q string, args ...any) ([]ids.UUID, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, q, args...)
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

func (s *Store) Unconfirmed(ctx context.Context, before time.Time, limit int) ([]ids.UUID, error) {
	return s.list(ctx, `SELECT a.account_id FROM account AS a
		 WHERE a.deleted_at IS NULL AND a.created_at < $1 AND NOT EXISTS
		       (SELECT 1 FROM sign_in_method AS m WHERE m.account_id = a.account_id AND m.deleted_at IS NULL
		           AND (m.kind <> 'password' OR m.email_verified_at IS NOT NULL))
		 ORDER BY a.account_id LIMIT $2`, before, limit)
}

// home is every live account with what it is kept with: its family, or itself.
const home = `WITH home AS (
	SELECT a.account_id, a.last_used_on, coalesce(f.player_group_id, a.account_id) AS household, f.player_group_id AS family
	  FROM account AS a
	  LEFT JOIN (SELECT m.account_id, m.player_group_id FROM player_group_membership AS m JOIN player_group AS g USING (player_group_id)
	              WHERE m.deleted_at IS NULL AND g.deleted_at IS NULL AND g.kind = 'family') AS f USING (account_id)
	 WHERE a.deleted_at IS NULL)`

// address is where an account can be written to: its confirmed password address, or Google's.
const address = `(SELECT m.email FROM sign_in_method AS m WHERE m.account_id = h.account_id AND m.deleted_at IS NULL AND m.email_verified_at IS NOT NULL
	ORDER BY m.kind = 'password' DESC, m.sign_in_method_id DESC LIMIT 1)`

// idle is one account of each household unused since $1, with no role in it.
const idle = home + ` SELECT (array_agg(h.account_id ORDER BY h.account_id))[1]
	  FROM home AS h LEFT JOIN deletion_warning AS w USING (account_id)
	 GROUP BY h.household
	HAVING max(h.last_used_on) <= $1
	   AND NOT EXISTS (SELECT 1 FROM account_role AS r JOIN home AS x USING (account_id) WHERE x.household = h.household)
	   AND `

func (s *Store) UnusedUnwarned(ctx context.Context, lastUsed time.Time, limit int) ([]ids.UUID, error) {
	return s.list(ctx, idle+`bool_or(w.account_id IS NULL) AND bool_or(`+address+` IS NOT NULL) ORDER BY 1 LIMIT $2`, lastUsed, limit)
}

func (s *Store) UnusedDue(ctx context.Context, lastUsed, warnedBy time.Time, limit int) ([]ids.UUID, error) {
	return s.list(ctx, idle+`bool_and(coalesce(w.sent_at <= $2, false)) ORDER BY 1 LIMIT $3`, lastUsed, warnedBy, limit)
}

func (s *Store) Household(ctx context.Context, id ids.UUID) (h account.Household, err error) {
	err = db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		// Locked first, so nobody's visit or role can slip in while we decide.
		if _, err := tx.Exec(ctx, home+` SELECT 1 FROM account WHERE account_id IN
			(SELECT account_id FROM home WHERE household = (SELECT household FROM home WHERE account_id = $1)) ORDER BY account_id FOR UPDATE`, id); err != nil {
			return err
		}
		rows, _ := tx.Query(ctx, home+` SELECT h.account_id, h.family, h.last_used_on, coalesce(`+address+`, ''),
			       EXISTS (SELECT 1 FROM guardianship AS g WHERE g.child_account_id = h.account_id AND g.deleted_at IS NULL),
			       EXISTS (SELECT 1 FROM account_role AS r WHERE r.account_id = h.account_id), w.sent_at
			  FROM home AS h LEFT JOIN deletion_warning AS w USING (account_id)
			 WHERE h.household = (SELECT household FROM home WHERE account_id = $1) ORDER BY h.account_id`, id)
		var family *ids.UUID
		var used time.Time
		var r account.Resident
		_, err := pgx.ForEachRow(rows, []any{&r.ID, &family, &used, &r.Email, &r.Child, &r.Exempt, &r.Warned}, func() error {
			if family != nil {
				h.Family = *family
			}
			if used.After(h.LastUsed) {
				h.LastUsed = used
			}
			h.Members = append(h.Members, r)
			r.Warned = nil
			return nil
		})
		if err == nil && len(h.Members) == 0 {
			err = account.ErrNotFound
		}
		return err
	})
	return h, err
}

func (s *Store) Warn(ctx context.Context, id ids.UUID, at time.Time) error {
	return s.exec(ctx, false, `INSERT INTO deletion_warning (account_id, sent_at) VALUES ($1, $2) ON CONFLICT (account_id) DO NOTHING`, id, at)
}

func (s *Store) ForgetWarnings(ctx context.Context) error {
	return s.exec(ctx, false, home+` DELETE FROM deletion_warning AS w USING home AS h WHERE h.account_id = w.account_id
		AND (SELECT max(x.last_used_on) FROM home AS x WHERE x.household = h.household) >= (w.sent_at AT TIME ZONE 'UTC')::date`)
}

func (s *Store) AddHandover(ctx context.Context, h account.Handover) error {
	return s.exec(ctx, false, `INSERT INTO login_handover (token_hash, account_id, asked_by_account_id, email, created_at, expires_at) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (account_id) DO UPDATE SET token_hash = excluded.token_hash, asked_by_account_id = excluded.asked_by_account_id,
		email = excluded.email, created_at = excluded.created_at, expires_at = excluded.expires_at`,
		h.TokenHash[:], h.Child, h.By, h.Email, h.CreatedAt, h.ExpiresAt)
}

func (s *Store) handover(ctx context.Context, where string, arg any, now time.Time) (h account.Handover, err error) {
	var hash []byte
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT token_hash, account_id, asked_by_account_id, email, created_at, expires_at FROM login_handover
		WHERE expires_at > $2 AND `+where, arg, now).Scan(&hash, &h.Child, &h.By, &h.Email, &h.CreatedAt, &h.ExpiresAt)
	copy(h.TokenHash[:], hash)
	return h, found(err)
}

func (s *Store) Handover(ctx context.Context, hash [32]byte, now time.Time) (account.Handover, error) {
	return s.handover(ctx, `token_hash = $1`, hash[:], now)
}
func (s *Store) HandoverOf(ctx context.Context, child ids.UUID, now time.Time) (account.Handover, error) {
	return s.handover(ctx, `account_id = $1`, child, now)
}
func (s *Store) EndHandover(ctx context.Context, child ids.UUID) error {
	return s.exec(ctx, true, `DELETE FROM login_handover WHERE account_id = $1`, child)
}

func (s *Store) EndChild(ctx context.Context, id ids.UUID) error {
	return s.exec(ctx, true, `UPDATE sign_in_method SET username = NULL, secret_hash = NULL, deleted_at = now()
		WHERE account_id = $1 AND kind = 'child' AND deleted_at IS NULL`, id)
}

func (s *Store) SetGrown(ctx context.Context, family, id ids.UUID) error {
	return s.exec(ctx, true, `UPDATE player_group_membership SET role = 'grown' WHERE player_group_id = $1 AND account_id = $2 AND deleted_at IS NULL`, family, id)
}
