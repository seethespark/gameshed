package account

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/nickname"
	"gameshed/internal/passphrase"
)

const (
	// InviteTTL is how long a link into a family works.
	InviteTTL = 7 * 24 * time.Hour
	// MaxChildren is more than most families need, and few enough to be no use to anyone else.
	MaxChildren = 10
	maxAdults   = 2
)

var (
	// ErrUsername is a username of the wrong shape, or with a word we don't allow.
	ErrUsername = code.New("account.username")
	// ErrUsernameTaken is one somebody else has.
	ErrUsernameTaken = code.New("account.username_taken")
	// ErrDeclare is an adult who hasn't said that they are one, and look after the children.
	ErrDeclare = code.New("account.declare")
	// ErrFull is a family with as many children as it can have.
	ErrFull = code.New("account.family_full", "max", "10")
	// ErrTwoAdults is a family that already has two.
	ErrTwoAdults = code.New("account.two_adults")
	// ErrInFamily is somebody who already belongs to one.
	ErrInFamily = code.New("account.in_family")
	// ErrOwnLink is somebody opening the link they made for another adult.
	ErrOwnLink = code.New("account.own_link")
)

// Guardianship is one adult looking after one child.
type Guardianship struct {
	Guardian, Child ids.UUID
	ConfirmedAt     time.Time
	MayPlay         bool // this adult agrees to friends outside the family
	Paused          bool // this adult has said friends aren't to ask the child to play
}

// Paused is whether somebody isn't to be asked to play (specs/friends.md).
type Paused struct {
	Own     bool // their own switch
	GrownUp bool // an adult who looks after them has theirs on, which they can't undo
}

// Any reports whether either is on.
func (p Paused) Any() bool { return p.Own || p.GrownUp }

// Member is somebody in a family.
type Member struct {
	Account
	Username string // a child's
	Owner    bool
	Grown    bool // took their own login over, and looks after nobody
}

// Family is a parent, perhaps another adult, and the children they look after.
type Family struct {
	ID            ids.UUID
	Members       []Member // oldest account first
	Guardianships []Guardianship
}

