package storetest

import (
	"crypto/rand"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

func google(t *testing.T, s account.Store) {
	at := now()
	only := account.Account{ID: ids.New(), Nickname: "Vole", Active: true, LastUsedOn: at}
	g := account.Method{ID: ids.New(), AccountID: only.ID, Email: "v@example.com", Subject: "sub-1", VerifiedAt: &at}
	ok(t, "Create with Google", s.Create(ctx, only, g))
	both, pass := player(t, s, "b@example.com")
	linked := account.Method{ID: ids.New(), AccountID: both.ID, Email: "other@example.com", Subject: "sub-2", VerifiedAt: &at}
	ok(t, "AddMethod", s.AddMethod(ctx, linked))

	for what, c := range map[string]struct {
		find func() (account.Method, error)
		want account.Method
	}{
		"MethodByGoogle":      {func() (account.Method, error) { return s.MethodByGoogle(ctx, "sub-1") }, g},
		"GoogleOf":            {func() (account.Method, error) { return s.GoogleOf(ctx, only.ID) }, g},
		"GoogleByEmail":       {func() (account.Method, error) { return s.GoogleByEmail(ctx, "v@example.com") }, g},
		"GoogleOf both":       {func() (account.Method, error) { return s.GoogleOf(ctx, both.ID) }, linked},
		"MethodOf is not it":  {func() (account.Method, error) { return s.MethodOf(ctx, both.ID) }, pass},
		"MethodByEmail is pw": {func() (account.Method, error) { return s.MethodByEmail(ctx, "b@example.com") }, pass},
	} {
		got, err := c.find()
		if err != nil || got.ID != c.want.ID || got.AccountID != c.want.AccountID || got.Email != c.want.Email || got.Subject != c.want.Subject ||
			got.SecretHash != c.want.SecretHash || (got.VerifiedAt == nil) != (c.want.VerifiedAt == nil) {
			t.Errorf("%s = %+v, %v, want %+v", what, got, err, c.want)
		}
	}
	// Google's methods are only ever found by the Google lookups.
	for what, err := range map[string]error{
		"MethodOf a Google-only account": second(s.MethodOf(ctx, only.ID)),
		"MethodByEmail of Google's":      second(s.MethodByEmail(ctx, "v@example.com")),
		"Method of Google's":             second(s.Method(ctx, g.ID)),
		"an unknown subject":             second(s.MethodByGoogle(ctx, "sub-9")),
		"an empty subject":               second(s.MethodByGoogle(ctx, "")),
		"GoogleByEmail of a password's":  second(s.GoogleByEmail(ctx, "b@example.com")),
		"GoogleOf nobody":                second(s.GoogleOf(ctx, ids.New())),
	} {
		is(t, what, err, account.ErrNotFound)
	}
	third, _ := player(t, s, "c@example.com")
	is(t, "a subject twice", s.AddMethod(ctx, account.Method{ID: ids.New(), AccountID: third.ID, Email: "c@example.com", Subject: "sub-1", VerifiedAt: &at}), account.ErrTaken)
	is(t, "an address with a password twice", s.AddMethod(ctx, account.Method{ID: ids.New(), AccountID: third.ID, Email: "b@example.com", SecretHash: "h", VerifiedAt: &at}), account.ErrTaken)
	// The same address may be on a password account and a Google one.
	ok(t, "a password for the Google account", s.AddMethod(ctx, account.Method{ID: ids.New(), AccountID: only.ID, Email: "v@example.com", SecretHash: "h", VerifiedAt: &at}))

	h, err := s.Held(ctx, only.ID)
	if err != nil || h.Email != "v@example.com" || h.Google != "sub-1" {
		t.Errorf("Held = %+v, %v", h, err)
	}

	ok(t, "EndGoogle", s.EndGoogle(ctx, only.ID))
	is(t, "after EndGoogle", second(s.MethodByGoogle(ctx, "sub-1")), account.ErrNotFound)
	is(t, "EndGoogle again", s.EndGoogle(ctx, only.ID), account.ErrNotFound)
	if _, err := s.MethodOf(ctx, only.ID); err != nil {
		t.Errorf("EndGoogle took the password too: %v", err)
	}
	ok(t, "the subject is free again", s.AddMethod(ctx, account.Method{ID: ids.New(), AccountID: third.ID, Email: "c@example.com", Subject: "sub-1", VerifiedAt: &at}))

	newer, _ := player(t, s, "d@example.com")
	latest := account.Method{ID: ids.NewAt(at.Add(time.Minute), rand.Reader), AccountID: newer.ID, Email: "other@example.com", Subject: "sub-3", VerifiedAt: &at}
	ok(t, "another Google account at an address", s.AddMethod(ctx, latest))
	for range 5 {
		if got, err := s.GoogleByEmail(ctx, "other@example.com"); err != nil || got.ID != latest.ID {
			t.Fatalf("GoogleByEmail = %+v, %v, want the newest", got, err)
		}
	}

	ok(t, "Erase", s.Erase(ctx, both.ID, at))
	is(t, "a deleted account's subject", second(s.MethodByGoogle(ctx, "sub-2")), account.ErrNotFound)
}

func second(_ account.Method, err error) error { return err }
