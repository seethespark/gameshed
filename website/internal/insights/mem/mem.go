// Package mem is the in-memory insights.Store.
package mem

import (
	"context"
	"slices"
	"sync"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/insights"
)

// Store is safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	tokens  []insights.Token // oldest first
	calls   []insights.Call
	deploys []insights.Deploy
	// Names are what accounts are called.
	Names map[ids.UUID]string
}

var _ insights.Store = (*Store)(nil)

func New() *Store { return &Store{Names: map[ids.UUID]string{}} }

func (s *Store) Add(_ context.Context, t insights.Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.tokens {
		if s.tokens[i].Agent == t.Agent && s.tokens[i].Revoked == nil {
			at := t.Made
			s.tokens[i].Revoked = &at
		}
	}
	s.tokens = append(s.tokens, t)
	return nil
}

func (s *Store) ByHash(_ context.Context, hash [32]byte) (insights.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.tokens {
		if t.Hash == hash {
			return t, nil
		}
	}
	return insights.Token{}, insights.ErrNotFound
}

func (s *Store) Tokens(context.Context) ([]insights.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.tokens)
	slices.Reverse(out)
	for i := range out {
		out[i].MadeByName = s.Names[out[i].MadeBy]
		for _, c := range s.calls {
			if c.Token == out[i].ID && c.Status != 401 && (out[i].LastUsed == nil || c.At.After(*out[i].LastUsed)) {
				at := c.At
				out[i].LastUsed = &at
			}
		}
	}
	return out, nil
}

func (s *Store) Revoke(_ context.Context, id ids.UUID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.tokens {
		if s.tokens[i].ID == id && s.tokens[i].Revoked == nil {
			s.tokens[i].Revoked = &at
			return nil
		}
	}
	return insights.ErrNotFound
}

func (s *Store) Record(_ context.Context, c insights.Call) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, c)
	return nil
}

// Calls are those recorded, oldest first. For tests.
func (s *Store) Calls() []insights.Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

func (s *Store) Deployed(_ context.Context, d insights.Deploy) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.ContainsFunc(s.deploys, func(o insights.Deploy) bool { return o.Build == d.Build }) {
		s.deploys = append(s.deploys, d)
	}
	return nil
}

func (s *Store) Deploys(_ context.Context, from, to time.Time, limit int) ([]insights.Deploy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []insights.Deploy
	for _, d := range s.deploys {
		if !d.FirstSeen.Before(from) && d.FirstSeen.Before(to) {
			out = append(out, d)
		}
	}
	slices.SortFunc(out, func(a, b insights.Deploy) int { return b.FirstSeen.Compare(a.FirstSeen) })
	return out[:min(len(out), limit)], nil
}
