package storetest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gameshed/internal/settings"
)

// RunBinding is the suite for resaving what a store holds, bound to its name. It wants an empty
// store.
func RunBinding(t *testing.T, s settings.Store) {
	ctx, c := context.Background(), oldCipher(t)
	for _, b := range before {
		if err := s.InsertSetting(ctx, settings.Row{Key: b.key, Value: []byte(b.stored), Ending: "wxyz", Secret: b.key == "token"}); err != nil {
			t.Fatal(err)
		}
	}
	// A row that nothing declares any more is never read, and so is left as it is.
	if err := s.InsertSetting(ctx, settings.Row{Key: "retired", Value: []byte("under some lost key")}); err != nil {
		t.Fatal(err)
	}
	live := settings.NewLive(declared(), s, c, time.Now)
	stored := func() map[string]settings.Row {
		t.Helper()
		rows, err := s.Settings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]settings.Row{}
		for _, r := range rows {
			out[r.Key] = r
		}
		return out
	}
	unchanged := func(when string, was map[string]settings.Row) {
		t.Helper()
		for k, r := range stored() {
			if string(r.Value) != string(was[k].Value) {
				t.Errorf("%s: %s was rewritten", when, k)
			}
		}
	}

	// All or nothing. The last to be looked at is the bad one, so the others have been worked
	// out by then.
	token := before[1]
	for _, bad := range []struct {
		name   string
		stored []byte
		want   error
	}{
		{"unreadable", []byte("not a value at all"), settings.ErrUndecryptable},
		{"moved", mustEncryptFor(t, c, settings.Bound("address"), "sam@example.com"), settings.ErrMisplaced},
	} {
		if err := s.SetSetting(ctx, token.key, bad.stored, "wxyz"); err != nil {
			t.Fatal(err)
		}
		was := stored()
		n, err := live.Bind(ctx)
		if !errors.Is(err, bad.want) || n != 0 {
			t.Fatalf("%s: bound %d, %v", bad.name, n, err)
		}
		for _, b := range before {
			if b.value != "" && strings.Contains(err.Error(), b.value) {
				t.Errorf("%s: the error gives away a value: %v", bad.name, err)
			}
		}
		unchanged(bad.name, was)
	}
	if err := s.SetSetting(ctx, token.key, []byte(token.stored), "wxyz"); err != nil {
		t.Fatal(err)
	}

	was := stored()
	if n, err := live.Bind(ctx); err != nil || n != len(before) {
		t.Fatalf("Bind = %d, %v", n, err)
	}
	now := stored()
	for _, b := range before {
		r := now[b.key]
		if got, err := c.DecryptFor(settings.Bound(b.key), r.Value); err != nil || got != b.value {
			t.Errorf("%s is now %q, %v", b.key, got, err)
		}
		// This is how the code before GS48 reads. It can't, so the site must not be rolled
		// back that far afterwards.
		if _, err := c.Decrypt(r.Value); err == nil {
			t.Errorf("%s still opens with no name", b.key)
		}
		if r.Ending != was[b.key].Ending || r.Secret != was[b.key].Secret {
			t.Errorf("%s: more than the value changed: %q, %v", b.key, r.Ending, r.Secret)
		}
	}
	if string(now["retired"].Value) != "under some lost key" {
		t.Error("a retired setting was rewritten")
	}
	read, err := live.Snapshot(ctx)
	if err != nil || read.String("address") != "sam@example.com" || read.String("token") != "not-a-real-token" {
		t.Errorf("read after binding: %v", err)
	}

	// Again, and nothing is touched.
	if n, err := live.Bind(ctx); err != nil || n != 0 {
		t.Errorf("a second Bind = %d, %v", n, err)
	}
	unchanged("a second time", now)
}

func mustEncryptFor(t *testing.T, c *settings.Cipher, context, value string) []byte {
	t.Helper()
	sealed, err := c.EncryptFor(context, value)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}
