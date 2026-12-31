package account

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/nickname"
)

// Signing in with Google (specs/google-sign-in.md). Everything here trusts its GoogleIdentity, so
// it must only ever be given one that package google has checked.
//
// Accounts are matched on the subject. An address never opens or joins an account by itself.
//
// An account with no password can only get a session from Google, so the age of its session is the
// age of its last Google sign-in. Keep it that way: fresh depends on it.

// GoogleFresh is how long a Google sign-in stands in for a password.
const GoogleFresh = 5 * time.Minute

var (
	// ErrCheckGoogle is an account with no password whose Google sign-in is too old.
	ErrCheckGoogle = code.New("account.check_google")
	// ErrOtherGoogle is a different Google account from the one connected.
	ErrOtherGoogle = code.New("account.other_google")
	// ErrGoogleTaken is a Google account that somebody else's account uses.
	ErrGoogleTaken = code.New("account.google_taken")
	// ErrHasGoogle is an account that already has a Google account.
	ErrHasGoogle = code.New("account.has_google")
	// ErrHasPassword is an account that has a password, which must be typed first.
	ErrHasPassword = code.New("account.has_password")
	// ErrNeedsPassword is a change to a family, or one that would delete a child, by somebody with
	// no password. A Google sign-in isn't enough: a child at their computer could pass one.
	ErrNeedsPassword = code.New("account.needs_password")
	// ErrOnlyWayIn is removing the only way into an account.
	ErrOnlyWayIn = code.New("account.only_way_in")
)

// GoogleIdentity is who Google says somebody is, with an address it has verified.
type GoogleIdentity struct{ Subject, Email string }

// Ways is how an account can be got into.
type Ways struct {
	Password bool
	Google   bool
	// Fresh is a Google sign-in recent enough to stand in for a password that isn't there.
	Fresh bool
}

type sessionKey struct{}

// WithSession says which session is asking, for the changes an account without a password may
// only make just after signing in with Google. Without it they are all refused.
func WithSession(ctx context.Context, session string) context.Context {
	return context.WithValue(ctx, sessionKey{}, session)
}

// fresh is the Google method of an account whose session came from Google a moment ago.
func (s *Service) fresh(ctx context.Context, id ids.UUID) (Method, error) {
	g, err := s.Store.GoogleOf(ctx, id)
	if err != nil {
		return Method{}, err
	}
	token, _ := ctx.Value(sessionKey{}).(string)
	ses, err := s.Store.Session(ctx, ids.HashToken(token))
	if errors.Is(err, ErrNotFound) || err == nil && (ses.AccountID != id || s.Now().Sub(ses.CreatedAt) >= GoogleFresh) {
		return Method{}, ErrCheckGoogle
	}
	return g, err
}

// Ways says how somebody signs in.
func (s *Service) Ways(ctx context.Context, id ids.UUID) (w Ways, err error) {
	if _, err := s.Store.MethodOf(ctx, id); err == nil {
		w.Password = true
	} else if !errors.Is(err, ErrNotFound) {
		return w, err
	}
	switch _, err := s.Store.GoogleOf(ctx, id); {
	case errors.Is(err, ErrNotFound):
		return w, nil
	case err != nil:
		return w, err
	}
	w.Google = true
	if !w.Password {
		_, err := s.fresh(ctx, id)
		if w.Fresh = err == nil; err != nil && !errors.Is(err, ErrCheckGoogle) {
			return w, err
		}
	}
	return w, nil
}

// provePassword is prove where only a typed password will do.
func (s *Service) provePassword(ctx context.Context, id ids.UUID, pass string) (Method, error) {
	if _, err := s.Store.MethodOf(ctx, id); errors.Is(err, ErrNotFound) {
		return Method{}, ErrNeedsPassword
	} else if err != nil {
		return Method{}, err
	}
	return s.prove(ctx, id, pass)
}

