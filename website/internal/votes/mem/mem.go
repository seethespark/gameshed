// Package mem is the in-memory votes.Store, for tests.
package mem

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/votes"
)

// Store is safe for concurrent use. Games are the folders there are, and when each was released.
type Store struct {
	Games map[string]*time.Time
	Now   func() time.Time
	// Err, if set, is what every call returns.
	Err error

	mu    sync.Mutex
	stars map[ids.UUID]map[string]time.Time
}

var _ votes.Store = (*Store)(nil)

func (s *Store) Set(_ context.Context, account ids.UUID, game string, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	if _, ok := s.Games[game]; !ok {
		return votes.ErrNotFound
	}
	if s.stars == nil {
		s.stars = map[ids.UUID]map[string]time.Time{}
	}
	if s.stars[account] == nil {
		s.stars[account] = map[string]time.Time{}
	}
	if !on {
		delete(s.stars[account], game)
	} else if _, ok := s.stars[account][game]; !ok {
		s.stars[account][game] = s.Now()
	}
	return nil
}

func (s *Store) Of(_ context.Context, account ids.UUID) (out []votes.Star, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range slices.Sorted(maps.Keys(s.stars[account])) {
		out = append(out, votes.Star{Game: g, At: s.stars[account][g]})
	}
	return out, s.Err
}

func (s *Store) Standings(context.Context) (out []votes.Standing, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, s.Err
	}
	for _, g := range slices.Sorted(maps.Keys(s.Games)) {
		x := votes.Standing{Game: g, Released: s.Games[g]}
		for _, has := range s.stars {
			if _, ok := has[g]; ok {
				x.Stars++
			}
		}
		out = append(out, x)
	}
	return out, nil
}
