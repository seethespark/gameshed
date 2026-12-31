package main

import (
	"context"
	"os"
	"slices"
	"testing"

	"gameshed/internal/site"
)

// A page missing from the binary would only show up once deployed.
func TestBuiltInGamesMatchDisk(t *testing.T) {
	onDisk, err := site.FindGames(os.DirFS("games"))
	if err != nil {
		t.Fatal(err)
	}
	embedded, err := site.FindGames(builtIn)
	if err != nil {
		t.Fatal(err)
	}
	if len(onDisk) == 0 || !slices.Equal(onDisk, embedded) {
		t.Errorf("built-in games = %v, on disk = %v", embedded, onDisk)
	}
}

// However the database is misconfigured or missing, the server starts and collects nothing.
func TestAFaultyDatabaseNeverStopsTheGames(t *testing.T) {
	const key = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	for name, env := range map[string][3]string{
		"none":          {"", "", ""},
		"no key":        {"production", "postgres://a@127.0.0.1:1/b", ""},
		"a bad key":     {"production", "postgres://a@127.0.0.1:1/b", "short"},
		"a bad address": {"production", "nonsense://", key},
		"a bad APP_ENV": {"prod", "postgres://a@127.0.0.1:1/b", key},
		"unreachable":   {"production", "postgres://a@127.0.0.1:1/b", key},
	} {
		t.Setenv("APP_ENV", env[0])
		t.Setenv("DATABASE_URL", env[1])
		t.Setenv("ENCRYPTION_KEY", env[2])
		d, err := connect(context.Background(), true, builtIn)
		if err != nil || d != nil && d.collect.Allowed(context.Background()) {
			t.Errorf("%s: err = %v, and collecting is allowed", name, err)
		}
	}
}
