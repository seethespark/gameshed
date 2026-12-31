// Package collect decides whether Game Shed may collect information about people (spec.md §2,
// Collecting nothing). Everything that stores or receives anything about a person asks it first.
package collect

import (
	"context"
	"log/slog"
	"sync"

	"gameshed/internal/settings"
)

// Key is the setting. It is off unless its row can be read and says otherwise.
const Key = "collect_data"

// Declaration declares the setting.
var Declaration = settings.Declaration{Key: Key, Scope: settings.ScopeWeb, Kind: settings.KindBool, Default: "false", HasConsequence: true}

// Gate answers the question. A nil Gate, which is what a server with no database has, says no.
type Gate struct {
	live  *settings.Live
	ready func(context.Context) error

	mu      sync.Mutex
	checked bool
}

// NewGate makes a gate. ready reports whether the database is fit to hold anything about people:
// fully migrated, and with a role that can't rewrite the log. It is asked until it says yes.
func NewGate(live *settings.Live, ready func(context.Context) error) *Gate {
	return &Gate{live: live, ready: ready}
}

// Allowed reports whether anything about a person may be collected. Every doubt is a no: no
// database, no row, an error, or a stale answer after an error.
func (g *Gate) Allowed(ctx context.Context) bool {
	if g == nil {
		return false
	}
	s, err := g.live.Snapshot(ctx)
	if err != nil || s.Source(Key) != settings.SourceRow || !s.Bool(Key) {
		return false
	}
	if err := g.check(ctx); err != nil {
		// Logged with nothing held: the server counts its errors, and asks this gate if it may.
		slog.Error("collecting is on but the database isn't ready, so nothing is collected", "err", err)
		return false
	}
	return true
}

// check asks ready until it says yes.
func (g *Gate) check(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.checked {
		return nil
	}
	err := g.ready(ctx)
	g.checked = err == nil
	return err
}
