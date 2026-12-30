// Package mem is the in-memory usage.Store, for tests.
package mem

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/usage"
)

// Store is safe for concurrent use.
type Store struct {
	mu     sync.Mutex
	games  []string
	visits []usage.Visit
	totals []usage.Total
	faults map[string]*usage.Known
}

// New makes a store that knows these games.
func New(games ...string) *Store { return &Store{games: games, faults: map[string]*usage.Known{}} }

var _ usage.Store = (*Store)(nil)

func (s *Store) at(id ids.UUID) int {
	return slices.IndexFunc(s.visits, func(v usage.Visit) bool { return v.ID == id })
}

func (s *Store) Add(_ context.Context, v usage.Visit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(s.games, v.Game) {
		return usage.ErrNotFound
	}
	if s.at(v.ID) < 0 {
		s.visits = append(s.visits, v)
	}
	return nil
}

func (s *Store) Update(_ context.Context, v usage.Visit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.at(v.ID)
	if i < 0 || s.visits[i].Game != v.Game {
		return usage.ErrNotFound
	}
	have := &s.visits[i]
	have.ActiveSeconds = max(have.ActiveSeconds, min(v.ActiveSeconds, have.ActiveSeconds+usage.MaxRise))
	if have.ReadyMS == 0 {
		have.ReadyMS = v.ReadyMS
	}
	have.HadError = have.HadError || v.HadError
	return nil
}

func (s *Store) find(keep func(usage.Visit) bool) []usage.Visit {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []usage.Visit
	for _, v := range s.visits {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}

func (s *Store) Visits(_ context.Context, from, to time.Time) ([]usage.Visit, error) {
	return s.find(func(v usage.Visit) bool { return !v.Day.Before(from) && v.Day.Before(to) }), nil
}

func (s *Store) Of(_ context.Context, account ids.UUID) ([]usage.Visit, error) {
	return s.find(func(v usage.Visit) bool { return v.Account == account }), nil
}

// Unlink is what the database does by itself when an account is deleted.
func (s *Store) Unlink(account ids.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.visits {
		if s.visits[i].Account == account {
			s.visits[i].Account = ids.UUID{}
		}
	}
}

func (s *Store) Keep(_ context.Context, totals []usage.Total) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.totals = slices.DeleteFunc(s.totals, func(old usage.Total) bool {
		return slices.ContainsFunc(totals, func(t usage.Total) bool {
			return t.Game == old.Game && t.Period == old.Period && t.Start.Equal(old.Start)
		})
	})
	s.totals = append(s.totals, totals...)
	return nil
}

func (s *Store) Totals(_ context.Context, period string, from, to time.Time) ([]usage.Total, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []usage.Total
	for _, t := range s.totals {
		if t.Period == period && !t.Start.Before(from) && t.Start.Before(to) {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, usage.Order)
	return out, nil
}

func (s *Store) Break(_ context.Context, f usage.Fault, fingerprint string, day time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.faults[fingerprint]
	if k == nil {
		if len(s.faults) >= usage.MaxFaults {
			return nil
		}
		k = &usage.Known{Fault: f, First: day}
		s.faults[fingerprint] = k
	}
	k.Count, k.Last, k.Browser, k.Build = k.Count+1, day, f.Browser, f.Build
	return nil
}

func (s *Store) Faults(context.Context) ([]usage.Known, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []usage.Known
	for _, k := range s.faults {
		out = append(out, *k)
	}
	slices.SortFunc(out, func(a, b usage.Known) int {
		return cmp.Or(b.Last.Compare(a.Last), cmp.Compare(b.Count, a.Count), cmp.Compare(a.Message, b.Message))
	})
	return out, nil
}

func (s *Store) Forget(_ context.Context, visitsBefore, faultsBefore time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.visits = slices.DeleteFunc(s.visits, func(v usage.Visit) bool { return v.Day.Before(visitsBefore) })
	for f, k := range s.faults {
		if k.Last.Before(faultsBefore) {
			delete(s.faults, f)
		}
	}
	return nil
}
