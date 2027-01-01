// Package account is who plays: joining, signing in and out, and leaving (spec.md §3). It began as
// plinth's identity and account packages.
//
// Two rules run through it. Nothing it returns says whether an address has an account, except to
// somebody who proves the address is theirs. And nobody gets into an account on the strength of a
// link alone: confirming an address also takes the password chosen with it.
package account

import (
	"context"
	"crypto/rand"
	"errors"
	"net/mail"
	"strings"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/nickname"
	"gameshed/internal/password"
)

const (
	// SessionTTL is how long somebody stays signed in after their last visit.
	SessionTTL = 90 * 24 * time.Hour
	// VerifyTTL and ResetTTL are how long links in emails work.
	VerifyTTL = 48 * time.Hour
	ResetTTL  = time.Hour

	// KeepLinks is how long a finished link is kept, to help with "it says it has been used".
	KeepLinks = 7 * 24 * time.Hour

	extendAfter = 24 * time.Hour // how often a visit moves the expiry
	seenEvery   = time.Minute    // how often a visit is noted
)

var (
	// ErrWrong covers an unknown address, a wrong password and an account that may not sign in,
	// so the answer never says which.
	ErrWrong = code.New("account.wrong")
	// ErrUnconfirmed is the right password for an address nobody has confirmed yet.
	ErrUnconfirmed = code.New("account.unconfirmed")
	// ErrLink is a link that is unknown, used, expired or for something else.
	ErrLink = code.New("account.link")
	// ErrEmail is an address that can't be one.
	ErrEmail = code.New("account.email")
	// ErrSignedOut is a missing, unknown or expired session.
	ErrSignedOut = code.New("account.signed_out")

	// ErrLastAdmin is stopping or deleting the only account that can give out roles.
	ErrLastAdmin = code.New("account.last_admin")

	ErrTaken    = code.New("account.taken")
	ErrNotFound = code.New("account.not_found")
)

// Mailer sends one of the emails below. params are for its wording; link is a path and query on
// this site, or empty.
type Mailer interface {
	Send(ctx context.Context, template string, to string, account ids.UUID, link string) error
}

// The emails. Their words are in the message catalogue.
const (
	MailConfirm = "confirm_address"
	MailAlready = "already_joined"
	MailReset   = "reset_password"
	// MailUsesGoogle answers a forgotten password for an account that hasn't got one.
	MailUsesGoogle = "uses_google"
)

// Service is everything a player can do to their account.
type Service struct {
	Store  Store
	Mail   Mailer
	Check  func(ctx context.Context, password string, personal ...string) error
	Hash   func(password string) (string, error)
	Now    func() time.Time
	Verify func(password, hash string) (bool, error)
	// OutKey keys the hashes of those kept out. It comes from the encryption key, and is for this
	// alone.
	OutKey []byte
}

// New makes a service with the real password rules.
func New(store Store, mail Mailer) *Service {
	return &Service{Store: store, Mail: mail, Check: password.Checker{}.Check, Hash: password.Hash, Verify: password.Verify, Now: time.Now}
}

// CleanEmail is the stored form of an address, or ErrEmail.
func CleanEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email || len(email) > 320 {
		return "", ErrEmail
	}
	return email, nil
}

