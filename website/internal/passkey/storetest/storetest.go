// Package storetest is the suite every passkey.Store must pass.
package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/passkey"
)

// Run runs the suite. open returns an empty store, and a way to make an account with a session.
func Run(t *testing.T, open func(t *testing.T) (passkey.Store, func() (account ids.UUID, session [32]byte))) {
	ctx, at := context.Background(), time.Now().UTC().Truncate(time.Millisecond)
	is := func(t *testing.T, what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("%s = %v, want %v", what, err, want)
		}
	}
	t.Run("passkeys", func(t *testing.T) {
		s, person := open(t)
		a, _ := person()
		b, _ := person()
		one := passkey.Passkey{ID: ids.New(), Account: a, Label: "Phone", CredentialID: []byte("one"), PublicKey: []byte("key"), SignCount: 3, BackupEligible: true}
		is(t, "Add", s.Add(ctx, one), nil)
		is(t, "Add the same one", s.Add(ctx, passkey.Passkey{ID: ids.New(), Account: b, Label: "Mine", CredentialID: []byte("one"), PublicKey: []byte("key")}), passkey.ErrTaken)
		is(t, "SetUsed", s.SetUsed(ctx, one.ID, 4000000000, true), nil)
		got, err := s.List(ctx, a)
		if err != nil || len(got) != 1 {
			t.Fatalf("List = %+v, %v", got, err)
		}
		if k := got[0]; k.ID != one.ID || k.Label != "Phone" || string(k.CredentialID) != "one" || string(k.PublicKey) != "key" || k.SignCount != 4000000000 ||
			!k.BackupEligible || !k.BackedUp || k.CreatedAt.IsZero() {
			t.Errorf("the passkey = %+v", k)
		}
		if got, _ := s.List(ctx, b); len(got) != 0 {
			t.Errorf("somebody else's: %+v", got)
		}
		is(t, "Remove somebody else's", s.Remove(ctx, b, one.ID), passkey.ErrNotFound)
		is(t, "Remove", s.Remove(ctx, a, one.ID), nil)
		is(t, "Remove again", s.Remove(ctx, a, one.ID), passkey.ErrNotFound)
		is(t, "SetUsed after", s.SetUsed(ctx, one.ID, 1, false), passkey.ErrNotFound)
		one.ID = ids.New()
		is(t, "Add it again", s.Add(ctx, one), nil)
	})
	t.Run("sessions", func(t *testing.T) {
		s, person := open(t)
		_, x := person()
		_, y := person()
		nobody := [32]byte{99}
		is(t, "SetChallenge", s.SetChallenge(ctx, x, [32]byte{1}, at.Add(time.Minute)), nil)
		is(t, "SetChallenge again", s.SetChallenge(ctx, x, [32]byte{2}, at.Add(time.Minute)), nil)
		_, err := s.TakeChallenge(ctx, y, at)
		is(t, "another session's", err, passkey.ErrNotFound)
		if c, err := s.TakeChallenge(ctx, x, at); err != nil || c != [32]byte{2} {
			t.Errorf("TakeChallenge = %v, %v", c, err)
		}
		_, err = s.TakeChallenge(ctx, x, at)
		is(t, "TakeChallenge twice", err, passkey.ErrNotFound)
		is(t, "SetChallenge", s.SetChallenge(ctx, x, [32]byte{3}, at.Add(time.Minute)), nil)
		_, err = s.TakeChallenge(ctx, x, at.Add(time.Minute))
		is(t, "too late", err, passkey.ErrNotFound)
		is(t, "SetChallenge for nobody", s.SetChallenge(ctx, nobody, [32]byte{1}, at), passkey.ErrNotFound)

		if got, err := s.Confirmed(ctx, x); err != nil || !got.IsZero() {
			t.Errorf("Confirmed before = %v, %v", got, err)
		}
		is(t, "SetConfirmed", s.SetConfirmed(ctx, x, at), nil)
		if got, err := s.Confirmed(ctx, x); err != nil || !got.Equal(at) {
			t.Errorf("Confirmed = %v, %v", got, err)
		}
		if got, _ := s.Confirmed(ctx, y); !got.IsZero() {
			t.Error("another session was confirmed")
		}
		_, err = s.Confirmed(ctx, nobody)
		is(t, "Confirmed for nobody", err, passkey.ErrNotFound)
	})
	t.Run("codes", func(t *testing.T) {
		s, person := open(t)
		a, _ := person()
		b, _ := person()
		is(t, "SetCodes", s.SetCodes(ctx, a, [][32]byte{{1}, {2}}), nil)
		is(t, "SetCodes", s.SetCodes(ctx, b, [][32]byte{{5}}), nil)
		is(t, "SetCodes again", s.SetCodes(ctx, a, [][32]byte{{3}, {4}}), nil)
		is(t, "an old code", s.UseCode(ctx, a, [32]byte{1}, at), passkey.ErrNotFound)
		is(t, "somebody else's", s.UseCode(ctx, a, [32]byte{5}, at), passkey.ErrNotFound)
		is(t, "UseCode", s.UseCode(ctx, a, [32]byte{3}, at), nil)
		is(t, "UseCode twice", s.UseCode(ctx, a, [32]byte{3}, at), passkey.ErrNotFound)
		if n, err := s.CodesLeft(ctx, a); err != nil || n != 1 {
			t.Errorf("CodesLeft = %d, %v", n, err)
		}
		if n, _ := s.CodesLeft(ctx, b); n != 1 {
			t.Errorf("CodesLeft for the other = %d", n)
		}
		is(t, "Record", s.Record(ctx, "passkey_used", a, at), nil)
	})
	t.Run("transactions", func(t *testing.T) {
		s, person := open(t)
		a, _ := person()
		is(t, "SetCodes", s.SetCodes(ctx, a, [][32]byte{{1}}), nil)
		is(t, "InTx", s.InTx(ctx, func(ctx context.Context) error {
			if err := s.UseCode(ctx, a, [32]byte{1}, at); err != nil {
				return err
			}
			return passkey.ErrRefused
		}), passkey.ErrRefused)
		if n, _ := s.CodesLeft(ctx, a); n != 1 {
			t.Error("half a transaction was kept")
		}
	})
}
