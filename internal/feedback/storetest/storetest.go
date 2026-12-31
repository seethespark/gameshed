// Package storetest is the suite every feedback.Store must pass.
package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/feedback"
	"gameshed/internal/ids"
)

// Run runs the suite. open returns an empty store that knows the games "moth" and "golf", and a way
// to make an account of a nickname.
func Run(t *testing.T, open func(t *testing.T) (feedback.Store, func(nickname string) ids.UUID)) {
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	is := func(t *testing.T, what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("%s = %v, want %v", what, err, want)
		}
	}

	t.Run("feedback", func(t *testing.T) {
		s, person := open(t)
		sam, kit := person("Sam"), person("Kit")
		add := func(who ids.UUID, child bool, game string, score int, comment string, at time.Time) {
			t.Helper()
			is(t, "Add", s.Add(ctx, feedback.Feedback{ID: ids.New(), Account: who, Child: child, Game: game, Score: score, Comment: comment, Path: "/" + game, Build: "b", At: at}), nil)
		}
		add(sam, false, "moth", 5, "Lovely", now.AddDate(-3, 0, 0))
		add(sam, false, "", 0, "The shed", now.Add(time.Second))
		add(kit, true, "moth", 2, "", now.Add(2*time.Second))
		is(t, "Add for no such game", s.Add(ctx, feedback.Feedback{ID: ids.New(), Account: sam, Game: "nothing", Score: 1, At: now}), feedback.ErrNotFound)

		all, err := s.List(ctx, "", 10)
		is(t, "List", err, nil)
		if len(all) != 3 || all[0].Nickname != "" || !all[0].Child || all[0].Score != 2 || all[1].Nickname != "Sam" || all[1].Game != "" || all[2].Comment != "Lovely" {
			t.Fatalf("List = %+v", all)
		}
		for game, want := range map[string]int{"moth": 2, feedback.Shed: 1, "golf": 0} {
			if got, err := s.List(ctx, game, 10); err != nil || len(got) != want {
				t.Errorf("List(%q) = %d, %v", game, len(got), err)
			}
		}
		if got, err := s.List(ctx, "", 1); err != nil || len(got) != 1 {
			t.Errorf("the limit: %d, %v", len(got), err)
		}

		months, err := s.Months(ctx, now.AddDate(0, -1, 0))
		is(t, "Months", err, nil)
		if len(months) != 1 || months[0].Game != "moth" || months[0].Count != 1 || months[0].Sum != 2 || !months[0].Month.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("Months = %+v", months)
		}

		is(t, "Scrub", s.Scrub(ctx, now.AddDate(-2, 0, 0)), nil)
		mine, err := s.Of(ctx, sam)
		is(t, "Of", err, nil)
		if len(mine) != 2 || mine[0].Comment != "" || mine[0].Score != 5 || mine[1].Comment != "The shed" {
			t.Errorf("after scrubbing, Of = %+v", mine)
		}
	})

	t.Run("concerns", func(t *testing.T) {
		s, person := open(t)
		sam, kit, boss := person("Sam"), person("Kit"), person("Boss")
		made := now.Add(-time.Hour)
		first := feedback.Concern{ID: ids.New(), By: kit, ByName: "Kit", ByChild: true, Kind: feedback.BadName, At: now,
			Room: ids.New(), Game: "golf", RoomMade: &made, Players: []feedback.Present{
				{Account: sam, Name: "Sam", Seat: 0, Maker: true, Asked: made, Admitted: &made},
				{Account: kit, Name: "Kit", Seat: -1, Asked: now}}}
		second := feedback.Concern{ID: ids.New(), By: sam, ByName: "Sam", Kind: feedback.SomethingElse, At: now.Add(time.Minute)}
		is(t, "Raise", s.Raise(ctx, first), nil)
		is(t, "Raise", s.Raise(ctx, second), nil)
		at := now.Add(time.Hour)
		is(t, "Told", s.Told(ctx, first.ID, &at, nil), nil)

		all, err := s.Concerns(ctx, 10)
		is(t, "Concerns", err, nil)
		if len(all) != 2 || all[0].ID != first.ID || all[0].ParentsTold == nil || all[0].AdminsTold != nil || all[0].Game != "golf" || len(all[0].Players) != 2 ||
			all[0].Players[0].Name != "Sam" || !all[0].Players[0].Maker || all[0].Players[1].Seat != -1 || all[1].Room != (ids.UUID{}) || len(all[1].Players) != 0 {
			t.Fatalf("Concerns = %+v", all)
		}

		is(t, "Resolve", s.Resolve(ctx, first.ID, boss, at, "Name reset"), nil)
		is(t, "Resolve again", s.Resolve(ctx, first.ID, boss, at, "Again"), feedback.ErrNotFound)
		is(t, "Resolve nothing", s.Resolve(ctx, ids.New(), boss, at, "x"), feedback.ErrNotFound)
		all, err = s.Concerns(ctx, 10)
		is(t, "Concerns", err, nil)
		if all[0].ID != second.ID || all[1].Note != "Name reset" || all[1].ResolvedBy != boss || all[1].Resolved == nil {
			t.Errorf("resolved ones come last: %+v", all)
		}

		one, err := s.Concern(ctx, first.ID)
		is(t, "Concern", err, nil)
		if one.ID != first.ID || one.Note != "Name reset" || len(one.Players) != 2 || one.Players[0].Name != "Sam" {
			t.Errorf("Concern = %+v", one)
		}
		_, err = s.Concern(ctx, ids.New())
		is(t, "Concern of nothing", err, feedback.ErrNotFound)

		mine, err := s.RaisedBy(ctx, []ids.UUID{kit})
		is(t, "RaisedBy", err, nil)
		if len(mine) != 1 || mine[0].ID != first.ID || len(mine[0].Players) != 0 {
			t.Errorf("RaisedBy = %+v", mine)
		}
	})
}
