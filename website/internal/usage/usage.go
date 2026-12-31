// Package usage counts what is played and what breaks (specs/usage.md, spec.md §7).
//
// Nothing here may be reached unless collect.Gate says so: the site serves none of its routes
// otherwise, and ServerFault asks for itself.
package usage

import (
	"context"
	"errors"
	"time"
	_ "time/tzdata" // UK days, whatever the host has installed

	"gameshed/internal/ids"
)

// The audiences. All is only ever a total.
const (
	All     = "all"
	Player  = "player"
	Child   = "child"
	Visitor = "visitor"
)

// The periods.
const (
	Day   = "day"
	Week  = "week"
	Month = "month"
)

const (
	// KeepDays is how many days of visits are held, today among them, and how long an unseen fault is.
	KeepDays = 90
	// MinimumGroup is the fewest a kept total may speak of.
	MinimumGroup = 5
	// Hidden is a figure not said, as too few would be behind it.
	Hidden = -1

	// MaxSeconds is the longest a visit can claim, and MaxRise the most one message can add.
	MaxSeconds = 12 * 60 * 60
	MaxRise    = 10 * 60
	// MaxReadyMS is the longest a game can claim to have taken to load.
	MaxReadyMS = 10 * 60 * 1000
	// MaxFaults is how many different faults are kept, so that made-up ones can't fill the database.
	MaxFaults = 500
)

// ErrNotFound is a visit or game that isn't there.
var ErrNotFound = errors.New("usage: not found")

// Visit is one game page opened.
type Visit struct {
	ID            ids.UUID
	Game          string // its folder
	Build         string
	Audience      string
	Account       ids.UUID // a player's only
	Day           time.Time
	ActiveSeconds int
	ReadyMS       int // 0: never ready
	HadError      bool
}

// Total is one game's figures for one period and audience.
type Total struct {
	Game          string
	Period        string
	Start         time.Time
	Audience      string
	Visits        int
	Players       int // these six may be Hidden
	Returning     int
	TotalSeconds  int
	MedianSeconds int
	MedianReadyMS int
	P95ReadyMS    int
	ErrorVisits   int
}

// Fault is one thing that broke, already cleaned.
type Fault struct {
	Game     string // empty: the server
	Message  string
	Position string
	Browser  string
	Build    string
}

// Known is a fault and how often it has happened.
type Known struct {
	Fault
	Count       int
	First, Last time.Time // days
}

// Store keeps visits, totals and faults. Packages mem and pg implement it, and storetest holds them
// to the same behaviour. Every time given or returned is a UK day, as midnight UTC.
type Store interface {
	// Add begins a visit. It is ErrNotFound for a game there isn't, and does nothing if the id is taken.
	Add(ctx context.Context, v Visit) error
	// Update raises a visit's running total by no more than MaxRise, keeps the first load time, and
	// remembers an error. It is ErrNotFound if this game has no visit with that id.
	Update(ctx context.Context, v Visit) error
	// Visits are those from one day up to but not including another.
	Visits(ctx context.Context, from, to time.Time) ([]Visit, error)
	// Of are the visits linked to an account.
	Of(ctx context.Context, account ids.UUID) ([]Visit, error)
	// Keep replaces everything held for each game, period and start among the totals.
	Keep(ctx context.Context, totals []Total) error
	// Totals are those of one kind of period starting from one day up to but not including another.
	Totals(ctx context.Context, period string, from, to time.Time) ([]Total, error)
	// Break counts a fault under its fingerprint. A new one beyond MaxFaults is dropped.
	Break(ctx context.Context, f Fault, fingerprint string, day time.Time) error
	// Faults are the latest seen first.
	Faults(ctx context.Context) ([]Known, error)
	// Forget really deletes visits from before one day, and faults not seen since before another.
	Forget(ctx context.Context, visitsBefore, faultsBefore time.Time) error
}
