// Package mem is the in-memory account.Store, for tests.
package mem

import (
	"bytes"
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

type link struct {
	account.Link
	used bool
}

// Event is one recorded event.
type Event struct {
	Kind    string
	Account *ids.UUID
	at      time.Time
}

// Store is safe for concurrent use.
type Store struct {
	mu       sync.Mutex
	accounts map[ids.UUID]account.Account
	methods  map[ids.UUID]account.Method
	sessions map[[32]byte]account.Session
	links    map[[32]byte]link
	events   []Event

	families    map[ids.UUID]family
	members     map[ids.UUID]ids.UUID // account to family
	guardians   map[pair]account.Guardianship
	invitations map[[32]byte]invitation

	grown     map[ids.UUID]bool
	warned    map[ids.UUID]time.Time
	paused    map[ids.UUID]bool
	handovers map[ids.UUID]account.Handover // by child
	roles     map[ids.UUID]bool
	out       map[[32]byte][32]byte // kept out, by hash, with the address it came with
}

func New() *Store {
	return &Store{accounts: map[ids.UUID]account.Account{}, methods: map[ids.UUID]account.Method{},
		sessions: map[[32]byte]account.Session{}, links: map[[32]byte]link{},
		families: map[ids.UUID]family{}, members: map[ids.UUID]ids.UUID{}, guardians: map[pair]account.Guardianship{}, invitations: map[[32]byte]invitation{},
		grown: map[ids.UUID]bool{}, paused: map[ids.UUID]bool{}, warned: map[ids.UUID]time.Time{}, handovers: map[ids.UUID]account.Handover{}, roles: map[ids.UUID]bool{}, out: map[[32]byte][32]byte{}}
}

var _ account.Store = (*Store)(nil)

// Events are what was recorded, oldest first.
func (s *Store) Events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Event(nil), s.events...)
}

type inTx struct{}

// InTx puts everything back if fn fails.
func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(inTx{}) != nil {
		return fn(ctx)
	}
	s.mu.Lock()
	old := &Store{accounts: clone(s.accounts), methods: clone(s.methods), sessions: clone(s.sessions), links: clone(s.links), events: append([]Event(nil), s.events...),
		families: clone(s.families), members: clone(s.members), guardians: clone(s.guardians), invitations: clone(s.invitations),
		grown: clone(s.grown), warned: clone(s.warned), handovers: clone(s.handovers), out: clone(s.out), paused: clone(s.paused)}
	s.mu.Unlock()
	err := fn(context.WithValue(ctx, inTx{}, true))
	if err != nil {
		s.mu.Lock()
		s.accounts, s.methods, s.sessions, s.links, s.events = old.accounts, old.methods, old.sessions, old.links, old.events
		s.families, s.members, s.guardians, s.invitations = old.families, old.members, old.guardians, old.invitations
		s.grown, s.warned, s.handovers, s.out, s.paused = old.grown, old.warned, old.handovers, old.out, old.paused
		s.mu.Unlock()
	}
	return err
}

func clone[K comparable, V any](m map[K]V) map[K]V {
	c := make(map[K]V, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

func (s *Store) Create(_ context.Context, a account.Account, m account.Method) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taken(m) {
		return account.ErrTaken
	}
	s.accounts[a.ID], s.methods[m.ID] = a, m
	return nil
}

// taken is what the unique indexes in Postgres refuse.
func (s *Store) taken(m account.Method) bool {
	for _, o := range s.methods {
		switch {
		case m.Subject != "" && o.Subject == m.Subject,
			m.Username != "" && o.Username == m.Username,
			m.Subject == "" && m.Email != "" && o.Subject == "" && o.Email == m.Email:
			return true
		}
	}
	return false
}

func (s *Store) AddMethod(_ context.Context, m account.Method) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taken(m) {
		return account.ErrTaken
	}
	s.methods[m.ID] = m
	return nil
}

