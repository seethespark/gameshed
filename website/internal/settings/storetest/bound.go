package storetest

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/settings"
)

// Rows as the code before GS48 wrote them, each encrypted with nothing to say whose it is. Made by
// that code with a key of 32 sevens. They must be read for as long as any database may hold them.
var before = []struct{ key, value, stored string }{
	{"address", "sam@example.com", "YAIs6LenL/auS0FX8FKdu6R52yAHqGL6ENgjTr0CqXu2DocryA4ohlJlkQ=="},
	{"token", "not-a-real-token", "3dmwoKiRsV5e1o9IZRlgIwbvngMM1VGbTc70KW9GVvQ8dZrhtvcvsjDGWQg="},
	{"empty", "", "H6YblRhQbbXCyVjT7595qCDWYNNECCvi6V9xxQ=="},
}

func oldCipher(t *testing.T) *settings.Cipher {
	t.Helper()
	c, err := settings.NewCipher(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func declared() *settings.Registry {
	r := settings.NewRegistry()
	for _, b := range before {
		r.Declare(settings.Declaration{Key: b.key, Scope: settings.ScopeWeb, Kind: settings.KindString, Default: "by default"})
	}
	return r
}

// RunReading is the suite for reading what a store holds: old values and bound ones, and values
// that have been moved. It wants an empty store.
func RunReading(t *testing.T, s settings.Store) {
	ctx, c := context.Background(), oldCipher(t)
	for _, b := range before {
		if err := s.InsertSetting(ctx, settings.Row{Key: b.key, Value: []byte(b.stored)}); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	live := settings.NewLive(declared(), s, c, func() time.Time { return now })
	read := func() (settings.Snapshot, error) {
		now = now.Add(settings.RefreshInterval)
		return live.Snapshot(ctx)
	}
	wants := func(when string, want map[string]string) {
		t.Helper()
		got, err := read()
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		for k, v := range want {
			if got.String(k) != v || got.Source(k) != settings.SourceRow {
				t.Errorf("%s: %s is %q from %v, want %q", when, k, got.String(k), got.Source(k), v)
			}
		}
	}
	all := map[string]string{"address": "sam@example.com", "token": "not-a-real-token", "empty": ""}
	wants("as the old code left it", all)

	bound := func(key, value string) []byte {
		t.Helper()
		sealed, err := c.EncryptFor(settings.Bound(key), value)
		if err != nil {
			t.Fatal(err)
		}
		return sealed
	}
	set := func(key string, stored []byte) {
		t.Helper()
		if err := s.SetSetting(ctx, key, stored, ""); err != nil {
			t.Fatal(err)
		}
	}
	// One bound to its name, among old ones.
	set("token", bound("token", "a newer token"))
	all["token"] = "a newer token"
	wants("one bound", all)

	// A bound value moved to another row is refused, and says from where. As with a wrong key,
	// the whole read fails: what was last read stands, and a fresh start has only the defaults.
	set("address", bound("token", "a newer token"))
	got, err := read()
	var e *code.Error
	if !errors.Is(err, settings.ErrMisplaced) || !errors.As(err, &e) || e.Params["key"] != "address" || e.Params["from"] != "token" {
		t.Fatalf("moved: %v", err)
	}
	if got.String("address") != "sam@example.com" {
		t.Errorf("moved: address is %q, want the last good one", got.String("address"))
	}
	fresh, err := settings.NewLive(declared(), s, c, time.Now).Snapshot(ctx)
	if !errors.Is(err, settings.ErrMisplaced) || fresh.String("token") != "by default" || fresh.Source("token") == settings.SourceRow {
		t.Errorf("moved, from a fresh start: %q, %v", fresh.String("token"), err)
	}
	if _, err := live.Set(ctx, "empty", "x"); !errors.Is(err, settings.ErrMisplaced) {
		t.Errorf("Set while one is moved: %v", err)
	}
	set("address", []byte(before[0].stored))

	// A value that no name opens is the key's fault, as before.
	other, err := settings.NewCipher(bytes.Repeat([]byte{8}, 32))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := other.EncryptFor(settings.Bound("address"), "x")
	if err != nil {
		t.Fatal(err)
	}
	set("address", sealed)
	if _, err := read(); !errors.Is(err, settings.ErrUndecryptable) || errors.Is(err, settings.ErrMisplaced) {
		t.Errorf("another key's: %v", err)
	}
	set("address", []byte(before[0].stored))
	wants("put right", all)
}
