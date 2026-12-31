// Package evidence keeps what a serious report needs (specs/evidence.md): a separate, encrypted
// copy of a concern and what is held about the people in it, for a year.
//
// It is a copy and not a block. Deleting an account works exactly as it did, and nothing shows
// anybody that a copy exists.
package evidence

import (
	"context"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

// Window is how far before a concern the copy reaches (SI 2026/268 reg 8(2)).
const Window = 14 * 24 * time.Hour

// What has been done with a hold. Ended is by somebody, and Expired by the daily job.
const (
	Taken      = "taken"
	Opened     = "opened"
	Referenced = "referenced"
	Extended   = "extended"
	Ended      = "ended"
	Expired    = "expired"
)

// Reasons are the ones a hold may be extended for.
var Reasons = []string{"police_asked", "investigation_open", "report_sent_later"}

var (
	// ErrNotFound is a hold that isn't there, or whose time is up.
	ErrNotFound = code.New("evidence.not_found")
	// ErrReference is a reference number that isn't letters, digits and dashes.
	ErrReference = code.New("evidence.reference")
	// ErrReason is extending with no reason chosen.
	ErrReason = code.New("evidence.reason")
	// ErrChanged is extending a hold that has been extended since the page was drawn.
	ErrChanged = code.New("evidence.changed")
)

// Hold is one copy and what is known about it outside the copy, none of which says who is in it.
type Hold struct {
	ID          ids.UUID
	Concern     ids.UUID
	TakenBy     ids.UUID
	TakenByName string // filled in when reading
	Taken       time.Time
	Expires     time.Time
	Reference   string
	Last        string // Taken, Opened, Referenced or Extended
	Reason      string // why it was last extended
	Copy        []byte // encrypted, and only from Store.Hold
}

// Step is one thing done with a hold.
type Step struct {
	Action string
	By     ids.UUID // zero for the daily job
	ByName string
	At     time.Time
	Reason string
}

// Store keeps holds. Packages mem and pg implement it and storetest holds them to the same
// behaviour. A hold whose time is up is not found, even before the daily job has deleted it.
type Store interface {
	Add(ctx context.Context, h Hold) error
	// Hold is one, with its copy.
	Hold(ctx context.Context, id ids.UUID, now time.Time) (Hold, error)
	// List is the newest first, without the copies.
	List(ctx context.Context, now time.Time) ([]Hold, error)
	// Opened notes that somebody has read the copy.
	Opened(ctx context.Context, id ids.UUID, now time.Time) error
	SetReference(ctx context.Context, id ids.UUID, reference string, now time.Time) error
	// Extend moves the end of a hold that still ends at from, and is ErrChanged otherwise.
	Extend(ctx context.Context, id ids.UUID, reason string, from, to, now time.Time) error
	// End really deletes one.
	End(ctx context.Context, id ids.UUID, now time.Time) error
	// History is what has been done with each hold, oldest first, those that have gone included.
	History(ctx context.Context) (map[ids.UUID][]Step, error)
}