// Join makes an account that can't be used until its address is confirmed, and emails a link.
//
// It answers the same whether or not the address already has an account; the email differs. An
// account that was never confirmed is taken over by the newest attempt, as nobody has shown that
// the address is theirs.
func (s *Service) Join(ctx context.Context, email, pass, nick string) error {
	email, err := CleanEmail(email)
	if err != nil {
		return err
	}
	nick, err = nickname.Clean(nick)
	if err != nil {
		return err
	}
	if err := s.Check(ctx, pass, email, nick); err != nil {
		return err
	}
	hash, err := s.Hash(pass) // before looking, so both answers take the same work
	if err != nil {
		return err
	}
	now := s.Now()
	// After the same work as anybody else, and saying the same.
	if out, err := s.isOut(ctx, email, ""); err != nil {
		return err
	} else if out {
		return s.turnAway(ctx, email)
	}
	m, err := s.Store.MethodByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		if g, gerr := s.Store.GoogleByEmail(ctx, email); gerr == nil {
			return s.Mail.Send(ctx, MailAlready, email, g.AccountID, "/sign-in")
		} else if !errors.Is(gerr, ErrNotFound) {
			return gerr
		}
	}
	switch {
	case errors.Is(err, ErrNotFound):
		a := Account{ID: ids.NewAt(now, rand.Reader), Nickname: nick, Active: true, LastUsedOn: day(now)}
		m = Method{ID: ids.NewAt(now, rand.Reader), AccountID: a.ID, Email: email, SecretHash: hash}
		if err := s.Store.InTx(ctx, func(ctx context.Context) error {
			if err := s.Store.Create(ctx, a, m); err != nil {
				return err
			}
			return s.Store.Record(ctx, "joined", &a.ID, now)
		}); errors.Is(err, ErrTaken) {
			return nil // somebody joined with it a moment ago, and has their link
		} else if err != nil {
			return err
		}
	case err != nil:
		return err
	case m.VerifiedAt != nil:
		return s.Mail.Send(ctx, MailAlready, email, m.AccountID, "/sign-in")
	default:
		if err := s.Store.InTx(ctx, func(ctx context.Context) error {
			if err := s.Store.SetSecret(ctx, m.ID, hash); err != nil {
				return err
			}
			if err := s.Store.SetNickname(ctx, m.AccountID, nick); err != nil {
				return err
			}
			return s.Store.EndLinks(ctx, m.ID, Verify, now)
		}); err != nil {
			return err
		}
	}
	return s.sendLink(ctx, m, Verify)
}

func (s *Service) sendLink(ctx context.Context, m Method, p Purpose) error {
	secret, now := ids.Token(), s.Now()
	template, path, ttl := MailConfirm, "/confirm", VerifyTTL
	if p == Reset {
		template, path, ttl = MailReset, "/reset", ResetTTL
	}
	if err := s.Store.AddLink(ctx, Link{TokenHash: ids.HashToken(secret), MethodID: m.ID, Purpose: p, CreatedAt: now, ExpiresAt: now.Add(ttl)}); err != nil {
		return err
	}
	return s.Mail.Send(ctx, template, m.Email, m.AccountID, path+"?link="+secret)
}

// Confirm proves an address, and signs its owner in. It needs the password as well as the link:
// otherwise a stranger could join with your address and their password, and wait for you to click.
func (s *Service) Confirm(ctx context.Context, link, pass string) (session string, err error) {
	l, m, err := s.link(ctx, link, Verify)
	if err != nil {
		return "", err
	}
	if ok, err := s.Verify(pass, m.SecretHash); err != nil {
		return "", err
	} else if !ok {
		s.record(ctx, "confirm_failed", &m.AccountID)
		return "", ErrWrong
	}
	if err := s.refuseKeptOut(ctx, m.Email); err != nil {
		return "", err
	}
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.useLink(ctx, l); err != nil {
			return err
		}
		if err := s.Store.SetVerified(ctx, m.ID, s.Now()); err != nil {
			return err
		}
		session, err = s.begin(ctx, m.AccountID, "confirmed")
		return err
	})
	return session, err
}

// CheckLink reports whether a link still works, for the page it opens.
func (s *Service) CheckLink(ctx context.Context, link string, p Purpose) error {
	_, _, err := s.link(ctx, link, p)
	return err
}

func (s *Service) link(ctx context.Context, link string, p Purpose) (Link, Method, error) {
	l, err := s.Store.Link(ctx, ids.HashToken(link), p, s.Now())
	if errors.Is(err, ErrNotFound) {
		return Link{}, Method{}, ErrLink
	} else if err != nil {
		return Link{}, Method{}, err
	}
	m, err := s.Store.Method(ctx, l.MethodID)
	if errors.Is(err, ErrNotFound) {
		return Link{}, Method{}, ErrLink
	}
	return l, m, err
}

func (s *Service) useLink(ctx context.Context, l Link) error {
	if err := s.Store.UseLink(ctx, l.TokenHash, s.Now()); errors.Is(err, ErrNotFound) {
		return ErrLink
	} else if err != nil {
		return err
	}
	return nil
}

