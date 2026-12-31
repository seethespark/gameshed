// Package storetest is the suite every evidence.Store must pass.
package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/actor"
	"gameshed/internal/evidence"
	"gameshed/internal/ids"
)

// Run tests a store. open also gives back a function that makes an account with a nickname.
func Run(t *testing.T, open func(t *testing.T) (evidence.Store, func(nickname string) ids.UUID)) {
	s, person := open(t)
	boss, other := person("Boss"), person("Other")
	now := time.Now().UTC().Truncate(time.Microsecond)
	ctx, asBoss, asOther := context.Background(), actor.With(context.Background(), boss), actor.With(context.Background(), other)
	is := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("%s: %v, want %v", what, err, want)
		}
	}
	list := func(at time.Time) []evidence.Hold {
		t.Helper()
		all, err := s.List(ctx, at)
		is("List", err, nil)
		return all
	}
	if len(list(now)) != 0 {
		t.Fatal("something to begin with")
	}
	first := evidence.Hold{ID: ids.New(), Concern: ids.New(), TakenBy: boss, Taken: now, Expires: now.AddDate(1, 0, 0), Last: evidence.Taken, Copy: []byte("sealed one")}
	second := evidence.Hold{ID: ids.New(), Concern: ids.New(), TakenBy: other, Taken: now.Add(time.Second), Expires: now.AddDate(1, 0, 1), Last: evidence.Taken, Copy: []byte("sealed two")}
	is("Add", s.Add(asBoss, first), nil)
	is("Add", s.Add(asOther, second), nil)

	all := list(now)
	if len(all) != 2 || all[0].ID != second.ID || all[1].TakenByName != "Boss" || all[1].Copy != nil || all[1].Concern != first.Concern || !all[1].Expires.Equal(first.Expires) {
		t.Fatalf("List = %+v", all)
	}
	got, err := s.Hold(ctx, first.ID, now)
	is("Hold", err, nil)
	if string(got.Copy) != "sealed one" || got.Reference != "" || got.Last != evidence.Taken {
		t.Errorf("Hold = %+v", got)
	}

	is("Opened", s.Opened(asOther, first.ID, now), nil)
	is("SetReference", s.SetReference(asBoss, first.ID, "NCA-123", now), nil)
	to := first.Expires.AddDate(1, 0, 0)
	is("Extend", s.Extend(asBoss, first.ID, "police_asked", first.Expires, to, now), nil)
	is("Extend twice from the same page", s.Extend(asBoss, first.ID, "police_asked", first.Expires, to, now), evidence.ErrChanged)
	got, err = s.Hold(ctx, first.ID, now)
	is("Hold", err, nil)
	if got.Reference != "NCA-123" || !got.Expires.Equal(to) || got.Reason != "police_asked" || got.Last != evidence.Extended {
		t.Errorf("after changes = %+v", got)
	}

	// One whose time is up is gone, whether or not the job has been.
	later := second.Expires
	if all := list(later); len(all) != 1 || all[0].ID != first.ID {
		t.Errorf("after its year, List = %+v", all)
	}
	_, err = s.Hold(ctx, second.ID, later)
	is("Hold when up", err, evidence.ErrNotFound)
	is("Opened when up", s.Opened(asBoss, second.ID, later), evidence.ErrNotFound)
	is("SetReference when up", s.SetReference(asBoss, second.ID, "x", later), evidence.ErrNotFound)
	is("Extend when up", s.Extend(asBoss, second.ID, "police_asked", second.Expires, to, later), evidence.ErrNotFound)
	is("End when up", s.End(asBoss, second.ID, later), evidence.ErrNotFound)

	is("End", s.End(asOther, first.ID, now), nil)
	is("End again", s.End(asOther, first.ID, now), evidence.ErrNotFound)
	_, err = s.Hold(ctx, first.ID, now)
	is("Hold after End", err, evidence.ErrNotFound)

	history, err := s.History(ctx)
	is("History", err, nil)
	var actions, who []string
	for _, step := range history[first.ID] {
		actions, who = append(actions, step.Action), append(who, step.ByName)
		if step.At.IsZero() || (step.Reason == "police_asked") != (step.Action == evidence.Extended) {
			t.Errorf("step = %+v", step)
		}
	}
	want := []string{evidence.Taken, evidence.Opened, evidence.Referenced, evidence.Extended, evidence.Ended}
	if len(actions) != len(want) {
		t.Fatalf("history = %v by %v", actions, who)
	}
	for i := range want {
		if actions[i] != want[i] || who[i] != []string{"Boss", "Other", "Boss", "Boss", "Other"}[i] {
			t.Errorf("history = %v by %v", actions, who)
			break
		}
	}
}