func (s *Store) MethodByGoogle(_ context.Context, subject string) (account.Method, error) {
	return s.find(func(m account.Method) bool { return subject != "" && m.Subject == subject })
}
func (s *Store) GoogleOf(_ context.Context, id ids.UUID) (account.Method, error) {
	return s.find(func(m account.Method) bool { return m.Subject != "" && m.AccountID == id })
}
func (s *Store) GoogleByEmail(_ context.Context, email string) (newest account.Method, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	err = account.ErrNotFound
	for _, m := range s.methods {
		if m.Subject != "" && m.Email == email && (err != nil || bytes.Compare(m.ID[:], newest.ID[:]) > 0) {
			newest, err = m, nil
		}
	}
	return newest, err
}
func (s *Store) EndGoogle(_ context.Context, id ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for k, m := range s.methods {
		if m.AccountID == id && m.Subject != "" {
			delete(s.methods, k)
			n++
		}
	}
	if n == 0 {
		return account.ErrNotFound
	}
	return nil
}

func get[K comparable, V any](s *Store, m map[K]V, k K) (V, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := m[k]
	if !ok {
		return v, account.ErrNotFound
	}
	return v, nil
}

func change[K comparable, V any](s *Store, m map[K]V, k K, fn func(*V)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := m[k]
	if !ok {
		return account.ErrNotFound
	}
	fn(&v)
	m[k] = v
	return nil
}

func (s *Store) Account(_ context.Context, id ids.UUID) (account.Account, error) {
	a, err := get(s, s.accounts, id)
	s.mu.Lock()
	defer s.mu.Unlock()
	a.Child = err == nil && s.isChild(id)
	return a, err
}
func (s *Store) SetNickname(_ context.Context, id ids.UUID, n string) error {
	return change(s, s.accounts, id, func(a *account.Account) { a.Nickname = n })
}

// LockNickname doesn't know about rooms.
func (s *Store) LockNickname(_ context.Context, id ids.UUID, n string) error {
	return change(s, s.accounts, id, func(a *account.Account) { a.Nickname, a.NicknameLocked = n, true })
}
func (s *Store) UnlockNickname(_ context.Context, id ids.UUID) error {
	return change(s, s.accounts, id, func(a *account.Account) { a.NicknameLocked = false })
}
func (s *Store) SetUsed(_ context.Context, id ids.UUID, day time.Time) error {
	return change(s, s.accounts, id, func(a *account.Account) { a.LastUsedOn = day })
}

// SetActive doesn't know about roles, so it never refuses.
func (s *Store) SetActive(_ context.Context, id ids.UUID, active bool) error {
	return change(s, s.accounts, id, func(a *account.Account) { a.Active = active })
}

func (s *Store) People(_ context.Context, name string, limit int) (out []account.Person, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, a := range s.accounts {
		a.Child = s.isChild(id)
		p, signsIn := account.Person{Account: a, JoinedAt: id.Time()}, false
		for _, m := range s.methods {
			if m.AccountID == id {
				p.Username = m.Username
				signsIn = signsIn || name != "" && (strings.EqualFold(m.Email, name) || strings.EqualFold(m.Username, name))
			}
		}
		if signsIn || strings.Contains(strings.ToLower(a.Nickname), strings.ToLower(name)) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b account.Person) int { return bytes.Compare(b.ID[:], a.ID[:]) })
	return out[:min(limit, len(out))], nil
}

func (s *Store) Person(ctx context.Context, id ids.UUID) (account.Person, error) {
	all, err := s.People(ctx, "", math.MaxInt)
	for _, p := range all {
		if p.ID == id {
			return p, err
		}
	}
	return account.Person{}, account.ErrNotFound
}

