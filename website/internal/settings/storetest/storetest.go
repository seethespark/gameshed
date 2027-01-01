// Package storetest is the suite every settings.Store must pass.
package storetest

import (
	"context"
	"errors"
	"testing"

	"gameshed/internal/settings"
)

// Run runs the suite against an empty store.
func Run(t *testing.T, s settings.Store) {
	ctx := context.Background()
	if rows, err := s.Settings(ctx); err != nil || len(rows) != 0 {
		t.Fatalf("an empty store: %v, %v", rows, err)
	}
	for _, k := range []string{"zeta", "alpha"} {
		if err := s.InsertSetting(ctx, settings.Row{Key: k, Value: []byte("sealed-" + k), Ending: "wxyz", Secret: k == "zeta"}); err != nil {
			t.Fatalf("InsertSetting(%s): %v", k, err)
		}
	}
	// Insert never overwrites: an administrator's value outranks the default on every later start.
	if err := s.SetSetting(ctx, "alpha", []byte("chosen"), ""); err != nil {
		t.Fatal(err)
	}
	if err := s.InsertSetting(ctx, settings.Row{Key: "alpha", Value: []byte("default again")}); err != nil {
		t.Errorf("inserting a stored key = %v, want a no-op", err)
	}
	// Ciphertext is bytes, stored exactly.
	raw := []byte{0, 1, 2, 255, 'A', 0}
	if err := s.SetSetting(ctx, "zeta", raw, "9f3c"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Settings(ctx)
	if err != nil || len(rows) != 2 || rows[0].Key != "alpha" || rows[1].Key != "zeta" {
		t.Fatalf("Settings = %+v, %v: want two rows sorted by key", rows, err)
	}
	if string(rows[0].Value) != "chosen" || rows[0].Ending != "" || rows[1].Ending != "9f3c" || rows[0].Secret || string(rows[1].Value) != string(raw) || !rows[1].Secret {
		t.Errorf("rows = %+v", rows)
	}
	if err := s.SetSetting(ctx, "never_inserted", []byte("x"), ""); !errors.Is(err, settings.ErrNotFound) {
		t.Errorf("SetSetting(unknown) = %v", err)
	}

	// Rewrite offers every row, and stores what it is given back.
	var offered []string
	n, err := s.Rewrite(ctx, func(r settings.Row) ([]byte, error) {
		offered = append(offered, r.Key+" "+string(r.Value))
		if r.Key == "alpha" {
			return []byte("rewritten"), nil
		}
		return nil, nil
	})
	if err != nil || n != 1 || len(offered) != 2 || offered[0] != "alpha chosen" {
		t.Fatalf("Rewrite = %d, %v, offered %q", n, err, offered)
	}
	// All or none.
	stop := errors.New("stop")
	if n, err := s.Rewrite(ctx, func(r settings.Row) ([]byte, error) {
		if r.Key == "zeta" {
			return nil, stop
		}
		return []byte("half done"), nil
	}); !errors.Is(err, stop) || n != 0 {
		t.Errorf("a Rewrite that fails = %d, %v", n, err)
	}
	rows, err = s.Settings(ctx)
	if err != nil || len(rows) != 2 || string(rows[0].Value) != "rewritten" || rows[0].Ending != "" || string(rows[1].Value) != string(raw) || rows[1].Ending != "9f3c" {
		t.Errorf("after Rewrite: %+v, %v", rows, err)
	}
}
