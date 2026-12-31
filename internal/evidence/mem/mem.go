// Package mem is an evidence.Store and Source in memory, for tests.
package mem

import (
	"bytes"
	"context"
	"slices"
	"sync"
	"time"

	"gameshed/internal/actor"
	"gameshed/internal/evidence"
	"gameshed/internal/ids"
)

// Store is ready to use. Names says what each account is called, and People is what is held about
// them.
type Store struct {
	Names  map[ids.UUID]string
	People map[ids.UUID]evidence.Person
	Now    func() time.Time

	mu    sync.Mutex
	holds []evidence.Hold
	steps map[ids.UUID][]evidence.Step
}

var (
	_ evidence.Store  = (*Store)(nil)
	_ evidence.Source = (*Store)(nil)
)

// Rows are every hold as it is kept, for tests that look for what shouldn't be there.
func (s *Store) Rows() []evidence.Hold {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.holds)
}

func (s *Store) Person(_ context.Context, id ids.UUID, _, _ time.Time) (evidence.Person, error) {
	p := s.People[id]
	p.Account, p.NicknameNow = evidence.ID{UUID: id}, s.Names[id]
	return p, nil
}

func (s *Store) note(ctx context.Context, id ids.UUID, action, reason string) {
	by, _ := actor.From(ctx)
	at := time.Now()
	if s.Now != nil {
		at = s.Now()
	}
	if s.steps == nil {
		s.steps = map[ids.UUID][]evidence.Step{}
	}
	s.steps[id] = append(s.steps[id], evidence.Step{Action: action, By: by, ByName: s.Names[by], At: at, Reason: reason})
}

func (s *Store) Add(ctx context.Context, h evidence.Hold) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h.Copy = bytes.Clone(h.Copy)
	s.holds = append(s.holds, h)
	s.note(ctx, h.ID, evidence.Taken, "")
	return nil
}

// at is a hold whose time isn't up.
func (s *Store) at(id ids.UUID, now time.Time) (*evidence.Hold, error) {
	for i := range s.holds {
		if s.holds[i].ID == id && s.holds[i].Expires.After(now) {
			return &s.holds[i], nil
		}
	}
	return nil, evidence.ErrNotFound
}

func (s *Store) Hold(_ context.Context, id ids.UUID, now time.Time) (evidence.Hold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, err := s.at(id, now)
	if err != nil {
		return evidence.Hold{}, err
	}
	out := *h
	out.TakenByName, out.Copy = s.Names[h.TakenBy], bytes.Clone(h.Copy)
	return out, nil
}

func (s *Store) List(_ context.Context, now time.Time) (out []evidence.Hold, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range slices.Backward(s.holds) {
		if h.Expires.After(now) {
			h.TakenByName, h.Copy = s.Names[h.TakenBy], nil
			out = append(out, h)
		}
	}
	return out, nil
}

func (s *Store) change(ctx context.Context, id ids.UUID, now time.Time, action string, do func(*evidence.Hold) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, err := s.at(id, now)
	if err != nil {
		return err
	}
	if err := do(h); err != nil {
		return err
	}
	h.Last = action
	reason := ""
	if action == evidence.Extended {
		reason = h.Reason
	}
	s.note(ctx, id, action, reason)
	return nil
}

func (s *Store) Opened(ctx context.Context, id ids.UUID, now time.Time) error {
	return s.change(ctx, id, now, evidence.Opened, func(*evidence.Hold) error { return nil })
}

func (s *Store) SetReference(ctx context.Context, id ids.UUID, reference string, now time.Time) error {
	return s.change(ctx, id, now, evidence.Referenced, func(h *evidence.Hold) error {
		h.Reference = reference
		return nil
	})
}

func (s *Store) Extend(ctx context.Context, id ids.UUID, reason string, from, to, now time.Time) error {
	return s.change(ctx, id, now, evidence.Extended, func(h *evidence.Hold) error {
		if !h.Expires.Equal(from) {
			return evidence.ErrChanged
		}
		h.Expires, h.Reason = to, reason
		return nil
	})
}

func (s *Store) End(ctx context.Context, id ids.UUID, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.at(id, now); err != nil {
		return err
	}
	s.holds = slices.DeleteFunc(s.holds, func(h evidence.Hold) bool { return h.ID == id })
	s.note(ctx, id, evidence.Ended, "")
	return nil
}

func (s *Store) History(context.Context) (map[ids.UUID][]evidence.Step, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[ids.UUID][]evidence.Step{}
	for id, steps := range s.steps {
		out[id] = slices.Clone(steps)
	}
	return out, nil
}
