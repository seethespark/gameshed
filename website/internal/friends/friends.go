// Package friends keeps who has agreed to be friends with whom (specs/friends.md). Like everything
// about people, it works only while collecting is on, and for those feature.friends is open to.
//
// Family are friends without being kept here: they are read from the family. Nobody is ever added by
// one side alone, and nothing here says whether anybody has an account, is a child, is online or has
// refused somebody.
package friends

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/rooms"
	"gameshed/internal/usage"
)

// Gate is the feature that must be open, as well as rooms.Gate. It starts closed.
const Gate = rooms.FriendsGate

const (
	// Most is how many friends somebody can have, family aside.
	Most = 100
	// mostLinks is how many links somebody can have open.
	mostLinks = 5
	// LinkTTL is how long a link works.
	LinkTTL = 7 * 24 * time.Hour
)

// How two people became friends.
const (
	ByLink = "link"
	ByGame = "game"
)

var (
	// ErrNotFound is a friend, link or request that isn't there, or isn't yours.
	ErrNotFound = code.New("friends.not_found")
	// ErrDeadLink is every link that doesn't work, whatever the reason.
	ErrDeadLink = code.New("friends.dead_link")
	// ErrFamilyOnly is a child whose parents haven't all agreed to friends.
	ErrFamilyOnly = code.New("friends.family_only")
	// ErrTooManyLinks is somebody with as many links open as they can have.
	ErrTooManyLinks = code.New("friends.too_many_links")
	// ErrMost is somebody who has as many friends as anybody can.
	ErrMost = code.New("friends.most", "max", "100")
	// ErrTaken is a Store's answer to a pair who are friends already, or a code in use.
	ErrTaken = errors.New("friends: already there")
)

var (
	makeLink = limit.Rule{Name: "friend_link_make", Max: 20, Window: time.Hour}
	openLink = limit.Rule{Name: "friend_link_open", Max: 30, Window: time.Hour}
)

// Friendship is two people who have agreed to be friends. Lower is the lesser of the two ids, so
// that a pair can't be kept twice.
type Friendship struct {
	ID            ids.UUID
	Lower, Higher ids.UUID
	By            string // ByLink or ByGame
	Made          time.Time
	Ended         *time.Time
}

// Pair is a new friendship between two people.
func Pair(a, b ids.UUID, by string, at time.Time) Friendship {
	if slices.Compare(a[:], b[:]) > 0 {
		a, b = b, a
	}
	return Friendship{ID: ids.New(), Lower: a, Higher: b, By: by, Made: at}
}

// Other is who somebody is friends with in it. ok is false if they aren't in it.
func (f Friendship) Other(who ids.UUID) (ids.UUID, bool) {
	switch who {
	case f.Lower:
		return f.Higher, true
	case f.Higher:
		return f.Lower, true
	}
	return ids.UUID{}, false
}

// Link is a link somebody made to pass on. Only its code's keyed hash is known.
type Link struct {
	ID, Account ids.UUID
	Hash        [32]byte
	Made        time.Time
	Expires     time.Time
	AnsweredBy  ids.UUID // who opened it and said yes, or zero
	AnsweredAt  *time.Time
	DecidedAt   *time.Time // when whose it is said yes or no
	Accepted    *bool
	Ended       *time.Time // cancelled
}

// Live reports whether anything can still be done with it.
func (l Link) Live(now time.Time) bool {
	return l.Ended == nil && l.DecidedAt == nil && now.Before(l.Expires)
}

// Refusal is somebody saying not to be asked by another. Between brother and sister it only hides
// the other from their list.
type Refusal struct {
	ID, Account, Refused ids.UUID
	Made                 time.Time
	Ended                *time.Time
}

// History is everything kept about one person, ended or not, for their download.
type History struct {
	Friendships []Friendship
	Links       []Link // made by them
	Used        []Link // somebody else's, which they said yes to
	Refusals    []Refusal
}

