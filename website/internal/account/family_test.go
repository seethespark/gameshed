package account_test

import (
	"errors"
	"strings"
	"testing"

	"gameshed/internal/account"
	"gameshed/internal/ids"
	"gameshed/internal/nickname"
)

// person is another confirmed player.
func (w *world) person(email string) account.Account {
	w.t.Helper()
	w.is("Join", w.Join(w.ctx, email, good, "Pat"), nil)
	_, link := w.post.last(w.t)
	ses, err := w.Confirm(w.ctx, link, good)
	w.is("Confirm", err, nil)
	a, err := w.Who(w.ctx, ses)
	w.is("Who", err, nil)
	return a
}

// kid is a child of parent's, its passphrase and a session.
func (w *world) kid(parent account.Account, username string) (account.Account, string, string) {
	w.t.Helper()
	pass, err := w.AddChild(w.ctx, parent.ID, good, "Newt", username, true)
	w.is("AddChild", err, nil)
	ses, err := w.SignIn(w.ctx, username, pass)
	w.is("SignIn", err, nil)
	a, err := w.Who(w.ctx, ses)
	w.is("Who", err, nil)
	return a, pass, ses
}

func (w *world) signedIn(ses string) bool {
	_, err := w.Who(w.ctx, ses)
	if err != nil && !errors.Is(err, account.ErrSignedOut) {
		w.t.Fatal(err)
	}
	return err == nil
}

func TestAddChild(t *testing.T) {
	w := newWorld(t)
	mum, _ := w.joined()
	for what, c := range map[string]struct {
		pass, nick, username string
		declared             bool
		want                 error
	}{
		"the wrong password":     {next, "Newt", "newt", true, account.ErrWrong},
		"no declaration":         {good, "Newt", "newt", false, account.ErrDeclare},
		"an address as username": {good, "Newt", "newt@example.com", true, account.ErrUsername},
		"a short username":       {good, "Newt", "ne", true, account.ErrUsername},
		"a bad nickname":         {good, "<b>", "newt", true, nickname.ErrShape},
	} {
		_, err := w.AddChild(w.ctx, mum.ID, c.pass, c.nick, c.username, c.declared)
		w.is(what, err, c.want)
	}
	if _, err := w.Family(w.ctx, mum.ID); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("a refused child began a family: %v", err)
	}
	newt, pass, _ := w.kid(mum, " Newt-7 ")
	if !newt.Child || newt.Nickname != "Newt" {
		t.Errorf("child = %+v", newt)
	}
	_, err := w.AddChild(w.ctx, mum.ID, good, "Newt", "NEWT-7", true)
	w.is("a username twice", err, account.ErrUsernameTaken)
	for _, typed := range []string{pass, strings.ToUpper(pass), strings.ReplaceAll(pass, "-", "  "), " " + pass + " "} {
		_, err := w.SignIn(w.ctx, "newt-7", typed)
		w.is("SignIn with "+typed, err, nil)
	}
	_, err = w.SignIn(w.ctx, "newt-7", pass+"-moss")
	w.is("the wrong passphrase", err, account.ErrWrong)
	_, err = w.SignIn(w.ctx, "nobody", pass)
	w.is("an unknown username", err, account.ErrWrong)
}

func TestTooManyChildren(t *testing.T) {
	w := newWorld(t)
	mum, _ := w.joined()
	for i := range account.MaxChildren {
		w.kid(mum, "newt-"+string(rune('a'+i)))
	}
	_, err := w.AddChild(w.ctx, mum.ID, good, "Newt", "one-more", true)
	w.is("one too many", err, account.ErrFull)
}

func TestChildHasNoPowers(t *testing.T) {
	w := newWorld(t)
	mum, _ := w.joined()
	newt, pass, _ := w.kid(mum, "newt")
	_, _, _ = w.kid(mum, "toad")
	_, err := w.AddChild(w.ctx, newt.ID, pass, "Tad", "tad", true)
	w.is("AddChild by a child", err, account.ErrNotFound)
	_, err = w.Invite(w.ctx, newt.ID, pass)
	w.is("Invite by a child", err, account.ErrNotFound)
	_, err = w.ChangePassword(w.ctx, newt.ID, pass, next)
	w.is("ChangePassword by a child", err, account.ErrNotFound)
	w.is("Delete by a child", w.Delete(w.ctx, newt.ID, pass), account.ErrNotFound)
	w.is("LetPlay by a child", w.LetPlay(w.ctx, newt.ID, newt.ID, true, pass), account.ErrNotFound)
	w.is("LetPlay with the child's passphrase", w.LetPlay(w.ctx, mum.ID, newt.ID, true, pass), account.ErrWrong)
	w.is("Leave by a child", w.Leave(w.ctx, newt.ID), account.ErrNotFound)
	link, err := w.Invite(w.ctx, mum.ID, good)
	w.is("Invite", err, nil)
	w.is("Accept by a child", w.Accept(w.ctx, newt.ID, secret(link), true), account.ErrInFamily)
}

