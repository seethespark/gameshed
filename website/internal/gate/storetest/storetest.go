// Package storetest is the suite every gate.Store must pass.
package storetest

import (
	"context"
	"errors"
	"slices"
	"testing"

	"gameshed/internal/gate"
	"gameshed/internal/ids"
)

// Run runs the suite. open returns an empty store and a way to make an account.
func Run(t *testing.T, open func(t *testing.T) (s gate.Store, account func(child bool) ids.UUID)) {
	ctx := context.Background()
	is := func(t *testing.T, what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s = %v, want %v", what, err, want)
		}
	}
	declared := []gate.Declaration{{Key: "game.balloons", Title: "Balloons", Open: true}, {Key: "game.new", Title: "New"}, {Key: "feature.votes"}}
	t.Run("gates", func(t *testing.T) {
		s, _ := open(t)
		is(t, "Declare", s.Declare(ctx, declared), nil)
		want := []gate.Gate{{Key: "feature.votes"}, {Key: "game.balloons", Open: true}, {Key: "game.new"}}
		if r, err := s.Rules(ctx); err != nil || !slices.Equal(r.Gates, want) {
			t.Errorf("Rules = %+v, %v", r, err)
		}
		changed := gate.Gate{Key: "game.balloons", Tier: 2, Stopped: true}
		is(t, "SetGate", s.SetGate(ctx, changed), nil)
		is(t, "SetGate for nothing", s.SetGate(ctx, gate.Gate{Key: "game.nothing"}), gate.ErrNotFound)
		is(t, "SetGate to no such tier", s.SetGate(ctx, gate.Gate{Key: "game.new", Tier: 9}), gate.ErrNotFound)
		declared[0].Title = "Balloons Two"
		is(t, "Declare again", s.Declare(ctx, declared), nil) // as every start does: it must not undo a choice
		if r, _ := s.Rules(ctx); r.Gates[1] != changed || r.Gates[2].Open {
			t.Errorf("after declaring again = %+v", r.Gates)
		}
		if ts, err := s.Tiers(ctx); err != nil || len(ts) != 2 || ts[0] != (gate.Tier{Name: "free", Position: 1, Available: true}) || ts[1].Available {
			t.Errorf("Tiers = %+v, %v", ts, err)
		}
	})
	t.Run("names", func(t *testing.T) {
		s, account := open(t)
		is(t, "Declare", s.Declare(ctx, declared), nil)
		a := account(false)
		is(t, "SetNamed", s.SetNamed(ctx, gate.Named{Key: "game.new", Account: a, Allowed: true}), nil)
		is(t, "SetNamed again", s.SetNamed(ctx, gate.Named{Key: "game.new", Account: a}), nil)
		is(t, "SetNamed for nobody", s.SetNamed(ctx, gate.Named{Key: "game.new", Account: ids.New()}), gate.ErrNotFound)
		is(t, "SetNamed for nothing", s.SetNamed(ctx, gate.Named{Key: "game.nothing", Account: a}), gate.ErrNotFound)
		if r, _ := s.Rules(ctx); len(r.Named) != 1 || r.Named[0] != (gate.Named{Key: "game.new", Account: a}) {
			t.Errorf("Named = %+v", r.Named)
		}
		is(t, "EndNamed", s.EndNamed(ctx, "game.new", a), nil)
		is(t, "EndNamed again", s.EndNamed(ctx, "game.new", a), gate.ErrNotFound)
	})
	t.Run("groups", func(t *testing.T) {
		s, account := open(t)
		is(t, "Declare", s.Declare(ctx, declared), nil)
		testers, helpers, a, b := ids.New(), ids.New(), account(false), account(false)
		is(t, "AddGroup", s.AddGroup(ctx, testers, "Testers"), nil)
		is(t, "AddGroup", s.AddGroup(ctx, helpers, "helpers"), nil)
		is(t, "AddGroup with a name taken", s.AddGroup(ctx, ids.New(), "TESTERS"), gate.ErrTaken)
		is(t, "AddMember", s.AddMember(ctx, testers, a), nil)
		is(t, "AddMember again", s.AddMember(ctx, testers, a), nil)
		is(t, "AddMember, a child", s.AddMember(ctx, testers, account(true)), gate.ErrChild)
		is(t, "AddMember, nobody", s.AddMember(ctx, testers, ids.New()), gate.ErrNotFound)
		is(t, "AddMember to nothing", s.AddMember(ctx, ids.New(), a), gate.ErrNotFound)
		is(t, "SetGroupTier", s.SetGroupTier(ctx, testers, 2), nil)
		is(t, "SetGroupTier to no such tier", s.SetGroupTier(ctx, testers, 9), gate.ErrNotFound)
		is(t, "SetGrant", s.SetGrant(ctx, gate.Grant{Key: "game.new", Group: testers}, true), nil)
		is(t, "SetGrant again", s.SetGrant(ctx, gate.Grant{Key: "game.new", Group: testers}, true), nil)
		is(t, "SetGrant for nothing", s.SetGrant(ctx, gate.Grant{Key: "game.nothing", Group: testers}, true), gate.ErrNotFound)
		is(t, "SetGrant to nothing", s.SetGrant(ctx, gate.Grant{Key: "game.new", Group: ids.New()}, true), gate.ErrNotFound)
		if r, _ := s.Rules(ctx); len(r.Grants) != 1 || r.Grants[0] != (gate.Grant{Key: "game.new", Group: testers}) {
			t.Errorf("Grants = %+v", r.Grants)
		}
		gs, err := s.Groups(ctx)
		if err != nil || len(gs) != 2 || gs[0].ID != helpers || len(gs[0].Members) != 0 || gs[1].Tier != 2 || !slices.Equal(gs[1].Members, []ids.UUID{a}) {
			t.Errorf("Groups = %+v, %v", gs, err)
		}
		if v, err := s.Viewer(ctx, a); err != nil || v.Account != a || v.Tier != 2 || !slices.Equal(v.Groups, []ids.UUID{testers}) {
			t.Errorf("Viewer = %+v, %v", v, err)
		}
		if v, err := s.Viewer(ctx, b); err != nil || v.Tier != 1 || len(v.Groups) != 0 {
			t.Errorf("Viewer in no group = %+v, %v", v, err)
		}
		_, err = s.Viewer(ctx, ids.New())
		is(t, "Viewer for nobody", err, gate.ErrNotFound)
		is(t, "EndMember", s.EndMember(ctx, testers, a), nil)
		is(t, "EndMember again", s.EndMember(ctx, testers, a), gate.ErrNotFound)
		is(t, "EndGroup", s.EndGroup(ctx, testers), nil)
		is(t, "EndGroup again", s.EndGroup(ctx, testers), gate.ErrNotFound)
		if r, _ := s.Rules(ctx); len(r.Grants) != 0 {
			t.Error("a group that has gone still opens a gate")
		}
		is(t, "AddGroup with its name", s.AddGroup(ctx, ids.New(), "Testers"), nil)
	})
}
