package mem

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

type family struct{ owner ids.UUID }

type pair struct{ a, b ids.UUID } // guardian and child

type invitation struct {
	account.Invitation
	used bool
}

func (s *Store) AddFamily(_ context.Context, id, owner ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.families[id], s.members[owner] = family{owner}, id
	return nil
}

func (s *Store) isChild(id ids.UUID) bool {
	for p := range s.guardians {
		if p.b == id {
			return true
		}
	}
	return false
}

func (s *Store) FamilyOf(_ context.Context, id ids.UUID) (account.Family, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fid, ok := s.members[id]
	if !ok {
		return account.Family{}, account.ErrNotFound
	}
	f := account.Family{ID: fid}
	for who, in := range s.members {
		if in != fid {
			continue
		}
		m := account.Member{Account: s.accounts[who], Owner: s.families[fid].owner == who}
		m.Child, m.Grown = s.isChild(who), s.grown[who]
		for _, x := range s.methods {
			if x.AccountID == who && x.Username != "" {
				m.Username = x.Username
			}
		}
		f.Members = append(f.Members, m)
	}
	slices.SortFunc(f.Members, func(a, b account.Member) int { return cmp.Compare(a.ID.String(), b.ID.String()) })
	for p, g := range s.guardians {
		if s.members[p.b] == fid {
			f.Guardianships = append(f.Guardianships, g)
		}
	}
	slices.SortFunc(f.Guardianships, func(a, b account.Guardianship) int {
		return cmp.Compare(a.Child.String()+a.Guardian.String(), b.Child.String()+b.Guardian.String())
	})
	return f, nil
}

func (s *Store) SetOwner(_ context.Context, id, who ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.members[who] != id {
		return account.ErrNotFound
	}
	s.families[id] = family{who}
	return nil
}

func (s *Store) EndFamily(_ context.Context, id ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.families[id]; !ok {
		return account.ErrNotFound
	}
	delete(s.families, id)
	for who, in := range s.members {
		if in == id {
			delete(s.members, who)
			delete(s.grown, who)
		}
	}
	return nil
}

func (s *Store) AddMember(_ context.Context, id, who ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.members[who]; ok {
		return errors.New("an account belongs to at most one family")
	}
	s.members[who] = id
	return nil
}

func (s *Store) EndMember(_ context.Context, id, who ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.members[who] != id {
		return account.ErrNotFound
	}
	delete(s.members, who)
	delete(s.grown, who)
	return nil
}

func (s *Store) AddGuardian(_ context.Context, g account.Guardianship) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for p := range s.guardians {
		if p.b == g.Child {
			n++
		}
		if p.b == g.Guardian || p.a == g.Child {
			return errors.New("a child can't be a guardian")
		}
	}
	if n >= 2 {
		return errors.New("a child has at most two guardians")
	}
	s.guardians[pair{g.Guardian, g.Child}] = g
	return nil
}
func (s *Store) SetMayPlay(_ context.Context, guardian, child ids.UUID, agree bool) error {
	return change(s, s.guardians, pair{guardian, child}, func(g *account.Guardianship) { g.MayPlay = agree })
}

func (s *Store) SetPaused(ctx context.Context, id ids.UUID, paused bool) error {
	if _, err := s.Account(ctx, id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paused[id] = paused
	return nil
}

func (s *Store) SetChildPaused(_ context.Context, guardian, child ids.UUID, paused bool) error {
	return change(s, s.guardians, pair{guardian, child}, func(g *account.Guardianship) { g.Paused = paused })
}

func (s *Store) Paused(ctx context.Context, id ids.UUID) (account.Paused, error) {
	if _, err := s.Account(ctx, id); err != nil {
		return account.Paused{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := account.Paused{Own: s.paused[id]}
	for p, g := range s.guardians {
		out.GrownUp = out.GrownUp || p.b == id && g.Paused
	}
	return out, nil
}

// EndGuardian checks at once what Postgres checks at the end of the transaction.
func (s *Store) EndGuardian(_ context.Context, guardian, child ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.guardians[pair{guardian, child}]; !ok {
		return account.ErrNotFound
	}
	delete(s.guardians, pair{guardian, child})
	hasChildLogin := false
	for _, m := range s.methods {
		hasChildLogin = hasChildLogin || m.AccountID == child && m.Username != ""
	}
	if hasChildLogin && !s.isChild(child) {
		s.guardians[pair{guardian, child}] = account.Guardianship{Guardian: guardian, Child: child}
		return errors.New("a child needs a guardian")
	}
	return nil
}

func (s *Store) AddInvitation(_ context.Context, i account.Invitation) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, o := range s.invitations {
		if o.FamilyID == i.FamilyID && !o.used {
			delete(s.invitations, h)
		}
	}
	s.invitations[i.TokenHash] = invitation{Invitation: i}
	return nil
}
func (s *Store) Invitation(_ context.Context, h [32]byte, now time.Time) (account.Invitation, error) {
	i, err := get(s, s.invitations, h)
	if err != nil || i.used || !now.Before(i.ExpiresAt) {
		return account.Invitation{}, account.ErrNotFound
	}
	return i.Invitation, nil
}
func (s *Store) UseInvitation(_ context.Context, h [32]byte, _ ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.invitations[h]
	if !ok || i.used {
		return account.ErrNotFound
	}
	i.used = true
	s.invitations[h] = i
	return nil
}

func (s *Store) Held(ctx context.Context, id ids.UUID) (account.Held, error) {
	a, err := s.Account(ctx, id)
	if err != nil {
		return account.Held{}, err
	}
	m, _ := s.MethodOf(ctx, id)
	g, _ := s.GoogleOf(ctx, id)
	h := account.Held{Nickname: a.Nickname, Email: cmp.Or(m.Email, g.Email), Username: m.Username, Google: g.Subject, JoinedAt: id.Time(), LastUsed: a.LastUsedOn.Format(time.DateOnly)}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.sessions {
		if x.AccountID == id {
			h.Sessions = append(h.Sessions, x.CreatedAt)
		}
	}
	for _, e := range s.events {
		if e.Account != nil && *e.Account == id {
			h.Events = append(h.Events, account.HeldEvent{Kind: e.Kind, At: e.at})
		}
	}
	return h, nil
}
