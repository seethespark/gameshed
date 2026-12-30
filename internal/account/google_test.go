package account_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/nickname"
	"gameshed/internal/password"
)

var sam = account.GoogleIdentity{Subject: "google-sam", Email: "Sam@Example.com"}

// googler is somebody who joined with Google and has no password.
func (w *world) googler(g account.GoogleIdentity) (account.Account, string) {
	w.t.Helper()
	ses, err := w.JoinWithGoogle(w.ctx, g, "Vole")
	w.is("JoinWithGoogle", err, nil)
	a, err := w.Who(w.ctx, ses)
	w.is("Who", err, nil)
	return a, ses
}

func (w *world) in(ses string) context.Context { return account.WithSession(w.ctx, ses) }

func TestJoiningWithGoogle(t *testing.T) {
	w := newWorld(t)
	ses, link, err := w.FindGoogle(w.ctx, sam)
	if ses != "" || !link.IsZero() || err != nil {
		t.Fatalf("somebody new = %q, %v, %v", ses, link, err)
	}
	if _, err := w.store.MethodByGoogle(w.ctx, sam.Subject); !errors.Is(err, account.ErrNotFound) {
		t.Error("something was kept before they said who they are")
	}
	a, _ := w.googler(sam)
	if a.Nickname != "Vole" {
		t.Errorf("nickname = %q", a.Nickname)
	}
	m, err := w.store.MethodByGoogle(w.ctx, sam.Subject)
	if err != nil || m.Email != addr || m.VerifiedAt == nil || m.SecretHash != "" {
		t.Errorf("method = %+v, %v", m, err)
	}
	// Next time, the subject is enough, whatever the address has become.
	ses, _, err = w.FindGoogle(w.ctx, account.GoogleIdentity{Subject: sam.Subject, Email: "moved@example.com"})
	w.is("signing in", err, nil)
	if got, err := w.Who(w.ctx, ses); err != nil || got.ID != a.ID {
		t.Errorf("signed in as %+v, %v", got, err)
	}
	// Joining twice makes one account.
	ses, err = w.JoinWithGoogle(w.ctx, sam, "Another")
	w.is("joining again", err, nil)
	if got, _ := w.Who(w.ctx, ses); got.ID != a.ID || got.Nickname != "Vole" {
		t.Errorf("a second account: %+v", got)
	}
	// A password can't be used on it, and the answer gives nothing away.
	_, err = w.SignIn(w.ctx, addr, good)
	w.is("a password on a Google account", err, account.ErrWrong)

	w.is("a bad nickname", second2(w.JoinWithGoogle(w.ctx, account.GoogleIdentity{Subject: "x", Email: "x@example.com"}, "<b>")), nickname.ErrShape)
	w.store.SetActive(a.ID, false)
	_, _, err = w.FindGoogle(w.ctx, sam)
	w.is("a switched-off account", err, account.ErrWrong)
}

// The address alone never opens or joins anything.
func TestAGoogleAddressThatHasAPasswordAsksForIt(t *testing.T) {
	w := newWorld(t)
	a, _ := w.joined()
	ses, link, err := w.FindGoogle(w.ctx, sam)
	if ses != "" || link != a.ID || err != nil {
		t.Fatalf("FindGoogle = %q, %v, %v", ses, link, err)
	}
	w.is("joining instead", second2(w.JoinWithGoogle(w.ctx, sam, "Vole")), account.ErrHasPassword)
	w.is("the wrong password", second2(w.LinkGoogle(w.ctx, a.ID, next, sam)), account.ErrWrong)
	if _, err := w.store.GoogleOf(w.ctx, a.ID); !errors.Is(err, account.ErrNotFound) {
		t.Fatal("linked without the password")
	}
	ses, err = w.LinkGoogle(w.ctx, a.ID, good, sam)
	w.is("LinkGoogle", err, nil)
	if got, _ := w.Who(w.ctx, ses); got.ID != a.ID {
		t.Errorf("signed in as %+v", got)
	}
	ses, _, err = w.FindGoogle(w.ctx, sam)
	if got, _ := w.Who(w.ctx, ses); got.ID != a.ID || err != nil {
		t.Errorf("Google next time: %+v, %v", got, err)
	}
	_, err = w.SignIn(w.ctx, addr, good)
	w.is("the password still works", err, nil)
	w.is("a second Google account", second2(w.LinkGoogle(w.ctx, a.ID, good, account.GoogleIdentity{Subject: "other", Email: "o@example.com"})), account.ErrHasGoogle)
	w.is("CanLink when linked", w.CanLink(w.ctx, a.ID), account.ErrHasGoogle)

	w.is("Join", w.Join(w.ctx, "pat@example.com", good, "Pat"), nil)
	_, l := w.post.last(t)
	pat, err := w.Confirm(w.ctx, l, good)
	w.is("Confirm", err, nil)
	p, _ := w.Who(w.ctx, pat)
	w.is("somebody else's Google", second2(w.LinkGoogle(w.ctx, p.ID, good, sam)), account.ErrGoogleTaken)
}

