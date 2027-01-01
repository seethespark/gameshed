package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"gameshed/internal/account"
	"gameshed/internal/db"
	"gameshed/internal/ids"
)

func (s *Store) AddFamily(ctx context.Context, family, owner ids.UUID) error {
	return s.InTx(ctx, func(ctx context.Context) error {
		if err := s.exec(ctx, false, `INSERT INTO player_group (player_group_id, kind) VALUES ($1, 'family')`, family); err != nil {
			return err
		}
		return s.exec(ctx, false, `INSERT INTO player_group_membership (player_group_id, account_id, role) VALUES ($1, $2, 'owner')`, family, owner)
	})
}

func (s *Store) FamilyOf(ctx context.Context, id ids.UUID) (f account.Family, err error) {
	q := db.Q(ctx, s.pool)
	if err := q.QueryRow(ctx, `SELECT g.player_group_id FROM player_group_membership AS m JOIN player_group AS g USING (player_group_id)
		WHERE m.account_id = $1 AND m.deleted_at IS NULL AND g.kind = 'family' AND g.deleted_at IS NULL`, id).Scan(&f.ID); err != nil {
		return account.Family{}, found(err)
	}
	rows, _ := q.Query(ctx, `SELECT a.account_id, a.nickname, a.is_active, a.last_used_on, m.role = 'owner', m.role = 'grown', coalesce(c.username, ''),
		       EXISTS (SELECT 1 FROM guardianship AS g WHERE g.child_account_id = a.account_id AND g.deleted_at IS NULL)
		  FROM player_group_membership AS m JOIN account AS a USING (account_id)
		  LEFT JOIN sign_in_method AS c ON c.account_id = a.account_id AND c.kind = 'child' AND c.deleted_at IS NULL
		 WHERE m.player_group_id = $1 AND m.deleted_at IS NULL AND a.deleted_at IS NULL ORDER BY a.account_id`, f.ID)
	if f.Members, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (m account.Member, err error) {
		return m, r.Scan(&m.ID, &m.Nickname, &m.Active, &m.LastUsedOn, &m.Owner, &m.Grown, &m.Username, &m.Child)
	}); err != nil {
		return account.Family{}, err
	}
	rows, _ = q.Query(ctx, `SELECT g.guardian_account_id, g.child_account_id, g.responsibility_confirmed_at, g.may_play_with_friends, g.invitations_paused
		  FROM guardianship AS g JOIN player_group_membership AS m ON m.account_id = g.child_account_id AND m.deleted_at IS NULL
		 WHERE m.player_group_id = $1 AND g.deleted_at IS NULL ORDER BY g.guardianship_id`, f.ID)
	f.Guardianships, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (g account.Guardianship, err error) {
		return g, r.Scan(&g.Guardian, &g.Child, &g.ConfirmedAt, &g.MayPlay, &g.Paused)
	})
	return f, err
}

func (s *Store) SetOwner(ctx context.Context, family, id ids.UUID) error {
	return s.InTx(ctx, func(ctx context.Context) error {
		if err := s.exec(ctx, false, `UPDATE player_group_membership SET role = 'member' WHERE player_group_id = $1 AND role = 'owner' AND deleted_at IS NULL`, family); err != nil {
			return err
		}
		return s.exec(ctx, true, `UPDATE player_group_membership SET role = 'owner' WHERE player_group_id = $1 AND account_id = $2 AND deleted_at IS NULL`, family, id)
	})
}

func (s *Store) EndFamily(ctx context.Context, family ids.UUID) error {
	return s.InTx(ctx, func(ctx context.Context) error {
		if err := s.exec(ctx, false, `UPDATE player_group_membership SET deleted_at = now() WHERE player_group_id = $1 AND deleted_at IS NULL`, family); err != nil {
			return err
		}
		return s.exec(ctx, true, `UPDATE player_group SET deleted_at = now() WHERE player_group_id = $1 AND deleted_at IS NULL`, family)
	})
}

func (s *Store) AddMember(ctx context.Context, family, id ids.UUID) error {
	return s.exec(ctx, false, `INSERT INTO player_group_membership (player_group_id, account_id, role) VALUES ($1, $2, 'member')`, family, id)
}
func (s *Store) EndMember(ctx context.Context, family, id ids.UUID) error {
	return s.exec(ctx, true, `UPDATE player_group_membership SET deleted_at = now() WHERE player_group_id = $1 AND account_id = $2 AND deleted_at IS NULL`, family, id)
}

