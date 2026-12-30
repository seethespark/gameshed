// Package insights is the read-only Insights API of standards.md §6 (specs/insights.md): how agents
// see how the live site is doing without touching its database.
//
// Nothing that could point to a person crosses it. Everything answered is built here from counts,
// from words on a list, or from values of a checked shape. Nothing typed by anybody is passed on as
// it was.
//
// It is served only while collect.Gate says yes, like everything that receives anything.
package insights

import (
	"context"
	"errors"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

const (
	// MinimumGroup is the fewest anything answered may speak of.
	MinimumGroup = 5
	// Life is how long a token works.
	Life = 90 * 24 * time.Hour
)

var (
	// ErrUnauthorised is a missing, wrong, ended or revoked token. Which is never said.
	ErrUnauthorised = code.New("insights.unauthorised")
	// ErrWindow is a from or to that isn't a date, or the wrong way round.
	ErrWindow = code.New("insights.window")
	// ErrUnknown is an address under the API that isn't one.
	ErrUnknown = code.New("insights.unknown")
	// ErrMethod is anything but GET. Nothing here can be written.
	ErrMethod = code.New("insights.method")
	// ErrAgent is a name that isn't an agent's.
	ErrAgent = code.New("insights.agent")
	// ErrNotFound is a token that isn't there.
	ErrNotFound = errors.New("insights: not found")
)

// Token is leave for one agent. The token itself is never kept, only its hash.
type Token struct {
	ID      ids.UUID
	Agent   string
	Hash    [32]byte
	MadeBy  ids.UUID
	Made    time.Time
	Expires time.Time
	Revoked *time.Time

	// Filled in by Tokens, for the page that lists them.
	MadeByName string
	LastUsed   *time.Time
}

// Live reports whether it works at a time.
func (t Token) Live(now time.Time) bool { return t.Revoked == nil && now.Before(t.Expires) }

// Call is one call, without what was asked or answered.
type Call struct {
	Token    ids.UUID // zero for one nobody made
	Endpoint string
	Status   int
	At       time.Time
}

// Deploy is one build that has run.
type Deploy struct {
	Build     string
	Committed *time.Time
	FirstSeen time.Time
}

// Store keeps the tokens, the record of calls and the builds. Packages mem and pg implement it, and
// storetest holds them to the same behaviour.
type Store interface {
	// Add keeps a token, and revokes any other of the same agent's that isn't: one each.
	Add(ctx context.Context, t Token) error
	// ByHash finds one, working or not. ErrNotFound for a hash nobody has.
	ByHash(ctx context.Context, hash [32]byte) (Token, error)
	// Tokens are all of them, newest first, with when each was last used.
	Tokens(ctx context.Context) ([]Token, error)
	// Revoke ends one now. ErrNotFound if there is none to end.
	Revoke(ctx context.Context, id ids.UUID, at time.Time) error
	// Record notes a call.
	Record(ctx context.Context, c Call) error
	// Deployed notes that a build has run. The first time stands.
	Deployed(ctx context.Context, d Deploy) error
	// Deploys are those first seen from one time up to another, newest first.
	Deploys(ctx context.Context, from, to time.Time, limit int) ([]Deploy, error)
}

// Count is how often something happened on one UK day.
type Count struct {
	Day   time.Time // as midnight UTC
	Event string
	Count int
	// People is how many different people were behind it, as far as that can be told. Where it
	// can't be, it is the same as Count.
	People int
}

// Plays are one game's visits on one UK day.
type Plays struct {
	Day    time.Time
	Game   string
	Visits int
	Ready  []int // load times in milliseconds, of those that loaded
}

// Given is one piece of feedback.
type Given struct {
	At      time.Time
	Game    string // empty: the shed
	Build   string
	Score   int // 0: none
	Comment string
	Account ids.UUID // zero once deleted. Used to count people, and never answered
}

// Broken is one kind of fault.
type Broken struct {
	Fingerprint string
	Game        string // empty: the server
	Message     string // never answered whole: only its kind
	Position    string
	Browser     string
	Build       string
	Count       int
	First, Last time.Time // days
}

// Source is what the API reads. Only package pg implements it.
type Source interface {
	// Events are those on days from from up to but not including to.
	Events(ctx context.Context, from, to time.Time) ([]Count, error)
	Plays(ctx context.Context, from, to time.Time) ([]Plays, error)
	// Feedback is what was given from one instant up to another.
	Feedback(ctx context.Context, from, to time.Time) ([]Given, error)
	// Faults are those last seen on days from from up to but not including to.
	Faults(ctx context.Context, from, to time.Time) ([]Broken, error)
}