// A stranger joins with your address before you ever come, and never confirms it.
func TestAPlantedAccountDoesNotCatchGoogle(t *testing.T) {
	w := newWorld(t)
	w.is("the stranger joins", w.Join(w.ctx, addr, next, "Stranger"), nil)
	_, planted := w.post.last(t)

	ses, link, err := w.FindGoogle(w.ctx, sam)
	if ses != "" || !link.IsZero() || err != nil {
		t.Fatalf("FindGoogle = %q, %v, %v: asked for the stranger's password, or signed in to it", ses, link, err)
	}
	mine, _ := w.googler(sam)
	if mine.Nickname != "Vole" {
		t.Errorf("got the stranger's account: %+v", mine)
	}
	_, err = w.SignIn(w.ctx, addr, next)
	w.is("the stranger's password", err, account.ErrWrong)
	w.is("the stranger's link", second2(w.Confirm(w.ctx, planted, next)), account.ErrLink)

	// And coming back afterwards gets them nowhere either.
	sent := len(*w.post)
	w.is("joining again", w.Join(w.ctx, addr, next, "Stranger"), nil)
	m, _ := w.post.last(t)
	if len(*w.post) != sent+1 || m.template != account.MailAlready || m.to != addr {
		t.Errorf("email = %+v", m)
	}
	_, err = w.SignIn(w.ctx, addr, next)
	w.is("the stranger's password again", err, account.ErrWrong)

	w.is("Forgot", w.Forgot(w.ctx, addr), nil)
	if m, _ := w.post.last(t); m.template != account.MailUsesGoogle || m.link != "/sign-in" {
		t.Errorf("email = %+v", m)
	}
}

func TestAFreshGoogleSignInStandsForAPassword(t *testing.T) {
	w := newWorld(t)
	a, ses := w.googler(sam)
	other := account.GoogleIdentity{Subject: "google-pat", Email: "pat@example.com"}
	_, pats := w.googler(other)

	add := func(ctx context.Context, name string) error {
		_, err := w.AddChild(ctx, a.ID, "", "Newt", name, true)
		return err
	}
	w.is("fresh", add(w.in(ses), "newt-one"), nil)
	w.is("no session", add(w.ctx, "newt-two"), account.ErrCheckGoogle)
	w.is("somebody else's session", add(w.in(pats), "newt-two"), account.ErrCheckGoogle)
	w.is("a made-up session", add(w.in("nonsense"), "newt-two"), account.ErrCheckGoogle)

	w.now = w.now.Add(account.GoogleFresh - time.Second)
	w.is("just under five minutes", add(w.in(ses), "newt-three"), nil)
	w.now = w.now.Add(time.Second)
	_, err := w.Who(w.ctx, ses) // using the session doesn't make it fresh
	w.is("Who", err, nil)
	kid, _ := w.Family(w.ctx, a.ID)
	child := kid.Children()[0].ID
	w.is("adding", add(w.in(ses), "newt-four"), account.ErrCheckGoogle)
	w.is("friends", w.LetPlay(w.in(ses), a.ID, child, true, ""), account.ErrCheckGoogle)
	w.is("deleting a child", w.DeleteChild(w.in(ses), a.ID, child, ""), account.ErrCheckGoogle)
	w.is("inviting", second2(w.Invite(w.in(ses), a.ID, "")), account.ErrCheckGoogle)
	w.is("removing", w.RemoveAdult(w.in(ses), a.ID, ""), account.ErrCheckGoogle)
	w.is("adding a password", second2(w.AddPassword(w.in(ses), a.ID, next)), account.ErrCheckGoogle)
	w.is("deleting", w.Delete(w.in(ses), a.ID, ""), account.ErrCheckGoogle)
	w.is("stopping friends needs nothing", w.LetPlay(w.ctx, a.ID, child, false, ""), nil)

	// Checking again must be the same Google account.
	w.is("another Google account", second2(w.ConfirmWithGoogle(w.ctx, a.ID, ses, other)), account.ErrOtherGoogle)
	again, err := w.ConfirmWithGoogle(w.ctx, a.ID, ses, sam)
	w.is("ConfirmWithGoogle", err, nil)
	if w.signedIn(ses) || !w.signedIn(again) {
		t.Error("the old session wasn't replaced")
	}
	w.is("deleting, checked", w.Delete(w.in(again), a.ID, ""), nil)
	_, err = w.store.MethodByGoogle(w.ctx, sam.Subject)
	w.is("the subject afterwards", err, account.ErrNotFound)
}

// Where there is a password, Google is no way round it.
func TestAPasswordIsStillAskedFor(t *testing.T) {
	w := newWorld(t)
	a, _ := w.joined()
	ses, err := w.LinkGoogle(w.ctx, a.ID, good, sam)
	w.is("LinkGoogle", err, nil)
	ses, _, err = w.FindGoogle(w.ctx, sam)
	w.is("a fresh Google sign-in", err, nil)
	w.is("deleting without it", w.Delete(w.in(ses), a.ID, ""), account.ErrWrong)
	w.is("inviting without it", second2(w.Invite(w.in(ses), a.ID, "")), account.ErrWrong)
}