// Invitation is a link into a family. Only its secret's hash is known.
type Invitation struct {
	TokenHash [32]byte
	FamilyID  ids.UUID
	By        ids.UUID
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Held is what we hold about somebody, for them or their parent to download.
type Held struct {
	Nickname string `json:"nickname"`
	Email    string `json:"email,omitempty"`
	Username string `json:"username,omitempty"`
	Google   string `json:"google_identifier,omitempty"`
	// Handover is the address a child's login is waiting to go to.
	Handover string      `json:"waiting_to_be_handed_to,omitempty"`
	JoinedAt time.Time   `json:"joined_at"`
	LastUsed string      `json:"last_used_on"`
	Sessions []time.Time `json:"signed_in_browsers_since"`
	Events   []HeldEvent `json:"events_in_the_last_90_days"`
}

// HeldEvent is something that happened to an account.
type HeldEvent struct {
	Kind string    `json:"what"`
	At   time.Time `json:"when"`
}

// Adults are the members who look after the children: not the children, and not those who grew up
// here and took their own login over.
func (f Family) Adults() (out []Member) {
	return f.only(func(m Member) bool { return !m.Child && !m.Grown })
}

// Children are the members somebody looks after.
func (f Family) Children() (out []Member) { return f.only(func(m Member) bool { return m.Child }) }

// Grown are those who took their own login over.
func (f Family) Grown() (out []Member) { return f.only(func(m Member) bool { return m.Grown }) }

// IsGrown reports whether id is one of them.
func (f Family) IsGrown(id ids.UUID) bool {
	return slices.ContainsFunc(f.Members, func(m Member) bool { return m.ID == id && m.Grown })
}

func (f Family) only(want func(Member) bool) (out []Member) {
	for _, m := range f.Members {
		if want(m) {
			out = append(out, m)
		}
	}
	return out
}

// Owns reports whether id made the family, or took it over.
func (f Family) Owns(id ids.UUID) bool {
	return slices.ContainsFunc(f.Members, func(m Member) bool { return m.ID == id && m.Owner })
}

// Guardians are who looks after a child.
func (f Family) Guardians(child ids.UUID) (out []Guardianship) {
	for _, g := range f.Guardianships {
		if g.Child == child {
			out = append(out, g)
		}
	}
	return out
}

// MayPlay is whether a child may play with friends outside the family: only if everyone who looks
// after them agrees.
func (f Family) MayPlay(child ids.UUID) bool {
	gs := f.Guardians(child)
	return len(gs) > 0 && !slices.ContainsFunc(gs, func(g Guardianship) bool { return !g.MayPlay })
}

var usernameShape = regexp.MustCompile(`^[a-z0-9-]{3,24}$`)

// CleanUsername is the stored form of a child's username, or ErrUsername.
func CleanUsername(name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !usernameShape.MatchString(name) {
		return "", ErrUsername
	}
	if nickname.Blocked(name) { // its digits are fine: only the family sees it
		return "", ErrUsername
	}
	return name, nil
}

// spoken is a passphrase as we made it, however a child typed it: "Otter lantern  biscuit moss".
func spoken(pass string) string {
	return strings.ToLower(strings.Join(strings.FieldsFunc(pass, func(r rune) bool { return r == ' ' || r == '-' || r == '\t' }), "-"))
}

// Family is the family somebody belongs to, or ErrNotFound.
func (s *Service) Family(ctx context.Context, id ids.UUID) (Family, error) {
	return s.Store.FamilyOf(ctx, id)
}

// Company is what decides who somebody may play with.
type Company struct {
	Family     ids.UUID // zero for nobody's
	FamilyOnly bool     // a child whose parents haven't all agreed to friends
}

// SameFamily reports whether two people belong to one.
func (c Company) SameFamily(o Company) bool { return !c.Family.IsZero() && c.Family == o.Family }

// Company looks that up for a live account.
func (s *Service) Company(ctx context.Context, id ids.UUID) (Company, error) {
	a, err := s.Store.Account(ctx, id)
	if err != nil {
		return Company{}, err
	}
	f, err := s.Store.FamilyOf(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return Company{FamilyOnly: a.Child}, nil // a child always has one: if not, nothing says they may
	} else if err != nil {
		return Company{}, err
	}
	return Company{Family: f.ID, FamilyOnly: a.Child && !f.MayPlay(id)}, nil
}

// AddChild makes a login for a child and returns its passphrase, which can't be seen again. It
// takes the parent's password, typed, as a child may be sitting at a parent's computer.
func (s *Service) AddChild(ctx context.Context, parent ids.UUID, pass, nick, username string, declared bool) (passphrase string, err error) {
	if nick, err = nickname.Clean(nick); err != nil {
		return "", err
	}
	if username, err = CleanUsername(username); err != nil {
		return "", err
	}
	if !declared {
		return "", ErrDeclare
	}
	if _, err := s.provePassword(ctx, parent, pass); err != nil {
		return "", err
	}
	passphrase, hash, err := s.newPassphrase()
	if err != nil {
		return "", err
	}
	now := s.Now()
	child := Account{ID: ids.NewAt(now, rand.Reader), Nickname: nick, Active: true, LastUsedOn: day(now)}
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		f, err := s.familyFor(ctx, parent)
		if err != nil {
			return err
		}
		if len(f.Children()) >= MaxChildren {
			return ErrFull
		}
		m := Method{ID: ids.NewAt(now, rand.Reader), AccountID: child.ID, Username: username, SecretHash: hash}
		if err := s.Store.Create(ctx, child, m); errors.Is(err, ErrTaken) {
			return ErrUsernameTaken
		} else if err != nil {
			return err
		}
		for _, a := range f.Adults() { // the other adult said the same when they joined the family
			if err := s.Store.AddGuardian(ctx, Guardianship{Guardian: a.ID, Child: child.ID, ConfirmedAt: now}); err != nil {
				return err
			}
		}
		if err := s.Store.AddMember(ctx, f.ID, child.ID); err != nil {
			return err
		}
		return s.Store.Record(ctx, "child_added", &child.ID, now)
	})
	if err != nil {
		return "", err
	}
	return passphrase, nil
}

func (s *Service) newPassphrase() (pass, hash string, err error) {
	pass = passphrase.New()
	hash, err = s.Hash(pass)
	return pass, hash, err
}

// familyFor is a parent's family, begun now if they haven't one.
func (s *Service) familyFor(ctx context.Context, parent ids.UUID) (Family, error) {
	f, err := s.Store.FamilyOf(ctx, parent)
	if err == nil && f.IsGrown(parent) {
		return Family{}, ErrInFamily // they look after nobody here, and must leave to start their own
	}
	if !errors.Is(err, ErrNotFound) {
		return f, err
	}
	if err := s.Store.AddFamily(ctx, ids.NewAt(s.Now(), rand.Reader), parent); err != nil {
		return Family{}, err
	}
	return s.Store.FamilyOf(ctx, parent)
}

// childOf is a child this adult looks after. Anyone else's is ErrNotFound, the same as none.
func (s *Service) childOf(ctx context.Context, parent, child ids.UUID) (Family, error) {
	f, err := s.Store.FamilyOf(ctx, parent)
	if err != nil {
		return Family{}, err
	}
	for _, g := range f.Guardians(child) {
		if g.Guardian == parent {
			return f, nil
		}
	}
	return Family{}, ErrNotFound
}