// OnlyAdult counts the children somebody alone looks after, who go if they do.
func (s *Service) OnlyAdult(ctx context.Context, id ids.UUID) (n int, err error) {
	f, err := s.Store.FamilyOf(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	for _, c := range f.Children() {
		if gs := f.Guardians(c.ID); len(gs) == 1 && gs[0].Guardian == id {
			n++
		}
	}
	return n, nil
}

// signInGoogle starts a session for an account that Google has just vouched for.
func (s *Service) signInGoogle(ctx context.Context, id ids.UUID) (string, error) {
	a, err := s.Store.Account(ctx, id)
	if err != nil {
		return "", err
	}
	if !a.Active {
		s.record(ctx, "sign_in_failed", &id)
		return "", ErrWrong
	}
	_ = s.Store.Tidy(ctx, s.Now())
	return s.begin(ctx, id, "signed_in_google")
}

// passwordFor is the confirmed password account at an address, or ErrNotFound. One nobody has
// confirmed doesn't count: nobody has shown that the address is theirs, and Google has.
func (s *Service) passwordFor(ctx context.Context, email string) (Method, error) {
	m, err := s.Store.MethodByEmail(ctx, email)
	if err == nil && m.VerifiedAt == nil {
		return m, ErrNotFound
	}
	return m, err
}

// FindGoogle is what happens when somebody arrives from Google. They are signed in, or link is
// the account at their address whose password is needed first, or neither: they are new, and
// nothing has been kept.
func (s *Service) FindGoogle(ctx context.Context, g GoogleIdentity) (session string, link ids.UUID, err error) {
	email, err := CleanEmail(g.Email)
	if err != nil {
		return "", link, err
	}
	m, err := s.Store.MethodByGoogle(ctx, g.Subject)
	if err == nil {
		a, err := s.Store.Account(ctx, m.AccountID)
		if err != nil {
			return "", link, err
		}
		if !a.Active { // Google has proved who they are, so they may be told
			if err := s.refuseGoogle(ctx, email, g.Subject); err != nil {
				return "", link, err
			}
		}
		session, err = s.signInGoogle(ctx, m.AccountID)
		return session, link, err
	} else if !errors.Is(err, ErrNotFound) {
		return "", link, err
	}
	if err := s.refuseGoogle(ctx, email, g.Subject); err != nil {
		return "", link, err
	}
	m, err = s.passwordFor(ctx, email)
	if errors.Is(err, ErrNotFound) {
		return "", link, nil
	}
	return "", m.AccountID, err
}

// JoinWithGoogle makes an account for somebody new who has said they are old enough. An
// unconfirmed account at their address is deleted, so that whoever made it has nothing.
func (s *Service) JoinWithGoogle(ctx context.Context, g GoogleIdentity, nick string) (session string, err error) {
	email, err := CleanEmail(g.Email)
	if err != nil {
		return "", err
	}
	if nick, err = nickname.Clean(nick); err != nil {
		return "", err
	}
	now := s.Now()
	if _, err := s.Store.MethodByGoogle(ctx, g.Subject); errors.Is(err, ErrNotFound) {
		if err := s.refuseGoogle(ctx, email, g.Subject); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if m, err := s.Store.MethodByGoogle(ctx, g.Subject); err == nil {
			session, err = s.signInGoogle(ctx, m.AccountID)
			return err
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		switch m, err := s.Store.MethodByEmail(ctx, email); {
		case errors.Is(err, ErrNotFound):
		case err != nil:
			return err
		case m.VerifiedAt != nil:
			return ErrHasPassword
		default:
			if err := s.erase(ctx, m.AccountID); err != nil {
				return err
			}
		}
		a := Account{ID: ids.NewAt(now, rand.Reader), Nickname: nick, Active: true, LastUsedOn: day(now)}
		m := Method{ID: ids.NewAt(now, rand.Reader), AccountID: a.ID, Email: email, Subject: g.Subject, VerifiedAt: &now}
		if err := s.Store.Create(ctx, a, m); err != nil {
			return err
		}
		session, err = s.begin(ctx, a.ID, "joined_google")
		return err
	})
	if err != nil {
		return "", err
	}
	return session, nil
}

// CanLink reports whether Google can be added to an account: it must have a password, which will
// be asked for, and no Google account yet.
func (s *Service) CanLink(ctx context.Context, id ids.UUID) error {
	m, err := s.Store.MethodOf(ctx, id)
	if err != nil {
		return err
	}
	if m.Username != "" {
		return ErrNotFound
	}
	if _, err := s.Store.GoogleOf(ctx, id); err == nil {
		return ErrHasGoogle
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

// LinkGoogle adds Google to a password account, once its password is given, and signs them in.
func (s *Service) LinkGoogle(ctx context.Context, id ids.UUID, pass string, g GoogleIdentity) (session string, err error) {
	email, err := CleanEmail(g.Email)
	if err != nil {
		return "", err
	}
	if err := s.CanLink(ctx, id); err != nil {
		return "", err
	}
	m, err := s.prove(ctx, id, pass)
	if err != nil {
		return "", err
	}
	a, err := s.Store.Account(ctx, id)
	if err != nil {
		return "", err
	}
	if !a.Active || m.VerifiedAt == nil {
		return "", ErrWrong
	}
	if err := s.refuseGoogle(ctx, email, g.Subject); err != nil {
		return "", err
	}
	now := s.Now()
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.Store.AddMethod(ctx, Method{ID: ids.NewAt(now, rand.Reader), AccountID: id, Email: email, Subject: g.Subject, VerifiedAt: &now}); errors.Is(err, ErrTaken) {
			return ErrGoogleTaken
		} else if err != nil {
			return err
		}
		session, err = s.begin(ctx, id, "google_connected")
		return err
	})
	if err != nil {
		return "", err
	}
	s.Notify(ctx, id, MailGoogleConnected)
	return session, nil
}

// ConfirmWithGoogle is a fresh Google sign-in by somebody already signed in. It must be their own
// Google account. The new session replaces the old.
func (s *Service) ConfirmWithGoogle(ctx context.Context, id ids.UUID, old string, g GoogleIdentity) (session string, err error) {
	m, err := s.Store.MethodByGoogle(ctx, g.Subject)
	if errors.Is(err, ErrNotFound) || err == nil && m.AccountID != id {
		return "", ErrOtherGoogle
	} else if err != nil {
		return "", err
	}
	if session, err = s.signInGoogle(ctx, id); err != nil {
		return "", err
	}
	return session, s.SignOut(ctx, old)
}

// refuseGoogle is ErrKeptOut for somebody kept out whom Google vouches for.
func (s *Service) refuseGoogle(ctx context.Context, email, subject string) error {
	if out, err := s.isOut(ctx, email, subject); err != nil || !out {
		return err
	}
	s.record(ctx, eventRefused, nil)
	return ErrKeptOut
}

func (s *Service) endGoogle(ctx context.Context, id ids.UUID) error {
	if err := s.Store.EndGoogle(ctx, id); err != nil {
		return err
	}
	return s.Store.Record(ctx, "google_disconnected", &id, s.Now())
}

// DisconnectGoogle stops Google getting into an account that has a password as well. It signs out
// everywhere, in case it was somebody else's Google, and returns a new session.
func (s *Service) DisconnectGoogle(ctx context.Context, id ids.UUID, pass string) (session string, err error) {
	switch m, err := s.Store.MethodOf(ctx, id); {
	case errors.Is(err, ErrNotFound):
		return "", ErrOnlyWayIn
	case err != nil:
		return "", err
	case m.Username != "":
		return "", ErrNotFound
	}
	if _, err := s.prove(ctx, id, pass); err != nil {
		return "", err
	}
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		if err := s.endGoogle(ctx, id); err != nil {
			return err
		}
		if err := s.Store.EndSessions(ctx, id); err != nil {
			return err
		}
		session, err = s.begin(ctx, id, "signed_in")
		return err
	})
	if err == nil {
		s.Notify(ctx, id, MailGoogleDisconnected)
	}
	return session, err
}