func TestNobodyRemovesTheirOnlyWayIn(t *testing.T) {
	w := newWorld(t)
	a, ses := w.googler(sam)
	w.is("disconnecting the only way in", second2(w.DisconnectGoogle(w.in(ses), a.ID, "")), account.ErrOnlyWayIn)
	w.is("changing a password that isn't there", second2(w.ChangePassword(w.in(ses), a.ID, "", next)), account.ErrNotFound)

	w.is("a weak password", second2(w.AddPassword(w.in(ses), a.ID, "short")), password.ErrTooShort)
	elsewhere, _, _ := w.FindGoogle(w.ctx, sam)
	ways, err := w.Ways(w.in(ses), a.ID)
	if err != nil || ways != (account.Ways{Google: true, Fresh: true}) {
		t.Errorf("Ways = %+v, %v", ways, err)
	}
	now, err := w.AddPassword(w.in(ses), a.ID, next)
	w.is("AddPassword", err, nil)
	if w.signedIn(ses) || w.signedIn(elsewhere) || !w.signedIn(now) {
		t.Error("adding a password didn't end the other sessions")
	}
	ways, err = w.Ways(w.in(now), a.ID)
	if err != nil || !ways.Password || !ways.Google {
		t.Errorf("Ways = %+v, %v", ways, err)
	}
	_, err = w.SignIn(w.ctx, addr, next)
	w.is("the new password", err, nil)
	w.is("adding a second", second2(w.AddPassword(w.in(now), a.ID, good)), account.ErrHasPassword)

	w.is("disconnecting without the password", second2(w.DisconnectGoogle(w.in(now), a.ID, good)), account.ErrWrong)
	other, _, _ := w.FindGoogle(w.ctx, sam)
	left, err := w.DisconnectGoogle(w.ctx, a.ID, next)
	w.is("DisconnectGoogle", err, nil)
	if w.signedIn(other) || !w.signedIn(left) {
		t.Error("disconnecting didn't end the other sessions")
	}
	if ses, link, _ := w.FindGoogle(w.ctx, sam); ses != "" || link != a.ID {
		t.Error("Google still gets in")
	}
}

// Somebody taking an account back by email doesn't leave an intruder's Google on it.
func TestAResetDropsAGoogleAccountWithAnotherAddress(t *testing.T) {
	for _, c := range []struct {
		email string
		stays bool
	}{{addr, true}, {"intruder@example.com", false}} {
		w := newWorld(t)
		a, _ := w.joined()
		g := account.GoogleIdentity{Subject: "s", Email: c.email}
		_, err := w.LinkGoogle(w.ctx, a.ID, good, g)
		w.is("LinkGoogle", err, nil)
		w.is("Forgot", w.Forgot(w.ctx, addr), nil)
		_, link := w.post.last(t)
		_, err = w.ResetPassword(w.ctx, link, next)
		w.is("ResetPassword", err, nil)
		_, err = w.store.GoogleOf(w.ctx, a.ID)
		if (err == nil) != c.stays {
			t.Errorf("%s after a reset: %v", c.email, err)
		}
	}
}

func TestAChildNeverUsesGoogle(t *testing.T) {
	w := newWorld(t)
	mum := w.person(addr)
	child, _, ses := w.kid(mum, "newt")
	w.is("CanLink", w.CanLink(w.ctx, child.ID), account.ErrNotFound)
	w.is("LinkGoogle", second2(w.LinkGoogle(w.ctx, child.ID, good, account.GoogleIdentity{Subject: "k", Email: "k@example.com"})), account.ErrNotFound)
	w.is("AddPassword", second2(w.AddPassword(w.in(ses), child.ID, next)), account.ErrNotFound)
	w.is("DisconnectGoogle", second2(w.DisconnectGoogle(w.in(ses), child.ID, good)), account.ErrNotFound)
	w.is("ConfirmWithGoogle", second2(w.ConfirmWithGoogle(w.ctx, child.ID, ses, sam)), account.ErrOtherGoogle)
}

func TestGoogleEventsAreRecorded(t *testing.T) {
	w := newWorld(t)
	a, ses := w.googler(sam)
	_, _, err := w.FindGoogle(w.ctx, sam)
	w.is("FindGoogle", err, nil)
	_, err = w.AddPassword(w.in(ses), a.ID, next)
	w.is("AddPassword", err, nil)
	_, err = w.DisconnectGoogle(w.ctx, a.ID, next)
	w.is("Disconnect", err, nil)
	_, err = w.LinkGoogle(w.ctx, a.ID, next, sam)
	w.is("LinkGoogle", err, nil)
	w.GoogleFailed(w.ctx)
	var got []string
	for _, e := range w.store.Events() {
		got = append(got, e.Kind)
	}
	want := []string{"joined_google", "signed_in_google", "password_added", "google_disconnected", "google_connected", "google_failed"}
	for _, k := range want {
		if !slices.Contains(got, k) {
			t.Errorf("no %s in %v", k, got)
		}
	}
}

func second2[T any](_ T, err error) error { return err }
