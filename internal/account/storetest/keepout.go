package storetest

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"

	"gameshed/internal/account"
)

func keptOut(t *testing.T, s account.Store) {
	h := func(x string) [32]byte { return sha256.Sum256([]byte(x)) }
	email, subject, other := h("email"), h("subject"), h("other")
	is := func(what string, want bool, hashes ...[32]byte) {
		t.Helper()
		got, err := s.KeptOut(ctx, hashes...)
		ok(t, "KeptOut", err)
		if got != want {
			t.Errorf("%s: kept out = %v, want %v", what, got, want)
		}
	}
	is("nothing yet", false, email, subject)
	is("nothing asked about", false)
	both := []account.Identity{{Hash: email, Address: email}, {Hash: subject, Address: email}, {Hash: email, Address: email}}
	ok(t, "KeepOut", s.KeepOut(ctx, both))
	ok(t, "KeepOut again", s.KeepOut(ctx, both))
	ok(t, "KeepOut another", s.KeepOut(ctx, []account.Identity{{Hash: other, Address: other}}))
	is("the address", true, email)
	is("either of two", true, h("nobody"), subject)
	is("somebody else", false, h("nobody"))
	// Lifting by the address takes what was kept with it, and nothing else.
	ok(t, "LetIn", s.LetIn(ctx, email))
	is("after lifting", false, email, subject)
	is("another's stays", true, other)
	ok(t, "LetIn of nothing", s.LetIn(ctx, email))
	ok(t, "LetIn of none", s.LetIn(ctx))
	// A transaction that fails keeps nobody out, and lets nobody in.
	boom := errors.New("boom")
	is("rolled back", true, other)
	if err := s.InTx(ctx, func(ctx context.Context) error {
		ok(t, "KeepOut inside", s.KeepOut(ctx, both))
		ok(t, "LetIn inside", s.LetIn(ctx, other))
		return boom
	}); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	is("a failed keeping out", false, email, subject)
	is("a failed lifting", true, other)
}