// AddPassword gives a first password to an account that only has Google, just after a Google
// sign-in. It signs out everywhere else.
func (s *Service) AddPassword(ctx context.Context, id ids.UUID, pass string) (session string, err error) {
	switch m, err := s.Store.MethodOf(ctx, id); {
	case err == nil && m.Username != "":
		return "", ErrNotFound // a child
	case err == nil:
		return "", ErrHasPassword
	case !errors.Is(err, ErrNotFound):
		return "", err
	}
	g, err := s.fresh(ctx, id)
	if err != nil {
		return "", err
	}
	if err := s.refuseGoogle(ctx, g.Email, ""); err != nil {
		return "", err
	}
	if err := s.Check(ctx, pass, g.Email); err != nil {
		return "", err
	}
	hash, err := s.Hash(pass)
	if err != nil {
		return "", err
	}
	now := s.Now()
	m := Method{ID: ids.NewAt(now, rand.Reader), AccountID: id, Email: g.Email, VerifiedAt: g.VerifiedAt, SecretHash: hash}
	err = s.Store.InTx(ctx, func(ctx context.Context) error {
		// An unconfirmed account at the address is nobody's, as when joining.
		if o, err := s.Store.MethodByEmail(ctx, g.Email); err == nil && o.VerifiedAt == nil {
			if err := s.erase(ctx, o.AccountID); err != nil {
				return err
			}
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.Store.AddMethod(ctx, m); err != nil {
			return err
		}
		session, err = s.newPassword(ctx, m, hash, "password_added")
		return err
	})
	if err != nil {
		return "", err
	}
	s.Notify(ctx, id, MailPasswordAdded)
	return session, nil
}

// GoogleFailed notes a sign-in with Google that didn't work, for the success signal.
func (s *Service) GoogleFailed(ctx context.Context) { s.record(ctx, "google_failed", nil) }
