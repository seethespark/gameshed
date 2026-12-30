// Package storetest is the suite every usage.Store must pass.
package storetest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/usage"
)

func day(n int) time.Time { return time.Date(2026, 12, n, 0, 0, 0, 0, time.UTC) }

// Run runs the suite. open returns an empty store knowing the games moth and golf, a way to make an
// account and a way to delete one.
func Run(t *testing.T, open func(t *testing.T) (s usage.Store, account func() ids.UUID)) {
	ctx := context.Background()
	is := func(t *testing.T, what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s = %v, want %v", what, err, want)
		}
	}
	visits := func(t *testing.T, s usage.Store) []usage.Visit {
		t.Helper()
		vs, err := s.Visits(ctx, day(1), day(31))
		if err != nil {
			t.Fatal(err)
		}
		return vs
	}

	t.Run("visits", func(t *testing.T) {
		s, account := open(t)
		a := account()
		v := usage.Visit{ID: ids.New(), Game: "moth", Build: "abc", Audience: usage.Player, Account: a, Day: day(10), ActiveSeconds: 5}
		is(t, "Update of nothing", s.Update(ctx, v), usage.ErrNotFound)
		is(t, "Add", s.Add(ctx, v), nil)
		is(t, "Add for no such game", s.Add(ctx, usage.Visit{ID: ids.New(), Game: "chess", Audience: usage.Visitor, Day: day(10)}), usage.ErrNotFound)
		is(t, "Add again", s.Add(ctx, usage.Visit{ID: v.ID, Game: "golf", Audience: usage.Visitor, Day: day(11), ActiveSeconds: 99}), nil)
		if got := visits(t, s); len(got) != 1 || got[0] != v {
			t.Fatalf("Visits = %+v", got)
		}
		up := usage.Visit{ID: v.ID, Game: "golf", ActiveSeconds: 50}
		is(t, "Update as another game", s.Update(ctx, up), usage.ErrNotFound)
		up.Game, up.ReadyMS, up.HadError = "moth", 800, true
		is(t, "Update", s.Update(ctx, up), nil)
		// Lower, later and calmer changes nothing. Nor does anything else about it.
		is(t, "Update lower", s.Update(ctx, usage.Visit{ID: v.ID, Game: "moth", ActiveSeconds: 10, ReadyMS: 5, Audience: usage.Child, Day: day(20)}), nil)
		v.ActiveSeconds, v.ReadyMS, v.HadError = 50, 800, true
		if got := visits(t, s); got[0] != v {
			t.Errorf("after updates = %+v, want %+v", got[0], v)
		}
		is(t, "Update far too fast", s.Update(ctx, usage.Visit{ID: v.ID, Game: "moth", ActiveSeconds: 40000}), nil)
		if got := visits(t, s); got[0].ActiveSeconds != 50+usage.MaxRise {
			t.Errorf("one message added %d seconds", got[0].ActiveSeconds-50)
		}
		if got, err := s.Visits(ctx, day(11), day(12)); err != nil || len(got) != 0 {
			t.Errorf("another day = %+v, %v", got, err)
		}
		if got, err := s.Of(ctx, a); err != nil || len(got) != 1 || got[0].ID != v.ID {
			t.Errorf("Of = %+v, %v", got, err)
		}
	})

	t.Run("totals", func(t *testing.T) {
		s, _ := open(t)
		row := usage.Total{Game: "moth", Period: usage.Day, Start: day(10), Audience: usage.All, Visits: 7, Players: usage.Hidden, Returning: 0,
			TotalSeconds: 70, MedianSeconds: 10, MedianReadyMS: usage.Hidden, P95ReadyMS: usage.Hidden, ErrorVisits: 1}
		part := row
		part.Audience = usage.Visitor
		golf := row
		golf.Game = "golf"
		is(t, "Keep", s.Keep(ctx, []usage.Total{row, part, golf}), nil)
		// Worked out again, the split has gone. So must its row, and nothing else.
		row.Visits = 8
		is(t, "Keep again", s.Keep(ctx, []usage.Total{row}), nil)
		got, err := s.Totals(ctx, usage.Day, day(10), day(11))
		slices.SortFunc(got, usage.Order)
		if err != nil || !slices.Equal(got, []usage.Total{golf, row}) {
			t.Errorf("Totals = %+v, %v", got, err)
		}
		if got, err := s.Totals(ctx, usage.Week, day(1), day(31)); err != nil || len(got) != 0 {
			t.Errorf("weeks = %+v, %v", got, err)
		}
	})

	t.Run("faults", func(t *testing.T) {
		s, _ := open(t)
		f := usage.Fault{Game: "moth", Message: "x is not a function", Position: "index.html:10:2", Browser: "Chrome", Build: "abc"}
		is(t, "Break", s.Break(ctx, f, "one", day(10)), nil)
		f.Browser, f.Build = "Safari", "def"
		is(t, "Break again", s.Break(ctx, f, "one", day(12)), nil)
		server := usage.Fault{Message: "an admin page failed", Position: "admin.go:1", Browser: "server"}
		is(t, "Break in the server", s.Break(ctx, server, "two", day(11)), nil)
		got, err := s.Faults(ctx)
		want := []usage.Known{{Fault: f, Count: 2, First: day(10), Last: day(12)}, {Fault: server, Count: 1, First: day(11), Last: day(11)}}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("Faults = %+v, %v, want %+v", got, err, want)
		}
		for i := range usage.MaxFaults + 10 {
			if err := s.Break(ctx, f, fmt.Sprint("made up ", i), day(1)); err != nil {
				t.Fatal(err)
			}
		}
		is(t, "Break a known one when full", s.Break(ctx, f, "one", day(13)), nil)
		if got, _ := s.Faults(ctx); len(got) != usage.MaxFaults || got[0].Count != 3 {
			t.Errorf("%d faults, the first counted %d", len(got), got[0].Count)
		}
	})

	t.Run("forgetting", func(t *testing.T) {
		s, _ := open(t)
		for _, n := range []int{4, 5} {
			is(t, "Add", s.Add(ctx, usage.Visit{ID: ids.New(), Game: "moth", Audience: usage.Visitor, Day: day(n)}), nil)
			is(t, "Break", s.Break(ctx, usage.Fault{Message: fmt.Sprint(n)}, fmt.Sprint(n), day(n)), nil)
		}
		row := usage.Total{Game: "moth", Period: usage.Day, Start: day(4), Audience: usage.All, Visits: 1}
		is(t, "Keep", s.Keep(ctx, []usage.Total{row}), nil)
		is(t, "Forget", s.Forget(ctx, day(5), day(5)), nil)
		if got := visits(t, s); len(got) != 1 || got[0].Day != day(5) {
			t.Errorf("Visits = %+v", got)
		}
		if got, _ := s.Faults(ctx); len(got) != 1 || got[0].Message != "5" {
			t.Errorf("Faults = %+v", got)
		}
		if got, _ := s.Totals(ctx, usage.Day, day(1), day(31)); len(got) != 1 {
			t.Errorf("totals are for good, but Totals = %+v", got)
		}
	})
}
