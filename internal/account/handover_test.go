package account_test

import (
	"slices"
	"testing"

	"gameshed/internal/account"
	"gameshed/internal/password"
)

const young = "newt@example.com"

// handed is a parent, a child, and the secret of the link sent to the young person.
func (w *world) handed() (mum, newt account.Account, username, pass, link string) {
	w.t.Helper()
	mum = w.person("mum@example.com")
	username = "newt"
	newt, pass, _ = w.kid(mum, username)
	w.is("HandOver", w.HandOver(w.ctx, mum.ID, newt.ID, good, " Newt@Example.com ", true), nil)
	m, link := w.post.last(w.t)
	if m.template != account.MailHandover || m.to != young || m.link != "/handover?link="+link {
		w.t.Fatalf("the email = %+v", m)
	}
	return mum, newt, username, pass, link
}

func TestHandingALoginOver(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		mum, newt, username, words, link := w.handed()
		childSession, err := w.SignIn(w.ctx, username, words)
		w.is("the child still signs in while it waits", err, nil)
		if got, err := w.PendingHandover(w.ctx, newt.ID); err != nil || got != young {
			t.Errorf("pending = %q, %v", got, err)
		}
		if held, err := w.HeldAboutChild(w.ctx, mum.ID, newt.ID); err != nil || held.Handover != young || held.Email != "" {
			t.Errorf("held = %+v, %v", held, err)
		}
		if from, err := w.HandoverFrom(w.ctx, link); err != nil || from != mum.Nickname {
			t.Errorf("from = %q, %v", from, err)
		}
		_, err = w.TakeOver(w.ctx, link, "not-newt", next)
		w.is("the wrong username", err, account.ErrHandoverUsername)
		_, err = w.TakeOver(w.ctx, link, username, "short")
		w.is("a short password", err, password.ErrTooShort)
		ses, err := w.TakeOver(w.ctx, link, " NEWT ", next)
		w.is("TakeOver", err, nil)

		if a, err := w.Who(w.ctx, ses); err != nil || a.ID != newt.ID || a.Child {
			t.Errorf("Who = %+v, %v", a, err)
		}
		if w.signedIn(childSession) {
			t.Error("the child's old session still works")
		}
		_, err = w.SignIn(w.ctx, username, words)
		w.is("the username and words", err, account.ErrWrong)
		_, err = w.SignIn(w.ctx, young, next)
		w.is("the new way in", err, nil)
		_, err = w.TakeOver(w.ctx, link, username, next)
		w.is("the link twice", err, account.ErrLink)

		f, err := w.Family(w.ctx, mum.ID)
		w.is("Family", err, nil)
		if len(f.Adults()) != 1 || len(f.Children()) != 0 || !f.IsGrown(newt.ID) || len(f.Members) != 2 {
			t.Errorf("the family = %+v", f)
		}
		w.is("the parent renaming them", w.RenameChild(w.ctx, mum.ID, newt.ID, "Other"), account.ErrNotFound)
		_, err = w.HeldAboutChild(w.ctx, mum.ID, newt.ID)
		w.is("the parent downloading theirs", err, account.ErrNotFound)
		if got := w.templates(2); !slices.Contains(got, account.MailHandedOver) {
			t.Errorf("the parent wasn't told: %v", got)
		}
	})
}

