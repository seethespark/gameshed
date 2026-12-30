package account_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/account/mem"
	"gameshed/internal/ids"
	"gameshed/internal/nickname"
	"gameshed/internal/password"
)

const (
	addr = "sam@example.com"
	good = "purple kettle on the third"
	next = "seven quiet geese in a row"
)

type mail struct{ template, to, link string }

type post []mail

func (p *post) Send(_ context.Context, template, to string, _ ids.UUID, link string) error {
	*p = append(*p, mail{template, to, link})
	return nil
}

// last is the newest email, and the secret in its link.
func (p post) last(t *testing.T) (mail, string) {
	t.Helper()
	if len(p) == 0 {
		t.Fatal("no email was sent")
	}
	m := p[len(p)-1]
	_, secret, _ := strings.Cut(m.link, "?link=")
	return m, secret
}

type world struct {
	*account.Service
	t     *testing.T
	store account.Store
	hold  func(ids.UUID) // gives an account a role
	post  *post
	now   time.Time
	ctx   context.Context
}

func newWorld(t *testing.T) *world {
	store := mem.New()
	return newWorldOn(t, store, store.Hold)
}

func newWorldOn(t *testing.T, store account.Store, hold func(ids.UUID)) *world {
	w := &world{t: t, store: store, hold: hold, post: &post{}, now: time.Now(), ctx: context.Background()}
	w.Service = account.New(w.store, w.post)
	w.Hash, w.Now = password.HashForTests, func() time.Time { return w.now }
	w.Check = func(_ context.Context, p string, _ ...string) error {
		if len(p) < password.MinLength {
			return password.ErrTooShort
		}
		return nil
	}
	return w
}

func (w *world) is(what string, err, want error) {
	w.t.Helper()
	if !errors.Is(err, want) {
		w.t.Errorf("%s = %v, want %v", what, err, want)
	}
}

// joined is a confirmed player, and their session.
func (w *world) joined() (account.Account, string) {
	w.t.Helper()
	w.is("Join", w.Join(w.ctx, addr, good, "Sam"), nil)
	_, link := w.post.last(w.t)
	ses, err := w.Confirm(w.ctx, link, good)
	w.is("Confirm", err, nil)
	a, err := w.Who(w.ctx, ses)
	w.is("Who", err, nil)
	return a, ses
}

func TestJoinConfirmAndSignIn(t *testing.T) {
	w := newWorld(t)
	w.is("Join", w.Join(w.ctx, "  Sam@Example.com ", good, " Sam  the Moth "), nil)
	m, link := w.post.last(t)
	if m.template != account.MailConfirm || m.to != addr || !strings.HasPrefix(m.link, "/confirm?link=") {
		t.Errorf("email = %+v", m)
	}
	_, err := w.SignIn(w.ctx, addr, good)
	w.is("signing in before confirming", err, account.ErrUnconfirmed)
	_, err = w.Confirm(w.ctx, link, "the wrong password here")
	w.is("confirming with the wrong password", err, account.ErrWrong)
	ses, err := w.Confirm(w.ctx, link, good)
	w.is("Confirm", err, nil)
	if a, err := w.Who(w.ctx, ses); err != nil || a.Nickname != "Sam the Moth" {
		t.Errorf("Who = %+v, %v", a, err)
	}
	_, err = w.Confirm(w.ctx, link, good)
	w.is("the same link twice", err, account.ErrLink)
	ses2, err := w.SignIn(w.ctx, "SAM@example.com", good)
	w.is("SignIn", err, nil)
	if ses2 == ses {
		t.Error("two sign-ins shared a session")
	}
	w.is("SignOut", w.SignOut(w.ctx, ses2), nil)
	_, err = w.Who(w.ctx, ses2)
	w.is("after signing out", err, account.ErrSignedOut)
	if _, err := w.Who(w.ctx, ses); err != nil {
		t.Error("signing out of one browser signed out the other")
	}
}

