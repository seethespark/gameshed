// Package storetest is the suite every account.Store must pass.
package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

// Run runs the suite, with a new empty store for each part.
func personOf(t *testing.T, s account.Store) {
	id := ids.New()
	at := time.Now()
	if err := s.Create(ctx, account.Account{ID: id, Nickname: "Moth", Active: true, LastUsedOn: at}, account.Method{ID: ids.New(), AccountID: id, Email: "one@example.com", SecretHash: "h"}); err != nil {
		t.Fatal(err)
	}
	if p, err := s.Person(ctx, id); err != nil || p.ID != id || p.Nickname != "Moth" || !p.Active || p.Child {
		t.Errorf("Person = %+v, %v", p, err)
	}
	if _, err := s.Person(ctx, ids.New()); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("Person of nobody = %v", err)
	}
}

func Run(t *testing.T, open func(t *testing.T) account.Store) {
	for name, f := range map[string]func(*testing.T, account.Store){
		"accounts": accounts, "sessions": sessions, "links": links, "erase": erase, "transactions": transactions,
		"families": families, "invitations": invitations, "held": held, "google": google,
		"tidying": tidying, "handovers": handovers, "one person": personOf, "keeping out": keptOut,
	} {
		t.Run(name, func(t *testing.T) { f(t, open(t)) })
	}
}

var ctx = context.Background()

func ok(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}
func is(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: %v, want %v", what, err, want)
	}
}

func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

func player(t *testing.T, s account.Store, email string) (account.Account, account.Method) {
	t.Helper()
	a := account.Account{ID: ids.New(), Nickname: "Moth", Active: true, LastUsedOn: now().Truncate(24 * time.Hour)}
	m := account.Method{ID: ids.New(), AccountID: a.ID, Email: email, SecretHash: "hash"}
	ok(t, "Create", s.Create(ctx, a, m))
	return a, m
}

func accounts(t *testing.T, s account.Store) {
	a, m := player(t, s, "a@example.com")
	b, _ := player(t, s, "b@example.com")
	is(t, "a second account for an address", s.Create(ctx, account.Account{ID: ids.New(), Nickname: "x", LastUsedOn: a.LastUsedOn}, account.Method{ID: ids.New(), Email: "a@example.com", SecretHash: "h"}), account.ErrTaken)
	got, err := s.Account(ctx, a.ID)
	ok(t, "Account", err)
	if got.Nickname != "Moth" || !got.Active || !got.LastUsedOn.Equal(a.LastUsedOn) {
		t.Errorf("Account = %+v, want %+v", got, a)
	}
	for what, find := range map[string]func() (account.Method, error){
		"MethodByEmail": func() (account.Method, error) { return s.MethodByEmail(ctx, "a@example.com") },
		"MethodOf":      func() (account.Method, error) { return s.MethodOf(ctx, a.ID) },
		"Method":        func() (account.Method, error) { return s.Method(ctx, m.ID) },
	} {
		if got, err := find(); err != nil || got != m {
			t.Errorf("%s = %+v, %v", what, got, err)
		}
	}
	at := now()
	ok(t, "SetVerified", s.SetVerified(ctx, m.ID, at))
	ok(t, "SetSecret", s.SetSecret(ctx, m.ID, "new"))
	ok(t, "SetNickname", s.SetNickname(ctx, a.ID, "Bat"))
	tomorrow := a.LastUsedOn.AddDate(0, 0, 1)
	ok(t, "SetUsed", s.SetUsed(ctx, a.ID, tomorrow))
	m2, _ := s.Method(ctx, m.ID)
	a2, _ := s.Account(ctx, a.ID)
	if m2.SecretHash != "new" || m2.VerifiedAt == nil || !m2.VerifiedAt.Equal(at) || a2.Nickname != "Bat" || !a2.LastUsedOn.Equal(tomorrow) {
		t.Errorf("after changes: %+v, %+v", m2, a2)
	}
	if b2, _ := s.Account(ctx, b.ID); b2.Nickname != "Moth" {
		t.Error("a change reached another account")
	}
	ok(t, "SetActive", s.SetActive(ctx, a.ID, false))
	if a2, _ := s.Account(ctx, a.ID); a2.Active {
		t.Error("SetActive didn't stop them")
	}
	is(t, "SetActive for nobody", s.SetActive(ctx, ids.New(), true), account.ErrNotFound)
	for name, want := range map[string]int{"": 2, "A@Example.com": 1, "example.com": 0, "bA": 1, "moth": 1, "%": 0} {
		if got, err := s.People(ctx, name, 10); err != nil || len(got) != want {
			t.Errorf("People(%q) = %+v, %v, want %d", name, got, err, want)
		}
	}
	if got, _ := s.People(ctx, "", 1); len(got) != 1 || got[0].JoinedAt.IsZero() || got[0].Child {
		t.Errorf("one of them = %+v", got)
	}
	nobody := ids.New()
	_, err = s.Account(ctx, nobody)
	is(t, "Account of nobody", err, account.ErrNotFound)
	_, err = s.MethodByEmail(ctx, "nobody@example.com")
	is(t, "MethodByEmail of nobody", err, account.ErrNotFound)
	ok(t, "LockNickname", s.LockNickname(ctx, a.ID, "New player"))
	if got, _ := s.Account(ctx, a.ID); got.Nickname != "New player" || !got.NicknameLocked {
		t.Errorf("after LockNickname = %+v", got)
	}
	ok(t, "UnlockNickname", s.UnlockNickname(ctx, a.ID))
	if got, _ := s.Account(ctx, a.ID); got.NicknameLocked {
		t.Error("still locked")
	}
	is(t, "LockNickname of nobody", s.LockNickname(ctx, nobody, "x"), account.ErrNotFound)
	is(t, "SetNickname of nobody", s.SetNickname(ctx, nobody, "x"), account.ErrNotFound)
	ok(t, "Record", s.Record(ctx, "signed_in", &a.ID, at))
	ok(t, "Record for nobody", s.Record(ctx, "sign_in_failed", nil, at))
}

