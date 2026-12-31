// Package mem is the in-memory passkey.Store, for tests.
package mem

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/passkey"
)

type session struct {
	challenge [32]byte
	expires   time.Time
	confirmed time.Time
}

type recovery struct {
	account ids.UUID
	used    bool
}

type state struct {
	keys     map[ids.UUID]passkey.Passkey
	sessions map[[32]byte]session
	codes    map[[32]byte]recovery
	events   []string
}

func (s state) clone() state {
	return state{maps.Clone(s.keys), maps.Clone(s.sessions), maps.Clone(s.codes), slices.Clone(s.events)}
}

// Store is safe for concurrent use. Known, if set, says which sessions exist; otherwise all do.
type Store struct {
	mu    sync.Mutex
	s     state
	Known func([32]byte) bool
}

func New() *Store {
	return &Store{s: state{keys: map[ids.UUID]passkey.Passkey{}, sessions: map[[32]byte]session{}, codes: map[[32]byte]recovery{}}}
}

var _ passkey.Store = (*Store)(nil)

type inTx struct{}

// InTx puts everything back if fn fails.
func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(inTx{}) != nil {
		return fn(ctx)
	}
	s.mu.Lock()
	old := s.s.clone()
	s.mu.Unlock()
	err := fn(context.WithValue(ctx, inTx{}, true))
	if err != nil {
		s.mu.Lock()
		s.s = old
		s.mu.Unlock()
	}
	return err
}

// Events are what was recorded, oldest first.
func (s *Store) Events() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.s.events)
}

func (s *Store) List(_ context.Context, account ids.UUID) (out []passkey.Passkey, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.s.keys {
		if k.Account == account {
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b passkey.Passkey) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	return out, nil
}
func (s *Store) Add(_ context.Context, p passkey.Passkey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.s.keys {
		if bytes.Equal(k.CredentialID, p.CredentialID) {
			return passkey.ErrTaken
		}
	}
	p.CreatedAt = time.Now()
	s.s.keys[p.ID] = p
	return nil
}
func (s *Store) SetUsed(_ context.Context, id ids.UUID, count uint32, backedUp bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, ok := s.s.keys[id]
	if !ok {
		return passkey.ErrNotFound
	}
	k.SignCount, k.BackedUp = count, backedUp
	s.s.keys[id] = k
	return nil
}
func (s *Store) Remove(_ context.Context, account, id ids.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k, ok := s.s.keys[id]; !ok || k.Account != account {
		return passkey.ErrNotFound
	}
	delete(s.s.keys, id)
	return nil
}

func (s *Store) change(h [32]byte, fn func(*session)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Known != nil && !s.Known(h) {
		return passkey.ErrNotFound
	}
	x := s.s.sessions[h]
	fn(&x)
	s.s.sessions[h] = x
	return nil
}
func (s *Store) SetChallenge(_ context.Context, h, c [32]byte, expires time.Time) error {
	return s.change(h, func(x *session) { x.challenge, x.expires = c, expires })
}
func (s *Store) TakeChallenge(_ context.Context, h [32]byte, now time.Time) (c [32]byte, err error) {
	if err := s.change(h, func(x *session) {
		if now.Before(x.expires) {
			c = x.challenge
		}
		x.challenge, x.expires = [32]byte{}, time.Time{}
	}); err != nil {
		return c, err
	}
	if c == ([32]byte{}) {
		return c, passkey.ErrNotFound
	}
	return c, nil
}
func (s *Store) SetConfirmed(_ context.Context, h [32]byte, at time.Time) error {
	return s.change(h, func(x *session) { x.confirmed = at })
}
func (s *Store) Confirmed(_ context.Context, h [32]byte) (at time.Time, err error) {
	return at, s.change(h, func(x *session) { at = x.confirmed })
}

func (s *Store) SetCodes(_ context.Context, account ids.UUID, hashes [][32]byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.s.codes, func(_ [32]byte, r recovery) bool { return r.account == account })
	for _, h := range hashes {
		s.s.codes[h] = recovery{account: account}
	}
	return nil
}
func (s *Store) UseCode(_ context.Context, account ids.UUID, h [32]byte, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.s.codes[h]
	if !ok || r.used || r.account != account {
		return passkey.ErrNotFound
	}
	r.used = true
	s.s.codes[h] = r
	return nil
}
func (s *Store) CodesLeft(_ context.Context, account ids.UUID) (n int, _ error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.s.codes {
		if r.account == account && !r.used {
			n++
		}
	}
	return n, nil
}

func (s *Store) Record(_ context.Context, kind string, _ ids.UUID, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.s.events = append(s.s.events, kind)
	return nil
}
