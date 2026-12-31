// Package feedback is what players tell us: a face and a comment, and "Something's wrong"
// (specs/feedback.md). Like everything about people, it works only while collecting is on.
package feedback

import (
	"context"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
)

const (
	// MaxComment is the most characters of a comment.
	MaxComment = 4000
	// MaxNote is the most characters of an administrator's note on a concern.
	MaxNote = 1000
	// KeepYears is how long a comment is kept, and a concern after it is resolved.
	KeepYears = 2
)

var (
	// ErrEmpty is feedback with neither a face nor a comment.
	ErrEmpty = code.New("feedback.empty")
	// ErrLong is a comment or a note that is too long.
	ErrLong = code.New("feedback.long")
	// ErrKind is a concern with no choice made.
	ErrKind = code.New("concern.kind")
	// ErrNotFound is a game or a concern that isn't there.
	ErrNotFound = code.New("feedback.not_found")
)

// Feedback is one face, comment or both.
type Feedback struct {
	ID      ids.UUID
	Account ids.UUID // zero once they have deleted it
	Child   bool     // as they were when they gave it
	Game    string   // its folder, or empty for the shed
	Score   int      // 1 to 5, or 0 for none
	Comment string   // always empty for a child
	Path    string
	Build   string
	At      time.Time
	// Nickname is filled in when listing, and never for a child.
	Nickname string
}

// Month is the faces given for one game in one month.
type Month struct {
	Game  string
	Month time.Time // its first day
	Count int
	Sum   int
}

// The choices somebody can make when something is wrong. There is no typing.
const (
	BadName       = "bad_name"
	UnknownPerson = "unknown_person"
	SomethingElse = "something_else"
)

// Kinds are those choices, in the order they are offered.
var Kinds = []string{BadName, UnknownPerson, SomethingElse}

// Concern is somebody saying that something is wrong.
type Concern struct {
	ID      ids.UUID
	By      ids.UUID
	ByName  string // as it was
	ByChild bool
	Kind    string
	At      time.Time

	// The room it was said in, kept here because the room goes after 30 days. Zero from elsewhere.
	Room     ids.UUID
	Game     string
	RoomMade *time.Time
	Players  []Present

	ParentsTold *time.Time // when an email reached one of them
	AdminsTold  *time.Time
	Resolved    *time.Time
	ResolvedBy  ids.UUID
	Note        string
}

// Present is somebody who was in the room, or waiting outside it.
type Present struct {
	Account  ids.UUID // zero if it had been deleted
	Name     string   // as it was
	Seat     int      // -1 if they were never let in
	Maker    bool
	Asked    time.Time
	Admitted *time.Time
	Left     *time.Time
}

// Store keeps both. Packages mem and pg implement it and storetest holds them to the same
// behaviour.
type Store interface {
	// Add keeps feedback. It is ErrNotFound for a game there isn't.
	Add(ctx context.Context, f Feedback) error
	// List is the newest first. game is a folder, "" for everything or Shed for the shed alone.
	List(ctx context.Context, game string, limit int) ([]Feedback, error)
	// Months are the faces given since a time, by game and UK month.
	Months(ctx context.Context, since time.Time) ([]Month, error)
	// Scrub removes the comments given before a time, and keeps the faces.
	Scrub(ctx context.Context, before time.Time) error
	// Of is what one account has given, oldest first.
	Of(ctx context.Context, account ids.UUID) ([]Feedback, error)

	Raise(ctx context.Context, c Concern) error
	// Told notes when emails about a concern got away. A nil time changes nothing.
	Told(ctx context.Context, id ids.UUID, parents, admins *time.Time) error
	// Concerns are those waiting, oldest first, then the resolved, newest first.
	Concerns(ctx context.Context, limit int) ([]Concern, error)
	// Resolve marks one. It is ErrNotFound if there is none waiting with that number.
	Resolve(ctx context.Context, id, by ids.UUID, at time.Time, note string) error
	// Concern is one, with who was there, or ErrNotFound.
	Concern(ctx context.Context, id ids.UUID) (Concern, error)
	// RaisedBy are the concerns of some accounts, newest first, without who else was there.
	RaisedBy(ctx context.Context, accounts []ids.UUID) ([]Concern, error)
}

// Shed is what List takes for feedback given on the shed page.
const Shed = "-"