// Store keeps them. Packages mem and pg implement it and storetest holds them to the same
// behaviour. What has ended is not there, but for History.
type Store interface {
	// InTx runs fn with every change made together or not at all.
	InTx(ctx context.Context, fn func(context.Context) error) error
	// Attempt is InTx, but a failure inside a transaction already begun undoes only its own part, so
	// that what it is a side effect of still happens.
	Attempt(ctx context.Context, fn func(context.Context) error) error
	// Lock makes anybody else changing these accounts' friends wait until this transaction ends.
	Lock(ctx context.Context, accounts ...ids.UUID) error

	// Of is somebody's friendships, oldest first.
	Of(ctx context.Context, who ids.UUID) ([]Friendship, error)
	Friendship(ctx context.Context, id ids.UUID) (Friendship, error)
	Between(ctx context.Context, a, b ids.UUID) (Friendship, error)
	// Add is ErrTaken for a pair who are friends already.
	Add(ctx context.Context, f Friendship) error
	End(ctx context.Context, id ids.UUID, at time.Time) error

	// AddLink is ErrTaken for a code in use.
	AddLink(ctx context.Context, l Link) error
	// Link and LinkByCode find one that is Live.
	Link(ctx context.Context, id ids.UUID, now time.Time) (Link, error)
	LinkByCode(ctx context.Context, hash [32]byte, now time.Time) (Link, error)
	// Links are the Live ones somebody made, oldest first.
	Links(ctx context.Context, who ids.UUID, now time.Time) ([]Link, error)
	// Answer says who said yes to a link. It is ErrNotFound if somebody already has.
	Answer(ctx context.Context, id, by ids.UUID, at time.Time) error
	// Decide says yes or no to whoever answered. It is ErrNotFound unless somebody is waiting.
	Decide(ctx context.Context, id ids.UUID, accepted bool, at time.Time) error
	EndLink(ctx context.Context, id ids.UUID, at time.Time) error

	// Refuses reports whether who has said not to be asked by other.
	Refuses(ctx context.Context, who, other ids.UUID) (bool, error)
	// Refusals are those somebody has made, oldest first.
	Refusals(ctx context.Context, who ids.UUID) ([]Refusal, error)
	// Refuse adds one. Doing it twice changes nothing.
	Refuse(ctx context.Context, r Refusal) error
	// Unrefuse takes it back. Doing it twice, or when there is none, changes nothing.
	Unrefuse(ctx context.Context, who, other ids.UUID, at time.Time) error

	// Made counts, for the UK day, a friendship made by a link or a game. Nothing says whose.
	Made(ctx context.Context, day time.Time, by string) error

	History(ctx context.Context, who ids.UUID) (History, error)
}

// People is what is needed to know about accounts.
type People interface {
	Account(ctx context.Context, id ids.UUID) (account.Account, error)
	Company(ctx context.Context, id ids.UUID) (account.Company, error)
	Family(ctx context.Context, id ids.UUID) (account.Family, error)
}

// Friends applies the rules.
type Friends struct {
	Store  Store
	People People
	Limits *limit.Limiter
	// Key keys the hashes of links' codes, and the names by which family are spoken of.
	Key []byte
	// Open says whether feature.friends and rooms.Gate are both open to somebody.
	Open func(ctx context.Context, who ids.UUID) (bool, error)
	Now  func() time.Time
}

// Friends is what package rooms asks of it.
var _ rooms.Friends = (*Friends)(nil)

func (s *Friends) mac(what string, parts ...[]byte) (out [32]byte) {
	m := hmac.New(sha256.New, s.Key)
	m.Write([]byte(what))
	for _, p := range parts {
		m.Write([]byte{0})
		m.Write(p)
	}
	copy(out[:], m.Sum(nil))
	return out
}

func (s *Friends) hash(c string) [32]byte {
	return s.mac("friend link", []byte(strings.ToUpper(strings.TrimSpace(c))))
}

// ref is how a member of somebody's family is spoken of in their own pages: it isn't an account's
// id, and is no use to anybody else.
func (s *Friends) ref(viewer, member ids.UUID) string {
	h := s.mac("family member", viewer[:], member[:])
	return hex.EncodeToString(h[:16])
}

