// Package rooms records who may play with whom (spec.md §10, multiplayer/SPEC.md §3). It never holds
// a game: that lives in the multiplayer service, which lets in whoever brings a ticket from here.
//
// Rooms are never listed to anybody outside them. You send a friend the code, and you let them in.
package rooms

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/usage"
)

const (
	MostSeats = 8
	MostKeep  = 7 * 24 * time.Hour
	mostMade  = 5  // rooms one player may have going at once
	mostAsks  = 10 // people who may wait outside one room
)

var (
	// ErrNotFound is a room that doesn't exist, has ended or isn't yours to see.
	ErrNotFound = code.New("rooms.not_found")
	// ErrSeats is more or fewer players than the game takes.
	ErrSeats = code.New("rooms.seats")
	// ErrTooManyRooms is having too many going at once.
	ErrTooManyRooms = code.New("rooms.too_many")
	// ErrFull is a room with no seat, or no more space to wait outside.
	ErrFull = code.New("rooms.full")
	// ErrRefused is somebody the maker turned away.
	ErrRefused = code.New("rooms.refused")
	// ErrWaiting is somebody the maker hasn't let in yet.
	ErrWaiting = code.New("rooms.waiting")
	// ErrFamilyOnly is a child who may only play with their family.
	ErrFamilyOnly = code.New("rooms.family_only")
	// ErrNotTogether is everybody else such a child can't play with. It doesn't say why.
	ErrNotTogether = code.New("rooms.not_together")
	// ErrNoService is a site whose multiplayer service isn't set up.
	ErrNoService = code.New("rooms.no_service")
	// ErrCodeTaken is a Store's answer to a code in use.
	ErrCodeTaken = errors.New("rooms: the code is taken")
)

var (
	askFriends = limit.Rule{Name: "room_friends", Max: 30, Window: time.Hour}
	makeRoom   = limit.Rule{Name: "room_make", Max: 10, Window: time.Hour}
	askToJoin  = limit.Rule{Name: "room_ask", Max: 30, Window: time.Hour}
	getTicket  = limit.Rule{Name: "room_ticket", Max: 200, Window: time.Hour}
	cameBack   = limit.Rule{Name: "room_back", Max: 60, Window: time.Hour}
)

// Room is a game somebody made for their friends.
type Room struct {
	ID       ids.UUID
	Code     string
	Game     string // its folder
	Maker    ids.UUID
	Seats    int
	Made     time.Time
	Expires  time.Time
	Finished *time.Time // when a game in it was first won or lost
	Players  []Player   // in the order they asked
}

// Player is somebody in a room, or outside it.
type Player struct {
	ID       ids.UUID // of their place here. Never their account's, which nobody else should see
	Account  ids.UUID // zero once they have deleted it
	Nickname string   // as it was when they asked. One that could change in a room could pass messages
	Seat     int
	Asked    time.Time
	Admitted *time.Time
	Refused  *time.Time
	Left     *time.Time
}

// In reports whether they have a seat and haven't given it up.
func (p Player) In() bool { return p.Admitted != nil && p.Left == nil }

// Waiting reports whether the maker has yet to decide.
func (p Player) Waiting() bool { return p.Admitted == nil && p.Refused == nil && p.Left == nil }

// Of finds somebody's place in the room.
func (r Room) Of(who ids.UUID) (Player, bool) {
	i := slices.IndexFunc(r.Players, func(p Player) bool { return p.Account == who && !who.IsZero() })
	if i < 0 {
		return Player{}, false
	}
	return r.Players[i], true
}

// free is the next seat nobody has ever had. A seat somebody left is never given to another: the
// service would take the newcomer for them.
func (r Room) free() (int, bool) {
	n := 0
	for _, p := range r.Players {
		if p.Admitted != nil {
			n++
		}
	}
	return n, n < r.Seats
}

