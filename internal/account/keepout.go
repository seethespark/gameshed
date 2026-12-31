package account

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

// Keeping somebody out (specs/evidence.md). What is kept is a keyed hash of each of their sign-in
// addresses and of their Google account, and nothing that says whose. It outlasts the account.
//
// Nothing here may let a stranger find out that an address is kept out: where an address is only
// typed, the page says what it always says, and the address itself is emailed. Only Google, which
// proves the address, is told on the page.

var (
	// ErrKeptOut is a Google account, or its address, that may not be used here.
	ErrKeptOut = code.New("account.kept_out")
	// ErrNoAddress is keeping out somebody with no address: a child.
	ErrNoAddress = code.New("account.no_address")

	errNoOutKey = errors.New("account: there is no key for keeping people out")
)

// MailKeptOut tells the owner of an address that it can't be used, and how to disagree.
const MailKeptOut = "kept_out"

// eventRefused is how often somebody kept out was turned away. It says nothing of who.
const eventRefused = "kept_out_refused"

func (s *Service) hash(kind, value string) (out [32]byte) {
	m := hmac.New(sha256.New, s.OutKey)
	m.Write([]byte(kind + "\x00" + value))
	copy(out[:], m.Sum(nil))
	return out
}

// Identity is what is kept for an address, which must be clean already.
func (s *Service) Identity(email string) Identity {
	h := s.hash("email", email)
	return Identity{Hash: h, Address: h}
}

// isOut reports whether a clean address, or a Google account, is kept out. Either may be empty.
func (s *Service) isOut(ctx context.Context, email, subject string) (bool, error) {
	if len(s.OutKey) == 0 {
		return false, nil // nothing can have been kept
	}
	var hashes [][32]byte
	if email != "" {
		hashes = append(hashes, s.hash("email", email))
	}
	if subject != "" {
		hashes = append(hashes, s.hash("google", subject))
	}
	return s.Store.KeptOut(ctx, hashes...)
}

// turnAway emails the address, which is the only place it is said.
func (s *Service) turnAway(ctx context.Context, email string) error {
	s.record(ctx, eventRefused, nil)
	return s.Mail.Send(ctx, MailKeptOut, email, ids.UUID{}, "")
}

// refuseKeptOut is for somebody who opened a link sent to the address. The link is as good as
// dead, and the address is told why.
func (s *Service) refuseKeptOut(ctx context.Context, email string) error {
	if out, err := s.isOut(ctx, email, ""); err != nil || !out {
		return err
	}
	if err := s.turnAway(ctx, email); err != nil {
		return err
	}
	return ErrLink
}

// identities is what would keep an account's owner out.
func (s *Service) identities(ctx context.Context, id ids.UUID) (out []Identity, err error) {
	if m, err := s.Store.MethodOf(ctx, id); err == nil {
		if m.Email != "" {
			out = append(out, s.Identity(m.Email))
		}
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if g, err := s.Store.GoogleOf(ctx, id); err == nil {
		at := s.Identity(g.Email)
		out = append(out, at, Identity{Hash: s.hash("google", g.Subject), Address: at.Hash})
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	return out, nil
}

func hashes(who []Identity) (out [][32]byte) {
	for _, w := range who {
		out = append(out, w.Hash)
	}
	return out
}

// IsKeptOut reports whether an account's owner would be turned away if they came back.
func (s *Service) IsKeptOut(ctx context.Context, id ids.UUID) (bool, error) {
	who, err := s.identities(ctx, id)
	if err != nil || len(who) == 0 {
		return false, err
	}
	return s.Store.KeptOut(ctx, hashes(who)...)
}

// StopAndKeepOut stops an account, and keeps its owner from coming back with the same address or
// Google account. A child has neither, and is ErrNoAddress.
func (s *Service) StopAndKeepOut(ctx context.Context, id ids.UUID) error {
	if len(s.OutKey) == 0 {
		return errNoOutKey
	}
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.Store.Account(ctx, id); err != nil {
			return err
		}
		who, err := s.identities(ctx, id)
		if err != nil {
			return err
		}
		if len(who) == 0 {
			return ErrNoAddress
		}
		if err := s.Store.KeepOut(ctx, who); err != nil {
			return err
		}
		return s.Stop(ctx, id)
	})
}

// AllowAddress stops keeping an address out, with any Google account kept with it. It succeeds
// whether or not it was.
func (s *Service) AllowAddress(ctx context.Context, email string) error {
	email, err := CleanEmail(email)
	if err != nil {
		return err
	}
	return s.Store.LetIn(ctx, s.hash("email", email))
}
