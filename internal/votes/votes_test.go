package votes_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/votes"
)

var now = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

func ago(days int) *time.Time { t := now.AddDate(0, 0, -days); return &t }

func TestArrange(t *testing.T) {
	standings := []votes.Standing{
		{Game: "old-loved", Stars: 9, Released: ago(100)},
		{Game: "new-unloved", Released: ago(3)},
		{Game: "new-liked", Stars: 2, Released: ago(13)},
		{Game: "just-too-old", Stars: 1, Released: ago(14)},
		{Game: "older", Released: ago(90)},
		{Game: "younger", Released: ago(30)},
		{Game: "twin-a", Released: ago(40)},
		{Game: "twin-b", Released: ago(40)},
	}
	folders := []string{"never", "older", "twin-a", "twin-b", "younger", "just-too-old", "new-unloved", "new-liked", "old-loved"}
	got := votes.Arrange(folders, standings, now)
	want := []string{"new-liked", "new-unloved", "old-loved", "just-too-old", "younger", "twin-a", "twin-b", "older", "never"}
	if !slices.Equal(got, want) {
		t.Errorf("Arrange = %v\nwant      %v", got, want)
	}
	if folders[0] != "never" {
		t.Error("the list given was changed")
	}
}

// counting is a store that counts how often the order is read, and can fail.
type counting struct {
	votes.Store
	reads int
	err   error
}

func (c *counting) Standings(context.Context) ([]votes.Standing, error) {
	c.reads++
	return []votes.Standing{{Game: "b", Stars: 1, Released: ago(100)}, {Game: "a", Released: ago(100)}}, c.err
}

func TestTheOrderIsKeptForAMinute(t *testing.T) {
	store, clock := &counting{}, now
	s := &votes.Service{Store: store, Now: func() time.Time { return clock }}
	ask := func() []string { return s.Order(context.Background(), []string{"a", "b"}) }
	for range 3 {
		if got := ask(); !slices.Equal(got, []string{"b", "a"}) {
			t.Fatalf("Order = %v", got)
		}
		clock = clock.Add(19 * time.Second)
	}
	if store.reads != 1 {
		t.Fatalf("%d reads in under a minute", store.reads)
	}
	clock = now.Add(61 * time.Second)
	ask()
	if store.reads != 2 {
		t.Fatalf("%d reads after a minute", store.reads)
	}
}

func TestAFailingDatabaseLeavesTheDefaultOrder(t *testing.T) {
	store, clock := &counting{}, now
	s := &votes.Service{Store: store, Now: func() time.Time { return clock }}
	ask := func() []string { return s.Order(context.Background(), []string{"a", "b"}) }
	ask()
	store.err, clock = errors.New("gone"), now.Add(2*time.Minute)
	for range 3 {
		if got := ask(); !slices.Equal(got, []string{"a", "b"}) {
			t.Fatalf("Order with no database = %v", got)
		}
	}
	if store.reads != 2 {
		t.Errorf("%d reads: a failure should not be tried on every visit", store.reads)
	}
}

func TestStarredNeedsAnAccount(t *testing.T) {
	s := &votes.Service{}
	if err := s.Set(context.Background(), ids.UUID{}, "a", true); !errors.Is(err, votes.ErrNotFound) {
		t.Errorf("Set for nobody = %v", err)
	}
}