// Store keeps the rooms. Those that have ended or expired are ErrNotFound.
type Store interface {
	// InTx runs fn with every change made together or not at all.
	InTx(ctx context.Context, fn func(context.Context) error) error
	// Add keeps a new room and the players in it.
	Add(ctx context.Context, r Room) error
	// Room finds one. In a transaction it is also locked, so two decisions can't cross.
	Room(ctx context.Context, code string, now time.Time) (Room, error)
	// Past is the newest room with a code that somebody has been in, or asked to join, whether or
	// not it has ended. It is for saying that something was wrong in it.
	Past(ctx context.Context, code string, who ids.UUID) (Room, error)
	// Rooms are those somebody has a seat in, newest first.
	Rooms(ctx context.Context, who ids.UUID, now time.Time) ([]Room, error)
	// Made counts the rooms somebody made that are still going.
	Made(ctx context.Context, who ids.UUID, now time.Time) (int, error)
	AddPlayer(ctx context.Context, room ids.UUID, p Player) error
	// SetPlayer changes a player's seat and times.
	SetPlayer(ctx context.Context, p Player) error
	// Extend puts off a room's end, and never brings it forward.
	Extend(ctx context.Context, room ids.UUID, until time.Time) error
	Finish(ctx context.Context, room ids.UUID, at time.Time) error
	// CameBack counts, for the UK day, somebody who got back into a room. Nothing says who.
	CameBack(ctx context.Context, day time.Time) error
	End(ctx context.Context, room ids.UUID, at time.Time) error

	// LockAsker makes anybody else asking for this person wait until the transaction ends.
	LockAsker(ctx context.Context, who ids.UUID) error
	// AddInvitation keeps an invitation. One to the same room and person that was never answered is
	// replaced by it.
	AddInvitation(ctx context.Context, i Invitation) error
	// Invitation finds one, whatever has become of it or its room.
	Invitation(ctx context.Context, id ids.UUID) (Invitation, error)
	// Waiting are those to somebody that are unanswered, unexpired and to a room still going, oldest first.
	Waiting(ctx context.Context, to ids.UUID, now time.Time) ([]Invitation, error)
	// AnswerInvitation is ErrNotFound if it has been answered.
	AnswerInvitation(ctx context.Context, id ids.UUID, answer string, at time.Time) error
	// NotNows are when somebody said Not now, since a time, to rooms a person made.
	NotNows(ctx context.Context, to, maker ids.UUID, since time.Time) ([]time.Time, error)
	// JoinedByInvitation reports whether anybody has joined a room that way.
	JoinedByInvitation(ctx context.Context, room ids.UUID) (bool, error)
	// Invitations are all that are kept about somebody being asked, for their download.
	Invitations(ctx context.Context, to ids.UUID) ([]Invitation, error)
	// Tally counts, for the UK day, one of the Count names. Nothing says who.
	Tally(ctx context.Context, day time.Time, name string) error
}

// People is what the rules need to know about accounts.
type People interface {
	Company(ctx context.Context, id ids.UUID) (account.Company, error)
	// Paused is whether somebody isn't to be asked to play.
	Paused(ctx context.Context, id ids.UUID) (account.Paused, error)
}

// Friends is what a room needs to know of friends (specs/friends.md).
type Friends interface {
	// Blocked reports whether the maker has said not to be asked by somebody.
	Blocked(ctx context.Context, maker, who ids.UUID) (bool, error)
	// Would reports whether letting them in would make the two friends.
	Would(ctx context.Context, maker, who ids.UUID) bool
	// Joined is told when the maker has just let somebody in. Nothing it does can undo that.
	Joined(ctx context.Context, maker, who ids.UUID)
	// Askable is somebody's list as it shows to them.
	Askable(ctx context.Context, who ids.UUID) ([]Askable, error)
	// Lists reports whether other is on who's list as it shows to them.
	Lists(ctx context.Context, who, other ids.UUID) (bool, error)
	// HasAny reports whether anybody at all could be on somebody's list.
	HasAny(ctx context.Context, who ids.UUID) (bool, error)
}

// Game is what a game says about being played together.
type Game struct {
	Folder string
	Most   int // players
	Keep   time.Duration
}

