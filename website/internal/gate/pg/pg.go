// Package pg is the Postgres gate.Store.
package pg

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/gate"
	"gameshed/internal/ids"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ gate.Store = (*Store)(nil)

func (s *Store) tx(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	err := db.Run(ctx, s.pool, fn)
	switch db.Constraint(err) {
	case "player_group_staff_name_uq":
		return gate.ErrTaken
	case "gate_account_exception_account_fk", "player_group_membership_account_fk":
		return gate.ErrNotFound
	}
	return err
}

func (s *Store) exec(ctx context.Context, q string, args ...any) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, q, args...)
		if err == nil && tag.RowsAffected() == 0 {
			return gate.ErrNotFound
		}
		return err
	})
}

// Declare writes only what differs, as it runs whenever a copy of the server starts.
func (s *Store) Declare(ctx context.Context, ds []gate.Declaration) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		for _, d := range ds {
			if folder, ok := strings.CutPrefix(d.Key, "game."); ok {
				if _, err := tx.Exec(ctx, `INSERT INTO game AS g (folder, title, released_at) VALUES ($1, $2, CASE WHEN $3 THEN now() END)
					ON CONFLICT (folder) DO UPDATE SET title = EXCLUDED.title WHERE g.title <> EXCLUDED.title`, folder, d.Title, d.Open); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `INSERT INTO gate (gate_key, is_open) VALUES ($1, $2) ON CONFLICT (gate_key) DO NOTHING`, d.Key, d.Open); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) Rules(ctx context.Context) (r gate.Rules, err error) {
	q := db.Q(ctx, s.pool)
	rows, _ := q.Query(ctx, `SELECT g.gate_key, g.is_open, coalesce(t.position, 0), g.is_stopped FROM gate AS g LEFT JOIN tier AS t ON t.tier_id = g.minimum_tier_id ORDER BY g.gate_key`)
	if r.Gates, err = pgx.CollectRows(rows, func(x pgx.CollectableRow) (g gate.Gate, err error) {
		return g, x.Scan(&g.Key, &g.Open, &g.Tier, &g.Stopped)
	}); err != nil {
		return r, err
	}
	rows, _ = q.Query(ctx, `SELECT g.gate_key, e.account_id, e.is_allowed FROM gate_account_exception AS e JOIN gate AS g USING (gate_id)
		JOIN account AS a USING (account_id) WHERE a.deleted_at IS NULL ORDER BY e.created_at, e.account_id`)
	if r.Named, err = pgx.CollectRows(rows, func(x pgx.CollectableRow) (n gate.Named, err error) {
		return n, x.Scan(&n.Key, &n.Account, &n.Allowed)
	}); err != nil {
		return r, err
	}
	rows, _ = q.Query(ctx, `SELECT g.gate_key, e.player_group_id FROM gate_group_grant AS e JOIN gate AS g USING (gate_id) ORDER BY e.created_at, e.player_group_id`)
	r.Grants, err = pgx.CollectRows(rows, func(x pgx.CollectableRow) (g gate.Grant, err error) { return g, x.Scan(&g.Key, &g.Group) })
	return r, err
}

func (s *Store) SetGate(ctx context.Context, g gate.Gate) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE gate SET is_open = $2, is_stopped = $3, minimum_tier_id = (SELECT tier_id FROM tier WHERE position = $4)
			WHERE gate_key = $1 AND ($4 = 0 OR EXISTS (SELECT 1 FROM tier WHERE position = $4))`, g.Key, g.Open, g.Stopped, g.Tier)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return gate.ErrNotFound
		}
		if folder, ok := strings.CutPrefix(g.Key, "game."); ok && g.Open {
			_, err = tx.Exec(ctx, `UPDATE game SET released_at = now() WHERE folder = $1 AND released_at IS NULL`, folder)
		}
		return err
	})
}

func (s *Store) SetNamed(ctx context.Context, n gate.Named) error {
	return s.exec(ctx, `INSERT INTO gate_account_exception (gate_id, account_id, is_allowed) SELECT gate_id, $2, $3 FROM gate WHERE gate_key = $1
		ON CONFLICT (gate_id, account_id) DO UPDATE SET is_allowed = EXCLUDED.is_allowed`, n.Key, n.Account, n.Allowed)
}
func (s *Store) EndNamed(ctx context.Context, key string, account ids.UUID) error {
	return s.exec(ctx, `DELETE FROM gate_account_exception WHERE account_id = $2 AND gate_id = (SELECT gate_id FROM gate WHERE gate_key = $1)`, key, account)
}
func (s *Store) SetGrant(ctx context.Context, g gate.Grant, on bool) error {
	if !on {
		return s.exec(ctx, `DELETE FROM gate_group_grant WHERE player_group_id = $2 AND gate_id = (SELECT gate_id FROM gate WHERE gate_key = $1)`, g.Key, g.Group)
	}
	return s.exec(ctx, `INSERT INTO gate_group_grant AS x (gate_id, player_group_id) SELECT g.gate_id, p.player_group_id FROM gate AS g, player_group AS p
		WHERE g.gate_key = $1 AND p.player_group_id = $2 AND p.kind = 'staff' AND p.deleted_at IS NULL
		ON CONFLICT (gate_id, player_group_id) DO UPDATE SET player_group_id = x.player_group_id`, g.Key, g.Group)
}

func (s *Store) Tiers(ctx context.Context) ([]gate.Tier, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT name, position, is_available FROM tier WHERE deleted_at IS NULL ORDER BY position`)
	return pgx.CollectRows(rows, func(x pgx.CollectableRow) (t gate.Tier, err error) {
		return t, x.Scan(&t.Name, &t.Position, &t.Available)
	})
}