func (s *Friends) side(ctx context.Context, who, other ids.UUID) (Side, error) {
	var x Side
	var err error
	if x.Open, err = s.Open(ctx, who); err != nil {
		return x, err
	}
	if x.Company, err = s.People.Company(ctx, who); err != nil {
		return x, err
	}
	if x.Refuses, err = s.Store.Refuses(ctx, who, other); err != nil {
		return x, err
	}
	all, err := s.Store.Of(ctx, who)
	x.Friends = len(all)
	return x, err
}

// judge is Judge for two accounts, with both sides.
func (s *Friends) judge(ctx context.Context, a, b ids.UUID) (Verdict, Side, Side, error) {
	x, err := s.side(ctx, a, b)
	if err != nil {
		return Closed, x, Side{}, err
	}
	y, err := s.side(ctx, b, a)
	if err != nil {
		return Closed, x, y, err
	}
	_, err = s.Store.Between(ctx, a, b)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Closed, x, y, err
	}
	return Judge(x, y, a == b, err == nil), x, y, nil
}

func (s *Friends) familyOnly(ctx context.Context, who ids.UUID) error {
	c, err := s.People.Company(ctx, who)
	if err == nil && c.FamilyOnly {
		return ErrFamilyOnly
	}
	return err
}

// ---------- links ----------

// MakeLink makes a link and returns its code, which can't be seen again.
func (s *Friends) MakeLink(ctx context.Context, who ids.UUID) (string, error) {
	if err := s.Limits.Allow(ctx, makeLink, who.String()); err != nil {
		return "", err
	}
	if err := s.familyOnly(ctx, who); err != nil {
		return "", err
	}
	now := s.Now()
	for range 5 { // a clash is one in billions
		c := rooms.NewCode()
		err := s.Store.InTx(ctx, func(ctx context.Context) error {
			if err := s.Store.Lock(ctx, who); err != nil {
				return err
			}
			open, err := s.Store.Links(ctx, who, now)
			if err != nil {
				return err
			} else if len(open) >= mostLinks {
				return ErrTooManyLinks
			}
			friends, err := s.Store.Of(ctx, who)
			if err != nil {
				return err
			} else if len(friends) >= Most {
				return ErrMost
			}
			return s.Store.AddLink(ctx, Link{ID: ids.New(), Account: who, Hash: s.hash(c), Made: now, Expires: now.Add(LinkTTL)})
		})
		if errors.Is(err, ErrTaken) {
			continue
		} else if err != nil {
			return "", err
		}
		return c, nil
	}
	return "", ErrTaken
}

// usable finds a link somebody may say yes to, and whose it is. Whatever is wrong with the link, or
// between the two, is ErrDeadLink. Only what is wrong with whoever is asking is told them.
func (s *Friends) usable(ctx context.Context, who ids.UUID, c string) (Link, account.Account, error) {
	var none account.Account
	// A child is told about themselves before anything is looked up.
	if err := s.familyOnly(ctx, who); err != nil {
		return Link{}, none, err
	}
	l, err := s.Store.LinkByCode(ctx, s.hash(c), s.Now())
	if errors.Is(err, ErrNotFound) || err == nil && !l.AnsweredBy.IsZero() && l.AnsweredBy != who {
		return Link{}, none, ErrDeadLink
	} else if err != nil {
		return Link{}, none, err
	}
	owner, err := s.People.Account(ctx, l.Account)
	if errors.Is(err, account.ErrNotFound) {
		return Link{}, none, ErrDeadLink
	} else if err != nil {
		return Link{}, none, err
	}
	v, me, _, err := s.judge(ctx, who, l.Account)
	switch {
	case err != nil:
		return Link{}, none, err
	case v == Full && me.Friends >= Most:
		return Link{}, none, ErrMost
	case v != May:
		return Link{}, none, ErrDeadLink
	}
	return l, owner, nil
}