func (s *Store) AddGuardian(ctx context.Context, g account.Guardianship) error {
	return s.exec(ctx, false, `INSERT INTO guardianship (guardian_account_id, child_account_id, responsibility_confirmed_at, may_play_with_friends) VALUES ($1, $2, $3, $4)`,
		g.Guardian, g.Child, g.ConfirmedAt, g.MayPlay)
}
func (s *Store) SetMayPlay(ctx context.Context, guardian, child ids.UUID, agree bool) error {
	return s.exec(ctx, true, `UPDATE guardianship SET may_play_with_friends = $3 WHERE guardian_account_id = $1 AND child_account_id = $2 AND deleted_at IS NULL`, guardian, child, agree)
}
func (s *Store) SetPaused(ctx context.Context, id ids.UUID, paused bool) error {
	return s.exec(ctx, true, `UPDATE account SET invitations_paused = $2 WHERE account_id = $1 AND deleted_at IS NULL`, id, paused)
}
func (s *Store) SetChildPaused(ctx context.Context, guardian, child ids.UUID, paused bool) error {
	return s.exec(ctx, true, `UPDATE guardianship SET invitations_paused = $3 WHERE guardian_account_id = $1 AND child_account_id = $2 AND deleted_at IS NULL`, guardian, child, paused)
}
func (s *Store) Paused(ctx context.Context, id ids.UUID) (p account.Paused, err error) {
	err = db.Q(ctx, s.pool).QueryRow(ctx, `SELECT invitations_paused,
		EXISTS (SELECT 1 FROM guardianship AS g WHERE g.child_account_id = $1 AND g.deleted_at IS NULL AND g.invitations_paused)
		FROM account WHERE account_id = $1 AND deleted_at IS NULL`, id).Scan(&p.Own, &p.GrownUp)
	return p, found(err)
}
func (s *Store) EndGuardian(ctx context.Context, guardian, child ids.UUID) error {
	return s.exec(ctx, true, `UPDATE guardianship SET deleted_at = now() WHERE guardian_account_id = $1 AND child_account_id = $2 AND deleted_at IS NULL`, guardian, child)
}

func (s *Store) AddInvitation(ctx context.Context, i account.Invitation) error {
	return s.InTx(ctx, func(ctx context.Context) error {
		if err := s.exec(ctx, false, `DELETE FROM player_group_invitation WHERE player_group_id = $1 AND accepted_by_account_id IS NULL`, i.FamilyID); err != nil {
			return err
		}
		return s.exec(ctx, false, `INSERT INTO player_group_invitation (player_group_id, invited_by_account_id, token_hash, created_at, expires_at) VALUES ($1, $2, $3, $4, $5)`,
			i.FamilyID, i.By, i.TokenHash[:], i.CreatedAt, i.ExpiresAt)
	})
}
func (s *Store) Invitation(ctx context.Context, h [32]byte, now time.Time) (account.Invitation, error) {
	i := account.Invitation{TokenHash: h}
	err := db.Q(ctx, s.pool).QueryRow(ctx, `SELECT player_group_id, invited_by_account_id, created_at, expires_at FROM player_group_invitation
		WHERE token_hash = $1 AND accepted_by_account_id IS NULL AND expires_at > $2`, h[:], now).Scan(&i.FamilyID, &i.By, &i.CreatedAt, &i.ExpiresAt)
	return i, found(err)
}
func (s *Store) UseInvitation(ctx context.Context, h [32]byte, by ids.UUID) error {
	return s.exec(ctx, true, `UPDATE player_group_invitation SET accepted_by_account_id = $2 WHERE token_hash = $1 AND accepted_by_account_id IS NULL`, h[:], by)
}

func (s *Store) Held(ctx context.Context, id ids.UUID) (h account.Held, err error) {
	q := db.Q(ctx, s.pool)
	var used time.Time
	if err := q.QueryRow(ctx, `SELECT a.nickname, a.created_at, a.last_used_on, coalesce(max(m.email), ''), coalesce(max(m.username), ''), coalesce(max(m.google_subject), '')
		  FROM account AS a LEFT JOIN sign_in_method AS m ON m.account_id = a.account_id AND m.deleted_at IS NULL
		 WHERE a.account_id = $1 AND a.deleted_at IS NULL GROUP BY a.account_id`, id).Scan(&h.Nickname, &h.JoinedAt, &used, &h.Email, &h.Username, &h.Google); err != nil {
		return account.Held{}, found(err)
	}
	h.LastUsed = used.Format(time.DateOnly)
	rows, _ := q.Query(ctx, `SELECT created_at FROM session WHERE account_id = $1 ORDER BY created_at`, id)
	sessions, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	rows, _ = q.Query(ctx, `SELECT kind, occurred_at FROM sign_in_event WHERE account_id = $1 ORDER BY occurred_at, sign_in_event_id`, id)
	events, err2 := pgx.CollectRows(rows, func(r pgx.CollectableRow) (e account.HeldEvent, err error) { return e, r.Scan(&e.Kind, &e.At) })
	h.Sessions, h.Events = sessions, events
	return h, errors.Join(err, err2)
}