func sessions(t *testing.T, s account.Store) {
	a, _ := player(t, s, "a@example.com")
	b, _ := player(t, s, "b@example.com")
	at := now()
	add := func(h byte, who ids.UUID, ttl time.Duration) [32]byte {
		hash := [32]byte{h}
		ok(t, "AddSession", s.AddSession(ctx, account.Session{TokenHash: hash, AccountID: who, CreatedAt: at.Add(-2 * time.Hour), LastSeenAt: at, ExpiresAt: at.Add(ttl)}))
		return hash
	}
	one, two, other, old := add(1, a.ID, time.Hour), add(2, a.ID, time.Hour), add(3, b.ID, time.Hour), add(4, b.ID, -time.Hour)
	ok(t, "TouchSession", s.TouchSession(ctx, one, at.Add(time.Minute), at.Add(account.SessionTTL)))
	got, err := s.Session(ctx, one)
	if err != nil || got.AccountID != a.ID || !got.LastSeenAt.Equal(at.Add(time.Minute)) || !got.ExpiresAt.Equal(at.Add(account.SessionTTL)) {
		t.Errorf("Session = %+v, %v", got, err)
	}
	ok(t, "Tidy", s.Tidy(ctx, at))
	_, err = s.Session(ctx, old)
	is(t, "an expired session after Tidy", err, account.ErrNotFound)
	ok(t, "EndSession", s.EndSession(ctx, two))
	ok(t, "EndSession again", s.EndSession(ctx, two))
	_, err = s.Session(ctx, two)
	is(t, "an ended session", err, account.ErrNotFound)
	ok(t, "EndSessions", s.EndSessions(ctx, a.ID))
	_, err = s.Session(ctx, one)
	is(t, "after EndSessions", err, account.ErrNotFound)
	if _, err := s.Session(ctx, other); err != nil {
		t.Errorf("EndSessions reached another account: %v", err)
	}
}