// Look is who a link is from, for somebody deciding whether to say yes. Every try is counted before
// anything is looked up, so that codes can't be guessed.
func (s *Friends) Look(ctx context.Context, who ids.UUID, c string) (nickname string, err error) {
	if err := s.Limits.Allow(ctx, openLink, who.String()); err != nil {
		return "", err
	}
	_, owner, err := s.usable(ctx, who, c)
	return owner.Nickname, err
}

// SayYes is somebody who opened a link agreeing. Whose link it is must then agree too. One person
// can do it to a link, and saying it twice changes nothing.
func (s *Friends) SayYes(ctx context.Context, who ids.UUID, c string) error {
	if err := s.Limits.Allow(ctx, openLink, who.String()); err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		l, _, err := s.usable(ctx, who, c)
		if err != nil || l.AnsweredBy == who {
			return err
		}
		if err := s.Store.Answer(ctx, l.ID, who, s.Now()); errors.Is(err, ErrNotFound) {
			return ErrDeadLink
		} else if err != nil {
			return err
		}
		return nil
	})
}

// mine is a live link this person made.
func (s *Friends) mine(ctx context.Context, who, link ids.UUID) (Link, error) {
	l, err := s.Store.Link(ctx, link, s.Now())
	if err == nil && l.Account != who {
		return Link{}, ErrNotFound
	}
	return l, err
}

// Cancel stops a link this person made.
func (s *Friends) Cancel(ctx context.Context, who, link ids.UUID) error {
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.mine(ctx, who, link); err != nil {
			return err
		}
		return s.Store.EndLink(ctx, link, s.Now())
	})
}

// Decide is whose link it is saying yes or no to who answered it. The rule is checked again.
func (s *Friends) Decide(ctx context.Context, who, link ids.UUID, yes bool) error {
	var dead error // told after the link has been closed
	err := s.Store.InTx(ctx, func(ctx context.Context) error {
		l, err := s.mine(ctx, who, link)
		if err != nil {
			return err
		} else if l.AnsweredBy.IsZero() {
			return ErrNotFound
		}
		now := s.Now()
		if !yes {
			return s.Store.Decide(ctx, link, false, now)
		}
		if err := s.familyOnly(ctx, who); err != nil {
			return err
		}
		if err := s.Store.Lock(ctx, who, l.AnsweredBy); err != nil {
			return err
		}
		v, me, _, err := s.judge(ctx, who, l.AnsweredBy)
		switch {
		case errors.Is(err, account.ErrNotFound):
			v = Closed // they have deleted their account
		case err != nil:
			return err
		}
		switch {
		case v == May:
			if err := s.Store.Add(ctx, Pair(who, l.AnsweredBy, ByLink, now)); err != nil {
				return err
			}
			if err := s.Store.Made(ctx, usage.UKDay(now), ByLink); err != nil {
				return err
			}
		case v == Already || v == Family:
		case v == Full && me.Friends >= Most:
			return ErrMost // theirs to mend, so the request stays
		default:
			dead = ErrDeadLink
			return s.Store.Decide(ctx, link, false, now)
		}
		return s.Store.Decide(ctx, link, true, now)
	})
	if err != nil {
		return err
	}
	return dead
}

// ---------- the list ----------

// Relative is somebody in your family, who is on your list without being asked.
type Relative struct {
	Ref      string // how your pages speak of them
	Nickname string
	CanHide  bool // a brother or sister. Whoever manages the family can't be hidden
}

// Friend is somebody on your list.
type Friend struct {
	ID       ids.UUID // of the friendship
	Nickname string
	Since    time.Time
}

// Request is somebody who said yes to your link, waiting for your answer.
type Request struct {
	ID       ids.UUID // of the link
	Nickname string
}

// Open is a link you made that nobody has answered.
type Open struct {
	ID      ids.UUID
	Expires time.Time
}

// List is somebody's page of friends.
type List struct {
	Family   []Relative
	Hidden   []Relative // brothers and sisters they have hidden
	Friends  []Friend
	Requests []Request
	Links    []Open
	// FamilyOnly is a child whose parents haven't all agreed: only their family is listed.
	FamilyOnly bool
}