// decoy is hashed against when there is no account, so that a miss takes as long as a hit.
const decoy = "a password nobody has"

// CleanWho is the stored form of what somebody signs in with: an email address, or a child's
// username.
func CleanWho(who string) (string, error) {
	if strings.Contains(who, "@") {
		return CleanEmail(who)
	}
	return CleanUsername(who)
}

func (s *Service) methodBy(ctx context.Context, who string) (Method, error) {
	clean, err := CleanWho(who)
	switch {
	case err != nil:
		return Method{}, ErrNotFound
	case strings.Contains(clean, "@"):
		return s.Store.MethodByEmail(ctx, clean)
	}
	return s.Store.MethodByUsername(ctx, clean)
}

// SignIn checks a password, or a child's passphrase, and starts a session.
func (s *Service) SignIn(ctx context.Context, who, pass string) (session string, err error) {
	m, err := s.methodBy(ctx, who)
	if errors.Is(err, ErrNotFound) {
		_, _ = s.Hash(decoy)
		s.record(ctx, "sign_in_failed", nil)
		return "", ErrWrong
	} else if err != nil {
		return "", err
	}
	if m.Username != "" {
		pass = spoken(pass)
	}
	ok, err := s.Verify(pass, m.SecretHash)
	if err != nil {
		return "", err
	}
	a, err := s.Store.Account(ctx, m.AccountID)
	if err != nil {
		return "", err
	}
	if !ok || !a.Active {
		s.record(ctx, "sign_in_failed", &m.AccountID)
		return "", ErrWrong
	}
	if m.VerifiedAt == nil && m.Username == "" { // only after the right password, so it gives nothing away
		if err := s.sendLink(ctx, m, Verify); err != nil {
			return "", err
		}
		return "", ErrUnconfirmed
	}
	_ = s.Store.Tidy(ctx, s.Now()) // little and often; a failure is no reason to refuse anybody
	return s.begin(ctx, m.AccountID, "signed_in")
}

func (s *Service) begin(ctx context.Context, id ids.UUID, event string) (string, error) {
	token, now := ids.Token(), s.Now()
	if err := s.Store.AddSession(ctx, Session{TokenHash: ids.HashToken(token), AccountID: id, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(SessionTTL)}); err != nil {
		return "", err
	}
	if err := s.Store.SetUsed(ctx, id, day(now)); err != nil {
		return "", err
	}
	s.record(ctx, event, &id)
	return token, nil
}

// Who says whose session this is, and keeps it alive.
func (s *Service) Who(ctx context.Context, session string) (Account, error) {
	if session == "" {
		return Account{}, ErrSignedOut
	}
	hash, now := ids.HashToken(session), s.Now()
	ses, err := s.Store.Session(ctx, hash)
	if errors.Is(err, ErrNotFound) || err == nil && !now.Before(ses.ExpiresAt) {
		return Account{}, ErrSignedOut
	} else if err != nil {
		return Account{}, err
	}
	a, err := s.Store.Account(ctx, ses.AccountID)
	if errors.Is(err, ErrNotFound) || err == nil && !a.Active {
		return Account{}, ErrSignedOut
	} else if err != nil {
		return Account{}, err
	}
	expires := ses.ExpiresAt
	if expires.Before(now.Add(SessionTTL - extendAfter)) {
		expires = now.Add(SessionTTL)
	}
	if expires != ses.ExpiresAt || now.Sub(ses.LastSeenAt) >= seenEvery {
		_ = s.Store.TouchSession(ctx, hash, now, expires) // a visit isn't refused over bookkeeping
	}
	if a.LastUsedOn.Before(day(now)) {
		_ = s.Store.SetUsed(ctx, a.ID, day(now))
	}
	return a, nil
}

// SignOut ends one session. It succeeds if there wasn't one.
func (s *Service) SignOut(ctx context.Context, session string) error {
	return s.Store.EndSession(ctx, ids.HashToken(session))
}

// SignOutEverywhere ends all of a player's sessions, this one included.
func (s *Service) SignOutEverywhere(ctx context.Context, id ids.UUID) error {
	s.record(ctx, "signed_out_everywhere", &id)
	return s.Store.EndSessions(ctx, id)
}

