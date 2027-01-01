// Package mem is the in-memory friends.Store, for tests.
package mem

import (
	"context"
	"slices"
	"sync"
	"time"

	"gameshed/internal/friends"
	"gameshed/internal/ids"
)

// Store is safe for concurrent use. A transaction holds it until it ends.
type Store struct {
	mu       sync.Mutex
	all      []friends.Friendship
	links    []friends.Link
	refusals []friends.Refusal
	// Counted is the friendships made, by day and how. For tests.
	Counted map[Day]int
	// Broken makes adding a friendship fail. For tests.
	Broken error
}

// Day is what friendships are counted by.
type Day struct {
	Day time.Time
	By  string
}

func New() *Store { return &Store{} }

var _ friends.Store = (*Store)(nil)

type inTx struct{}

func (s *Store) lock(ctx context.Context) func() {
	if ctx.Value(inTx{}) == s {
		return func() {}
	}
	s.mu.Lock()
	return s.mu.Unlock
}

func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	defer s.lock(ctx)()
	all, links, refusals := slices.Clone(s.all), slices.Clone(s.links), slices.Clone(s.refusals)
	counted := map[Day]int{}
	for k, v := range s.Counted {
		counted[k] = v
	}
	err := fn(context.WithValue(ctx, inTx{}, s))
	if err != nil {
		s.all, s.links, s.refusals, s.Counted = all, links, refusals, counted
	}
	return err
}

func (s *Store) Attempt(ctx context.Context, fn func(context.Context) error) error {
	return s.InTx(ctx, fn)
}

func (s *Store) Lock(context.Context, ...ids.UUID) error { return nil }

func (s *Store) find(want func(friends.Friendship) bool) (int, error) {
	i := slices.IndexFunc(s.all, func(f friends.Friendship) bool { return f.Ended == nil && want(f) })
	if i < 0 {
		return 0, friends.ErrNotFound
	}
	return i, nil
}

func (s *Store) Of(ctx context.Context, who ids.UUID) ([]friends.Friendship, error) {
	defer s.lock(ctx)()
	var out []friends.Friendship
	for _, f := range s.all {
		if _, ok := f.Other(who); ok && f.Ended == nil {
			out = append(out, f)
		}
	}
	return out, nil
}

func (s *Store) Friendship(ctx context.Context, id ids.UUID) (friends.Friendship, error) {
	defer s.lock(ctx)()
	i, err := s.find(func(f friends.Friendship) bool { return f.ID == id })
	if err != nil {
		return friends.Friendship{}, err
	}
	return s.all[i], nil
}

func (s *Store) Between(ctx context.Context, a, b ids.UUID) (friends.Friendship, error) {
	defer s.lock(ctx)()
	want := friends.Pair(a, b, "", time.Time{})
	i, err := s.find(func(f friends.Friendship) bool { return f.Lower == want.Lower && f.Higher == want.Higher })
	if err != nil {
		return friends.Friendship{}, err
	}
	return s.all[i], nil
}

func (s *Store) Add(ctx context.Context, f friends.Friendship) error {
	defer s.lock(ctx)()
	if s.Broken != nil {
		return s.Broken
	}
	if _, err := s.find(func(o friends.Friendship) bool { return o.Lower == f.Lower && o.Higher == f.Higher }); err == nil {
		return friends.ErrTaken
	}
	s.all = append(s.all, f)
	return nil
}

func (s *Store) End(ctx context.Context, id ids.UUID, at time.Time) error {
	defer s.lock(ctx)()
	i, err := s.find(func(f friends.Friendship) bool { return f.ID == id })
	if err != nil {
		return err
	}
	s.all[i].Ended = &at
	return nil
}

func (s *Store) AddLink(ctx context.Context, l friends.Link) error {
	defer s.lock(ctx)()
	if slices.ContainsFunc(s.links, func(o friends.Link) bool { return o.Hash == l.Hash }) {
		return friends.ErrTaken
	}
	s.links = append(s.links, l)
	return nil
}

func (s *Store) link(now time.Time, want func(friends.Link) bool) (int, error) {
	i := slices.IndexFunc(s.links, func(l friends.Link) bool { return l.Live(now) && want(l) })
	if i < 0 {
		return 0, friends.ErrNotFound
	}
	return i, nil
}