// family is the others in somebody's family, and whether they manage it.
func (s *Friends) family(ctx context.Context, who ids.UUID) ([]account.Member, bool, error) {
	f, err := s.People.Family(ctx, who)
	if errors.Is(err, account.ErrNotFound) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	manages := slices.ContainsFunc(f.Adults(), func(m account.Member) bool { return m.ID == who })
	var others []account.Member
	for _, m := range f.Members {
		if m.ID != who {
			others = append(others, m)
		}
	}
	return others, manages, nil
}

// hideable reports whether one member of a family may hide another: brothers and sisters, which is
// everybody who doesn't manage it. Those who took their own login over count as them.
func hideable(iManage bool, m account.Member) bool { return !iManage && (m.Child || m.Grown) }

// friends are the people somebody has friendships with who aren't in their family, by the
// friendship. With hidden, those a parent's no is hiding are left out.
func (s *Friends) friends(ctx context.Context, who ids.UUID, family []account.Member, hidden bool) ([]Friend, error) {
	all, err := s.Store.Of(ctx, who)
	if err != nil {
		return nil, err
	}
	var out []Friend
	for _, f := range all {
		other, _ := f.Other(who)
		if slices.ContainsFunc(family, func(m account.Member) bool { return m.ID == other }) {
			continue // shown once, as family
		}
		a, err := s.People.Account(ctx, other)
		if errors.Is(err, account.ErrNotFound) {
			continue // just deleted
		} else if err != nil {
			return nil, err
		}
		if hidden && a.Child {
			if err := s.familyOnly(ctx, other); errors.Is(err, ErrFamilyOnly) {
				continue
			} else if err != nil {
				return nil, err
			}
		}
		out = append(out, Friend{ID: f.ID, Nickname: a.Nickname, Since: f.Made})
	}
	return out, nil
}

// List is what somebody sees at /friends.
func (s *Friends) List(ctx context.Context, who ids.UUID) (List, error) {
	var out List
	family, manages, err := s.family(ctx, who)
	if err != nil {
		return out, err
	}
	refusals, err := s.Store.Refusals(ctx, who)
	if err != nil {
		return out, err
	}
	for _, m := range family {
		x := Relative{Ref: s.ref(who, m.ID), Nickname: m.Nickname, CanHide: hideable(manages, m)}
		if x.CanHide && slices.ContainsFunc(refusals, func(r Refusal) bool { return r.Refused == m.ID }) {
			out.Hidden = append(out.Hidden, x)
		} else {
			out.Family = append(out.Family, x)
		}
	}
	switch err := s.familyOnly(ctx, who); {
	case errors.Is(err, ErrFamilyOnly):
		out.FamilyOnly = true
		return out, nil
	case err != nil:
		return out, err
	}
	if out.Friends, err = s.friends(ctx, who, family, true); err != nil {
		return out, err
	}
	links, err := s.Store.Links(ctx, who, s.Now())
	if err != nil {
		return out, err
	}
	for _, l := range links {
		if l.AnsweredBy.IsZero() {
			out.Links = append(out.Links, Open{l.ID, l.Expires})
			continue
		}
		a, err := s.People.Account(ctx, l.AnsweredBy)
		if errors.Is(err, account.ErrNotFound) {
			continue
		} else if err != nil {
			return out, err
		}
		out.Requests = append(out.Requests, Request{l.ID, a.Nickname})
	}
	return out, nil
}

// theirs is a friendship this person is in, and who the other is.
func (s *Friends) theirs(ctx context.Context, who, friendship ids.UUID) (ids.UUID, error) {
	f, err := s.Store.Friendship(ctx, friendship)
	if err != nil {
		return ids.UUID{}, err
	}
	other, ok := f.Other(who)
	if !ok {
		return ids.UUID{}, ErrNotFound
	}
	return other, nil
}

