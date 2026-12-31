// Package storetest holds every insights.Store to the same behaviour.
package storetest

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/insights"
)

// Run tries a store. open makes an empty one, and a maker of accounts with a nickname.
func Run(t *testing.T, open func(*testing.T) (insights.Store, func(string) ids.UUID)) {
	ctx := context.Background()
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	ok := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	token := func(agent string, by ids.UUID, made time.Time) insights.Token {
		id := ids.New()
		return insights.Token{ID: id, Agent: agent, Hash: sha256.Sum256(id[:]), MadeBy: by, Made: made, Expires: made.Add(insights.Life)}
	}

	t.Run("tokens", func(t *testing.T) {
		s, person := open(t)
		sam := person("Sam")
		first, other := token("agent.claude.sonnet", sam, at), token("agent.claude.opus", sam, at.Add(time.Second))
		ok(t, s.Add(ctx, first))
		ok(t, s.Add(ctx, other))
		got, err := s.ByHash(ctx, first.Hash)
		if err != nil || got.ID != first.ID || got.Agent != first.Agent || !got.Expires.Equal(first.Expires) || got.Revoked != nil || !got.Live(at) {
			t.Fatalf("ByHash = %+v, %v", got, err)
		}
		if got.Live(first.Expires) {
			t.Error("a token works at the moment it ends")
		}
		if _, err := s.ByHash(ctx, sha256.Sum256(nil)); !errors.Is(err, insights.ErrNotFound) {
			t.Errorf("a hash nobody has: %v", err)
		}
		// One each: a new one ends the old, and nobody else's.
		second := token("agent.claude.sonnet", sam, at.Add(time.Hour))
		ok(t, s.Add(ctx, second))
		if got, _ := s.ByHash(ctx, first.Hash); got.Revoked == nil {
			t.Error("the old token still works")
		}
		if got, _ := s.ByHash(ctx, other.Hash); got.Revoked != nil {
			t.Error("another agent's token was ended")
		}
		ok(t, s.Revoke(ctx, second.ID, at.Add(2*time.Hour)))
		if err := s.Revoke(ctx, second.ID, at); !errors.Is(err, insights.ErrNotFound) {
			t.Errorf("revoking twice: %v", err)
		}
		all, err := s.Tokens(ctx)
		if err != nil || len(all) != 3 || all[0].ID != second.ID || all[2].ID != first.ID || all[0].MadeByName != "Sam" || all[0].Revoked == nil {
			t.Fatalf("Tokens = %+v, %v", all, err)
		}
	})

	t.Run("calls say when a token was last used", func(t *testing.T) {
		s, person := open(t)
		tok := token("agent.claude.sonnet", person("Sam"), at)
		ok(t, s.Add(ctx, tok))
		for i, status := range []int{200, 429, 401} {
			ok(t, s.Record(ctx, insights.Call{Token: tok.ID, Endpoint: "events", Status: status, At: at.Add(time.Duration(i) * time.Minute)}))
		}
		ok(t, s.Record(ctx, insights.Call{Endpoint: "other", Status: 401, At: at}))
		all, err := s.Tokens(ctx)
		// A refusal isn't use: whoever held the ended token was turned away.
		if err != nil || len(all) != 1 || all[0].LastUsed == nil || !all[0].LastUsed.Equal(at.Add(time.Minute)) {
			t.Fatalf("Tokens = %+v, %v", all, err)
		}
	})

	t.Run("builds", func(t *testing.T) {
		s, _ := open(t)
		made := at.Add(-time.Hour)
		ok(t, s.Deployed(ctx, insights.Deploy{Build: "aaaaaaaaaaaa", Committed: &made, FirstSeen: at}))
		ok(t, s.Deployed(ctx, insights.Deploy{Build: "bbbbbbbbbbbb", FirstSeen: at.Add(time.Hour)}))
		ok(t, s.Deployed(ctx, insights.Deploy{Build: "aaaaaaaaaaaa", FirstSeen: at.Add(2 * time.Hour)})) // a restart
		got, err := s.Deploys(ctx, at.Add(-time.Hour), at.Add(24*time.Hour), 10)
		if err != nil || len(got) != 2 || got[0].Build != "bbbbbbbbbbbb" || !got[1].FirstSeen.Equal(at) || got[1].Committed == nil || !got[1].Committed.Equal(made) {
			t.Fatalf("Deploys = %+v, %v", got, err)
		}
		if got, _ := s.Deploys(ctx, at.Add(time.Minute), at.Add(24*time.Hour), 10); len(got) != 1 {
			t.Errorf("from later: %+v", got)
		}
		if got, _ := s.Deploys(ctx, at.Add(-time.Hour), at.Add(24*time.Hour), 1); len(got) != 1 {
			t.Errorf("limited: %+v", got)
		}
	})
}
