package rooms

// Asking a friend to play (specs/friends.md). Whoever made a room asks people on their own list.
// Asking is letting in: a friend who says Join is seated. The answer to asking is the same whatever
// happens to it, so nothing here says who is online, paused, under 13 or has said no.

import (
	"context"
	"errors"
	"slices"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/usage"
)

// FriendsGate is the feature that must be open too. Package friends gives it its name.
const FriendsGate = "feature.friends"

const (
	// InvitationTTL is how long somebody has to answer.
	InvitationTTL = 2 * time.Minute
	// mostNotNow within notNowWithin, and no more arrives from that person until the next UK day.
	mostNotNow   = 3
	notNowWithin = time.Hour
)

// What was answered to an invitation.
const (
	Joined = "joined"
	NotNow = "not_now"
)

// What is counted for each UK day. Nothing says who.
const (
	CountSent   = "invitations_sent"
	CountJoined = "invitations_joined"
	CountRooms  = "rooms_by_invitation"
)

var (
	// ErrInvitationOver is an invitation that has run out, or that no longer stands.
	ErrInvitationOver = code.New("rooms.invitation_over")
	// ErrThatFull and ErrFinished are said to somebody joining by invitation, who hasn't seen the room.
	ErrThatFull = code.New("rooms.that_full")
	ErrFinished = code.New("rooms.finished")
)

var invite = limit.Rule{Name: "room_invite", Max: 20, Window: time.Hour}

// Invitation is a friend asked to a room.
type Invitation struct {
	ID, Room ids.UUID
	Code     string // the room's
	To       ids.UUID
	Made     time.Time
	Expires  time.Time
	Answered *time.Time
	Answer   string // Joined, NotNow or empty
}

// Askable is somebody on your list, whom you may ask.
type Askable struct {
	Ref      string   // how your pages speak of them
	Account  ids.UUID // never sent to a page
	Nickname string
	Family   bool
}

// Invitee is what decides whether an invitation reaches somebody.
type Invitee struct {
	Open     bool // friends, playing together and the game are open to them
	Paused   bool // they, or their grown-up, have said not to be asked
	Listed   bool // whoever asks is on their list as it shows to them
	Known    bool // they are in the room, or have left it or been turned away or put out
	Together bool // the under-13 rule lets them play with everybody seated
	Asked    bool // an invitation from the same person is waiting for them already
	Pestered bool // they have said Not now too often
}

// Delivers is the rule. Whoever asked is never told which way it went.
func Delivers(i Invitee) bool {
	return i.Open && !i.Paused && i.Listed && !i.Known && i.Together && !i.Asked && !i.Pestered
}

// Pestered reports whether the times somebody said Not now to one person mean no more today:
// three within an hour, and then for the rest of the UK day of the third.
func Pestered(notNow []time.Time, now time.Time) bool {
	t := slices.SortedFunc(slices.Values(notNow), time.Time.Compare)
	for i := mostNotNow - 1; i < len(t); i++ {
		if t[i].Sub(t[i-mostNotNow+1]) < notNowWithin && usage.UKDay(t[i]).Equal(usage.UKDay(now)) {
			return true
		}
	}
	return false
}

// Opens says which gates are open to somebody, and may they play this game.
type Opens func(ctx context.Context, who ids.UUID) (func(game string) bool, error)

// maker is the room if this person made it and still has their seat.
func (s *Rooms) maker(ctx context.Context, who ids.UUID, code string) (Room, error) {
	r, p, err := s.Look(ctx, who, code)
	if err == nil && (r.Maker != who || !p.In()) {
		err = ErrNotFound
	}
	return r, err
}

