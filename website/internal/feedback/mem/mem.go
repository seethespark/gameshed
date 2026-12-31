// Package mem is a feedback.Store in memory, for tests.
package mem

import (
	"context"
	"slices"
	"sync"
	"time"

	"gameshed/internal/feedback"
	"gameshed/internal/ids"
)

// Store is safe for concurrent use.
type Store struct {
	// Games are the folders there are, and Names are nicknames by account.
	Games []string
	Names map[ids.UUID]string

	mu       sync.Mutex
	feedback []feedback.Feedback
	concerns []feedback.Concern
}

var _ feedback.Store = (*Store)(nil)

func (s *Store) Add(_ context.Context, f feedback.Feedback) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f.Game != "" && !slices.Contains(s.Games, f.Game) {
		return feedback.ErrNotFound
	}
	f.Nickname = ""
	s.feedback = append(s.feedback, f)
	return nil
}

func (s *Store) List(_ context.Context, game string, limit int) (out []feedback.Feedback, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range slices.Backward(s.feedback) {
		if len(out) == limit || game == feedback.Shed && f.Game != "" || game != "" && game != feedback.Shed && f.Game != game {
			continue
		}
		if !f.Child {
			f.Nickname = s.Names[f.Account]
		}
		out = append(out, f)
	}
	return out, nil
}

func (s *Store) Months(_ context.Context, since time.Time) (out []feedback.Month, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	uk, err := time.LoadLocation("Europe/London")
	if err != nil {
		return nil, err
	}
	for _, f := range s.feedback {
		if f.Score == 0 || f.At.Before(since) {
			continue
		}
		y, m, _ := f.At.In(uk).Date()
		month := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
		i := slices.IndexFunc(out, func(x feedback.Month) bool { return x.Game == f.Game && x.Month.Equal(month) })
		if i < 0 {
			i, out = len(out), append(out, feedback.Month{Game: f.Game, Month: month})
		}
		out[i].Count, out[i].Sum = out[i].Count+1, out[i].Sum+f.Score
	}
	return out, nil
}

func (s *Store) Scrub(_ context.Context, before time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.feedback {
		if s.feedback[i].At.Before(before) {
			s.feedback[i].Comment = ""
		}
	}
	return nil
}

func (s *Store) Of(_ context.Context, id ids.UUID) (out []feedback.Feedback, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.feedback {
		if f.Account == id {
			out = append(out, f)
		}
	}
	return out, nil
}

func (s *Store) Raise(_ context.Context, c feedback.Concern) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c.Players = slices.Clone(c.Players)
	s.concerns = append(s.concerns, c)
	return nil
}

func (s *Store) at(id ids.UUID) int {
	return slices.IndexFunc(s.concerns, func(c feedback.Concern) bool { return c.ID == id })
}

func (s *Store) Told(_ context.Context, id ids.UUID, parents, admins *time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.at(id)
	if i < 0 {
		return feedback.ErrNotFound
	}
	if parents != nil {
		s.concerns[i].ParentsTold = parents
	}
	if admins != nil {
		s.concerns[i].AdminsTold = admins
	}
	return nil
}

func (s *Store) Concerns(_ context.Context, limit int) ([]feedback.Concern, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var waiting, done []feedback.Concern
	for _, c := range s.concerns {
		if c.Resolved == nil {
			waiting = append(waiting, c)
		} else {
			done = append(done, c)
		}
	}
	slices.Reverse(done)
	all := append(waiting, done...)
	return all[:min(limit, len(all))], nil
}

func (s *Store) Concern(_ context.Context, id ids.UUID) (feedback.Concern, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.at(id)
	if i < 0 {
		return feedback.Concern{}, feedback.ErrNotFound
	}
	c := s.concerns[i]
	c.Players = slices.Clone(c.Players)
	return c, nil
}

func (s *Store) Resolve(_ context.Context, id, by ids.UUID, at time.Time, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.at(id)
	if i < 0 || s.concerns[i].Resolved != nil {
		return feedback.ErrNotFound
	}
	s.concerns[i].Resolved, s.concerns[i].ResolvedBy, s.concerns[i].Note = &at, by, note
	return nil
}

func (s *Store) RaisedBy(_ context.Context, accounts []ids.UUID) (out []feedback.Concern, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range slices.Backward(s.concerns) {
		if slices.Contains(accounts, c.By) {
			c.Players = nil
			out = append(out, c)
		}
	}
	return out, nil
}