// LooksAfter is nil if parent looks after child, and ErrNotFound if not.
func (s *Service) LooksAfter(ctx context.Context, parent, child ids.UUID) error {
	_, err := s.childOf(ctx, parent, child)
	return err
}

// RenameChild changes the name others see.
func (s *Service) RenameChild(ctx context.Context, parent, child ids.UUID, name string) error {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return err
	}
	return s.ChangeNickname(ctx, child, name)
}

// NewPassphrase gives a child another passphrase and signs them out everywhere.
func (s *Service) NewPassphrase(ctx context.Context, parent, child ids.UUID) (passphrase string, err error) {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return "", err
	}
	m, err := s.Store.MethodOf(ctx, child)
	if err != nil {
		return "", err
	}
	passphrase, hash, err := s.newPassphrase()
	if err != nil {
		return "", err
	}
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.SetSecret(ctx, m.ID, hash); err != nil {
			return err
		}
		if err := s.Store.EndSessions(ctx, child); err != nil {
			return err
		}
		return s.Store.Record(ctx, "passphrase_changed", &child, s.Now())
	})
	if err != nil {
		return "", err
	}
	return passphrase, nil
}

// SignOutChild ends every session a child has.
func (s *Service) SignOutChild(ctx context.Context, parent, child ids.UUID) error {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return err
	}
	return s.SignOutEverywhere(ctx, child)
}

// LetPlay records whether this adult agrees to a child playing with friends outside the family.
// Agreeing takes the adult's password. Stopping doesn't.
func (s *Service) LetPlay(ctx context.Context, parent, child ids.UUID, agree bool, pass string) error {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return err
	}
	event := "friends_stopped"
	if agree {
		event = "friends_allowed"
		if _, err := s.provePassword(ctx, parent, pass); err != nil {
			return err
		}
	}
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.SetMayPlay(ctx, parent, child, agree); err != nil {
			return err
		}
		return s.Store.Record(ctx, event, &child, s.Now())
	})
}

// Paused is whether somebody isn't to be asked to play.
func (s *Service) Paused(ctx context.Context, id ids.UUID) (Paused, error) {
	return s.Store.Paused(ctx, id)
}

// Pause is somebody's own switch.
func (s *Service) Pause(ctx context.Context, id ids.UUID, paused bool) error {
	return s.Store.SetPaused(ctx, id, paused)
}

// PauseChild is an adult's switch for a child they look after.
func (s *Service) PauseChild(ctx context.Context, parent, child ids.UUID, paused bool) error {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return err
	}
	return s.Store.SetChildPaused(ctx, parent, child, paused)
}

// DeleteChild removes a child's account and everything personal in it, for good.
func (s *Service) DeleteChild(ctx context.Context, parent, child ids.UUID, pass string) error {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return err
	}
	if _, err := s.provePassword(ctx, parent, pass); err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(ctx context.Context) error { return s.erase(ctx, child) })
}

func (s *Service) erase(ctx context.Context, id ids.UUID) error {
	if err := s.Store.Record(ctx, "deleted", &id, s.Now()); err != nil {
		return err
	}
	return s.Store.Erase(ctx, id, s.Now())
}

// leaveFamily is the family's side of an adult's account being deleted. Children nobody else looks
// after are deleted too. If another adult is left, the family becomes theirs.
func (s *Service) leaveFamily(ctx context.Context, id ids.UUID) (after func(context.Context) error, err error) {
	nothing := func(context.Context) error { return nil }
	f, err := s.Store.FamilyOf(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nothing, nil
	} else if err != nil {
		return nil, err
	}
	for _, c := range f.Children() {
		if gs := f.Guardians(c.ID); len(gs) == 1 && gs[0].Guardian == id {
			if err := s.erase(ctx, c.ID); err != nil {
				return nil, err
			}
		}
	}
	for _, a := range f.Adults() {
		if a.ID != id {
			if !f.Owns(id) {
				return nothing, nil
			}
			return func(ctx context.Context) error { return s.Store.SetOwner(ctx, f.ID, a.ID) }, nil
		}
	}
	return func(ctx context.Context) error { return s.Store.EndFamily(ctx, f.ID) }, nil
}

// Invite makes a link for another adult who looks after the same children. Whoever made it passes
// it on: we don't ask for the other person's address.
func (s *Service) Invite(ctx context.Context, parent ids.UUID, pass string) (link string, err error) {
	if _, err := s.provePassword(ctx, parent, pass); err != nil {
		return "", err
	}
	secret, now := ids.Token(), s.Now()
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		f, err := s.familyFor(ctx, parent)
		if err != nil {
			return err
		}
		if len(f.Adults()) >= maxAdults {
			return ErrTwoAdults
		}
		return s.Store.AddInvitation(ctx, Invitation{TokenHash: ids.HashToken(secret), FamilyID: f.ID, By: parent, CreatedAt: now, ExpiresAt: now.Add(InviteTTL)})
	})
	if err != nil {
		return "", err
	}
	return "/family/join?link=" + secret, nil
}