// Remove ends a friendship, for both, without telling the other. With refuse, they can't ask again.
func (s *Friends) Remove(ctx context.Context, who, friendship ids.UUID, refuse bool) error {
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		other, err := s.theirs(ctx, who, friendship)
		if err != nil {
			return err
		}
		now := s.Now()
		if refuse {
			if err := s.Store.Refuse(ctx, Refusal{ID: ids.New(), Account: who, Refused: other, Made: now}); err != nil {
				return err
			}
		}
		return s.Store.End(ctx, friendship, now)
	})
}

// Hide takes a brother or sister off your list, or with hidden false puts them back.
func (s *Friends) Hide(ctx context.Context, who ids.UUID, ref string, hidden bool) error {
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		family, manages, err := s.family(ctx, who)
		if err != nil {
			return err
		}
		for _, m := range family {
			if s.ref(who, m.ID) != ref || !hideable(manages, m) {
				continue
			}
			if !hidden {
				return s.Store.Unrefuse(ctx, who, m.ID, s.Now())
			}
			return s.Store.Refuse(ctx, Refusal{ID: ids.New(), Account: who, Refused: m.ID, Made: s.Now()})
		}
		return ErrNotFound
	})
}

// ---------- a parent's side ----------

// OfChild is a child's friends outside the family, hidden ones too, for a parent. The caller has
// checked that this adult looks after them.
func (s *Friends) OfChild(ctx context.Context, child ids.UUID) ([]Friend, error) {
	family, _, err := s.family(ctx, child)
	if err != nil {
		return nil, err
	}
	return s.friends(ctx, child, family, false)
}

// RemoveFromChild is a parent ending a child's friendship. It always means don't ask again. The
// caller has checked that this adult looks after them.
func (s *Friends) RemoveFromChild(ctx context.Context, child, friendship ids.UUID) error {
	return s.Remove(ctx, child, friendship, true)
}

// ---------- rooms ----------

// Blocked reports whether the maker of a room has said not to be asked by somebody. Family are
// never blocked: hiding a brother only takes him off a list.
func (s *Friends) Blocked(ctx context.Context, maker, who ids.UUID) (bool, error) {
	no, err := s.Store.Refuses(ctx, maker, who)
	if err != nil || !no {
		return false, err
	}
	a, err := s.People.Company(ctx, maker)
	if err != nil {
		return false, err
	}
	b, err := s.People.Company(ctx, who)
	return !a.SameFamily(b), err
}

// Would reports whether letting somebody into the maker's game would make them friends. Any doubt
// is a no, and says nothing of why.
func (s *Friends) Would(ctx context.Context, maker, who ids.UUID) bool {
	v, _, _, err := s.judge(ctx, maker, who)
	if err != nil {
		slog.Error("whether two players would become friends can't be told", "err", err)
		return false
	}
	return v == May
}

// Joined makes friends of the maker of a room and somebody they have just let in, if the rule
// allows. It never stops them being let in, and what goes wrong is logged without saying who.
func (s *Friends) Joined(ctx context.Context, maker, who ids.UUID) {
	err := s.Store.Attempt(ctx, func(ctx context.Context) error {
		if err := s.Store.Lock(ctx, maker, who); err != nil {
			return err
		}
		v, _, _, err := s.judge(ctx, maker, who)
		if err != nil || v != May {
			return err
		}
		now := s.Now()
		if err := s.Store.Add(ctx, Pair(maker, who, ByGame, now)); err != nil {
			return err
		}
		return s.Store.Made(ctx, usage.UKDay(now), ByGame)
	})
	if err != nil {
		slog.Error("two players let into a game weren't made friends", "err", err)
	}
}

// ---------- asking to play ----------