func TestJoinRefuses(t *testing.T) {
	w := newWorld(t)
	w.is("no address", w.Join(w.ctx, "sam", good, "Sam"), account.ErrEmail)
	w.is("a name in the address", w.Join(w.ctx, "Sam <sam@example.com>", good, "Sam"), account.ErrEmail)
	w.is("a header injection", w.Join(w.ctx, "sam@example.com\r\nBcc: x@example.com", good, "Sam"), account.ErrEmail)
	w.is("a short password", w.Join(w.ctx, addr, "short", "Sam"), password.ErrTooShort)
	w.is("a blocked name", w.Join(w.ctx, addr, good, "admin"), nickname.ErrBlocked)
	if len(*w.post) != 0 {
		t.Errorf("sent %v", *w.post)
	}
}

// Joining says the same whether or not the address is taken. Its owner is told by email.
func TestJoiningNeverSaysWhoHasAnAccount(t *testing.T) {
	w := newWorld(t)
	a, ses := w.joined()
	w.is("joining again", w.Join(w.ctx, addr, "a stranger's password", "Stranger"), nil)
	if m, _ := w.post.last(t); m.template != account.MailAlready || m.to != addr {
		t.Errorf("email = %+v", m)
	}
	if got, err := w.Who(w.ctx, ses); err != nil || got.Nickname != a.Nickname {
		t.Errorf("a stranger changed the account: %+v, %v", got, err)
	}
	_, err := w.SignIn(w.ctx, addr, "a stranger's password")
	w.is("the stranger's password", err, account.ErrWrong)
}

// A stranger joins with somebody else's address and waits. The owner's click must not let them in.
func TestAStrangerCannotPlantAPassword(t *testing.T) {
	w := newWorld(t)
	w.is("the stranger joins", w.Join(w.ctx, addr, "a stranger's password", "Stranger"), nil)
	_, planted := w.post.last(t)
	_, err := w.Confirm(w.ctx, planted, good)
	w.is("the owner clicks, but doesn't know the password", err, account.ErrWrong)

	w.is("the owner joins properly", w.Join(w.ctx, addr, good, "Sam"), nil)
	_, link := w.post.last(t)
	_, err = w.Confirm(w.ctx, planted, "a stranger's password")
	w.is("the stranger's old link", err, account.ErrLink)
	ses, err := w.Confirm(w.ctx, link, good)
	w.is("the owner's link", err, nil)
	if a, _ := w.Who(w.ctx, ses); a.Nickname != "Sam" {
		t.Errorf("nickname = %q", a.Nickname)
	}
	_, err = w.SignIn(w.ctx, addr, "a stranger's password")
	w.is("the stranger's password", err, account.ErrWrong)
}

func TestSignInNeverSaysWhy(t *testing.T) {
	w := newWorld(t)
	a, _ := w.joined()
	hashed := 0
	w.Hash = func(p string) (string, error) { hashed++; return password.HashForTests(p) }
	_, err := w.SignIn(w.ctx, "nobody@example.com", good)
	w.is("an unknown address", err, account.ErrWrong)
	_, err = w.SignIn(w.ctx, "not an address", good)
	w.is("not an address", err, account.ErrWrong)
	if hashed != 2 {
		t.Errorf("misses did %d hashes, want one each, or their speed gives them away", hashed)
	}
	_, err = w.SignIn(w.ctx, addr, "the wrong password here")
	w.is("a wrong password", err, account.ErrWrong)
	w.is("SetActive", w.store.SetActive(w.ctx, a.ID, false), nil)
	_, err = w.SignIn(w.ctx, addr, good)
	w.is("an account that's switched off", err, account.ErrWrong)
}

func TestSessionsLastNinetyDaysFromTheLastVisit(t *testing.T) {
	w := newWorld(t)
	_, ses := w.joined()
	for range 5 { // more than a year of visits, 80 days apart
		w.now = w.now.Add(80 * 24 * time.Hour)
		a, err := w.Who(w.ctx, ses)
		w.is("80 days later", err, nil)
		w.now = w.now.Add(time.Second)
		if a, _ = w.Who(w.ctx, ses); a.LastUsedOn != w.now.UTC().Truncate(24*time.Hour) {
			t.Errorf("last used on %v, and it is %v", a.LastUsedOn, w.now)
		}
	}
	w.now = w.now.Add(account.SessionTTL + time.Second)
	_, err := w.Who(w.ctx, ses)
	w.is("90 days after the last visit", err, account.ErrSignedOut)
}