// Forgot emails a link for choosing a new password, if the address has an account. It never says.
func (s *Service) Forgot(ctx context.Context, email string) error {
	email, err := CleanEmail(email)
	if err != nil {
		return err
	}
	m, err := s.Store.MethodByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		g, err := s.Store.GoogleByEmail(ctx, email)
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		return s.Mail.Send(ctx, MailUsesGoogle, email, g.AccountID, "/sign-in")
	} else if err != nil {
		return err
	}
	return s.sendLink(ctx, m, Reset)
}

// ResetPassword sets a new password, ends every session and link, and signs the owner in. The link
// went to the address, so this confirms it as well.
func (s *Service) ResetPassword(ctx context.Context, link, pass string) (session string, err error) {
	l, m, err := s.link(ctx, link, Reset)
	if err != nil {
		return "", err
	}
	if err := s.refuseKeptOut(ctx, m.Email); err != nil {
		return "", err
	}
	if err := s.Check(ctx, pass, m.Email); err != nil {
		return "", err
	}
	hash, err := s.Hash(pass)
	if err != nil {
		return "", err
	}
	if a, err := s.Store.Account(ctx, m.AccountID); err != nil || !a.Active {
		return "", errors.Join(ErrLink, err)
	}
	lostGoogle := false
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.useLink(ctx, l); err != nil {
			return err
		}
		if m.VerifiedAt == nil {
			if err := s.Store.SetVerified(ctx, m.ID, s.Now()); err != nil {
				return err
			}
		}
		// Somebody taking their account back shouldn't leave anybody else's Google on it.
		if g, err := s.Store.GoogleOf(ctx, m.AccountID); err == nil && g.Email != m.Email {
			if err := s.endGoogle(ctx, m.AccountID); err != nil {
				return err
			}
			lostGoogle = true
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		session, err = s.newPassword(ctx, m, hash, "password_reset")
		return err
	})
	if err == nil && lostGoogle {
		s.Notify(ctx, m.AccountID, MailGoogleDisconnected)
	}
	return session, err
}

// newPassword changes a password and shuts out anyone who had the old one: every session and
// every link goes, and the person who made the change gets a new session.
func (s *Service) newPassword(ctx context.Context, m Method, hash, event string) (string, error) {
	if err := s.Store.SetSecret(ctx, m.ID, hash); err != nil {
		return "", err
	}
	for _, p := range []Purpose{Reset, Verify} {
		if err := s.Store.EndLinks(ctx, m.ID, p, s.Now()); err != nil {
			return "", err
		}
	}
	if err := s.Store.EndSessions(ctx, m.AccountID); err != nil {
		return "", err
	}
	return s.begin(ctx, m.AccountID, event)
}

// ChangePassword takes the current password as well, because a signed-in browser doesn't prove who
// is sitting at it. An account with no password gets one with AddPassword.
func (s *Service) ChangePassword(ctx context.Context, id ids.UUID, current, next string) (session string, err error) {
	if _, err := s.Store.MethodOf(ctx, id); err != nil {
		return "", err
	}
	m, err := s.prove(ctx, id, current)
	if err != nil {
		return "", err
	}
	if err := s.Check(ctx, next, m.Email); err != nil {
		return "", err
	}
	hash, err := s.Hash(next)
	if err != nil {
		return "", err
	}
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		session, err = s.newPassword(ctx, m, hash, "password_changed")
		return err
	})
	return session, err
}

// ChangeNickname sets the name other players see.
func (s *Service) ChangeNickname(ctx context.Context, id ids.UUID, name string) error {
	name, err := nickname.Clean(name)
	if err != nil {
		return err
	}
	a, err := s.Store.Account(ctx, id)
	if err != nil {
		return err
	} else if a.NicknameLocked {
		return ErrNicknameLocked
	}
	return s.Store.SetNickname(ctx, id, name)
}

// Account is one live account, or ErrNotFound.
func (s *Service) Account(ctx context.Context, id ids.UUID) (Account, error) {
	return s.Store.Account(ctx, id)
}

