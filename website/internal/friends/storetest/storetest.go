// Package storetest is the suite every friends.Store must pass.
package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/friends"
	"gameshed/internal/ids"
)

// Run runs the suite. open returns an empty store, and a way to make an account.
func Run(t *testing.T, open func(t *testing.T) (friends.Store, func(nickname string) ids.UUID)) {
	ctx := context.Background()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	is := func(t *testing.T, what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("%s = %v, want %v", what, err, want)
		}
	}
	link := func(owner ids.UUID, code byte) friends.Link {
		return friends.Link{ID: ids.New(), Account: owner, Hash: [32]byte{code}, Made: now, Expires: now.Add(friends.LinkTTL)}
	}

	t.Run("a pair is kept once, whichever way round, and ends", func(t *testing.T) {
		s, person := open(t)
		sam, zoe, kit := person("Sam"), person("Zoe"), person("Kit")
		f := friends.Pair(zoe, sam, friends.ByLink, now)
		is(t, "Add", s.Add(ctx, f), nil)
		is(t, "Add again", s.Add(ctx, friends.Pair(sam, zoe, friends.ByGame, now)), friends.ErrTaken)
		for _, ask := range [][2]ids.UUID{{sam, zoe}, {zoe, sam}} {
			got, err := s.Between(ctx, ask[0], ask[1])
			is(t, "Between", err, nil)
			if got.ID != f.ID || got.By != friends.ByLink || !got.Made.Equal(now) || got.Ended != nil {
				t.Errorf("Between = %+v, want %+v", got, f)
			}
		}
		got, err := s.Friendship(ctx, f.ID)
		is(t, "Friendship", err, nil)
		if other, ok := got.Other(sam); !ok || other != zoe {
			t.Errorf("the other = %v %v", other, ok)
		}
		for who, want := range map[ids.UUID]int{sam: 1, zoe: 1, kit: 0} {
			all, err := s.Of(ctx, who)
			is(t, "Of", err, nil)
			if len(all) != want {
				t.Errorf("Of = %d, want %d", len(all), want)
			}
		}
		is(t, "End", s.End(ctx, f.ID, now), nil)
		is(t, "End again", s.End(ctx, f.ID, now), friends.ErrNotFound)
		_, err = s.Friendship(ctx, f.ID)
		is(t, "Friendship once ended", err, friends.ErrNotFound)
		_, err = s.Between(ctx, sam, zoe)
		is(t, "Between once ended", err, friends.ErrNotFound)
		is(t, "made again", s.Add(ctx, friends.Pair(sam, zoe, friends.ByGame, now.Add(time.Hour))), nil)
		h, err := s.History(ctx, zoe)
		is(t, "History", err, nil)
		if len(h.Friendships) != 2 || h.Friendships[0].Ended == nil || h.Friendships[1].Ended != nil {
			t.Errorf("History = %+v", h.Friendships)
		}
	})

	t.Run("a link is answered once and decided once", func(t *testing.T) {
		s, person := open(t)
		sam, zoe, kit := person("Sam"), person("Zoe"), person("Kit")
		l := link(sam, 1)
		is(t, "AddLink", s.AddLink(ctx, l), nil)
		is(t, "the same code", s.AddLink(ctx, link(zoe, 1)), friends.ErrTaken)
		got, err := s.LinkByCode(ctx, l.Hash, now)
		is(t, "LinkByCode", err, nil)
		if got.ID != l.ID || got.Account != sam || !got.Expires.Equal(l.Expires) || !got.Made.Equal(now) || !got.AnsweredBy.IsZero() {
			t.Errorf("LinkByCode = %+v", got)
		}
		is(t, "Decide before anybody answers", s.Decide(ctx, l.ID, true, now), friends.ErrNotFound)
		is(t, "Answer", s.Answer(ctx, l.ID, zoe, now), nil)
		is(t, "a second answer", s.Answer(ctx, l.ID, kit, now), friends.ErrNotFound)
		got, err = s.Link(ctx, l.ID, now)
		is(t, "Link", err, nil)
		if got.AnsweredBy != zoe || got.AnsweredAt == nil {
			t.Errorf("answered = %+v", got)
		}
		is(t, "Decide", s.Decide(ctx, l.ID, true, now), nil)
		is(t, "Decide again", s.Decide(ctx, l.ID, false, now), friends.ErrNotFound)
		_, err = s.Link(ctx, l.ID, now)
		is(t, "Link once decided", err, friends.ErrNotFound)
		is(t, "cancel once decided", s.EndLink(ctx, l.ID, now), friends.ErrNotFound)
		mine, err := s.History(ctx, sam)
		is(t, "History", err, nil)
		theirs, err := s.History(ctx, zoe)
		is(t, "History", err, nil)
		if len(mine.Links) != 1 || mine.Links[0].Accepted == nil || !*mine.Links[0].Accepted || len(theirs.Used) != 1 || len(theirs.Links) != 0 {
			t.Errorf("History = %+v and %+v", mine, theirs)
		}
	})

	t.Run("a link ends after its time or when cancelled", func(t *testing.T) {
		s, person := open(t)
		sam, zoe := person("Sam"), person("Zoe")
		a, b := link(sam, 1), link(sam, 2)
		is(t, "AddLink", s.AddLink(ctx, a), nil)
		is(t, "AddLink", s.AddLink(ctx, b), nil)
		is(t, "AddLink", s.AddLink(ctx, link(zoe, 3)), nil)
		count := func(at time.Time, want int) {
			t.Helper()
			all, err := s.Links(ctx, sam, at)
			is(t, "Links", err, nil)
			if len(all) != want {
				t.Errorf("Links = %d, want %d", len(all), want)
			}
		}
		count(now, 2)
		is(t, "EndLink", s.EndLink(ctx, a.ID, now), nil)
		count(now, 1)
		_, err := s.LinkByCode(ctx, a.Hash, now)
		is(t, "a cancelled link", err, friends.ErrNotFound)
		count(b.Expires, 0)
		_, err = s.LinkByCode(ctx, b.Hash, b.Expires)
		is(t, "an old link", err, friends.ErrNotFound)
		_, err = s.Link(ctx, b.ID, b.Expires)
		is(t, "an old link", err, friends.ErrNotFound)
	})

	t.Run("a refusal is one way, and can be taken back", func(t *testing.T) {
		s, person := open(t)
		sam, zoe := person("Sam"), person("Zoe")
		refuses := func(a, b ids.UUID, want bool) {
			t.Helper()
			got, err := s.Refuses(ctx, a, b)
			is(t, "Refuses", err, nil)
			if got != want {
				t.Errorf("Refuses = %v, want %v", got, want)
			}
		}
		r := friends.Refusal{ID: ids.New(), Account: sam, Refused: zoe, Made: now}
		is(t, "Unrefuse nothing", s.Unrefuse(ctx, sam, zoe, now), nil)
		is(t, "Refuse", s.Refuse(ctx, r), nil)
		again := r
		again.ID = ids.New()
		is(t, "Refuse again", s.Refuse(ctx, again), nil)
		refuses(sam, zoe, true)
		refuses(zoe, sam, false)
		all, err := s.Refusals(ctx, sam)
		is(t, "Refusals", err, nil)
		if len(all) != 1 || all[0].ID != r.ID || all[0].Refused != zoe {
			t.Errorf("Refusals = %+v", all)
		}
		is(t, "Unrefuse", s.Unrefuse(ctx, sam, zoe, now), nil)
		refuses(sam, zoe, false)
		if all, err := s.Refusals(ctx, sam); err != nil || len(all) != 0 {
			t.Errorf("Refusals = %+v %v", all, err)
		}
	})

	t.Run("a transaction that fails changes nothing, and friendships are counted", func(t *testing.T) {
		s, person := open(t)
		sam, zoe := person("Sam"), person("Zoe")
		boom := errors.New("boom")
		is(t, "InTx", s.InTx(ctx, func(ctx context.Context) error {
			is(t, "Lock", s.Lock(ctx, zoe, sam), nil)
			is(t, "Add", s.Add(ctx, friends.Pair(sam, zoe, friends.ByLink, now)), nil)
			return boom
		}), boom)
		_, err := s.Between(ctx, sam, zoe)
		is(t, "Between", err, friends.ErrNotFound)
		day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		for range 2 {
			is(t, "Made", s.Made(ctx, day, friends.ByLink), nil)
		}
		is(t, "Made", s.Made(ctx, day, friends.ByGame), nil)
	})

	// What a side effect gets wrong is undone, and what it follows from still happens.
	t.Run("an attempt that fails leaves the transaction it is in usable", func(t *testing.T) {
		s, person := open(t)
		sam, zoe, kit := person("Sam"), person("Zoe"), person("Kit")
		is(t, "InTx", s.InTx(ctx, func(ctx context.Context) error {
			is(t, "Add", s.Add(ctx, friends.Pair(sam, zoe, friends.ByLink, now)), nil)
			err := s.Attempt(ctx, func(ctx context.Context) error {
				is(t, "Add", s.Add(ctx, friends.Pair(sam, kit, friends.ByGame, now)), nil)
				// A friendship with somebody there isn't, which a database refuses, or our own error.
				if err := s.Add(ctx, friends.Pair(sam, ids.New(), friends.ByGame, now)); err != nil {
					return err
				}
				return errors.New("boom")
			})
			if err == nil {
				t.Error("the attempt didn't fail")
			}
			return nil
		}), nil)
		all, err := s.Of(ctx, sam)
		is(t, "Of", err, nil)
		if len(all) != 1 {
			t.Errorf("%d friendships, want only the one outside the attempt", len(all))
		}
	})
}
