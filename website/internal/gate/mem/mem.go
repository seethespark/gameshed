// Package mem is the in-memory gate.Store, for tests.
package mem

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"

	"gameshed/internal/gate"
	"gameshed/internal/ids"
)

// Store is safe for concurrent use. Err, if set, is what every read answers.
type Store struct {
	mu       sync.Mutex
	rules    gate.Rules
	groups   []gate.Group
	accounts map[ids.UUID]bool // known accounts, and whether each is a child
	Err      error
}

func New() *Store { return &Store{accounts: map[ids.UUID]bool{}} }

var _ gate.Store = (*Store)(nil)

// Account tells the store of somebody, as it can't see the account store.
func (s *Store) Account(id ids.UUID, child bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[id] = child
}

// Fail makes every read answer err.
func (s *Store) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Err = err
}

func (s *Store) gate(key string) int {
	return slices.IndexFunc(s.rules.Gates, func(g gate.Gate) bool { return g.Key == key })
}
func (s *Store) group(id ids.UUID) int {
	return slices.IndexFunc(s.groups, func(g gate.Group) bool { return g.ID == id })
}

func (s *Store) Declare(_ context.Context, ds []gate.Declaration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return s.Err
	}
	for _, d := range ds {
		if s.gate(d.Key) < 0 {
			s.rules.Gates = append(s.rules.Gates, gate.Gate{Key: d.Key, Open: d.Open})
		}
	}
	slices.SortFunc(s.rules.Gates, func(a, b gate.Gate) int { return cmp.Compare(a.Key, b.Key) })
	return nil
}
func (s *Store) Rules(context.Context) (gate.Rules, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return gate.Rules{Gates: slices.Clone(s.rules.Gates), Named: slices.Clone(s.rules.Named), Grants: slices.Clone(s.rules.Grants)}, s.Err
}

var tiers = []gate.Tier{{Name: "free", Position: 1, Available: true}, {Name: "family", Position: 2}}

func isTier(n int) bool { return n >= 0 && n <= len(tiers) }

func (s *Store) SetGate(_ context.Context, g gate.Gate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.gate(g.Key)
	if i < 0 || !isTier(g.Tier) {
		return gate.ErrNotFound
	}
	s.rules.Gates[i] = g
	return nil
}
func (s *Store) SetNamed(_ context.Context, n gate.Named) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[n.Account]; !ok || s.gate(n.Key) < 0 {
		return gate.ErrNotFound
	}
	if i := slices.IndexFunc(s.rules.Named, func(o gate.Named) bool { return o.Key == n.Key && o.Account == n.Account }); i >= 0 {
		s.rules.Named[i] = n
		return nil
	}
	s.rules.Named = append(s.rules.Named, n)
	return nil
}
func (s *Store) EndNamed(_ context.Context, key string, account ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.rules.Named)
	s.rules.Named = slices.DeleteFunc(s.rules.Named, func(o gate.Named) bool { return o.Key == key && o.Account == account })
	if n == len(s.rules.Named) {
		return gate.ErrNotFound
	}
	return nil
}
func (s *Store) SetGrant(_ context.Context, g gate.Grant, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.Index(s.rules.Grants, g)
	switch {
	case on && (s.gate(g.Key) < 0 || s.group(g.Group) < 0), !on && i < 0:
		return gate.ErrNotFound
	case on && i < 0:
		s.rules.Grants = append(s.rules.Grants, g)
	case !on:
		s.rules.Grants = slices.Delete(s.rules.Grants, i, i+1)
	}
	return nil
}

func (s *Store) Tiers(context.Context) ([]gate.Tier, error) { return slices.Clone(tiers), nil }

func (s *Store) Viewer(_ context.Context, account ids.UUID) (gate.Viewer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[account]; !ok {
		return gate.Viewer{}, gate.ErrNotFound
	}
	v := gate.Viewer{Account: account, Tier: 1}
	for _, g := range s.groups {
		if slices.Contains(g.Members, account) {
			v.Groups, v.Tier = append(v.Groups, g.ID), max(v.Tier, g.Tier)
		}
	}
	return v, s.Err
}

func (s *Store) Groups(context.Context) ([]gate.Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.groups)
	slices.SortFunc(out, func(a, b gate.Group) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}
func (s *Store) AddGroup(_ context.Context, id ids.UUID, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.groups, func(g gate.Group) bool { return strings.EqualFold(g.Name, name) }) {
		return gate.ErrTaken
	}
	s.groups = append(s.groups, gate.Group{ID: id, Name: name})
	return nil
}
func (s *Store) SetGroupTier(_ context.Context, id ids.UUID, tier int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.group(id)
	if i < 0 || !isTier(tier) {
		return gate.ErrNotFound
	}
	s.groups[i].Tier = tier
	return nil
}
func (s *Store) EndGroup(_ context.Context, id ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.group(id)
	if i < 0 {
		return gate.ErrNotFound
	}
	s.groups = slices.Delete(s.groups, i, i+1)
	s.rules.Grants = slices.DeleteFunc(s.rules.Grants, func(g gate.Grant) bool { return g.Group == id })
	return nil
}
func (s *Store) AddMember(_ context.Context, group, account ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.group(group)
	child, ok := s.accounts[account]
	switch {
	case i < 0 || !ok:
		return gate.ErrNotFound
	case child:
		return gate.ErrChild
	case !slices.Contains(s.groups[i].Members, account):
		s.groups[i].Members = append(slices.Clone(s.groups[i].Members), account)
	}
	return nil
}
func (s *Store) EndMember(_ context.Context, group, account ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.group(group)
	if i < 0 || !slices.Contains(s.groups[i].Members, account) {
		return gate.ErrNotFound
	}
	s.groups[i].Members = slices.DeleteFunc(slices.Clone(s.groups[i].Members), func(a ids.UUID) bool { return a == account })
	return nil
}