// Somebody who grew up in a family looks after nobody in it.
func TestSomebodyGrownIsNotOneOfTheAdults(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		mum, newt, username, _, link := w.handed()
		_, err := w.TakeOver(w.ctx, link, username, next)
		w.is("TakeOver", err, nil)

		_, err = w.AddChild(w.ctx, newt.ID, next, "Frog", "frog", true)
		w.is("them adding a child", err, account.ErrInFamily)
		_, err = w.Invite(w.ctx, newt.ID, next)
		w.is("them inviting an adult", err, account.ErrInFamily)
		sib, _, _ := w.kid(mum, "frog")
		f, _ := w.Family(w.ctx, mum.ID)
		if g := f.Guardians(sib.ID); len(g) != 1 || g[0].Guardian != mum.ID {
			t.Errorf("a new child is looked after by %+v", g)
		}
		w.is("them looking at a sibling", w.RenameChild(w.ctx, newt.ID, sib.ID, "Toad"), account.ErrNotFound)
		w.is("them removing the parent", w.RemoveAdult(w.ctx, newt.ID, next), account.ErrNotFound)
		w.is("removing them as the other adult", w.RemoveAdult(w.ctx, mum.ID, good), account.ErrNotFound)
		// There's still room for a second adult.
		dad := w.person("dad@example.com")
		inv, err := w.Invite(w.ctx, mum.ID, good)
		w.is("Invite", err, nil)
		w.is("Accept", w.Accept(w.ctx, dad.ID, secret(inv), true), nil)
		w.is("leaving", w.Leave(w.ctx, newt.ID), nil)
		if _, err := w.Family(w.ctx, newt.ID); err == nil {
			t.Error("still in the family")
		}
	})
}

func TestTheOwnerCanTakeThemOutOfTheFamily(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		mum, newt, username, _, link := w.handed()
		_, err := w.TakeOver(w.ctx, link, username, next)
		w.is("TakeOver", err, nil)
		w.is("with the wrong password", w.RemoveGrown(w.ctx, mum.ID, newt.ID, next), account.ErrWrong)
		w.is("them removing themselves this way", w.RemoveGrown(w.ctx, newt.ID, newt.ID, next), account.ErrNotFound)
		w.is("RemoveGrown", w.RemoveGrown(w.ctx, mum.ID, newt.ID, good), nil)
		if f, _ := w.Family(w.ctx, mum.ID); len(f.Members) != 1 {
			t.Errorf("members = %+v", f.Members)
		}
	})
}

// A parent deleting their account leaves the young person's alone.
func TestDeletingTheParentAfterwards(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		mum, newt, username, _, link := w.handed()
		_, err := w.TakeOver(w.ctx, link, username, next)
		w.is("TakeOver", err, nil)
		w.is("Delete", w.Delete(w.ctx, mum.ID, good), nil)
		if w.gone(newt) {
			t.Fatal("their account went too")
		}
		_, err = w.Family(w.ctx, newt.ID)
		w.is("the family", err, account.ErrNotFound)
	})
}

func TestHandingOverNeverSaysWhoHasAnAccount(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		mum := w.person("mum@example.com")
		newt, _, _ := w.kid(mum, "newt")
		w.person("taken@example.com")
		w.is("an address with an account", w.HandOver(w.ctx, mum.ID, newt.ID, good, "taken@example.com", true), nil)
		m, _ := w.post.last(t)
		if m.template != account.MailHandoverTaken || m.to != "taken@example.com" || m.link != "/sign-in" {
			t.Errorf("the email = %+v", m)
		}
		if got, _ := w.PendingHandover(w.ctx, newt.ID); got != "taken@example.com" {
			t.Errorf("the parent's page would differ: %q", got)
		}
	})
}

func TestTheWaitingAddressIsNoWayIn(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		_, _, username, _, link := w.handed()
		// A stranger joins with the address while it waits. They get nothing of the child's.
		w.is("Join", w.Join(w.ctx, young, "a stranger's long password", "Stranger"), nil)
		if m, _ := w.post.last(t); m.template != account.MailConfirm {
			t.Errorf("joining said %+v", m)
		}
		_, err := w.SignIn(w.ctx, young, "a stranger's long password")
		w.is("the stranger", err, account.ErrUnconfirmed)
		_, err = w.TakeOver(w.ctx, link, username, next)
		w.is("TakeOver over an unconfirmed account", err, nil)
		_, err = w.SignIn(w.ctx, young, "a stranger's long password")
		w.is("the stranger afterwards", err, account.ErrWrong)
	})
}

func TestAnAddressThatGainsAnAccountCannotTakeTheLogin(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		_, _, username, words, link := w.handed()
		w.person(young)
		_, err := w.TakeOver(w.ctx, link, username, next)
		w.is("TakeOver", err, account.ErrHandoverTaken)
		_, err = w.SignIn(w.ctx, username, words)
		w.is("the child is as before", err, nil)
	})
}