// Rooms applies the rules.
type Rooms struct {
	Store  Store
	People People
	Limits *limit.Limiter
	// Friends is optional. Nil, there are none.
	Friends Friends
	// Service is the multiplayer service, if it is set up.
	Service func(context.Context) (Service, bool)
	Now     func() time.Time
}

// Pass is a ticket and where to take it.
type Pass struct {
	Address string
	Ticket  []byte
}

// letters are what codes are made of: 32, none easily taken for another.
const letters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NewCode is eight letters that can be read out and typed. Friends' links use them too.
func NewCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // never fails
	for i := range b {
		b[i] = letters[b[i]%32]
	}
	return string(b)
}

// Make makes a room, with its maker in the first seat.
func (s *Rooms) Make(ctx context.Context, who account.Account, g Game, seats int) (Room, Pass, error) {
	if seats < 2 || seats > g.Most || seats > MostSeats {
		return Room{}, Pass{}, ErrSeats
	}
	service, ok := s.Service(ctx)
	if !ok {
		return Room{}, Pass{}, ErrNoService
	}
	now := s.Now()
	if n, err := s.Store.Made(ctx, who.ID, now); err != nil {
		return Room{}, Pass{}, err
	} else if n >= mostMade {
		return Room{}, Pass{}, ErrTooManyRooms
	}
	if err := s.Limits.Allow(ctx, makeRoom, who.ID.String()); err != nil {
		return Room{}, Pass{}, err
	}
	r := Room{ID: ids.New(), Game: g.Folder, Maker: who.ID, Seats: seats, Made: now, Expires: now.Add(g.Keep)}
	r.Players = []Player{{ID: ids.New(), Account: who.ID, Nickname: who.Nickname, Asked: now, Admitted: &now}}
	for range 5 { // a clash is one in billions
		r.Code = NewCode()
		err := s.Store.Add(ctx, r)
		if errors.Is(err, ErrCodeTaken) {
			continue
		} else if err != nil {
			return Room{}, Pass{}, err
		}
		pass, err := s.pass(r, r.Players[0], g, service)
		return r, pass, err
	}
	return Room{}, Pass{}, ErrCodeTaken
}

func (s *Rooms) pass(r Room, p Player, g Game, service Service) (Pass, error) {
	t, err := Ticket{Room: r.ID, Seat: p.Seat, Seats: r.Seats, Keep: g.Keep, Expires: s.Now().Add(TicketFor), Game: r.Game, Nickname: p.Nickname}.Sign(service.Key)
	return Pass{service.Address, t}, err
}

// Look finds a room for somebody in it or waiting outside. Anybody else hears there is none.
func (s *Rooms) Look(ctx context.Context, who ids.UUID, code string) (Room, Player, error) {
	r, err := s.Store.Room(ctx, code, s.Now())
	if err != nil {
		return Room{}, Player{}, err
	}
	p, ok := r.Of(who)
	if !ok || p.Left != nil {
		return Room{}, Player{}, ErrNotFound
	}
	return r, p, nil
}

// Mine are the rooms somebody has a seat in.
func (s *Rooms) Mine(ctx context.Context, who ids.UUID) ([]Room, error) {
	return s.Store.Rooms(ctx, who, s.Now())
}

