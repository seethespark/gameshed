package storetest

import (
	"context"
	"crypto/rand"
	"slices"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

func today() time.Time { return now().Truncate(24 * time.Hour) }

func tidying(t *testing.T, s account.Store) {
	// Unconfirmed: only a password account nobody has confirmed.
	waiting, _ := player(t, s, "waiting@example.com")
	sam, m := player(t, s, "sam@example.com")
	ok(t, "SetVerified", s.SetVerified(ctx, m.ID, now()))
	found, err := s.Unconfirmed(ctx, now().Add(time.Hour), 10)
	if err != nil || !slices.Equal(found, []ids.UUID{waiting.ID}) {
		t.Errorf("Unconfirmed = %v, %v", found, err)
	}
	if found, err := s.Unconfirmed(ctx, now().Add(-time.Hour), 10); err != nil || len(found) != 0 {
		t.Errorf("Unconfirmed made before an hour ago = %v, %v", found, err)
	}

	// A household is a family, with the latest day anybody in it came.
	family := ids.New()
	mum, mm := player(t, s, "mum@example.com")
	ok(t, "SetVerified", s.SetVerified(ctx, mm.ID, now()))
	ok(t, "AddFamily", s.AddFamily(ctx, family, mum.ID))
	newt := child(t, s, family, "newt", mum.ID)
	long := today().AddDate(-2, 0, 0)
	for _, id := range []ids.UUID{sam.ID, mum.ID} {
		ok(t, "SetUsed", s.SetUsed(ctx, id, long))
	}
	ok(t, "SetUsed", s.SetUsed(ctx, waiting.ID, today()))
	ok(t, "SetUsed", s.SetUsed(ctx, newt.ID, today()))
	cut := today().AddDate(-1, 0, 0)
	// One account stands for a household: whichever has the lowest id.
	ours := min(mum.ID.String(), newt.ID.String())
	names := func(heads []ids.UUID, want ...string) bool {
		var got []string
		for _, h := range heads {
			got = append(got, h.String())
		}
		slices.Sort(got)
		slices.Sort(want)
		return slices.Equal(got, want)
	}
	heads, err := s.UnusedUnwarned(ctx, cut, 10)
	if err != nil || !names(heads, sam.ID.String()) {
		t.Errorf("a child who plays keeps the family: UnusedUnwarned = %v, %v, want only %v", heads, err, sam.ID)
	}
	ok(t, "SetUsed", s.SetUsed(ctx, newt.ID, long))
	heads, err = s.UnusedUnwarned(ctx, cut, 10)
	if err != nil || !names(heads, sam.ID.String(), ours) {
		t.Errorf("UnusedUnwarned = %v, %v", heads, err)
	}
	if heads, _ := s.UnusedUnwarned(ctx, cut, 1); len(heads) != 1 {
		t.Errorf("a limit of one gave %v", heads)
	}
	h, err := s.Household(ctx, newt.ID)
	if err != nil || h.Family != family || !h.LastUsed.Equal(long) || len(h.Members) != 2 {
		t.Fatalf("Household = %+v, %v", h, err)
	}
	resident := func(h account.Household, id ids.UUID) account.Resident {
		for _, r := range h.Members {
			if r.ID == id {
				return r
			}
		}
		t.Fatalf("%v isn't in %+v", id, h)
		return account.Resident{}
	}
	if m, c := resident(h, mum.ID), resident(h, newt.ID); m.Email != "mum@example.com" || m.Child || c.Email != "" || !c.Child || c.Warned != nil {
		t.Errorf("members = %+v", h.Members)
	}
	if h, err := s.Household(ctx, sam.ID); err != nil || !h.Family.IsZero() || len(h.Members) != 1 {
		t.Errorf("one person's household = %+v, %v", h, err)
	}
	_, err = s.Household(ctx, ids.New())
	is(t, "nobody's household", err, account.ErrNotFound)

	// Warnings.
	warnedBy := now().Add(-account.Notice)
	if due, err := s.UnusedDue(ctx, cut, warnedBy, 10); err != nil || len(due) != 0 {
		t.Errorf("due with nobody warned = %v, %v", due, err)
	}
	old := now().Add(-20 * 24 * time.Hour)
	ok(t, "Warn", s.Warn(ctx, mum.ID, old))
	if due, _ := s.UnusedDue(ctx, cut, warnedBy, 10); len(due) != 0 {
		t.Errorf("due with a child not warned = %v", due)
	}
	ok(t, "Warn", s.Warn(ctx, newt.ID, old))
	ok(t, "a second warning", s.Warn(ctx, newt.ID, now()))
	if due, err := s.UnusedDue(ctx, cut, warnedBy, 10); err != nil || !names(due, ours) {
		t.Errorf("due = %v, %v: the first warning stands", due, err)
	}
	if h, _ := s.Household(ctx, mum.ID); resident(h, newt.ID).Warned == nil || !resident(h, newt.ID).Warned.Equal(old) {
		t.Errorf("warned = %+v", h.Members)
	}
	ok(t, "ForgetWarnings", s.ForgetWarnings(ctx))
	if due, _ := s.UnusedDue(ctx, cut, warnedBy, 10); len(due) != 1 {
		t.Error("a warning to somebody still away was forgotten")
	}
	ok(t, "SetUsed", s.SetUsed(ctx, newt.ID, today()))
	ok(t, "ForgetWarnings", s.ForgetWarnings(ctx))
	if h, _ := s.Household(ctx, mum.ID); resident(h, mum.ID).Warned != nil || resident(h, newt.ID).Warned != nil {
		t.Errorf("warnings kept after somebody came back: %+v", h.Members)
	}
}

func handovers(t *testing.T, s account.Store) {
	family := ids.New()
	mum, _ := player(t, s, "mum@example.com")
	ok(t, "AddFamily", s.AddFamily(ctx, family, mum.ID))
	newt := child(t, s, family, "newt", mum.ID)
	var one, two [32]byte
	_, _ = rand.Read(one[:])
	_, _ = rand.Read(two[:])
	h := account.Handover{TokenHash: one, Child: newt.ID, By: mum.ID, Email: "newt@example.com", CreatedAt: now(), ExpiresAt: now().Add(time.Hour)}
	ok(t, "AddHandover", s.AddHandover(ctx, h))
	// The waiting address is not a way of signing in, and doesn't stop anybody joining with it.
	_, err := s.MethodByEmail(ctx, h.Email)
	is(t, "the address as a way in", err, account.ErrNotFound)
	h.TokenHash = two
	ok(t, "AddHandover again", s.AddHandover(ctx, h))
	_, err = s.Handover(ctx, one, now())
	is(t, "the replaced link", err, account.ErrNotFound)
	if got, err := s.Handover(ctx, two, now()); err != nil || got.Child != newt.ID || got.By != mum.ID || got.Email != h.Email || got.TokenHash != two {
		t.Errorf("Handover = %+v, %v", got, err)
	}
	_, err = s.Handover(ctx, two, now().Add(2*time.Hour))
	is(t, "an expired one", err, account.ErrNotFound)
	_, err = s.HandoverOf(ctx, newt.ID, now().Add(2*time.Hour))
	is(t, "an expired one, by child", err, account.ErrNotFound)
	ok(t, "EndHandover", s.EndHandover(ctx, newt.ID))
	is(t, "ending it twice", s.EndHandover(ctx, newt.ID), account.ErrNotFound)

	// Taking the login over.
	ok(t, "take over", s.InTx(ctx, func(ctx context.Context) error {
		if err := s.EndChild(ctx, newt.ID); err != nil {
			return err
		}
		at := now()
		if err := s.AddMethod(ctx, account.Method{ID: ids.New(), AccountID: newt.ID, Email: h.Email, VerifiedAt: &at, SecretHash: "new"}); err != nil {
			return err
		}
		if err := s.EndGuardian(ctx, mum.ID, newt.ID); err != nil {
			return err
		}
		return s.SetGrown(ctx, family, newt.ID)
	}))
	_, err = s.MethodByUsername(ctx, "newt")
	is(t, "the old username", err, account.ErrNotFound)
	f, err := s.FamilyOf(ctx, newt.ID)
	if err != nil || len(f.Members) != 2 || len(f.Adults()) != 1 || len(f.Children()) != 0 || !f.IsGrown(newt.ID) || f.Members[1].Username != "" {
		t.Errorf("the family after = %+v, %v", f, err)
	}
	// Erasing the parent takes any waiting address with it.
	h.TokenHash, h.Child = one, newt.ID
	ok(t, "AddHandover", s.AddHandover(ctx, h))
	ok(t, "Erase", s.Erase(ctx, mum.ID, now()))
	_, err = s.Handover(ctx, one, now())
	is(t, "after its asker is erased", err, account.ErrNotFound)
}
