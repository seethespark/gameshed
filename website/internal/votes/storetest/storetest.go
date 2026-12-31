// Package storetest is the suite every votes.Store must pass.
package storetest

import (
	"context"
	"errors"
	"slices"
	"testing"

	"gameshed/internal/ids"
	"gameshed/internal/votes"
)

// Run runs the suite. open returns a store with no stars that knows the games "golf" and "moth",
// only moth released, and a way to make an account.
func Run(t *testing.T, open func(t *testing.T) (votes.Store, func(nickname string) ids.UUID)) {
	ctx := context.Background()
	s, person := open(t)
	sam, kit := person("Sam"), person("Kit")
	set := func(who ids.UUID, game string, on bool) {
		t.Helper()
		if err := s.Set(ctx, who, game, on); err != nil {
			t.Fatalf("Set %s %v = %v", game, on, err)
		}
	}
	stars := func(golf, moth int) {
		t.Helper()
		all, err := s.Standings(ctx)
		if err != nil || len(all) != 2 || all[0].Game != "golf" || all[1].Game != "moth" || all[0].Stars != golf || all[1].Stars != moth {
			t.Fatalf("Standings = %+v, %v; want golf %d and moth %d", all, err, golf, moth)
		}
		if all[0].Released != nil || all[1].Released == nil {
			t.Fatalf("Standings' releases = %+v", all)
		}
	}
	games := func(who ids.UUID, want ...string) {
		t.Helper()
		all, err := s.Of(ctx, who)
		var got []string
		for _, x := range all {
			got = append(got, x.Game)
			if x.At.IsZero() {
				t.Error("a star with no time")
			}
		}
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("Of = %v, %v; want %v", got, err, want)
		}
	}

	stars(0, 0)
	games(sam)
	set(sam, "moth", true)
	set(sam, "moth", true) // one each, however often
	set(sam, "golf", true)
	set(kit, "moth", true)
	stars(1, 2)
	games(sam, "golf", "moth")
	set(sam, "moth", false)
	set(sam, "moth", false)
	stars(1, 1)
	games(sam, "golf")
	set(sam, "moth", true) // and back again
	stars(1, 2)
	set(kit, "golf", false) // never given
	stars(1, 2)

	for _, on := range []bool{true, false} {
		if err := s.Set(ctx, sam, "nothing", on); !errors.Is(err, votes.ErrNotFound) {
			t.Errorf("Set for no such game, %v = %v", on, err)
		}
	}
}