func TestWhoMayHandALoginOver(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		mum := w.person("mum@example.com")
		username := "newt"
		newt, _, _ := w.kid(mum, username)
		other := w.person("other@example.com")
		w.is("somebody else's parent", w.HandOver(w.ctx, other.ID, newt.ID, good, young, true), account.ErrNotFound)
		w.is("the wrong password", w.HandOver(w.ctx, mum.ID, newt.ID, next, young, true), account.ErrWrong)
		w.is("not said to be 13", w.HandOver(w.ctx, mum.ID, newt.ID, good, young, false), account.ErrThirteen)
		w.is("no address", w.HandOver(w.ctx, mum.ID, newt.ID, good, "newt", true), account.ErrEmail)
		gmum, ses := w.googler(account.GoogleIdentity{Subject: "g", Email: "g@example.com"})
		kid, _, _ := w.kid(mum, "frog")
		link, err := w.Invite(w.ctx, mum.ID, good)
		w.is("Invite", err, nil)
		w.is("Accept", w.Accept(w.ctx, gmum.ID, secret(link), true), nil)
		w.is("no password, however fresh", w.HandOver(w.in(ses), gmum.ID, kid.ID, "", young, true), account.ErrNeedsPassword)

		// A link stops working when it is cancelled, when it is old, and when whoever asked has gone.
		for name, stop := range map[string]func(){
			"cancelled":  func() { w.is("Cancel", w.CancelHandover(w.ctx, mum.ID, newt.ID), nil) },
			"a week old": func() { w.later(8) },
			"asker left": func() { w.is("Delete", w.Delete(w.ctx, mum.ID, good), nil) },
		} {
			w.is("HandOver", w.HandOver(w.ctx, mum.ID, newt.ID, good, young, true), nil)
			_, link := w.post.last(t)
			stop()
			_, err := w.HandoverFrom(w.ctx, link)
			w.is(name, err, account.ErrLink)
			_, err = w.TakeOver(w.ctx, link, username, next)
			w.is(name+", taking over", err, account.ErrLink)
			if name == "asker left" {
				break
			}
		}
	})
}

// The owner of an account hears when what gets them in changes.
func TestChangesToHowSomebodySignsInAreTold(t *testing.T) {
	onBoth(t, func(t *testing.T, w *world) {
		g := account.GoogleIdentity{Subject: "g", Email: "g@example.com"}
		a, ses := w.googler(g)
		_, err := w.AddPassword(w.in(ses), a.ID, good)
		w.is("AddPassword", err, nil)
		w.told(account.MailPasswordAdded, "g@example.com")
		_, err = w.DisconnectGoogle(w.ctx, a.ID, good)
		w.is("DisconnectGoogle", err, nil)
		w.told(account.MailGoogleDisconnected, "g@example.com")
		_, err = w.LinkGoogle(w.ctx, a.ID, good, g)
		w.is("LinkGoogle", err, nil)
		w.told(account.MailGoogleConnected, "g@example.com")
		// A reset that drops somebody else's Google says so too.
		_, err = w.DisconnectGoogle(w.ctx, a.ID, good)
		w.is("DisconnectGoogle", err, nil)
		_, err = w.LinkGoogle(w.ctx, a.ID, good, account.GoogleIdentity{Subject: "thief", Email: "thief@example.com"})
		w.is("LinkGoogle", err, nil)
		w.is("Forgot", w.Forgot(w.ctx, "g@example.com"), nil)
		_, link := w.post.last(t)
		_, err = w.ResetPassword(w.ctx, link, next)
		w.is("ResetPassword", err, nil)
		w.told(account.MailGoogleDisconnected, "g@example.com")
	})
}

// told checks the newest email.
func (w *world) told(template, to string) {
	w.t.Helper()
	if m, _ := w.post.last(w.t); m.template != template || m.to != to || m.link != "" {
		w.t.Errorf("told = %+v, want %s to %s with no link", m, template, to)
	}
}

// templates are those of the newest n emails.
func (w *world) templates(n int) (out []string) {
	for _, m := range (*w.post)[max(0, len(*w.post)-n):] {
		out = append(out, m.template)
	}
	return out
}