func secret(link string) string { _, s, _ := strings.Cut(link, "?link="); return s }

func TestOnlyTheirOwnChildren(t *testing.T) {
	w := newWorld(t)
	mum, _ := w.joined()
	newt, _, ses := w.kid(mum, "newt")
	stranger := w.person("stranger@example.com")
	w.kid(stranger, "toad")
	for who, id := range map[string]ids.UUID{"a stranger": stranger.ID, "nobody": ids.New(), "the child": newt.ID} {
		_, err := w.NewPassphrase(w.ctx, id, newt.ID)
		w.is("NewPassphrase by "+who, err, account.ErrNotFound)
		_, err = w.HeldAboutChild(w.ctx, id, newt.ID)
		w.is("HeldAboutChild by "+who, err, account.ErrNotFound)
		w.is("RenameChild by "+who, w.RenameChild(w.ctx, id, newt.ID, "Rat"), account.ErrNotFound)
		w.is("SignOutChild by "+who, w.SignOutChild(w.ctx, id, newt.ID), account.ErrNotFound)
		w.is("LetPlay by "+who, w.LetPlay(w.ctx, id, newt.ID, true, good), account.ErrNotFound)
		w.is("DeleteChild by "+who, w.DeleteChild(w.ctx, id, newt.ID, good), account.ErrNotFound)
	}
	w.is("DeleteChild for an adult", w.DeleteChild(w.ctx, stranger.ID, mum.ID, good), account.ErrNotFound)
	if !w.signedIn(ses) {
		t.Error("somebody signed the child out")
	}
}

func TestLookingAfterAChild(t *testing.T) {
	w := newWorld(t)
	mum, _ := w.joined()
	newt, old, ses := w.kid(mum, "newt")
	w.is("RenameChild", w.RenameChild(w.ctx, mum.ID, newt.ID, "Toad"), nil)
	may := func() bool {
		c, err := w.Company(w.ctx, newt.ID)
		w.is("Company", err, nil)
		return !c.FamilyOnly
	}
	if may() {
		t.Error("a new child could play with friends")
	}
	w.is("LetPlay with the wrong password", w.LetPlay(w.ctx, mum.ID, newt.ID, true, next), account.ErrWrong)
	w.is("LetPlay", w.LetPlay(w.ctx, mum.ID, newt.ID, true, good), nil)
	if !may() {
		t.Error("the parent agreed, and the child couldn't")
	}
	w.is("LetPlay off", w.LetPlay(w.ctx, mum.ID, newt.ID, false, ""), nil)
	if may() {
		t.Error("the parent stopped it, and the child still could")
	}
	hers, err := w.Company(w.ctx, mum.ID)
	his, _ := w.Company(w.ctx, newt.ID)
	alone, _ := w.Company(w.ctx, w.person("alone@example.com").ID)
	if err != nil || hers.FamilyOnly || !hers.SameFamily(his) || alone.FamilyOnly || alone.SameFamily(his) || alone.SameFamily(alone) {
		t.Errorf("a parent: %+v, a child: %+v, somebody else: %+v, %v", hers, his, alone, err)
	}
	h, err := w.HeldAboutChild(w.ctx, mum.ID, newt.ID)
	if err != nil || h.Username != "newt" || h.Nickname != "Toad" || h.Email != "" || len(h.Events) == 0 {
		t.Errorf("HeldAboutChild = %+v, %v", h, err)
	}
	pass, err := w.NewPassphrase(w.ctx, mum.ID, newt.ID)
	w.is("NewPassphrase", err, nil)
	if w.signedIn(ses) {
		t.Error("a new passphrase left the child signed in")
	}
	_, err = w.SignIn(w.ctx, "newt", old)
	w.is("the old passphrase", err, account.ErrWrong)
	ses, err = w.SignIn(w.ctx, "newt", pass)
	w.is("the new one", err, nil)
	w.is("SignOutChild", w.SignOutChild(w.ctx, mum.ID, newt.ID), nil)
	if w.signedIn(ses) {
		t.Error("SignOutChild left the child signed in")
	}
	w.is("DeleteChild with the wrong password", w.DeleteChild(w.ctx, mum.ID, newt.ID, next), account.ErrWrong)
	w.is("DeleteChild", w.DeleteChild(w.ctx, mum.ID, newt.ID, good), nil)
	_, err = w.SignIn(w.ctx, "newt", pass)
	w.is("a deleted child", err, account.ErrWrong)
}