// Askable is everybody on somebody's list as it shows to them: family they haven't hidden, and
// friends, unless their parents haven't all agreed.
func (s *Friends) Askable(ctx context.Context, who ids.UUID) ([]rooms.Askable, error) {
	family, manages, err := s.family(ctx, who)
	if err != nil {
		return nil, err
	}
	var out []rooms.Askable
	for _, m := range family {
		if hideable(manages, m) {
			if hidden, err := s.Store.Refuses(ctx, who, m.ID); err != nil {
				return nil, err
			} else if hidden {
				continue
			}
		}
		out = append(out, rooms.Askable{Ref: s.ref(who, m.ID), Account: m.ID, Nickname: m.Nickname, Family: true})
	}
	if err := s.familyOnly(ctx, who); errors.Is(err, ErrFamilyOnly) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	all, err := s.friends(ctx, who, family, true)
	if err != nil {
		return nil, err
	}
	for _, f := range all {
		other, err := s.theirs(ctx, who, f.ID)
		if errors.Is(err, ErrNotFound) {
			continue // removed a moment ago
		} else if err != nil {
			return nil, err
		}
		out = append(out, rooms.Askable{Ref: f.ID.String(), Account: other, Nickname: f.Nickname})
	}
	return out, nil
}

// Lists is Askable for one person, without reading the rest of the list.
func (s *Friends) Lists(ctx context.Context, who, other ids.UUID) (bool, error) {
	if who == other || other.IsZero() {
		return false, nil
	}
	family, manages, err := s.family(ctx, who)
	if err != nil {
		return false, err
	}
	for _, m := range family {
		if m.ID != other {
			continue
		}
		if !hideable(manages, m) {
			return true, nil
		}
		hidden, err := s.Store.Refuses(ctx, who, other)
		return !hidden, err
	}
	if _, err := s.Store.Between(ctx, who, other); errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	// Neither a child whose parents haven't agreed, nor one their friend.
	for _, id := range []ids.UUID{who, other} {
		if err := s.familyOnly(ctx, id); errors.Is(err, ErrFamilyOnly) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	return true, nil
}

// HasAny reports whether somebody has family or a friendship, so that a page knows whether anybody
// could ever ask them.
func (s *Friends) HasAny(ctx context.Context, who ids.UUID) (bool, error) {
	family, _, err := s.family(ctx, who)
	if err != nil || len(family) > 0 {
		return len(family) > 0, err
	}
	all, err := s.Store.Of(ctx, who)
	return len(all) > 0, err
}

// ---------- downloading what we hold ----------

// Held is what is kept about one person's friends. It says when and how, never who.
type Held struct {
	Friendships []HeldFriendship `json:"friendships,omitempty"`
	Links       []HeldLink       `json:"links_you_made,omitempty"`
	Used        []string         `json:"links_you_said_yes_to_on,omitempty"`
	Refusals    []string         `json:"people_not_to_ask_or_show_since,omitempty"`
}

// HeldFriendship is one friendship without the other's name.
type HeldFriendship struct {
	Since string `json:"since"`
	How   string `json:"how"`
	Ended string `json:"ended,omitempty"`
}

// HeldLink is a link without its code, which isn't kept.
type HeldLink struct {
	Made string `json:"made_on"`
	Ends string `json:"works_until"`
}

// Held is what is kept about somebody, or nil for nothing.
func (s *Friends) Held(ctx context.Context, who ids.UUID) (*Held, error) {
	h, err := s.Store.History(ctx, who)
	if err != nil {
		return nil, err
	}
	day := func(t time.Time) string { return t.UTC().Format(time.DateOnly) }
	out := &Held{}
	for _, f := range h.Friendships {
		x := HeldFriendship{Since: day(f.Made), How: f.By}
		if f.Ended != nil {
			x.Ended = day(*f.Ended)
		}
		out.Friendships = append(out.Friendships, x)
	}
	for _, l := range h.Links {
		out.Links = append(out.Links, HeldLink{day(l.Made), day(l.Expires)})
	}
	for _, l := range h.Used {
		if l.AnsweredAt != nil {
			out.Used = append(out.Used, day(*l.AnsweredAt))
		}
	}
	for _, r := range h.Refusals {
		if r.Ended == nil {
			out.Refusals = append(out.Refusals, day(r.Made))
		}
	}
	if len(h.Friendships)+len(h.Links)+len(h.Used)+len(h.Refusals) == 0 {
		return nil, nil
	}
	return out, nil
}