func TestSwitchingAnAccountOffEndsItsSessions(t *testing.T) {
	w := newWorld(t)
	a, ses := w.joined()
	w.is("SetActive", w.store.SetActive(w.ctx, a.ID, false), nil)
	_, err := w.Who(w.ctx, ses)
	w.is("Who", err, account.ErrSignedOut)
}

func TestResettingAPassword(t *testing.T) {
	w := newWorld(t)
	_, old := w.joined()
	sent := len(*w.post)
	w.is("an unknown address", w.Forgot(w.ctx, "nobody@example.com"), nil)
	if len(*w.post) != sent {
		t.Error("emailed somebody with no account")
	}
	w.is("Forgot", w.Forgot(w.ctx, addr), nil)
	w.is("Forgot again", w.Forgot(w.ctx, addr), nil)
	_, first := (*w.post)[:len(*w.post)-1].last(t)
	m, link := w.post.last(t)
	if m.template != account.MailReset || !strings.HasPrefix(m.link, "/reset?link=") {
		t.Errorf("email = %+v", m)
	}
	_, err := w.Confirm(w.ctx, link, good)
	w.is("a reset link used to confirm", err, account.ErrLink)
	_, err = w.ResetPassword(w.ctx, link, "short")
	w.is("a short password", err, password.ErrTooShort)
	ses, err := w.ResetPassword(w.ctx, link, next)
	w.is("ResetPassword", err, nil)
	_, err = w.Who(w.ctx, ses)
	w.is("the new session", err, nil)
	_, err = w.Who(w.ctx, old)
	w.is("the session from before", err, account.ErrSignedOut)
	_, err = w.ResetPassword(w.ctx, link, good)
	w.is("the link again", err, account.ErrLink)
	_, err = w.ResetPassword(w.ctx, first, good)
	w.is("the earlier link", err, account.ErrLink)
	_, err = w.SignIn(w.ctx, addr, good)
	w.is("the old password", err, account.ErrWrong)

	w.is("Forgot", w.Forgot(w.ctx, addr), nil)
	_, late := w.post.last(t)
	w.now = w.now.Add(account.ResetTTL)
	_, err = w.ResetPassword(w.ctx, late, good)
	w.is("an hour later", err, account.ErrLink)
}

func TestChangingAPassword(t *testing.T) {
	w := newWorld(t)
	a, old := w.joined()
	_, err := w.ChangePassword(w.ctx, a.ID, "the wrong password here", next)
	w.is("without the current one", err, account.ErrWrong)
	ses, err := w.ChangePassword(w.ctx, a.ID, good, next)
	w.is("ChangePassword", err, nil)
	_, err = w.Who(w.ctx, old)
	w.is("other browsers", err, account.ErrSignedOut)
	_, err = w.Who(w.ctx, ses)
	w.is("this browser", err, nil)
	_, err = w.SignIn(w.ctx, addr, next)
	w.is("the new password", err, nil)
}

func TestDeleting(t *testing.T) {
	w := newWorld(t)
	a, ses := w.joined()
	w.is("with the wrong password", w.Delete(w.ctx, a.ID, "the wrong password here"), account.ErrWrong)
	w.is("Delete", w.Delete(w.ctx, a.ID, good), nil)
	_, err := w.Who(w.ctx, ses)
	w.is("the session", err, account.ErrSignedOut)
	_, err = w.SignIn(w.ctx, addr, good)
	w.is("the password", err, account.ErrWrong)
	w.is("joining again", w.Join(w.ctx, addr, good, "Sam"), nil)
	if m, _ := w.post.last(t); m.template != account.MailConfirm {
		t.Errorf("email = %+v", m)
	}
}

func TestEventsAreRecorded(t *testing.T) {
	w := newWorld(t)
	w.joined()
	w.SignIn(w.ctx, "nobody@example.com", good)
	w.SignIn(w.ctx, addr, good)
	var got []string
	for _, e := range w.store.(*mem.Store).Events() {
		got = append(got, e.Kind)
		if (e.Kind == "sign_in_failed") != (e.Account == nil) {
			t.Errorf("%s has account %v", e.Kind, e.Account)
		}
	}
	if want := []string{"joined", "confirmed", "sign_in_failed", "signed_in"}; !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}