// Invite asks friends, by how the maker's pages speak of them. The only errors are the maker's own:
// not their room, no seat free, or too many asked. allowed says whether the maker may open a game,
// and opens the same of anybody else.
func (s *Rooms) Invite(ctx context.Context, who account.Account, code string, refs []string, allowed func(game string) bool, opens Opens) error {
	if s.Friends == nil {
		return ErrNotFound
	}
	r, err := s.maker(ctx, who.ID, code)
	if err != nil {
		return err
	}
	if !allowed(r.Game) {
		return ErrNotFound
	}
	if _, ok := r.free(); !ok {
		return ErrFull
	}
	// Counted before anything is looked up about anybody, so the limit says nothing of them.
	refs = slices.Compact(slices.Sorted(slices.Values(refs)))
	for range refs {
		if err := s.Limits.Allow(ctx, invite, who.ID.String()); err != nil {
			return err
		}
	}
	list, err := s.Friends.Askable(ctx, who.ID)
	if err != nil {
		return err
	}
	for _, a := range list {
		if !slices.Contains(refs, a.Ref) {
			continue
		}
		if err := s.deliver(ctx, who.ID, code, a.Account, opens); err != nil && !errors.Is(err, account.ErrNotFound) && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

func (s *Rooms) deliver(ctx context.Context, maker ids.UUID, code string, to ids.UUID, opens Opens) error {
	// Gates are asked about before the transaction, which holds a connection of the few there are.
	may, err := opens(ctx, to)
	if err != nil {
		return err
	}
	now := s.Now()
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.LockAsker(ctx, maker); err != nil {
			return err
		}
		r, err := s.Store.Room(ctx, code, now)
		if err != nil {
			return err
		}
		if _, ok := r.free(); !ok {
			return nil
		}
		x := Invitee{Open: may(r.Game)}
		if !x.Open {
			return nil
		}
		paused, err := s.People.Paused(ctx, to)
		if err != nil {
			return err
		}
		x.Paused = paused.Any()
		if x.Listed, err = s.Friends.Lists(ctx, to, maker); err != nil {
			return err
		}
		p, known := r.Of(to)
		x.Known = known && !p.Waiting()
		switch err := s.together(ctx, r, to, true); {
		case errors.Is(err, ErrFamilyOnly), errors.Is(err, ErrNotTogether):
		case err != nil:
			return err
		default:
			x.Together = true
		}
		waiting, err := s.Store.Waiting(ctx, to, now)
		if err != nil {
			return err
		}
		for _, w := range waiting {
			other, err := s.Store.Room(ctx, w.Code, now)
			if errors.Is(err, ErrNotFound) {
				continue
			} else if err != nil {
				return err
			}
			x.Asked = x.Asked || other.ID == w.Room && other.Maker == maker
		}
		// A day and the hour before it is all that can matter.
		no, err := s.Store.NotNows(ctx, to, maker, now.Add(-26*time.Hour))
		if err != nil {
			return err
		}
		x.Pestered = Pestered(no, now)
		if !Delivers(x) {
			return nil
		}
		if err := s.Store.AddInvitation(ctx, Invitation{ID: ids.New(), Room: r.ID, Code: r.Code, To: to, Made: now, Expires: now.Add(InvitationTTL)}); err != nil {
			return err
		}
		return s.Store.Tally(ctx, usage.UKDay(now), CountSent)
	})
}

// Shown is an invitation as the strip says it.
type Shown struct {
	ID       ids.UUID
	Nickname string // of whoever asks, as it is in the room
	Game     string
	Left     time.Duration
}

// Invitations are those somebody can answer now, oldest first. watch is whether it is worth asking
// again: not with nobody on their list, or while they aren't to be asked.
func (s *Rooms) Invitations(ctx context.Context, who ids.UUID, allowed func(game string) bool, opens Opens) (watch bool, out []Shown, err error) {
	if s.Friends == nil {
		return false, nil, ErrNotFound
	}
	paused, err := s.People.Paused(ctx, who)
	if err != nil || paused.Any() {
		return false, nil, err
	}
	now := s.Now()
	waiting, err := s.Store.Waiting(ctx, who, now)
	if err != nil {
		return false, nil, err
	}
	if len(waiting) == 0 {
		watch, err = s.Friends.HasAny(ctx, who)
		return watch, nil, err
	}
	for _, i := range waiting {
		r, maker, err := s.standing(ctx, i, who, allowed, opens)
		switch {
		case errors.Is(err, ErrInvitationOver), errors.Is(err, ErrFinished):
			continue
		case err != nil:
			return false, nil, err
		}
		p, known := r.Of(who)
		if _, ok := r.free(); !ok || known && !p.Waiting() {
			continue
		}
		out = append(out, Shown{ID: i.ID, Nickname: maker.Nickname, Game: r.Game, Left: i.Expires.Sub(now)})
	}
	return true, out, nil
}

// standing is the room of an invitation, if it still stands: the game going, its maker in it and
// still on the list, and the game open to both.
func (s *Rooms) standing(ctx context.Context, i Invitation, who ids.UUID, allowed func(game string) bool, opens Opens) (Room, Player, error) {
	r, err := s.Store.Room(ctx, i.Code, s.Now())
	if errors.Is(err, ErrNotFound) || err == nil && r.ID != i.Room {
		return Room{}, Player{}, ErrFinished
	} else if err != nil {
		return Room{}, Player{}, err
	}
	maker, ok := r.Of(r.Maker)
	if !ok || !maker.In() {
		return Room{}, Player{}, ErrFinished
	}
	listed, err := s.Friends.Lists(ctx, who, r.Maker)
	if err != nil {
		return Room{}, Player{}, err
	}
	theirs, err := opens(ctx, r.Maker)
	if err != nil {
		return Room{}, Player{}, err
	}
	if !listed || !allowed(r.Game) || !theirs(r.Game) {
		return Room{}, Player{}, ErrInvitationOver
	}
	return r, maker, nil
}

