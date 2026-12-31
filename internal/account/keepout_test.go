package account_test

import (
	"bytes"
	"testing"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

var outKey = bytes.Repeat([]byte{3}, 32)

// banned is a confirmed player who is stopped and kept out.
func (w *world) banned(email string) account.Account {
	w.t.Helper()
	w.OutKey = outKey
	a := w.person(email)
	w.is("StopAndKeepOut", w.StopAndKeepOut(w.ctx, a.ID), nil)
	return a
}

func (w *world) kept(id ids.UUID) bool {
	w.t.Helper()
	got, err := w.IsKeptOut(w.ctx, id)
	w.is("IsKeptOut", err, nil)
	return got
}

// last is what the newest email was, and whom it went to.
func (w *world) sent(what, template, to string) {
	w.t.Helper()
	m, _ := w.post.last(w.t)
	if m.template != template || m.to != to || m.link != "" {
		w.t.Errorf("%s: sent %+v, want %s to %s with no link", what, m, template, to)
	}
}

func TestKeepingOut(t *testing.T) {
	w := newWorld(t)
	w.OutKey = outKey
	a := w.person(addr)
	if w.kept(a.ID) {
		t.Fatal("kept out before anything")
	}
	w.is("StopAndKeepOut", w.StopAndKeepOut(w.ctx, a.ID), nil)
	got, err := w.store.Account(w.ctx, a.ID)
	w.is("Account", err, nil)
	if got.Active || !w.kept(a.ID) {
		t.Fatalf("after stopping and keeping out: active %v, kept %v", got.Active, w.kept(a.ID))
	}
	// Allow again lifts it.
	w.is("Allow", w.Allow(w.ctx, a.ID), nil)
	if got, _ := w.store.Account(w.ctx, a.ID); !got.Active || w.kept(a.ID) {
		t.Errorf("after allowing: %+v, kept %v", got, w.kept(a.ID))
	}
	// Stopping alone keeps nobody out.
	w.is("Stop", w.Stop(w.ctx, a.ID), nil)
	if w.kept(a.ID) {
		t.Error("stopping kept them out")
	}
}

func TestKeepingOutNeedsAKey(t *testing.T) {
	w := newWorld(t)
	a := w.person(addr)
	if err := w.StopAndKeepOut(w.ctx, a.ID); err == nil {
		t.Error("kept out with no key")
	}
}

func TestAChildHasNoAddressToKeepOut(t *testing.T) {
	w := newWorld(t)
	w.OutKey = outKey
	mum, _ := w.joined()
	newt, _, _ := w.kid(mum, "newt")
	w.is("a child", w.StopAndKeepOut(w.ctx, newt.ID), account.ErrNoAddress)
	if got, _ := w.store.Account(w.ctx, newt.ID); !got.Active {
		t.Error("stopped all the same")
	}
	if w.kept(mum.ID) {
		t.Error("the parent is kept out")
	}
	w.is("nobody", w.StopAndKeepOut(w.ctx, ids.New()), account.ErrNotFound)
}

func TestJoiningWithAKeptOutAddress(t *testing.T) {
	w := newWorld(t)
	a := w.banned(addr)
	// While the account exists, and after it has gone.
	for _, what := range []string{"with the account", "after it is deleted"} {
		w.is(what, w.Join(w.ctx, " SAM@example.com ", good, "Sam"), nil)
		w.sent(what, account.MailKeptOut, addr)
		if what == "with the account" {
			w.is("deleting", w.store.Erase(w.ctx, a.ID, w.now), nil)
		}
	}
	if _, err := w.store.MethodByEmail(w.ctx, addr); err == nil {
		t.Error("an account was made")
	}
	// Somebody else joins as before.
	w.is("another address", w.Join(w.ctx, "sam2@example.com", good, "Sam"), nil)
	if m, _ := w.post.last(t); m.template != account.MailConfirm {
		t.Errorf("sent %+v", m)
	}
	// Lifted by address, they can join.
	w.is("AllowAddress", w.AllowAddress(w.ctx, "Sam@Example.com "), nil)
	w.is("AllowAddress of nobody", w.AllowAddress(w.ctx, "nobody@example.com"), nil)
	w.is("AllowAddress of nonsense", w.AllowAddress(w.ctx, "nonsense"), account.ErrEmail)
	w.is("joining", w.Join(w.ctx, addr, good, "Sam"), nil)
	if m, _ := w.post.last(t); m.template != account.MailConfirm {
		t.Errorf("sent %+v", m)
	}
}

// An unconfirmed account from before the ban can't be confirmed or reset into use.
func TestConfirmingAKeptOutAddress(t *testing.T) {
	w := newWorld(t)
	w.OutKey = outKey
	w.is("Join", w.Join(w.ctx, addr, good, "Sam"), nil)
	_, link := w.post.last(t)
	w.is("Forgot", w.Forgot(w.ctx, addr), nil)
	_, reset := w.post.last(t)
	m, err := w.store.MethodByEmail(w.ctx, addr)
	w.is("method", err, nil)
	other := w.person("other@example.com")
	w.is("keep out", w.store.KeepOut(w.ctx, []account.Identity{w.Identity(addr)}), nil)

	_, err = w.Confirm(w.ctx, link, "not the password at all")
	w.is("a wrong password", err, account.ErrWrong)
	if m, _ := w.post.last(t); m.template == account.MailKeptOut {
		t.Error("told somebody who hadn't typed the password")
	}
	_, err = w.Confirm(w.ctx, link, good)
	w.is("Confirm", err, account.ErrLink)
	w.sent("Confirm", account.MailKeptOut, addr)
	_, err = w.ResetPassword(w.ctx, reset, next)
	w.is("ResetPassword", err, account.ErrLink)
	if got, _ := w.store.Method(w.ctx, m.ID); got.VerifiedAt != nil {
		t.Error("the address was confirmed")
	}
	_ = other
}

func TestGoogleWithAKeptOutAccount(t *testing.T) {
	w := newWorld(t)
	w.OutKey = outKey
	a, _ := w.googler(sam)
	w.is("StopAndKeepOut", w.StopAndKeepOut(w.ctx, a.ID), nil)

	_, _, err := w.FindGoogle(w.ctx, sam)
	w.is("signing in", err, account.ErrKeptOut)
	w.is("deleting", w.store.Erase(w.ctx, a.ID, w.now), nil)
	// The same Google account, whatever its address has become; and the same address on another.
	for what, g := range map[string]account.GoogleIdentity{
		"the same subject": {Subject: sam.Subject, Email: "moved@example.com"},
		"the same address": {Subject: "another", Email: "sam@example.com"},
	} {
		_, _, err = w.FindGoogle(w.ctx, g)
		w.is("finding, "+what, err, account.ErrKeptOut)
		_, err = w.JoinWithGoogle(w.ctx, g, "Sam")
		w.is("joining, "+what, err, account.ErrKeptOut)
	}
	// Connecting it to an account of their own is refused too.
	p := w.person("p@example.com")
	_, err = w.LinkGoogle(w.ctx, p.ID, good, sam)
	w.is("linking", err, account.ErrKeptOut)
	// Lifting the address lifts the Google account kept with it.
	w.is("AllowAddress", w.AllowAddress(w.ctx, addr), nil)
	_, _, err = w.FindGoogle(w.ctx, account.GoogleIdentity{Subject: sam.Subject, Email: "moved@example.com"})
	w.is("after lifting", err, nil)
}

func TestAPasswordForAKeptOutAddress(t *testing.T) {
	w := newWorld(t)
	w.OutKey = outKey
	a, ses := w.googler(sam)
	w.is("keep out", w.store.KeepOut(w.ctx, []account.Identity{w.Identity(addr)}), nil)
	_, err := w.AddPassword(w.in(ses), a.ID, next)
	w.is("AddPassword", err, account.ErrKeptOut)
	if _, err := w.store.MethodByEmail(w.ctx, addr); err == nil {
		t.Error("a password was added")
	}
}

func TestHandingOverToAKeptOutAddress(t *testing.T) {
	w := newWorld(t)
	w.banned("banned@example.com")
	mum, _ := w.joined()
	newt, _, _ := w.kid(mum, "newt")
	// The parent sees what they always see.
	w.is("HandOver", w.HandOver(w.ctx, mum.ID, newt.ID, good, "banned@example.com", true), nil)
	if got, err := w.PendingHandover(w.ctx, newt.ID); err != nil || got != "banned@example.com" {
		t.Errorf("pending = %q, %v", got, err)
	}
	w.sent("HandOver", account.MailKeptOut, "banned@example.com")

	// Banned after the link was sent.
	w.is("HandOver", w.HandOver(w.ctx, mum.ID, newt.ID, good, "late@example.com", true), nil)
	_, link := w.post.last(t)
	w.is("keep out", w.store.KeepOut(w.ctx, []account.Identity{w.Identity("late@example.com")}), nil)
	_, err := w.TakeOver(w.ctx, link, "newt", next)
	w.is("TakeOver", err, account.ErrLink)
	w.sent("TakeOver", account.MailKeptOut, "late@example.com")
	if m, err := w.store.MethodOf(w.ctx, newt.ID); err != nil || m.Username != "newt" {
		t.Errorf("the child's login changed: %+v, %v", m, err)
	}
}
