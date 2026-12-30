// Package pg is the Postgres rbac.Store, on the permission, role, role_permission and
// account_role tables. The last-holder guard is the database's:
// a deferred constraint trigger, so it holds whatever path a change takes.
package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/rbac"
)

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ rbac.Store = (*Store)(nil)

func mapErr(err error) error {
	switch db.Constraint(err) {
	case "":
		return err
	case "role_name_uq":
		return rbac.ErrRoleExists
	case "role_name_ck":
		return rbac.ErrRoleInvalid
	case "role_permission_permission_fk":
		return rbac.ErrUnknownPermission
	case "account_role_account_fk", "account_role_role_fk", "role_permission_role_fk":
		return rbac.ErrNotFound
	case "role_fixed_ck":
		return rbac.ErrSystemRole
	case "role_last_holder_ck":
		return rbac.ErrLastHolder
	}
	return err
}

func (s *Store) Permissions(ctx context.Context) ([]rbac.PermissionState, error) {
	rows, err := db.Q(ctx, s.pool).Query(ctx, `SELECT permission_code, is_retired FROM permission ORDER BY permission_code`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (p rbac.PermissionState, err error) {
		err = r.Scan(&p.Code, &p.Retired)
		return
	})
}

func (s *Store) InsertPermission(ctx context.Context, code string) error {
	return mapErr(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO permission (permission_code) VALUES ($1) ON CONFLICT (permission_code) DO NOTHING`, code)
		return err
	}))
}

func (s *Store) SetPermissionRetired(ctx context.Context, code string, retired bool) error {
	return mapErr(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE permission SET is_retired = $2 WHERE permission_code = $1`, code, retired)
		if err == nil && tag.RowsAffected() == 0 {
			return rbac.ErrNotFound
		}
		return err
	}))
}

const rolesSQL = `SELECT r.role_id, r.name, r.is_system,
		coalesce(array_agg(p.permission_code ORDER BY p.permission_code) FILTER (WHERE p.permission_code IS NOT NULL), '{}')
	FROM role r LEFT JOIN role_permission p ON p.role_id = r.role_id
	WHERE r.deleted_at IS NULL %s GROUP BY r.role_id ORDER BY lower(r.name)`

func scanRoles(rows pgx.Rows) ([]rbac.Role, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (x rbac.Role, err error) {
		err = r.Scan(&x.ID, &x.Name, &x.System, &x.Permissions)
		return
	})
}

func (s *Store) Roles(ctx context.Context) ([]rbac.Role, error) {
	rows, err := db.Q(ctx, s.pool).Query(ctx, fmt.Sprintf(rolesSQL, ""))
	if err != nil {
		return nil, err
	}
	return scanRoles(rows)
}

func setPermissions(ctx context.Context, tx pgx.Tx, role ids.UUID, permissions []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_permission WHERE role_id = $1 AND permission_code <> ALL ($2)`, role, permissions); err != nil {
		return err
	}
	for _, p := range permissions {
		if _, err := tx.Exec(ctx, `INSERT INTO role_permission (role_id, permission_code) VALUES ($1, $2) ON CONFLICT DO NOTHING`, role, p); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateRole(ctx context.Context, r rbac.Role) error {
	return mapErr(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO role (role_id, name, is_system) VALUES ($1, $2, $3)`, r.ID, r.Name, r.System); err != nil {
			return err
		}
		return setPermissions(ctx, tx, r.ID, r.Permissions)
	}))
}

func (s *Store) one(ctx context.Context, sql string, args ...any) error {
	return mapErr(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, sql, args...)
		if err == nil && tag.RowsAffected() == 0 {
			return rbac.ErrNotFound
		}
		return err
	}))
}

func (s *Store) RenameRole(ctx context.Context, id ids.UUID, name string) error {
	return s.one(ctx, `UPDATE role SET name = $2 WHERE role_id = $1 AND deleted_at IS NULL`, id, name)
}

func (s *Store) SetRolePermissions(ctx context.Context, id ids.UUID, permissions []string) error {
	return mapErr(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var live bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE role_id = $1 AND deleted_at IS NULL)`, id).Scan(&live); err != nil {
			return err
		}
		if !live {
			return rbac.ErrNotFound
		}
		return setPermissions(ctx, tx, id, permissions)
	}))
}

func (s *Store) DeleteRole(ctx context.Context, id ids.UUID) error {
	return s.one(ctx, `UPDATE role SET deleted_at = now() WHERE role_id = $1 AND deleted_at IS NULL`, id)
}

func (s *Store) Held(ctx context.Context, account ids.UUID) ([]rbac.Role, error) {
	rows, err := db.Q(ctx, s.pool).Query(ctx, fmt.Sprintf(rolesSQL, `AND r.role_id IN (SELECT role_id FROM account_role WHERE account_id = $1)`), account)
	if err != nil {
		return nil, err
	}
	return scanRoles(rows)
}

func (s *Store) Holders(ctx context.Context, role ids.UUID) ([]ids.UUID, error) {
	rows, err := db.Q(ctx, s.pool).Query(ctx, `SELECT a.account_id FROM account_role a JOIN role r ON r.role_id = a.role_id AND r.deleted_at IS NULL
		WHERE a.role_id = $1 ORDER BY a.account_id`, role)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

func (s *Store) Grant(ctx context.Context, account, role ids.UUID) error {
	return mapErr(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		var live bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM role WHERE role_id = $1 AND deleted_at IS NULL)`, role).Scan(&live); err != nil {
			return err
		}
		if !live {
			return rbac.ErrNotFound
		}
		_, err := tx.Exec(ctx, `INSERT INTO account_role (account_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, account, role)
		return err
	}))
}

func (s *Store) Revoke(ctx context.Context, account, role ids.UUID) error {
	err := mapErr(db.Run(ctx, s.pool, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM account_role WHERE account_id = $1 AND role_id = $2`, account, role)
		return err
	}))
	if errors.Is(err, rbac.ErrNotFound) {
		return nil
	}
	return err
}
