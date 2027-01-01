// Package mem is the in-memory rooms.Store, for tests.
package mem

import (
	"context"
	"slices"
	"sync"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/rooms"
)

// Store is safe for concurrent use. A transaction holds it until it ends.
type Store struct {
	mu    sync.Mutex
	rooms []stored
	// Back counts, by day, those who got back into a room. For tests.
	Back map[time.Time]int
	// Counts are the counts of invitations, by name. For tests.
	Counts      map[string]int
	invitations []rooms.Invitation
}

func (s *Store) CameBack(ctx context.Context, day time.Time) error {
	defer s.lock(ctx)()
	if s.Back == nil {
		s.Back = map[time.Time]int{}
	}
	s.Back[day]++
	return nil
}

type stored struct {
	rooms.Room
	ended *time.Time
}

func New() *Store { return &Store{} }

var _ rooms.Store = (*Store)(nil)

type inTx struct{}

func (s *Store) lock(ctx context.Context) func() {
	if ctx.Value(inTx{}) == s {
		return func() {}
	}
	s.mu.Lock()
	return s.mu.Unlock
}

func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	defer s.lock(ctx)()
	before := make([]stored, len(s.rooms))
	for i, r := range s.rooms {
		before[i] = stored{r.copy(), r.ended}
	}
	err := fn(context.WithValue(ctx, inTx{}, s))
	if err != nil {
		s.rooms = before
	}
	return err
}

func (r stored) copy() rooms.Room {
	c := r.Room
	c.Players = slices.Clone(c.Players)
	return c
}

func (r stored) live(now time.Time) bool { return r.ended == nil && r.Expires.After(now) }

func (s *Store) Add(ctx context.Context, r rooms.Room) error {
	defer s.lock(ctx)()
	if slices.ContainsFunc(s.rooms, func(o stored) bool { return o.Code == r.Code && o.live(r.Made) }) {
		return rooms.ErrCodeTaken
	}
	s.rooms = append(s.rooms, stored{stored{Room: r}.copy(), nil})
	return nil
}

func (s *Store) Room(ctx context.Context, code string, now time.Time) (rooms.Room, error) {
	defer s.lock(ctx)()
	for _, r := range s.rooms {
		if r.Code == code && r.live(now) {
			return r.copy(), nil
		}
	}
	return rooms.Room{}, rooms.ErrNotFound
}

func (s *Store) Past(ctx context.Context, code string, who ids.UUID) (rooms.Room, error) {
	defer s.lock(ctx)()
	for _, r := range slices.Backward(s.rooms) {
		if _, ok := r.Of(who); ok && r.Code == code {
			return r.copy(), nil
		}
	}
	return rooms.Room{}, rooms.ErrNotFound
}

func (s *Store) Rooms(ctx context.Context, who ids.UUID, now time.Time) (out []rooms.Room, _ error) {
	defer s.lock(ctx)()
	for _, r := range slices.Backward(s.rooms) {
		if p, ok := r.Of(who); ok && p.In() && r.live(now) {
			out = append(out, r.copy())
		}
	}
	return out, nil
}

func (s *Store) Made(ctx context.Context, who ids.UUID, now time.Time) (n int, _ error) {
	defer s.lock(ctx)()
	for _, r := range s.rooms {
		if r.Maker == who && r.live(now) {
			n++
		}
	}
	return n, nil
}

func (s *Store) change(ctx context.Context, room ids.UUID, fn func(*stored)) error {
	defer s.lock(ctx)()
	i := slices.IndexFunc(s.rooms, func(r stored) bool { return r.ID == room })
	if i < 0 {
		return rooms.ErrNotFound
	}
	fn(&s.rooms[i])
	return nil
}

func (s *Store) AddPlayer(ctx context.Context, room ids.UUID, p rooms.Player) error {
	return s.change(ctx, room, func(r *stored) { r.Players = append(r.Players, p) })
}