// Ask waits outside a room for its maker to decide. Asking again changes nothing. allowed says
// whether this player may open the room's game: if not, there is no such room.
func (s *Rooms) Ask(ctx context.Context, who account.Account, code string, allowed func(game string) bool) (r Room, p Player, err error) {
	// Counted before anything is looked up, so that codes can't be guessed.
	if err := s.Limits.Allow(ctx, askToJoin, who.ID.String()); err != nil {
		return r, p, err
	}
	now := s.Now()
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.Store.Room(ctx, code, now); err != nil {
			return err
		}
		if !allowed(r.Game) {
			return ErrNotFound
		}
		var known bool
		if p, known = r.Of(who.ID); known {
			if p.Refused != nil {
				return ErrRefused
			} else if p.Left != nil {
				return ErrNotFound
			}
			return nil
		}
		waiting := 0
		for _, o := range r.Players {
			if o.Waiting() {
				waiting++
			}
		}
		if _, ok := r.free(); !ok || waiting >= mostAsks {
			return ErrFull
		}
		if err := s.together(ctx, r, who.ID, true); err != nil {
			return err
		}
		if s.Friends != nil && !r.Maker.IsZero() {
			// The same words as any other refusal: it isn't said who has said what.
			if no, err := s.Friends.Blocked(ctx, r.Maker, who.ID); err != nil {
				return err
			} else if no {
				return ErrRefused
			}
		}
		p = Player{ID: ids.New(), Account: who.ID, Nickname: who.Nickname, Asked: now}
		r.Players = append(r.Players, p)
		return s.Store.AddPlayer(ctx, r.ID, p)
	})
	if err != nil {
		return Room{}, Player{}, err
	}
	return r, p, nil
}

// WouldBeFriends reports whether asking to join the room with this code, and being let in, would
// make the asker and its maker friends, so that the button can say so before they ask. Everything
// else, from no such room to a maker who has refused them, is the same plain no, and tries are
// counted before anything is looked up.
func (s *Rooms) WouldBeFriends(ctx context.Context, who account.Account, code string, allowed func(game string) bool) (bool, error) {
	if s.Friends == nil {
		return false, nil
	}
	if err := s.Limits.Allow(ctx, askFriends, who.ID.String()); errors.Is(err, limit.ErrTooMany) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	r, err := s.Store.Room(ctx, code, s.Now())
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if _, known := r.Of(who.ID); known || r.Maker.IsZero() || !allowed(r.Game) {
		return false, nil
	}
	return s.Friends.Would(ctx, r.Maker, who.ID), nil
}

// together is the rule for under-13s: until every parent agrees, a child plays only with their own
// family. It is checked against everybody with a seat. When theirs is false, only the limits on who
// themselves count, so that a child who may no longer play is the one to go, not their friends.
func (s *Rooms) together(ctx context.Context, r Room, who ids.UUID, theirs bool) error {
	me, err := s.People.Company(ctx, who)
	if err != nil {
		return err
	}
	for _, p := range r.Players {
		if !p.In() || p.Account == who || p.Account.IsZero() {
			continue
		}
		other, err := s.People.Company(ctx, p.Account)
		if errors.Is(err, account.ErrNotFound) {
			continue // just deleted
		} else if err != nil {
			return err
		}
		switch {
		case me.SameFamily(other):
		case me.FamilyOnly:
			return ErrFamilyOnly
		case other.FamilyOnly && theirs:
			return ErrNotTogether
		}
	}
	return nil
}

// Decide lets somebody in, or turns them away for good. Only the maker may.
func (s *Rooms) Decide(ctx context.Context, maker ids.UUID, code string, player ids.UUID, letIn bool) (r Room, err error) {
	now := s.Now()
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.Store.Room(ctx, code, now); err != nil {
			return err
		}
		if m, ok := r.Of(maker); !ok || r.Maker != maker || !m.In() {
			return ErrNotFound
		}
		i := slices.IndexFunc(r.Players, func(p Player) bool { return p.ID == player })
		if i < 0 {
			return ErrNotFound
		}
		p := &r.Players[i]
		if !p.Waiting() {
			return nil // decided already, perhaps by a second click
		}
		if !letIn {
			p.Refused = &now
			return s.Store.SetPlayer(ctx, *p)
		}
		seat, ok := r.free()
		if !ok {
			return ErrFull
		}
		// Again, as a parent may have changed their mind and others may have come in.
		if err := s.together(ctx, r, p.Account, true); errors.Is(err, ErrFamilyOnly) {
			return ErrNotTogether // that it is a child is theirs to tell
		} else if err != nil {
			return err
		}
		p.Seat, p.Admitted = seat, &now
		if err := s.Store.SetPlayer(ctx, *p); err != nil {
			return err
		}
		if s.Friends != nil && !p.Account.IsZero() {
			s.Friends.Joined(ctx, maker, p.Account)
		}
		return nil
	})
	if err != nil {
		return Room{}, err
	}
	return r, nil
}