func (s *Store) Viewer(ctx context.Context, account ids.UUID) (gate.Viewer, error) {
	v := gate.Viewer{Account: account}
	q := db.Q(ctx, s.pool)
	if err := q.QueryRow(ctx, `SELECT greatest(o.position, (SELECT max(t.position) FROM player_group_membership AS m JOIN player_group AS g USING (player_group_id)
		       JOIN tier AS t ON t.tier_id = g.tier_id WHERE m.account_id = a.account_id AND m.deleted_at IS NULL AND g.deleted_at IS NULL))
		FROM account AS a JOIN tier AS o USING (tier_id) WHERE a.account_id = $1 AND a.deleted_at IS NULL`, account).Scan(&v.Tier); err != nil {
		if err == pgx.ErrNoRows {
			return gate.Viewer{}, gate.ErrNotFound
		}
		return gate.Viewer{}, err
	}
	rows, _ := q.Query(ctx, `SELECT player_group_id FROM player_group_membership AS m JOIN player_group AS g USING (player_group_id)
		WHERE m.account_id = $1 AND m.deleted_at IS NULL AND g.deleted_at IS NULL ORDER BY 1`, account)
	var err error
	v.Groups, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	return v, err
}

func (s *Store) Groups(ctx context.Context) ([]gate.Group, error) {
	rows, _ := db.Q(ctx, s.pool).Query(ctx, `SELECT g.player_group_id, g.name, coalesce(t.position, 0),
		       coalesce(array_agg(m.account_id ORDER BY m.created_at, m.account_id) FILTER (WHERE m.account_id IS NOT NULL), '{}')
		  FROM player_group AS g LEFT JOIN tier AS t USING (tier_id) LEFT JOIN player_group_membership AS m ON m.player_group_id = g.player_group_id AND m.deleted_at IS NULL
		 WHERE g.kind = 'staff' AND g.deleted_at IS NULL GROUP BY g.player_group_id, t.position ORDER BY lower(g.name)`)
	return pgx.CollectRows(rows, func(x pgx.CollectableRow) (g gate.Group, err error) {
		return g, x.Scan(&g.ID, &g.Name, &g.Tier, &g.Members)
	})
}
func (s *Store) AddGroup(ctx context.Context, id ids.UUID, name string) error {
	return s.exec(ctx, `INSERT INTO player_group (player_group_id, kind, name) VALUES ($1, 'staff', $2)`, id, name)
}
func (s *Store) SetGroupTier(ctx context.Context, id ids.UUID, tier int) error {
	return s.exec(ctx, `UPDATE player_group SET tier_id = (SELECT tier_id FROM tier WHERE position = $2)
		WHERE player_group_id = $1 AND kind = 'staff' AND deleted_at IS NULL AND ($2 = 0 OR EXISTS (SELECT 1 FROM tier WHERE position = $2))`, id, tier)
}
func (s *Store) EndGroup(ctx context.Context, id ids.UUID) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE player_group SET deleted_at = now() WHERE player_group_id = $1 AND kind = 'staff' AND deleted_at IS NULL`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return gate.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `UPDATE player_group_membership SET deleted_at = now() WHERE player_group_id = $1 AND deleted_at IS NULL`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM gate_group_grant WHERE player_group_id = $1`, id)
		return err
	})
}
func (s *Store) AddMember(ctx context.Context, group, account ids.UUID) error {
	return s.tx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		var isGroup, isAccount, isChild, isMember bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM player_group WHERE player_group_id = $1 AND kind = 'staff' AND deleted_at IS NULL),
			EXISTS (SELECT 1 FROM account WHERE account_id = $2 AND deleted_at IS NULL),
			EXISTS (SELECT 1 FROM guardianship WHERE child_account_id = $2 AND deleted_at IS NULL),
			EXISTS (SELECT 1 FROM player_group_membership WHERE player_group_id = $1 AND account_id = $2 AND deleted_at IS NULL)`, group, account).
			Scan(&isGroup, &isAccount, &isChild, &isMember); err != nil {
			return err
		}
		switch {
		case !isGroup || !isAccount:
			return gate.ErrNotFound
		case isChild:
			return gate.ErrChild
		case isMember:
			return nil
		}
		_, err := tx.Exec(ctx, `INSERT INTO player_group_membership (player_group_id, account_id, role) VALUES ($1, $2, 'member')`, group, account)
		return err
	})
}
func (s *Store) EndMember(ctx context.Context, group, account ids.UUID) error {
	return s.exec(ctx, `UPDATE player_group_membership AS m SET deleted_at = now() FROM player_group AS g
		WHERE g.player_group_id = m.player_group_id AND g.kind = 'staff' AND m.player_group_id = $1 AND m.account_id = $2 AND m.deleted_at IS NULL`, group, account)
}