func (s *Store) Link(ctx context.Context, id ids.UUID, now time.Time) (friends.Link, error) {
	defer s.lock(ctx)()
	i, err := s.link(now, func(l friends.Link) bool { return l.ID == id })
	if err != nil {
		return friends.Link{}, err
	}
	return s.links[i], nil
}

func (s *Store) LinkByCode(ctx context.Context, hash [32]byte, now time.Time) (friends.Link, error) {
	defer s.lock(ctx)()
	i, err := s.link(now, func(l friends.Link) bool { return l.Hash == hash })
	if err != nil {
		return friends.Link{}, err
	}
	return s.links[i], nil
}

func (s *Store) Links(ctx context.Context, who ids.UUID, now time.Time) ([]friends.Link, error) {
	defer s.lock(ctx)()
	var out []friends.Link
	for _, l := range s.links {
		if l.Account == who && l.Live(now) {
			out = append(out, l)
		}
	}
	return out, nil
}

// change finds a link that hasn't been ended or decided, whatever the time.
func (s *Store) change(id ids.UUID, ok func(friends.Link) bool, do func(*friends.Link)) error {
	i := slices.IndexFunc(s.links, func(l friends.Link) bool { return l.ID == id && l.Ended == nil && l.DecidedAt == nil && ok(l) })
	if i < 0 {
		return friends.ErrNotFound
	}
	do(&s.links[i])
	return nil
}

func (s *Store) Answer(ctx context.Context, id, by ids.UUID, at time.Time) error {
	defer s.lock(ctx)()
	return s.change(id, func(l friends.Link) bool { return l.AnsweredBy.IsZero() }, func(l *friends.Link) { l.AnsweredBy, l.AnsweredAt = by, &at })
}

func (s *Store) Decide(ctx context.Context, id ids.UUID, accepted bool, at time.Time) error {
	defer s.lock(ctx)()
	return s.change(id, func(l friends.Link) bool { return !l.AnsweredBy.IsZero() }, func(l *friends.Link) { l.Accepted, l.DecidedAt = &accepted, &at })
}

func (s *Store) EndLink(ctx context.Context, id ids.UUID, at time.Time) error {
	defer s.lock(ctx)()
	return s.change(id, func(friends.Link) bool { return true }, func(l *friends.Link) { l.Ended = &at })
}

func (s *Store) refusal(who, other ids.UUID) int {
	return slices.IndexFunc(s.refusals, func(r friends.Refusal) bool { return r.Ended == nil && r.Account == who && r.Refused == other })
}

func (s *Store) Refuses(ctx context.Context, who, other ids.UUID) (bool, error) {
	defer s.lock(ctx)()
	return s.refusal(who, other) >= 0, nil
}

func (s *Store) Refusals(ctx context.Context, who ids.UUID) ([]friends.Refusal, error) {
	defer s.lock(ctx)()
	var out []friends.Refusal
	for _, r := range s.refusals {
		if r.Account == who && r.Ended == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Store) Refuse(ctx context.Context, r friends.Refusal) error {
	defer s.lock(ctx)()
	if s.refusal(r.Account, r.Refused) < 0 {
		s.refusals = append(s.refusals, r)
	}
	return nil
}

func (s *Store) Unrefuse(ctx context.Context, who, other ids.UUID, at time.Time) error {
	defer s.lock(ctx)()
	if i := s.refusal(who, other); i >= 0 {
		s.refusals[i].Ended = &at
	}
	return nil
}

func (s *Store) Made(ctx context.Context, day time.Time, by string) error {
	defer s.lock(ctx)()
	if s.Counted == nil {
		s.Counted = map[Day]int{}
	}
	s.Counted[Day{day, by}]++
	return nil
}

func (s *Store) History(ctx context.Context, who ids.UUID) (friends.History, error) {
	defer s.lock(ctx)()
	var h friends.History
	for _, f := range s.all {
		if _, ok := f.Other(who); ok {
			h.Friendships = append(h.Friendships, f)
		}
	}
	for _, l := range s.links {
		if l.Account == who {
			h.Links = append(h.Links, l)
		}
		if l.AnsweredBy == who {
			h.Used = append(h.Used, l)
		}
	}
	for _, r := range s.refusals {
		if r.Account == who {
			h.Refusals = append(h.Refusals, r)
		}
	}
	return h, nil
}