// Ticket is leave to sit down, for somebody let in. Every one checks the rules again, so a change of
// mind reaches a game in progress when its players next renew.
func (s *Rooms) Ticket(ctx context.Context, who account.Account, code string, game func(folder string) (Game, bool)) (Pass, error) {
	service, ok := s.Service(ctx)
	if !ok {
		return Pass{}, ErrNoService
	}
	r, p, err := s.Look(ctx, who.ID, code)
	if err != nil {
		return Pass{}, err
	}
	g, ok := game(r.Game)
	switch {
	case !ok:
		return Pass{}, ErrNotFound
	case p.Refused != nil:
		return Pass{}, ErrRefused
	case !p.In():
		return Pass{}, ErrWaiting
	}
	if err := s.Limits.Allow(ctx, getTicket, who.ID.String()); err != nil {
		return Pass{}, err
	}
	if err := s.together(ctx, r, who.ID, false); err != nil {
		return Pass{}, err
	}
	pass, err := s.pass(r, p, g, service)
	if err != nil {
		return Pass{}, err
	}
	return pass, s.Store.Extend(ctx, r.ID, s.Now().Add(g.Keep))
}

// Leave gives up a seat, or stops waiting, for good. The last to go ends the room, and so does its
// maker while they are alone, as nobody else could let anybody in.
func (s *Rooms) Leave(ctx context.Context, who ids.UUID, code string) error {
	now := s.Now()
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		r, err := s.Store.Room(ctx, code, now)
		if err != nil {
			return err
		}
		p, ok := r.Of(who)
		if !ok || p.Left != nil || p.Refused != nil {
			return ErrNotFound
		}
		p.Left = &now
		if err := s.Store.SetPlayer(ctx, p); err != nil {
			return err
		}
		for _, o := range r.Players {
			if o.ID != p.ID && o.In() {
				return nil
			}
		}
		if p.Admitted == nil {
			return nil
		}
		return s.Store.End(ctx, r.ID, now)
	})
}

// Remove puts somebody out of a room for good. Only the maker may, and the service must be told too: a
// ticket they hold already lasts until it needs renewing.
func (s *Rooms) Remove(ctx context.Context, maker ids.UUID, code string, seat int) (r Room, err error) {
	now := s.Now()
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.Store.Room(ctx, code, now); err != nil {
			return err
		}
		if m, ok := r.Of(maker); !ok || r.Maker != maker || !m.In() {
			return ErrNotFound
		}
		i := slices.IndexFunc(r.Players, func(p Player) bool { return p.Admitted != nil && p.Seat == seat && p.Account != maker })
		if i < 0 {
			return ErrNotFound
		}
		if r.Players[i].Left != nil {
			return nil
		}
		r.Players[i].Left = &now
		return s.Store.SetPlayer(ctx, r.Players[i])
	})
	if err != nil {
		return Room{}, err
	}
	return r, nil
}

// Back counts that somebody who had lost a room got back into it (specs/insights.md). Only their
// browser can know that it worked, so it is its word that is taken.
func (s *Rooms) Back(ctx context.Context, who ids.UUID, code string) error {
	_, p, err := s.Look(ctx, who, code)
	if err != nil {
		return err
	} else if !p.In() {
		return ErrNotFound
	}
	if err := s.Limits.Allow(ctx, cameBack, who.String()); err != nil {
		return err
	}
	return s.Store.CameBack(ctx, usage.UKDay(s.Now()))
}

// Finish records that a game was played to its end, which is how we know that this works.
func (s *Rooms) Finish(ctx context.Context, who ids.UUID, code string) error {
	r, p, err := s.Look(ctx, who, code)
	if err != nil {
		return err
	} else if !p.In() {
		return ErrNotFound
	} else if r.Finished != nil {
		return nil
	}
	return s.Store.Finish(ctx, r.ID, s.Now())
}