func (s *Store) SetPlayer(ctx context.Context, p rooms.Player) error {
	defer s.lock(ctx)()
	for _, r := range s.rooms {
		for i, o := range r.Players {
			if o.ID == p.ID {
				r.Players[i] = p
				return nil
			}
		}
	}
	return rooms.ErrNotFound
}

func (s *Store) Extend(ctx context.Context, room ids.UUID, until time.Time) error {
	return s.change(ctx, room, func(r *stored) {
		if until.After(r.Expires) {
			r.Expires = until
		}
	})
}

func (s *Store) Finish(ctx context.Context, room ids.UUID, at time.Time) error {
	return s.change(ctx, room, func(r *stored) {
		if r.Finished == nil {
			r.Finished = &at
		}
	})
}

func (s *Store) End(ctx context.Context, room ids.UUID, at time.Time) error {
	return s.change(ctx, room, func(r *stored) {
		if r.ended == nil {
			r.ended = &at
		}
	})
}

// LockAsker does nothing more: a transaction here holds the whole store.
func (s *Store) LockAsker(context.Context, ids.UUID) error { return nil }

func (s *Store) AddInvitation(ctx context.Context, i rooms.Invitation) error {
	defer s.lock(ctx)()
	s.invitations = slices.DeleteFunc(s.invitations, func(o rooms.Invitation) bool { return o.Room == i.Room && o.To == i.To && o.Answered == nil })
	s.invitations = append(s.invitations, i)
	return nil
}

func (s *Store) Invitation(ctx context.Context, id ids.UUID) (rooms.Invitation, error) {
	defer s.lock(ctx)()
	for _, i := range s.invitations {
		if i.ID == id {
			return i, nil
		}
	}
	return rooms.Invitation{}, rooms.ErrNotFound
}

// going reports whether a room has neither ended nor expired.
func (s *Store) going(id ids.UUID, now time.Time) bool {
	return slices.ContainsFunc(s.rooms, func(r stored) bool { return r.ID == id && r.ended == nil && r.Expires.After(now) })
}

func (s *Store) Waiting(ctx context.Context, to ids.UUID, now time.Time) (out []rooms.Invitation, err error) {
	defer s.lock(ctx)()
	for _, i := range s.invitations {
		if i.To == to && i.Answered == nil && i.Expires.After(now) && s.going(i.Room, now) {
			out = append(out, i)
		}
	}
	return out, nil
}

func (s *Store) AnswerInvitation(ctx context.Context, id ids.UUID, answer string, at time.Time) error {
	defer s.lock(ctx)()
	for n, i := range s.invitations {
		if i.ID == id && i.Answered == nil {
			s.invitations[n].Answer, s.invitations[n].Answered = answer, &at
			return nil
		}
	}
	return rooms.ErrNotFound
}

func (s *Store) NotNows(ctx context.Context, to, maker ids.UUID, since time.Time) (out []time.Time, err error) {
	defer s.lock(ctx)()
	for _, i := range s.invitations {
		if i.To == to && i.Answer == rooms.NotNow && !i.Answered.Before(since) &&
			slices.ContainsFunc(s.rooms, func(r stored) bool { return r.ID == i.Room && r.Maker == maker }) {
			out = append(out, *i.Answered)
		}
	}
	return out, nil
}

func (s *Store) JoinedByInvitation(ctx context.Context, room ids.UUID) (bool, error) {
	defer s.lock(ctx)()
	return slices.ContainsFunc(s.invitations, func(i rooms.Invitation) bool { return i.Room == room && i.Answer == rooms.Joined }), nil
}

func (s *Store) Invitations(ctx context.Context, to ids.UUID) (out []rooms.Invitation, err error) {
	defer s.lock(ctx)()
	for _, i := range s.invitations {
		if i.To == to {
			out = append(out, i)
		}
	}
	return out, nil
}

func (s *Store) Tally(ctx context.Context, _ time.Time, name string) error {
	defer s.lock(ctx)()
	if s.Counts == nil {
		s.Counts = map[string]int{}
	}
	s.Counts[name]++
	return nil
}