// mine is an invitation to this person.
func (s *Rooms) mine(ctx context.Context, who, id ids.UUID) (Invitation, error) {
	i, err := s.Store.Invitation(ctx, id)
	if err == nil && i.To != who {
		return Invitation{}, ErrNotFound
	}
	return i, err
}

// Accept seats somebody who was asked, in the next free seat, with nothing for the maker to do.
func (s *Rooms) Accept(ctx context.Context, who account.Account, id ids.UUID, allowed func(game string) bool, opens Opens) (r Room, err error) {
	if s.Friends == nil {
		return Room{}, ErrNotFound
	}
	i, err := s.mine(ctx, who.ID, id)
	if err != nil {
		return Room{}, err
	}
	now := s.Now()
	// What is asked of other packages' stores and gates is asked before the room is locked.
	paused, err := s.People.Paused(ctx, who.ID)
	if err != nil {
		return Room{}, err
	}
	stood, _, stands := s.standing(ctx, i, who.ID, allowed, opens)
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.Store.Room(ctx, i.Code, now); errors.Is(err, ErrNotFound) {
			return ErrFinished
		} else if err != nil {
			return err
		}
		if r.ID != i.Room {
			return ErrFinished
		}
		// Again, now that nobody else can change it.
		if i, err = s.mine(ctx, who.ID, id); err != nil {
			return err
		}
		p, known := r.Of(who.ID)
		switch {
		case known && p.In():
			return nil // pressed twice, or let in meanwhile
		case i.Answer != "":
			return ErrInvitationOver
		case stands != nil:
			return stands
		case stood.ID != r.ID:
			return ErrFinished
		case !now.Before(i.Expires), paused.Any():
			return ErrInvitationOver
		case known && (p.Refused != nil || p.Left != nil):
			return ErrRefused
		}
		if m, ok := r.Of(r.Maker); !ok || !m.In() {
			return ErrFinished
		}
		seat, ok := r.free()
		if !ok {
			return ErrThatFull
		}
		if err := s.together(ctx, r, who.ID, true); err != nil {
			return err
		}
		if known {
			p.Seat, p.Admitted = seat, &now
			if err := s.Store.SetPlayer(ctx, p); err != nil {
				return err
			}
		} else {
			p = Player{ID: ids.New(), Account: who.ID, Nickname: who.Nickname, Seat: seat, Asked: now, Admitted: &now}
			if err := s.Store.AddPlayer(ctx, r.ID, p); err != nil {
				return err
			}
		}
		before, err := s.Store.JoinedByInvitation(ctx, r.ID)
		if err != nil {
			return err
		}
		if err := s.Store.AnswerInvitation(ctx, id, Joined, now); err != nil {
			return err
		}
		day := usage.UKDay(now)
		if !before {
			if err := s.Store.Tally(ctx, day, CountRooms); err != nil {
				return err
			}
		}
		return s.Store.Tally(ctx, day, CountJoined)
	})
	if err != nil {
		return Room{}, err
	}
	return r, nil
}

// Decline is Not now. Whoever asked is told nothing.
func (s *Rooms) Decline(ctx context.Context, who, id ids.UUID) error {
	if s.Friends == nil {
		return ErrNotFound
	}
	i, err := s.mine(ctx, who, id)
	if err != nil || i.Answer != "" || !s.Now().Before(i.Expires) {
		return err
	}
	if err := s.Store.AnswerInvitation(ctx, id, NotNow, s.Now()); !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil // answered a moment ago
}

// HeldInvitation is one invitation as somebody's download has it: never who asked.
type HeldInvitation struct {
	AskedOn string `json:"asked_on"`
	Answer  string `json:"answer,omitempty"`
}

// Held is when somebody has been asked to play, and what they answered.
func (s *Rooms) Held(ctx context.Context, who ids.UUID) ([]HeldInvitation, error) {
	all, err := s.Store.Invitations(ctx, who)
	var out []HeldInvitation
	for _, i := range all {
		out = append(out, HeldInvitation{i.Made.UTC().Format(time.DateOnly), i.Answer})
	}
	return out, err
}
