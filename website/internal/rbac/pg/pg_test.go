package pg_test

import (
	"context"
	"sync"
	"testing"

	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/pgtest"
	"gameshed/internal/rbac"
	"gameshed/internal/rbac/pg"
	"gameshed/internal/rbac/storetest"
)

func accounts(t *testing.T, d *pgtest.DB) func() ids.UUID {
	return func() ids.UUID {
		id := ids.New()
		if _, err := d.Pool.Exec(context.Background(), `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, 'Moth', tier_id FROM tier WHERE name = 'free'`, id); err != nil {
			t.Fatal(err)
		}
		return id
	}
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (rbac.Store, func() ids.UUID) {
		d := pgtest.New(t)
		return pg.New(d.Pool), accounts(t, d)
	})
}

func administrators(t *testing.T, n int) (*pgtest.DB, *pg.Store, rbac.Role, []ids.UUID) {
	d, ctx := pgtest.New(t), context.Background()
	s, account := pg.New(d.Pool), accounts(t, d)
	admin := rbac.Role{ID: ids.New(), Name: "Administrator", System: true, Permissions: []string{rbac.RolesAssign}}
	if err := s.InsertPermission(ctx, rbac.RolesAssign); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRole(ctx, admin); err != nil {
		t.Fatal(err)
	}
	var who []ids.UUID
	for range n {
		id := account()
		if err := s.Grant(ctx, id, admin.ID); err != nil {
			t.Fatal(err)
		}
		who = append(who, id)
	}
	return d, s, admin, who
}

// The guard is the database's, so it holds for an account being stopped or deleted, which this
// store never sees.
func TestTheLastHolderCannotBeStoppedOrDeleted(t *testing.T) {
	d, _, _, who := administrators(t, 2)
	ctx := context.Background()
	if _, err := d.Pool.Exec(ctx, `UPDATE account SET is_active = false WHERE account_id = $1`, who[0]); err != nil {
		t.Errorf("stopping one of two: %v", err)
	}
	for what, q := range map[string]string{"stopping": `is_active = false`, "deleting": `deleted_at = now()`} {
		if _, err := d.Pool.Exec(ctx, `UPDATE account SET `+q+` WHERE account_id = $1`, who[1]); db.Constraint(err) != "role_last_holder_ck" {
			t.Errorf("%s the last holder = %v", what, err)
		}
	}
}

// Two administrators who remove each other at the same moment must not both succeed.
func TestRemovingEachOtherAtOnce(t *testing.T) {
	_, s, admin, who := administrators(t, 2)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() { errs[i] = s.Revoke(context.Background(), who[i], admin.ID) })
	}
	wg.Wait()
	if left, _ := s.Holders(context.Background(), admin.ID); len(left) != 1 {
		t.Errorf("%d administrators left: %v", len(left), errs)
	}
}
