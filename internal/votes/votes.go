// Package votes is the stars on the shelf, and the order they put it in (specs/shelf.md). Like
// everything about people, it works only while collecting is on.
package votes

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

// Gate is the feature that must be open to give a star. It starts closed.
const Gate = "feature.votes"

const (
	// NewFor is how long a newly released game stands at the front.
	NewFor = 14 * 24 * time.Hour
	// keep is how long the order is used before it is read again.
	keep = time.Minute
	// patience is the longest a visitor waits for it.
	patience = 2 * time.Second
)

// ErrNotFound is a game, or an account, that isn't there.
var ErrNotFound = code.New("votes.not_found")

// Standing is where one game stands.
type Standing struct {
	Game     string // its folder
	Stars    int
	Released *time.Time // nil if its gate has never been open
}

// Star is one an account has given and not taken back.
type Star struct {
	Game string
	At   time.Time
}

// Store keeps the stars. Packages mem and pg implement it and storetest holds them to the same
// behaviour.
type Store interface {
	// Set gives a star or takes it back. Doing either twice changes nothing. It is ErrNotFound
	// for a game there isn't.
	Set(ctx context.Context, account ids.UUID, game string, on bool) error
	// Of is the stars one account has, by game.
	Of(ctx context.Context, account ids.UUID) ([]Star, error)
	// Standings is every game, by folder.
	Standings(ctx context.Context) ([]Standing, error)
}

// Arrange puts games, by folder, in the order of the shelf: the newly released first, then the
// most starred, then the newest. Those level in all of that stay as they were given.
func Arrange(folders []string, standings []Standing, now time.Time) []string {
	by := map[string]Standing{}
	for _, s := range standings {
		by[s.Game] = s
	}
	released := func(s Standing) time.Time {
		if s.Released == nil {
			return time.Time{}
		}
		return *s.Released
	}
	new := func(s Standing) int {
		if s.Released != nil && now.Sub(*s.Released) < NewFor {
			return 1
		}
		return 0
	}
	out := slices.Clone(folders)
	slices.SortStableFunc(out, func(a, b string) int {
		x, y := by[a], by[b]
		return cmp.Or(new(y)-new(x), y.Stars-x.Stars, released(y).Compare(released(x)))
	})
	return out
}

// Service is what is done with them. It is safe for concurrent use.
type Service struct {
	Store Store
	Now   func() time.Time

	mu    sync.Mutex
	held  []Standing // nil after a failure: the default order
	until time.Time
}

// Order arranges the games. The standings are read at most once a minute, whatever the number of
// visitors. While they can't be read the games stay as they were given.
func (s *Service) Order(ctx context.Context, folders []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now()
	if !now.Before(s.until) {
		// Whoever asked may leave, and the answer is for everybody.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), patience)
		defer cancel()
		found, err := s.Store.Standings(ctx)
		if err != nil {
			slog.Warn("the shelf's order can't be read, so it is in its default order", "err", err)
			found = nil
		}
		s.held, s.until = found, now.Add(keep)
	}
	if s.held == nil {
		return folders
	}
	return Arrange(folders, s.held, now)
}

// Set gives a star or takes it back.
func (s *Service) Set(ctx context.Context, account ids.UUID, game string, on bool) error {
	if account.IsZero() {
		return ErrNotFound
	}
	return s.Store.Set(ctx, account, game, on)
}

// Starred is which games an account has starred. It is read every time, so that a star shows as
// soon as it is given.
func (s *Service) Starred(ctx context.Context, account ids.UUID) (map[string]bool, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	all, err := s.Store.Of(ctx, account)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, x := range all {
		out[x.Game] = true
	}
	return out, nil
}

// Given is a star as somebody downloading what we hold sees it.
type Given struct {
	Game string `json:"game"`
	On   string `json:"on"`
}

// Held is the stars one account has, for its download.
func (s *Service) Held(ctx context.Context, account ids.UUID) ([]Given, error) {
	all, err := s.Store.Of(ctx, account)
	out := []Given{}
	for _, x := range all {
		out = append(out, Given{x.Game, x.At.Format(time.DateOnly)})
	}
	return out, err
}
