package mem

import (
	"context"
	"slices"

	"gameshed/internal/account"
)

// Hashes are what is kept to keep people out, for tests that look.
func (s *Store) Hashes() (out [][32]byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h := range s.out {
		out = append(out, h)
	}
	return out
}

func (s *Store) KeepOut(_ context.Context, who []account.Identity) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range who {
		if _, ok := s.out[w.Hash]; !ok {
			s.out[w.Hash] = w.Address
		}
	}
	return nil
}

func (s *Store) KeptOut(_ context.Context, hashes ...[32]byte) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(hashes, func(h [32]byte) bool { _, ok := s.out[h]; return ok }), nil
}

func (s *Store) LetIn(_ context.Context, hashes ...[32]byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, address := range s.out {
		if slices.Contains(hashes, h) || slices.Contains(hashes, address) {
			delete(s.out, h)
		}
	}
	return nil
}
