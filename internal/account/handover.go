package account

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

// Handing a child's login over at 13 (specs/families.md). A parent gives the young person's
// address; whoever opens the link sent there, and knows the username, chooses a password, and the
// account is theirs.
//
// The address waits in its own table, never as a way of signing in: otherwise somebody joining
// with it could take the login over.

// HandoverTTL is how long the link works, and how long the address is kept.
const HandoverTTL = 7 * 24 * time.Hour

const (
	MailHandover = "handover"
	// MailHandoverTaken tells the owner of an address that already has an account, so that the
	// parent is never told.
	MailHandoverTaken = "handover_taken"
	// MailHandedOver tells the adults who looked after them.
	MailHandedOver = "handed_over"
)

var (
	// ErrThirteen is a parent who hasn't said that the young person is 13 or over.
	ErrThirteen = code.New("account.thirteen")
	// ErrHandoverUsername is the wrong username at the handover.
	ErrHandoverUsername = code.New("account.handover_username")
	// ErrHandoverTaken is an address that has gained an account since the link was sent. Only
	// somebody who opened that link is ever told.
	ErrHandoverTaken = code.New("account.handover_taken")
)

// Handover is a child's login waiting to become their own. Only its secret's hash is known.
type Handover struct {
	TokenHash [32]byte
	Child     ids.UUID
	By        ids.UUID
	Email     string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// hasAccount reports whether somebody has shown that an address is theirs.
func (s *Service) hasAccount(ctx context.Context, email string) (bool, error) {
	if _, err := s.passwordFor(ctx, email); !errors.Is(err, ErrNotFound) {
		return err == nil, err
	}
	_, err := s.Store.GoogleByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// HandOver emails the young person a link. It answers the same whether or not the address already
// has an account; the email differs.
func (s *Service) HandOver(ctx context.Context, parent, child ids.UUID, pass, email string, thirteen bool) error {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return err
	}
	email, err := CleanEmail(email)
	if err != nil {
		return err
	}
	if !thirteen {
		return ErrThirteen
	}
	if _, err := s.provePassword(ctx, parent, pass); err != nil {
		return err
	}
	taken, err := s.hasAccount(ctx, email)
	if err != nil {
		return err
	}
	secret, now := ids.Token(), s.Now()
	// Kept either way, so that the family page looks the same. Nobody gets the link of a taken one.
	if err := s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.AddHandover(ctx, Handover{TokenHash: ids.HashToken(secret), Child: child, By: parent, Email: email, CreatedAt: now, ExpiresAt: now.Add(HandoverTTL)}); err != nil {
			return err
		}
		return s.Store.Record(ctx, "handover_asked", &child, now)
	}); err != nil {
		return err
	}
	out, err := s.isOut(ctx, email, "")
	if err != nil {
		return err
	}
	template, path := MailHandover, "/handover?link="+secret
	switch {
	case out: // the parent isn't told, as with a taken one
		template, path = MailKeptOut, ""
		s.record(ctx, eventRefused, nil)
	case taken:
		template, path = MailHandoverTaken, "/sign-in"
	}
	if err := s.Mail.Send(ctx, template, email, child, path); err != nil {
		return errors.Join(err, s.Store.EndHandover(ctx, child))
	}
	return nil
}

// PendingHandover is the address a child's login is waiting to go to, or empty.
func (s *Service) PendingHandover(ctx context.Context, child ids.UUID) (string, error) {
	h, err := s.Store.HandoverOf(ctx, child, s.Now())
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	return h.Email, err
}

// CancelHandover stops the link working, and forgets the address.
func (s *Service) CancelHandover(ctx context.Context, parent, child ids.UUID) error {
	if _, err := s.childOf(ctx, parent, child); err != nil {
		return err
	}
	return s.Store.EndHandover(ctx, child)
}

// handover finds what a link is for. It is ErrLink unless it is live, the child is still a child
// who may sign in, and whoever asked still looks after them.
func (s *Service) handover(ctx context.Context, link string) (Handover, Family, error) {
	h, err := s.Store.Handover(ctx, ids.HashToken(link), s.Now())
	var f Family
	if err == nil {
		f, err = s.childOf(ctx, h.By, h.Child)
	}
	var a Account
	if err == nil {
		a, err = s.Store.Account(ctx, h.Child)
	}
	if errors.Is(err, ErrNotFound) || err == nil && !a.Active {
		return h, f, ErrLink
	}
	return h, f, err
}

// HandoverFrom is who the link is from, by nickname, for the page it opens. The child's own name
// is left out: typing their username is what shows they are the right person.
func (s *Service) HandoverFrom(ctx context.Context, link string) (string, error) {
	h, _, err := s.handover(ctx, link)
	if err != nil {
		return "", err
	}
	by, err := s.Store.Account(ctx, h.By)
	return by.Nickname, err
}

// TakeOver makes a child's login the young person's own, and signs them in. The username and words
// stop working, nobody looks after them any more, and they stay in the family.
func (s *Service) TakeOver(ctx context.Context, link, username, pass string) (session string, err error) {
	h, f, err := s.handover(ctx, link)
	if err != nil {
		return "", err
	}
	old, err := s.Store.MethodOf(ctx, h.Child)
	if err != nil {
		return "", err
	}
	if strings.ToLower(strings.TrimSpace(username)) != old.Username {
		return "", ErrHandoverUsername
	}
	if err := s.refuseKeptOut(ctx, h.Email); err != nil {
		return "", err
	}
	if err := s.Check(ctx, pass, h.Email, old.Username); err != nil {
		return "", err
	}
	hash, err := s.Hash(pass)
	if err != nil {
		return "", err
	}
	guardians := f.Guardians(h.Child)
	now := s.Now()
	m := Method{ID: ids.NewAt(now, rand.Reader), AccountID: h.Child, Email: h.Email, VerifiedAt: &now, SecretHash: hash}
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.EndHandover(ctx, h.Child); errors.Is(err, ErrNotFound) {
			return ErrLink // somebody else just used it
		} else if err != nil {
			return err
		}
		if taken, err := s.hasAccount(ctx, h.Email); err != nil {
			return err
		} else if taken {
			return ErrHandoverTaken
		}
		// An unconfirmed account at the address is nobody's, as when joining.
		if o, err := s.Store.MethodByEmail(ctx, h.Email); err == nil {
			if err := s.erase(ctx, o.AccountID); err != nil {
				return err
			}
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.Store.EndChild(ctx, h.Child); err != nil {
			return err
		}
		if err := s.Store.AddMethod(ctx, m); err != nil {
			return err
		}
		for _, g := range guardians {
			if err := s.Store.EndGuardian(ctx, g.Guardian, h.Child); err != nil {
				return err
			}
		}
		if err := s.Store.SetGrown(ctx, f.ID, h.Child); err != nil {
			return err
		}
		if err := s.Store.EndSessions(ctx, h.Child); err != nil {
			return err
		}
		session, err = s.begin(ctx, h.Child, "handed_over")
		return err
	})
	if err != nil {
		return "", err
	}
	for _, g := range guardians {
		s.Notify(ctx, g.Guardian, MailHandedOver)
	}
	return session, nil
}

// RemoveGrown takes somebody who took their login over out of the family that made it.
func (s *Service) RemoveGrown(ctx context.Context, owner, who ids.UUID, pass string) error {
	f, err := s.Store.FamilyOf(ctx, owner)
	if err != nil {
		return err
	}
	if !f.Owns(owner) || !f.IsGrown(who) {
		return ErrNotFound
	}
	if _, err := s.provePassword(ctx, owner, pass); err != nil {
		return err
	}
	return s.part(ctx, f, who)
}