// Invitation is who made a link, or ErrLink.
func (s *Service) Invitation(ctx context.Context, link string) (by Account, err error) {
	i, err := s.Store.Invitation(ctx, ids.HashToken(link), s.Now())
	if err == nil {
		by, err = s.Store.Account(ctx, i.By)
	}
	if errors.Is(err, ErrNotFound) {
		return Account{}, ErrLink
	}
	return by, err
}

// Accept lets another adult into a family. They look after its children from then on, and until
// they agree too, none of the children may play with friends outside it.
func (s *Service) Accept(ctx context.Context, id ids.UUID, link string, declared bool) error {
	if !declared {
		return ErrDeclare
	}
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		hash, now := ids.HashToken(link), s.Now()
		i, err := s.Store.Invitation(ctx, hash, now)
		if errors.Is(err, ErrNotFound) {
			return ErrLink
		} else if err != nil {
			return err
		}
		if i.By == id {
			return ErrOwnLink
		}
		if mine, err := s.Store.FamilyOf(ctx, id); err == nil {
			if len(mine.Members) > 1 { // which covers a child
				return ErrInFamily
			}
			if err := s.Store.EndMember(ctx, mine.ID, id); err != nil {
				return err
			}
			if err := s.Store.EndFamily(ctx, mine.ID); err != nil {
				return err
			}
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.Store.UseInvitation(ctx, hash, id); errors.Is(err, ErrNotFound) {
			return ErrLink
		} else if err != nil {
			return err
		}
		f, err := s.Store.FamilyOf(ctx, i.By)
		if errors.Is(err, ErrNotFound) || err == nil && f.ID != i.FamilyID {
			return ErrLink
		} else if err != nil {
			return err
		}
		if len(f.Adults()) >= maxAdults {
			return ErrTwoAdults
		}
		if err := s.Store.AddMember(ctx, f.ID, id); err != nil {
			return err
		}
		for _, c := range f.Children() {
			if err := s.Store.AddGuardian(ctx, Guardianship{Guardian: id, Child: c.ID, ConfirmedAt: now}); err != nil {
				return err
			}
		}
		return s.Store.Record(ctx, "family_joined", &id, now)
	})
}

// Leave takes the second adult out of a family. The one who made it can't: they delete the
// children's accounts, or their own. Nor can a child.
func (s *Service) Leave(ctx context.Context, id ids.UUID) error {
	f, err := s.Store.FamilyOf(ctx, id)
	if err != nil {
		return err
	}
	if f.Owns(id) || !f.IsGrown(id) && !slices.ContainsFunc(f.Adults(), func(m Member) bool { return m.ID == id }) {
		return ErrNotFound
	}
	return s.part(ctx, f, id)
}

// RemoveAdult takes the other adult out of a family somebody made.
func (s *Service) RemoveAdult(ctx context.Context, owner ids.UUID, pass string) error {
	f, err := s.Store.FamilyOf(ctx, owner)
	if err != nil {
		return err
	}
	if !f.Owns(owner) {
		return ErrNotFound
	}
	if _, err := s.provePassword(ctx, owner, pass); err != nil {
		return err
	}
	for _, a := range f.Adults() {
		if a.ID != owner {
			return s.part(ctx, f, a.ID)
		}
	}
	return ErrNotFound
}

func (s *Service) part(ctx context.Context, f Family, adult ids.UUID) error {
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		for _, g := range f.Guardianships {
			if g.Guardian == adult {
				if err := s.Store.EndGuardian(ctx, adult, g.Child); err != nil {
					return err
				}
			}
		}
		if err := s.Store.EndMember(ctx, f.ID, adult); err != nil {
			return err
		}
		return s.Store.Record(ctx, "family_left", &adult, s.Now())
	})
}

// Held is everything we hold about an adult.
func (s *Service) Held(ctx context.Context, id ids.UUID) (Held, error) { return s.Store.Held(ctx, id) }

// HeldAboutChild is everything we hold about a child, for an adult who looks after them.
func (s *Service) HeldAboutChild(ctx context.Context, parent, child ids.UUID) (Held, error) {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return Held{}, err
	}
	h, err := s.Store.Held(ctx, child)
	if err != nil {
		return h, err
	}
	h.Handover, err = s.PendingHandover(ctx, child)
	return h, err
}
