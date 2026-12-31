// Package mem is the in-memory settings.Store, for tests.
package mem

import (
	"bytes"
	"context"
	"sort"
	"sync"

	"gameshed/internal/settings"
)

// Store is safe for concurrent use.
type Store struct {
	mu   sync.Mutex
	rows map[string]settings.Row
}

func New() *Store { return &Store{rows: map[string]settings.Row{}} }

var _ settings.Store = (*Store)(nil)

func (s *Store) Settings(context.Context) ([]settings.Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]settings.Row, 0, len(s.rows))
	for _, r := range s.rows {
		r.Value = bytes.Clone(r.Value)
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func (s *Store) InsertSetting(_ context.Context, r settings.Row) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rows[r.Key]; !ok {
		r.Value = bytes.Clone(r.Value)
		s.rows[r.Key] = r
	}
	return nil
}

func (s *Store) SetSetting(_ context.Context, key string, value []byte, ending string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[key]
	if !ok {
		return settings.ErrNotFound.With("key", key)
	}
	r.Value, r.Ending = bytes.Clone(value), ending
	s.rows[key] = r
	return nil
}
