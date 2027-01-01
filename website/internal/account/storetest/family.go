package storetest

import (
	"context"
	"slices"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

func child(t *testing.T, s account.Store, family ids.UUID, username string, guardians ...ids.UUID) account.Account {
	t.Helper()
	a := account.Account{ID: ids.New(), Nickname: "Newt", Active: true, LastUsedOn: now().Truncate(24 * time.Hour)}
	ok(t, "adding a child", s.InTx(ctx, func(ctx context.Context) error {
		if err := s.Create(ctx, a, account.Method{ID: ids.New(), AccountID: a.ID, Username: username, SecretHash: "hash"}); err != nil {
			return err
		}
		for _, g := range guardians {
			if err := s.AddGuardian(ctx, account.Guardianship{Guardian: g, Child: a.ID, ConfirmedAt: now()}); err != nil {
				return err
			}
		}
		return s.AddMember(ctx, family, a.ID)
	}))
	return a
}

func refused(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil {
		t.Errorf("%s was allowed", what)
	}
}

func families(t *testing.T, s account.Store) {
	mum, _ := player(t, s, "mum@example.com")
	dad, _ := player(t, s, "dad@example.com")
	gran, _ := player(t, s, "gran@example.com")
	_, err := s.FamilyOf(ctx, mum.ID)
	is(t, "no family", err, account.ErrNotFound)
	id, other := ids.New(), ids.New()
	ok(t, "AddFamily", s.AddFamily(ctx, id, mum.ID))
	ok(t, "AddMember", s.AddMember(ctx, id, dad.ID))
	ok(t, "another family", s.AddFamily(ctx, other, gran.ID))
	refused(t, "a second family", s.AddMember(ctx, other, mum.ID))
	newt := child(t, s, id, "newt", mum.ID, dad.ID)

	refused(t, "a username twice", s.InTx(ctx, func(ctx context.Context) error {
		a := account.Account{ID: ids.New(), Nickname: "x", Active: true, LastUsedOn: mum.LastUsedOn}
		if err := s.Create(ctx, a, account.Method{ID: ids.New(), AccountID: a.ID, Username: "newt", SecretHash: "h"}); err != nil {
			return err
		}
		return s.AddGuardian(ctx, account.Guardianship{Guardian: mum.ID, Child: a.ID, ConfirmedAt: now()})
	}))
	refused(t, "a third guardian", s.AddGuardian(ctx, account.Guardianship{Guardian: gran.ID, Child: newt.ID, ConfirmedAt: now()}))
	refused(t, "a child as a guardian", s.AddGuardian(ctx, account.Guardianship{Guardian: newt.ID, Child: gran.ID, ConfirmedAt: now()}))
	refused(t, "a guardian as a child", s.AddGuardian(ctx, account.Guardianship{Guardian: gran.ID, Child: mum.ID, ConfirmedAt: now()}))

	ok(t, "SetMayPlay", s.SetMayPlay(ctx, dad.ID, newt.ID, true))
	f, err := s.FamilyOf(ctx, newt.ID)
	if err != nil || f.ID != id || len(f.Members) != 3 || !f.Owns(mum.ID) || f.Owns(dad.ID) || len(f.Adults()) != 2 || len(f.Children()) != 1 {
		t.Fatalf("FamilyOf = %+v, %v", f, err)
	}
	if c := f.Children()[0]; c.ID != newt.ID || c.Username != "newt" || c.Nickname != "Newt" || !c.LastUsedOn.Equal(newt.LastUsedOn) {
		t.Errorf("the child = %+v", c)
	}
	if f.MayPlay(newt.ID) {
		t.Error("one of two guardians was enough")
	}
	ok(t, "SetMayPlay", s.SetMayPlay(ctx, mum.ID, newt.ID, true))
	if f, _ := s.FamilyOf(ctx, mum.ID); !f.MayPlay(newt.ID) {
		t.Error("both guardians agreed, and it wasn't enough")
	}
	is(t, "SetMayPlay by a stranger", s.SetMayPlay(ctx, gran.ID, newt.ID, true), account.ErrNotFound)

	// Being asked to play: somebody's own switch, and each adult's for a child (specs/friends.md).
	paused := func(who ids.UUID) account.Paused {
		t.Helper()
		p, err := s.Paused(ctx, who)
		ok(t, "Paused", err)
		return p
	}
	if p := paused(newt.ID); p.Any() {
		t.Errorf("paused from the start: %+v", p)
	}
	ok(t, "SetPaused", s.SetPaused(ctx, newt.ID, true))
	ok(t, "SetChildPaused", s.SetChildPaused(ctx, dad.ID, newt.ID, true))
	if p := paused(newt.ID); !p.Own || !p.GrownUp {
		t.Errorf("both on: %+v", p)
	}
	ok(t, "SetPaused off", s.SetPaused(ctx, newt.ID, false))
	if p := paused(newt.ID); p.Own || !p.GrownUp {
		t.Errorf("the child's off, one adult's on: %+v", p)
	}
	if f, _ := s.FamilyOf(ctx, mum.ID); !slices.ContainsFunc(f.Guardians(newt.ID), func(g account.Guardianship) bool { return g.Guardian == dad.ID && g.Paused }) {
		t.Error("the family doesn't say who has it on")
	}
	if p := paused(mum.ID); p.Any() {
		t.Errorf("an adult's switch for a child isn't their own: %+v", p)
	}
	ok(t, "SetChildPaused off", s.SetChildPaused(ctx, dad.ID, newt.ID, false))
	if p := paused(newt.ID); p.Any() {
		t.Errorf("all off: %+v", p)
	}
	is(t, "SetChildPaused by a stranger", s.SetChildPaused(ctx, gran.ID, newt.ID, true), account.ErrNotFound)

	m, err := s.MethodByUsername(ctx, "newt")
	if err != nil || m.AccountID != newt.ID || m.Email != "" || m.Username != "newt" {
		t.Errorf("MethodByUsername = %+v, %v", m, err)
	}
	for who, want := range map[ids.UUID]bool{newt.ID: true, mum.ID: false} {
		if a, err := s.Account(ctx, who); err != nil || a.Child != want {
			t.Errorf("Account = %+v, %v, want child %v", a, err, want)
		}
	}

	ok(t, "SetOwner", s.SetOwner(ctx, id, dad.ID))
	ok(t, "EndGuardian", s.EndGuardian(ctx, mum.ID, newt.ID))
	refused(t, "ending the last guardianship", s.EndGuardian(ctx, dad.ID, newt.ID))
	ok(t, "EndMember", s.EndMember(ctx, id, mum.ID))
	is(t, "EndMember again", s.EndMember(ctx, id, mum.ID), account.ErrNotFound)
	f, err = s.FamilyOf(ctx, dad.ID)
	if err != nil || len(f.Members) != 2 || !f.Owns(dad.ID) || len(f.Guardians(newt.ID)) != 1 {
		t.Errorf("afterwards = %+v, %v", f, err)
	}
	refused(t, "deleting a child's only guardian", s.Erase(ctx, dad.ID, now()))
	ok(t, "Erase", s.InTx(ctx, func(ctx context.Context) error {
		if err := s.Erase(ctx, newt.ID, now()); err != nil {
			return err
		}
		return s.Erase(ctx, dad.ID, now())
	}))
	ok(t, "EndFamily", s.EndFamily(ctx, id))
	_, err = s.MethodByUsername(ctx, "newt")
	is(t, "a deleted child's username", err, account.ErrNotFound)
	child(t, s, other, "newt", gran.ID) // it is free again
	if f, err := s.FamilyOf(ctx, gran.ID); err != nil || len(f.Members) != 2 {
		t.Errorf("the other family = %+v, %v", f, err)
	}
}

func invitations(t *testing.T, s account.Store) {
	mum, _ := player(t, s, "mum@example.com")
	dad, _ := player(t, s, "dad@example.com")
	id, at := ids.New(), now()
	ok(t, "AddFamily", s.AddFamily(ctx, id, mum.ID))
	add := func(h byte) [32]byte {
		hash := [32]byte{h}
		ok(t, "AddInvitation", s.AddInvitation(ctx, account.Invitation{TokenHash: hash, FamilyID: id, By: mum.ID, CreatedAt: at, ExpiresAt: at.Add(time.Hour)}))
		return hash
	}
	old, link := add(1), add(2)
	_, err := s.Invitation(ctx, old, at)
	is(t, "an earlier invitation", err, account.ErrNotFound)
	_, err = s.Invitation(ctx, link, at.Add(time.Hour))
	is(t, "an expired invitation", err, account.ErrNotFound)
	if i, err := s.Invitation(ctx, link, at); err != nil || i.FamilyID != id || i.By != mum.ID {
		t.Errorf("Invitation = %+v, %v", i, err)
	}
	ok(t, "UseInvitation", s.UseInvitation(ctx, link, dad.ID))
	is(t, "UseInvitation again", s.UseInvitation(ctx, link, dad.ID), account.ErrNotFound)
	_, err = s.Invitation(ctx, link, at)
	is(t, "a used invitation", err, account.ErrNotFound)
	unused := add(3)
	ok(t, "Tidy", s.Tidy(ctx, at.Add(time.Hour+account.KeepLinks+time.Minute)))
	is(t, "one long finished", s.UseInvitation(ctx, unused, dad.ID), account.ErrNotFound)
}

func held(t *testing.T, s account.Store) {
	a, _ := player(t, s, "a@example.com")
	b, _ := player(t, s, "b@example.com")
	at := now()
	ok(t, "Record", s.Record(ctx, "signed_in", &a.ID, at))
	ok(t, "Record", s.Record(ctx, "signed_out_everywhere", &b.ID, at))
	ok(t, "AddSession", s.AddSession(ctx, account.Session{TokenHash: [32]byte{9}, AccountID: a.ID, CreatedAt: at, LastSeenAt: at, ExpiresAt: at.Add(time.Hour)}))
	h, err := s.Held(ctx, a.ID)
	if err != nil || h.Nickname != "Moth" || h.Email != "a@example.com" || h.Username != "" || time.Since(h.JoinedAt).Abs() > time.Minute ||
		len(h.Sessions) != 1 || !h.Sessions[0].Equal(at) || len(h.Events) != 1 || h.Events[0].Kind != "signed_in" || !h.Events[0].At.Equal(at) {
		t.Errorf("Held = %+v, %v", h, err)
	}
	_, err = s.Held(ctx, ids.New())
	is(t, "Held for nobody", err, account.ErrNotFound)
}