func links(t *testing.T, s account.Store) {
	_, m := player(t, s, "a@example.com")
	at := now()
	add := func(h byte, p account.Purpose) [32]byte {
		hash := [32]byte{h}
		ok(t, "AddLink", s.AddLink(ctx, account.Link{TokenHash: hash, MethodID: m.ID, Purpose: p, CreatedAt: at, ExpiresAt: at.Add(time.Hour)}))
		return hash
	}
	v1, v2, r := add(1, account.Verify), add(2, account.Verify), add(3, account.Reset)
	if l, err := s.Link(ctx, v1, account.Verify, at); err != nil || l.MethodID != m.ID {
		t.Errorf("Link = %+v, %v", l, err)
	}
	_, err := s.Link(ctx, v1, account.Reset, at)
	is(t, "a link for another purpose", err, account.ErrNotFound)
	_, err = s.Link(ctx, v1, account.Verify, at.Add(time.Hour))
	is(t, "an expired link", err, account.ErrNotFound)
	ok(t, "UseLink", s.UseLink(ctx, v1, at))
	is(t, "UseLink twice", s.UseLink(ctx, v1, at), account.ErrNotFound)
	_, err = s.Link(ctx, v1, account.Verify, at)
	is(t, "a used link", err, account.ErrNotFound)
	ok(t, "EndLinks", s.EndLinks(ctx, m.ID, account.Verify, at))
	_, err = s.Link(ctx, v2, account.Verify, at)
	is(t, "after EndLinks", err, account.ErrNotFound)
	if _, err := s.Link(ctx, r, account.Reset, at); err != nil {
		t.Errorf("EndLinks reached another purpose: %v", err)
	}
	ok(t, "Tidy", s.Tidy(ctx, at.Add(time.Hour+account.KeepLinks+time.Minute)))
	is(t, "a link long finished", s.UseLink(ctx, r, at), account.ErrNotFound)
}

func erase(t *testing.T, s account.Store) {
	a, m := player(t, s, "a@example.com")
	b, _ := player(t, s, "b@example.com")
	at := now()
	ok(t, "AddSession", s.AddSession(ctx, account.Session{TokenHash: [32]byte{1}, AccountID: a.ID, CreatedAt: at, LastSeenAt: at, ExpiresAt: at.Add(time.Hour)}))
	ok(t, "AddLink", s.AddLink(ctx, account.Link{TokenHash: [32]byte{2}, MethodID: m.ID, Purpose: account.Reset, CreatedAt: at, ExpiresAt: at.Add(time.Hour)}))
	ok(t, "Record", s.Record(ctx, "deleted", &a.ID, at))
	ok(t, "Erase", s.Erase(ctx, a.ID, at))
	_, err := s.Account(ctx, a.ID)
	is(t, "the account", err, account.ErrNotFound)
	_, err = s.MethodByEmail(ctx, "a@example.com")
	is(t, "the address", err, account.ErrNotFound)
	_, err = s.Session(ctx, [32]byte{1})
	is(t, "the session", err, account.ErrNotFound)
	_, err = s.Link(ctx, [32]byte{2}, account.Reset, at)
	is(t, "the link", err, account.ErrNotFound)
	is(t, "Erase again", s.Erase(ctx, a.ID, at), account.ErrNotFound)
	if _, err := s.Account(ctx, b.ID); err != nil {
		t.Errorf("Erase reached another account: %v", err)
	}
	player(t, s, "a@example.com") // the address is free again
}

func transactions(t *testing.T, s account.Store) {
	a, _ := player(t, s, "a@example.com")
	broken := errors.New("broken")
	is(t, "InTx", s.InTx(ctx, func(ctx context.Context) error {
		if err := s.SetNickname(ctx, a.ID, "Bat"); err != nil {
			return err
		}
		return broken
	}), broken)
	if got, _ := s.Account(ctx, a.ID); got.Nickname != "Moth" {
		t.Error("half a transaction was kept")
	}
}
