package evidence

import (
	"context"
	"time"

	"gameshed/internal/ids"
)

// Copy is what is encrypted, and what an administrator downloads. It has no password, token,
// passkey or Google subject, and about anybody who wasn't chosen only the account number and the
// name they had in a shared room.
type Copy struct {
	Taken   time.Time `json:"taken"`
	From    time.Time `json:"from"` // how far back it reaches, up to the concern
	To      time.Time `json:"to"`
	Concern Concern   `json:"concern"`
	People  []Person  `json:"people"`
}

// ID is an identifier, written as text in the file. No account is all zeros.
type ID struct{ ids.UUID }

// MarshalText writes it in the usual form.
func (i ID) MarshalText() ([]byte, error) { return []byte(i.String()), nil }

// UnmarshalText reads it back.
func (i *ID) UnmarshalText(b []byte) (err error) {
	i.UUID, err = ids.ParseUUID(string(b))
	return err
}

// Concern is what was reported, and who was there.
type Concern struct {
	ID          ID         `json:"concern_id"`
	Kind        string     `json:"kind"`
	Raised      time.Time  `json:"raised"`
	By          ID         `json:"raised_by_account_id"`
	ByName      string     `json:"raised_by_nickname"`
	ByChild     bool       `json:"raised_by_a_child"`
	Room        ID         `json:"room_id"`
	Game        string     `json:"game"`
	RoomMade    *time.Time `json:"room_made"`
	Present     []Present  `json:"who_was_there"`
	ParentsTold *time.Time `json:"parents_emailed"`
	AdminsTold  *time.Time `json:"administrators_emailed"`
	Resolved    *time.Time `json:"dealt_with"`
	ResolvedBy  ID         `json:"dealt_with_by_account_id"`
	Note        string     `json:"note"`
}

// Present is somebody who was in the room, or waiting outside it.
type Present struct {
	Account  ID         `json:"account_id"`
	Name     string     `json:"nickname"`
	Seat     int        `json:"seat"` // -1 if they were never let in
	Maker    bool       `json:"made_the_room"`
	Asked    time.Time  `json:"asked"`
	Admitted *time.Time `json:"let_in"`
	Left     *time.Time `json:"left"`
}

// Person is what is held about one of the people in a concern.
type Person struct {
	Account      ID        `json:"account_id"`
	NicknameThen string    `json:"nickname_then"`
	NicknameNow  string    `json:"nickname_now"`
	Deleted      bool      `json:"account_deleted"` // little is left of a deleted account
	Joined       time.Time `json:"joined"`
	SignInWith   []Login   `json:"sign_in_with"`
	SignIns      []Event   `json:"sign_in_events"`
	Rooms        []Room    `json:"rooms"`
	Visits       []Visit   `json:"visits"`
	Emails       []Email   `json:"emails_sent"`
}

// Login is an address or a username.
type Login struct {
	Kind     string `json:"kind"`
	Email    string `json:"email,omitempty"`
	Username string `json:"username,omitempty"`
}

// Event is something that happened to an account.
type Event struct {
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
}

// Room is a room somebody was in, or asked to join.
type Room struct {
	ID       ID         `json:"room_id"`
	Game     string     `json:"game"`
	Made     time.Time  `json:"made"`
	Ended    *time.Time `json:"ended"`
	Name     string     `json:"nickname_there"`
	Asked    time.Time  `json:"asked"`
	Admitted *time.Time `json:"let_in"`
	Refused  *time.Time `json:"turned_away"`
	Left     *time.Time `json:"left"`
	Others   []Other    `json:"others_there"`
}

// Other is somebody else in a room.
type Other struct {
	Account ID     `json:"account_id"`
	Name    string `json:"nickname_there"`
}

// Visit is a game page somebody opened.
type Visit struct {
	Game    string `json:"game"`
	Day     string `json:"day"`
	Seconds int    `json:"seconds_played"`
}

// Email is an email that went to somebody, without its words or address.
type Email struct {
	Template string    `json:"template"`
	At       time.Time `json:"sent"`
}

// Source reads what is held about one account between two times. NicknameThen is left empty.
type Source interface {
	Person(ctx context.Context, account ids.UUID, from, to time.Time) (Person, error)
}