func TestAnotherAdult(t *testing.T) {
	w := newWorld(t)
	mum, _ := w.joined()
	dad := w.person("dad@example.com")
	newt, _, _ := w.kid(mum, "newt")
	w.is("LetPlay", w.LetPlay(w.ctx, mum.ID, newt.ID, true, good), nil)
	_, err := w.Invite(w.ctx, mum.ID, next)
	w.is("Invite with the wrong password", err, account.ErrWrong)
	link, err := w.Invite(w.ctx, mum.ID, good)
	w.is("Invite", err, nil)
	by, err := w.Invitation(w.ctx, secret(link))
	if err != nil || by.ID != mum.ID {
		t.Errorf("Invitation = %+v, %v", by, err)
	}
	w.is("Accept your own", w.Accept(w.ctx, mum.ID, secret(link), true), account.ErrOwnLink)
	w.is("Accept with no declaration", w.Accept(w.ctx, dad.ID, secret(link), false), account.ErrDeclare)
	w.is("Accept", w.Accept(w.ctx, dad.ID, secret(link), true), nil)
	w.is("Accept again", w.Accept(w.ctx, w.person("other@example.com").ID, secret(link), true), account.ErrLink)
	_, err = w.Invite(w.ctx, mum.ID, good)
	w.is("a third adult", err, account.ErrTwoAdults)
	if c, _ := w.Company(w.ctx, newt.ID); !c.FamilyOnly {
		t.Error("the second adult hasn't agreed yet")
	}
	w.is("LetPlay by the other", w.LetPlay(w.ctx, dad.ID, newt.ID, true, good), nil)
	if c, _ := w.Company(w.ctx, newt.ID); c.FamilyOnly {
		t.Error("both agreed")
	}
	toad, _, _ := w.kid(dad, "toad") // looked after by both
	w.is("RenameChild by the other", w.RenameChild(w.ctx, mum.ID, toad.ID, "Frog"), nil)
	w.is("RemoveAdult by the second", w.RemoveAdult(w.ctx, dad.ID, good), account.ErrNotFound)
	w.is("Leave by the owner", w.Leave(w.ctx, mum.ID), account.ErrNotFound)

	w.is("Leave", w.Leave(w.ctx, dad.ID), nil)
	w.is("RenameChild after leaving", w.RenameChild(w.ctx, dad.ID, newt.ID, "Rat"), account.ErrNotFound)
	f, err := w.Family(w.ctx, mum.ID)
	if err != nil || len(f.Members) != 3 || len(f.Guardianships) != 2 {
		t.Errorf("the family left = %+v, %v", f, err)
	}

	link, _ = w.Invite(w.ctx, mum.ID, good)
	w.is("Accept", w.Accept(w.ctx, dad.ID, secret(link), true), nil)
	w.is("RemoveAdult with the wrong password", w.RemoveAdult(w.ctx, mum.ID, next), account.ErrWrong)
	w.is("RemoveAdult", w.RemoveAdult(w.ctx, mum.ID, good), nil)
	if f, _ := w.Family(w.ctx, mum.ID); len(f.Adults()) != 1 {
		t.Error("RemoveAdult left them in")
	}
	link, _ = w.Invite(w.ctx, mum.ID, good)
	w.now = w.now.Add(account.InviteTTL)
	w.is("a week later", w.Accept(w.ctx, dad.ID, secret(link), true), account.ErrLink)
}

func TestDeletingAParent(t *testing.T) {
	w := newWorld(t)
	mum, _ := w.joined()
	dad := w.person("dad@example.com")
	newt, _, ses := w.kid(mum, "newt")
	link, _ := w.Invite(w.ctx, mum.ID, good)
	w.is("Accept", w.Accept(w.ctx, dad.ID, secret(link), true), nil)
	w.is("Delete the first", w.Delete(w.ctx, mum.ID, good), nil)
	if !w.signedIn(ses) {
		t.Fatal("the child went, though the other adult looks after them")
	}
	f, err := w.Family(w.ctx, dad.ID)
	if err != nil || !f.Owns(dad.ID) || len(f.Members) != 2 {
		t.Errorf("the family = %+v, %v", f, err)
	}
	w.is("Delete the second", w.Delete(w.ctx, dad.ID, good), nil)
	if w.signedIn(ses) {
		t.Error("the child was left with nobody")
	}
	if _, err := w.store.Account(w.ctx, newt.ID); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("the child's account: %v", err)
	}
}

// Only the family sees a username, so it may hold numbers that a nickname may not.
func TestUsernamesMayHaveManyDigits(t *testing.T) {
	for name, want := range map[string]error{"newt-20190704": nil, "adm1n": account.ErrUsername, "newt whatsapp": account.ErrUsername} {
		if _, err := account.CleanUsername(name); !errors.Is(err, want) {
			t.Errorf("CleanUsername(%q) = %v, want %v", name, err, want)
		}
	}
}
