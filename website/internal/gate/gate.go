// Package gate decides who may open each game and feature (spec.md §6), and keeps the tiers and staff
// groups that decision rests on.
package gate

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

var (
	// ErrNotFound is a gate, group, tier or account that isn't there.
	ErrNotFound = code.New("gate.not_found")
	// ErrName is a group with no name, or a very long one.
	ErrName = code.New("gate.group_name")
	// ErrTaken is a name another group has.
	ErrTaken = code.New("gate.group_taken")
	// ErrChild is putting a child in a staff group. Children are looked after by a parent, who
	// hasn't agreed to unfinished games.
	ErrChild = code.New("gate.group_child")
)

// Gate is one game's or feature's.
type Gate struct {
	Key     string
	Open    bool
	Tier    int // the lowest position on the ladder it is open to; 0 is everybody, visitors included
	Stopped bool
}

// Viewer is what a decision needs to know about somebody. The zero Viewer is a visitor.
type Viewer struct {
	Account ids.UUID
	Tier    int // the highest of their own and their groups'
	Groups  []ids.UUID
}

// Answer is a decision, and the line of the rules that made it.
type Answer string

const (
	Open   Answer = "open"
	Closed Answer = "closed" // it might as well not exist
	Locked Answer = "locked" // it can be seen, but needs a higher tier
)

// Decide is the rules, in order. named is whether this account is let in or kept out by name, and
// granted whether one of its groups is let in.
func Decide(g Gate, v Viewer, named *bool, granted bool) Answer {
	switch {
	case g.Stopped:
		return Closed
	case named != nil && *named:
		return Open
	case named != nil:
		return Closed
	case granted: // before the next line, so that staff can play what nobody else can see
		return Open
	case !g.Open:
		return Closed
	case v.Tier < g.Tier:
		return Locked
	}
	return Open
}

// Decision is an answer for one viewer.
type Decision struct {
	Answer Answer
	Needs  int // the tier that would open it, when it is locked
}

// Declaration is a gate the code or a game's folder says there is.
type Declaration struct {
	Key   string
	Title string // a game's
	Open  bool   // how it starts
}

// GameKey is the gate of a game's folder.
func GameKey(folder string) string { return "game." + folder }

// Named is somebody let in or kept out by name.
type Named struct {
	Key     string
	Account ids.UUID
	Allowed bool
}

// Grant is a group let through a gate.
type Grant struct {
	Key   string
	Group ids.UUID
}

// Rules are every gate and exception. There are few enough to hold them all.
type Rules struct {
	Gates  []Gate
	Named  []Named
	Grants []Grant
}

// Tier is a step on the ladder.
type Tier struct {
	Name      string
	Position  int
	Available bool
}

// Group is staff who may try games before anybody else.
type Group struct {
	ID      ids.UUID
	Name    string
	Tier    int // the tier it lifts its members to, or 0
	Members []ids.UUID
}

// Store keeps the gates, the staff groups and who is in them. What isn't there is ErrNotFound.
type Store interface {
	// Declare adds the gates that are missing, and keeps games' titles up to date.
	Declare(ctx context.Context, ds []Declaration) error
	Rules(ctx context.Context) (Rules, error)
	// SetGate changes one. The first time a game opens, that is when it was released.
	SetGate(ctx context.Context, g Gate) error
	SetNamed(ctx context.Context, n Named) error
	EndNamed(ctx context.Context, key string, account ids.UUID) error
	SetGrant(ctx context.Context, g Grant, on bool) error

	Tiers(ctx context.Context) ([]Tier, error)
	// Viewer is where somebody stands: every group they are in, families included.
	Viewer(ctx context.Context, account ids.UUID) (Viewer, error)

	Groups(ctx context.Context) ([]Group, error) // staff groups, by name
	AddGroup(ctx context.Context, id ids.UUID, name string) error
	SetGroupTier(ctx context.Context, id ids.UUID, tier int) error
	EndGroup(ctx context.Context, id ids.UUID) error
	AddMember(ctx context.Context, group, account ids.UUID) error
	EndMember(ctx context.Context, group, account ids.UUID) error
}

const (
	fresh = 20 * time.Second // how long the rules are used before they are read again
	again = 5 * time.Second  // how soon after a failure
)

// Live answers from the stored rules. While they can't be read it uses the last ones it had, and
// without any, or without a store, the caller's own answer.
type Live struct {
	Store    Store
	Declared []Declaration
	Now      func() time.Time

	mu       sync.Mutex
	rules    map[string]Gate
	named    []Named
	grants   []Grant
	next     time.Time
	declared bool
}

func (l *Live) refresh(ctx context.Context) {
	if l.Store == nil || l.Now().Before(l.next) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	l.next = l.Now().Add(again)
	if !l.declared {
		if err := l.Store.Declare(ctx, l.Declared); err != nil {
			slog.Warn("gates can't be declared, so they stand as they were", "err", err)
			return
		}
		l.declared = true
	}
	r, err := l.Store.Rules(ctx)
	if err != nil {
		slog.Warn("gates can't be read, so they stand as they were", "err", err)
		return
	}
	l.rules = map[string]Gate{}
	for _, g := range r.Gates {
		l.rules[g.Key] = g
	}
	l.named, l.grants, l.next = r.Named, r.Grants, l.Now().Add(fresh)
}

// Changed makes the next answer read the rules again.
func (l *Live) Changed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next = time.Time{}
}

// For answers for one viewer. open is how a gate stands if nothing is known about it.
func (l *Live) For(ctx context.Context, v Viewer) func(key string, open bool) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.refresh(ctx)
	rules, named, grants := l.rules, l.named, l.grants // replaced whole, never changed
	return func(key string, open bool) Decision {
		g, ok := rules[key]
		if !ok {
			g = Gate{Key: key, Open: open}
		}
		var byName *bool
		granted := false
		if !v.Account.IsZero() {
			for _, n := range named {
				if n.Key == key && n.Account == v.Account {
					byName = &n.Allowed
				}
			}
			granted = slices.ContainsFunc(grants, func(x Grant) bool { return x.Key == key && slices.Contains(v.Groups, x.Group) })
		}
		return Decision{Decide(g, v, byName, granted), g.Tier}
	}
}

// Features are the names of the feature gates open to one viewer.
func (l *Live) Features(ctx context.Context, v Viewer) []string {
	answer := l.For(ctx, v)
	l.mu.Lock()
	rules := l.rules // replaced whole, never changed
	l.mu.Unlock()
	var out []string
	for key := range rules {
		if name, ok := strings.CutPrefix(key, "feature."); ok && answer(key, false).Answer == Open {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// CleanGroupName is a group's name as it is kept.
func CleanGroupName(n string) (string, error) {
	n = strings.Join(strings.Fields(n), " ")
	if l := len([]rune(n)); l < 1 || l > 60 {
		return "", ErrName
	}
	return n, nil
}