func (s *Store) Erase(ctx context.Context, id ids.UUID, _ time.Time) error {
	if _, err := s.Account(ctx, id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.guardians {
		if p.a == id {
			delete(s.guardians, p)
			if !s.isChild(p.b) {
				return errors.New("a child needs a guardian")
			}
		}
		if p.b == id {
			delete(s.guardians, p)
		}
	}
	delete(s.members, id)
	delete(s.grown, id)
	delete(s.warned, id)
	delete(s.paused, id)
	for child, h := range s.handovers {
		if child == id || h.By == id {
			delete(s.handovers, child)
		}
	}
	for h, i := range s.invitations {
		if i.By == id {
			delete(s.invitations, h)
		}
	}
	delete(s.accounts, id)
	for k, m := range s.methods {
		if m.AccountID == id {
			delete(s.methods, k)
			for h, l := range s.links {
				if l.MethodID == k {
					delete(s.links, h)
				}
			}
		}
	}
	for h, ses := range s.sessions {
		if ses.AccountID == id {
			delete(s.sessions, h)
		}
	}
	return nil
}

func (s *Store) find(ok func(account.Method) bool) (account.Method, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.methods {
		if ok(m) {
			return m, nil
		}
	}
	return account.Method{}, account.ErrNotFound
}
func (s *Store) MethodByEmail(_ context.Context, email string) (account.Method, error) {
	return s.find(func(m account.Method) bool { return m.Subject == "" && m.Email == email })
}
func (s *Store) MethodByUsername(_ context.Context, name string) (account.Method, error) {
	return s.find(func(m account.Method) bool { return m.Username == name })
}
func (s *Store) MethodOf(_ context.Context, id ids.UUID) (account.Method, error) {
	return s.find(func(m account.Method) bool { return m.Subject == "" && m.AccountID == id })
}
func (s *Store) Method(_ context.Context, id ids.UUID) (account.Method, error) {
	m, err := get(s, s.methods, id)
	if err == nil && m.Subject != "" {
		return account.Method{}, account.ErrNotFound
	}
	return m, err
}
func (s *Store) SetSecret(_ context.Context, id ids.UUID, hash string) error {
	return change(s, s.methods, id, func(m *account.Method) { m.SecretHash = hash })
}
func (s *Store) SetVerified(_ context.Context, id ids.UUID, at time.Time) error {
	return change(s, s.methods, id, func(m *account.Method) { m.VerifiedAt = &at })
}

func (s *Store) AddSession(_ context.Context, ses account.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[ses.TokenHash] = ses
	return nil
}
func (s *Store) Session(_ context.Context, h [32]byte) (account.Session, error) {
	return get(s, s.sessions, h)
}
func (s *Store) TouchSession(_ context.Context, h [32]byte, seen, expires time.Time) error {
	return change(s, s.sessions, h, func(x *account.Session) { x.LastSeenAt, x.ExpiresAt = seen, expires })
}
func (s *Store) EndSession(_ context.Context, h [32]byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, h)
	return nil
}
func (s *Store) EndSessions(_ context.Context, id ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, ses := range s.sessions {
		if ses.AccountID == id {
			delete(s.sessions, h)
		}
	}
	return nil
}

func (s *Store) AddLink(_ context.Context, l account.Link) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.links[l.TokenHash] = link{Link: l}
	return nil
}
func (s *Store) Link(_ context.Context, h [32]byte, p account.Purpose, now time.Time) (account.Link, error) {
	l, err := get(s, s.links, h)
	if err != nil || l.used || l.Purpose != p || !now.Before(l.ExpiresAt) {
		return account.Link{}, account.ErrNotFound
	}
	return l.Link, nil
}
func (s *Store) UseLink(_ context.Context, h [32]byte, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[h]
	if !ok || l.used {
		return account.ErrNotFound
	}
	l.used = true
	s.links[h] = l
	return nil
}
func (s *Store) EndLinks(_ context.Context, m ids.UUID, p account.Purpose, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, l := range s.links {
		if l.MethodID == m && l.Purpose == p {
			l.used = true
			s.links[h] = l
		}
	}
	return nil
}

func (s *Store) Record(_ context.Context, kind string, id *ids.UUID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, Event{kind, id, at})
	return nil
}
func (s *Store) Tidy(_ context.Context, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, ses := range s.sessions {
		if !now.Before(ses.ExpiresAt) {
			delete(s.sessions, h)
		}
	}
	for h, l := range s.links {
		if now.Sub(l.ExpiresAt) > account.KeepLinks {
			delete(s.links, h)
		}
	}
	for child, h := range s.handovers {
		if !now.Before(h.ExpiresAt) {
			delete(s.handovers, child)
		}
	}
	for h, i := range s.invitations {
		if now.Sub(i.ExpiresAt) > account.KeepLinks {
			delete(s.invitations, h)
		}
	}
	return nil
}