// People finds accounts, for administrators.
func (s *Service) People(ctx context.Context, name string, limit int) ([]Person, error) {
	return s.Store.People(ctx, strings.TrimSpace(name), limit)
}

// Person is one account as an administrator sees it.
func (s *Service) Person(ctx context.Context, id ids.UUID) (Person, error) {
	return s.Store.Person(ctx, id)
}

// Named finds the account that signs in with an address, for administrators.
func (s *Service) Named(ctx context.Context, email string) (Account, error) {
	email, err := CleanEmail(email)
	if err != nil {
		return Account{}, err
	}
	// A confirmed password account first, then Google's.
	m, err := s.passwordFor(ctx, email)
	if errors.Is(err, ErrNotFound) {
		m, err = s.Store.GoogleByEmail(ctx, email)
	}
	if err != nil {
		return Account{}, err
	}
	return s.Store.Account(ctx, m.AccountID)
}

// Stop signs somebody out everywhere and refuses them from then on.
func (s *Service) Stop(ctx context.Context, id ids.UUID) error {
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.SetActive(ctx, id, false); err != nil {
			return err
		}
		if err := s.Store.EndSessions(ctx, id); err != nil {
			return err
		}
		return s.Store.Record(ctx, "stopped", &id, s.Now())
	})
}

// Allow undoes Stop, and keeping them out.
func (s *Service) Allow(ctx context.Context, id ids.UUID) error {
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		who, err := s.identities(ctx, id)
		if err != nil {
			return err
		}
		if err := s.Store.LetIn(ctx, hashes(who)...); err != nil {
			return err
		}
		if err := s.Store.SetActive(ctx, id, true); err != nil {
			return err
		}
		return s.Store.Record(ctx, "allowed", &id, s.Now())
	})
}

// PlainNickname is what somebody is called until they choose, or when a name had to go.
const PlainNickname = "New player"

// ErrNicknameLocked is changing a name that an administrator reset.
var ErrNicknameLocked = code.New("account.nickname_locked")

// AllowNickname lets somebody whose name was reset choose another.
func (s *Service) AllowNickname(ctx context.Context, id ids.UUID) error {
	return s.Store.UnlockNickname(ctx, id)
}

// ResetNickname takes away an unsuitable name, and keeps it away: otherwise it could come straight
// back.
func (s *Service) ResetNickname(ctx context.Context, id ids.UUID) error {
	return s.Store.LockNickname(ctx, id, PlainNickname)
}

// Delete removes an account and everything personal in it, for good. Children nobody else looks
// after go with it.
func (s *Service) Delete(ctx context.Context, id ids.UUID, pass string) error {
	// Deleting an account also deletes the children only they look after, so that needs a password.
	proof := s.prove
	if n, err := s.OnlyAdult(ctx, id); err != nil {
		return err
	} else if n > 0 {
		proof = s.provePassword
	}
	if _, err := proof(ctx, id, pass); err != nil {
		return err
	}
	return s.Store.InTx(ctx, func(ctx context.Context) error {
		after, err := s.leaveFamily(ctx, id)
		if err != nil {
			return err
		}
		if err := s.erase(ctx, id); err != nil {
			return err
		}
		return after(ctx)
	})
}

// prove checks that whoever is asking is the account's owner, not just somebody at their signed-in
// browser. An account with a password types it. One with only Google must have signed in with
// Google in the last GoogleFresh. A child has none of these powers.
func (s *Service) prove(ctx context.Context, id ids.UUID, pass string) (Method, error) {
	m, err := s.Store.MethodOf(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return s.fresh(ctx, id)
	} else if err != nil {
		return Method{}, err
	}
	if m.Username != "" {
		return Method{}, ErrNotFound
	}
	if ok, err := s.Verify(pass, m.SecretHash); err != nil {
		return Method{}, err
	} else if !ok {
		s.record(ctx, "password_wrong", &id)
		return Method{}, ErrWrong
	}
	return m, nil
}

// record notes an event. A failure to is no reason to turn anybody away.
func (s *Service) record(ctx context.Context, kind string, id *ids.UUID) {
	_ = s.Store.Record(ctx, kind, id, s.Now())
}

func day(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }
