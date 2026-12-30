package mem

import (
	"bytes"
	"context"
	"slices"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

// Hold gives an account a role, which Postgres keeps in its own tables.
func (s *Store) Hold(id ids.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.roles[id] = true
}

func (s *Store) Unconfirmed(_ context.Context, before time.Time, limit int) (out []ids.UUID, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	confirmed := map[ids.UUID]bool{}
	for _, m := range s.methods {
		if m.Subject != "" || m.Username != "" || m.VerifiedAt != nil {
			confirmed[m.AccountID] = true
		}
	}
	for id := range s.accounts {
		if !confirmed[id] && id.Time().Before(before) {
			out = append(out, id)
		}
	}
	return first(out, limit), nil
}

func first(out []ids.UUID, limit int) []ids.UUID {
	slices.SortFunc(out, func(a, b ids.UUID) int { return bytes.Compare(a[:], b[:]) })
	return out[:min(limit, len(out))]
}

// household must be called with the lock held.
func (s *Store) household(id ids.UUID) (h account.Household) {
	in, family := []ids.UUID{id}, false
	if f, ok := s.members[id]; ok {
		h.Family, family, in = f, true, nil
		for who, g := range s.members {
			if g == f {
				in = append(in, who)
			}
		}
	}
	for _, who := range first(in, len(in)) {
		a, ok := s.accounts[who]
		if !ok {
			continue
		}
		if a.LastUsedOn.After(h.LastUsed) {
			h.LastUsed = a.LastUsedOn
		}
		r := account.Resident{ID: who, Child: family && s.isChild(who), Exempt: s.roles[who]}
		for _, m := range s.methods {
			if m.AccountID == who && m.VerifiedAt != nil && (r.Email == "" || m.Subject == "") {
				r.Email = m.Email
			}
		}
		if at, ok := s.warned[who]; ok {
			r.Warned = &at
		}
		h.Members = append(h.Members, r)
	}
	return h
}

func (s *Store) Household(_ context.Context, id ids.UUID) (account.Household, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[id]; !ok {
		return account.Household{}, account.ErrNotFound
	}
	return s.household(id), nil
}

// idle gives the first account of each household unused since lastUsed, with no role in it, that
// wanted accepts.
func (s *Store) idle(lastUsed time.Time, limit int, wanted func(account.Household) bool) []ids.UUID {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ids.UUID
	for id := range s.accounts {
		h := s.household(id)
		if h.Members[0].ID == id && !h.LastUsed.After(lastUsed) &&
			!slices.ContainsFunc(h.Members, func(r account.Resident) bool { return r.Exempt }) && wanted(h) {
			out = append(out, id)
		}
	}
	return first(out, limit)
}

func (s *Store) UnusedUnwarned(_ context.Context, lastUsed time.Time, limit int) ([]ids.UUID, error) {
	return s.idle(lastUsed, limit, func(h account.Household) bool {
		return slices.ContainsFunc(h.Members, func(r account.Resident) bool { return r.Warned == nil }) &&
			slices.ContainsFunc(h.Members, func(r account.Resident) bool { return r.Email != "" })
	}), nil
}

func (s *Store) UnusedDue(_ context.Context, lastUsed, warnedBy time.Time, limit int) ([]ids.UUID, error) {
	return s.idle(lastUsed, limit, func(h account.Household) bool {
		return !slices.ContainsFunc(h.Members, func(r account.Resident) bool { return r.Warned == nil || r.Warned.After(warnedBy) })
	}), nil
}

func (s *Store) Warn(_ context.Context, id ids.UUID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.warned[id]; !ok {
		s.warned[id] = at
	}
	return nil
}

func (s *Store) ForgetWarnings(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, at := range s.warned {
		if !at.UTC().Truncate(24 * time.Hour).After(s.household(id).LastUsed) {
			delete(s.warned, id)
		}
	}
	return nil
}

func (s *Store) AddHandover(_ context.Context, h account.Handover) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handovers[h.Child] = h
	return nil
}

func (s *Store) Handover(_ context.Context, hash [32]byte, now time.Time) (account.Handover, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, h := range s.handovers {
		if h.TokenHash == hash && now.Before(h.ExpiresAt) {
			return h, nil
		}
	}
	return account.Handover{}, account.ErrNotFound
}

func (s *Store) HandoverOf(_ context.Context, child ids.UUID, now time.Time) (account.Handover, error) {
	h, err := get(s, s.handovers, child)
	if err != nil || !now.Before(h.ExpiresAt) {
		return account.Handover{}, account.ErrNotFound
	}
	return h, nil
}

func (s *Store) EndHandover(_ context.Context, child ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.handovers[child]; !ok {
		return account.ErrNotFound
	}
	delete(s.handovers, child)
	return nil
}

func (s *Store) EndChild(_ context.Context, id ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, m := range s.methods {
		if m.AccountID == id && m.Username != "" {
			delete(s.methods, k)
			return nil
		}
	}
	return account.ErrNotFound
}

func (s *Store) SetGrown(_ context.Context, family, id ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.members[id] != family {
		return account.ErrNotFound
	}
	s.grown[id] = true
	return nil
}
