package account

import (
	"context"
	"time"

	"gameshed/internal/ids"
)

// Account is a player.
type Account struct {
	ID         ids.UUID
	Nickname   string
	Active     bool
	LastUsedOn time.Time // a day, at midnight UTC
	Child      bool      // somebody looks after it
	// NicknameLocked is a name an administrator reset, which stays until they allow another.
	NicknameLocked bool
}

// Method is a way of signing in: an email address and password, a child's username and passphrase,
// or a Google account.
type Method struct {
	ID         ids.UUID
	AccountID  ids.UUID
	Email      string // empty for a child
	Username   string // empty for everyone else
	VerifiedAt *time.Time
	SecretHash string // empty for Google
	Subject    string // Google's own identifier, for Google alone
}

// Person is an account as an administrator sees it. Not the address: they rarely need it.
type Person struct {
	Account
	Username string // a child's
	JoinedAt time.Time
}

// Session is one signed-in browser. Only the cookie's hash is known.
type Session struct {
	TokenHash  [32]byte
	AccountID  ids.UUID
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// Purpose is what a link sent by email may be used for.
type Purpose string

const (
	Verify Purpose = "verify"
	Reset  Purpose = "reset"
)

// Link is a link sent by email. Only its secret's hash is known.
type Link struct {
	TokenHash [32]byte
	MethodID  ids.UUID
	Purpose   Purpose
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Identity is one hashed way somebody who is kept out might come back: an address, or a Google
// account. Address is the hash of the address it was kept with, so that lifting by address lifts
// both. Nothing else is kept, and nothing says whose it was.
type Identity struct{ Hash, Address [32]byte }

// Store keeps accounts. Packages mem and pg implement it and storetest holds them to the same
// behaviour. A record that doesn't exist, or has been deleted, is ErrNotFound.
type Store interface {
	// InTx runs fn so that its writes happen together or not at all.
	InTx(ctx context.Context, fn func(context.Context) error) error

	// Create adds a player on the free tier and their method. It is ErrTaken if the address or
	// username is already somebody's. A child needs a guardian before the transaction ends.
	Create(ctx context.Context, a Account, m Method) error
	Account(ctx context.Context, id ids.UUID) (Account, error)
	SetNickname(ctx context.Context, id ids.UUID, nickname string) error
	// LockNickname sets a name, here and in every room they are in, and stops it being changed.
	LockNickname(ctx context.Context, id ids.UUID, nickname string) error
	UnlockNickname(ctx context.Context, id ids.UUID) error
	// SetActive lets somebody sign in, or stops them. It is ErrLastAdmin if nobody would be left to
	// give out roles.
	SetActive(ctx context.Context, id ids.UUID, active bool) error
	// People finds up to limit accounts, newest first: by email address or username if name is
	// exactly that, or by nickname if it holds name. An empty name finds everyone.
	People(ctx context.Context, name string, limit int) ([]Person, error)
	// Person finds one account, as People would.
	Person(ctx context.Context, id ids.UUID) (Person, error)
	SetUsed(ctx context.Context, id ids.UUID, day time.Time) error
	// Erase deletes a player and everything personal about them, in the log too. It ends their part
	// in any family, and is refused if that would leave a child with nobody. It is ErrLastAdmin if
	// nobody would be left to give out roles.
	Erase(ctx context.Context, id ids.UUID, at time.Time) error

	// AddMethod adds another way into an account. It is ErrTaken if the address already has a
	// password, or the Google account is already somebody's.
	AddMethod(ctx context.Context, m Method) error
	// The first four find passwords and passphrases, never Google.
	MethodByEmail(ctx context.Context, email string) (Method, error)
	MethodByUsername(ctx context.Context, username string) (Method, error)
	MethodOf(ctx context.Context, account ids.UUID) (Method, error)
	Method(ctx context.Context, id ids.UUID) (Method, error)
	MethodByGoogle(ctx context.Context, subject string) (Method, error)
	GoogleOf(ctx context.Context, account ids.UUID) (Method, error)
	// GoogleByEmail is the newest Google sign-in that came with this address.
	GoogleByEmail(ctx context.Context, email string) (Method, error)
	// EndGoogle removes Google from an account, and everything personal about it.
	EndGoogle(ctx context.Context, account ids.UUID) error
	// SetSecret changes a password.
	SetSecret(ctx context.Context, method ids.UUID, hash string) error
	SetVerified(ctx context.Context, method ids.UUID, at time.Time) error

	AddSession(ctx context.Context, s Session) error
	Session(ctx context.Context, hash [32]byte) (Session, error)
	TouchSession(ctx context.Context, hash [32]byte, seen, expires time.Time) error
	EndSession(ctx context.Context, hash [32]byte) error
	EndSessions(ctx context.Context, account ids.UUID) error

	AddLink(ctx context.Context, l Link) error
	// Link finds one that is live at the given time, unused and for that purpose.
	Link(ctx context.Context, hash [32]byte, p Purpose, now time.Time) (Link, error)
	// UseLink spends a link, and is ErrNotFound if somebody else just did.
	UseLink(ctx context.Context, hash [32]byte, at time.Time) error
	// EndLinks stops every unused link of that purpose for a method.
	EndLinks(ctx context.Context, method ids.UUID, p Purpose, at time.Time) error

	// AddFamily begins a family with its owner in it.
	AddFamily(ctx context.Context, family, owner ids.UUID) error
	FamilyOf(ctx context.Context, account ids.UUID) (Family, error)
	SetOwner(ctx context.Context, family, account ids.UUID) error
	EndFamily(ctx context.Context, family ids.UUID) error
	AddMember(ctx context.Context, family, account ids.UUID) error
	EndMember(ctx context.Context, family, account ids.UUID) error
	AddGuardian(ctx context.Context, g Guardianship) error
	SetMayPlay(ctx context.Context, guardian, child ids.UUID, agree bool) error
	// SetPaused is somebody's own switch against being asked to play, and SetChildPaused an adult's
	// for a child they look after.
	SetPaused(ctx context.Context, account ids.UUID, paused bool) error
	SetChildPaused(ctx context.Context, guardian, child ids.UUID, paused bool) error
	Paused(ctx context.Context, account ids.UUID) (Paused, error)
	EndGuardian(ctx context.Context, guardian, child ids.UUID) error

	// AddInvitation adds a link, and stops any earlier one to that family.
	AddInvitation(ctx context.Context, i Invitation) error
	// Invitation finds one that is live at the given time.
	Invitation(ctx context.Context, hash [32]byte, now time.Time) (Invitation, error)
	// UseInvitation spends one, and is ErrNotFound if somebody else just did.
	UseInvitation(ctx context.Context, hash [32]byte, by ids.UUID) error

	Held(ctx context.Context, id ids.UUID) (Held, error)

	// Deleting on time (specs/deletion.md). Unconfirmed finds password accounts made before a
	// time whose address nobody has confirmed.
	Unconfirmed(ctx context.Context, before time.Time, limit int) ([]ids.UUID, error)
	// Household is the accounts kept or deleted with this one, locked if inside InTx.
	Household(ctx context.Context, id ids.UUID) (Household, error)
	// UnusedUnwarned and UnusedDue give one account of each household that nobody has used since
	// lastUsed and that nobody in holds a role. Unwarned are those with somebody still to tell, and
	// an address to tell; due are those where everybody was told by warnedBy.
	UnusedUnwarned(ctx context.Context, lastUsed time.Time, limit int) ([]ids.UUID, error)
	UnusedDue(ctx context.Context, lastUsed, warnedBy time.Time, limit int) ([]ids.UUID, error)
	// Warn notes that somebody was told. The first time stands.
	Warn(ctx context.Context, id ids.UUID, at time.Time) error
	// ForgetWarnings drops those sent before somebody in the household last came: they are stale.
	ForgetWarnings(ctx context.Context) error

	// AddHandover replaces any other for that child.
	AddHandover(ctx context.Context, h Handover) error
	// Handover and HandoverOf find one that is live at the given time.
	Handover(ctx context.Context, hash [32]byte, now time.Time) (Handover, error)
	HandoverOf(ctx context.Context, child ids.UUID, now time.Time) (Handover, error)
	// EndHandover really deletes it, and is ErrNotFound if there wasn't one.
	EndHandover(ctx context.Context, child ids.UUID) error
	// EndChild removes a child's username and words, and everything personal about them.
	EndChild(ctx context.Context, account ids.UUID) error
	// SetGrown marks a member as somebody who grew up here and now has their own login.
	SetGrown(ctx context.Context, family, account ids.UUID) error

	// KeepOut keeps hashes. One already kept stays as it was.
	KeepOut(ctx context.Context, who []Identity) error
	// KeptOut reports whether any of these is kept.
	KeptOut(ctx context.Context, hashes ...[32]byte) (bool, error)
	// LetIn really deletes each of these, and whatever was kept with it as its address.
	LetIn(ctx context.Context, hashes ...[32]byte) error

	// Record notes what happened, and to whom if anyone.
	Record(ctx context.Context, kind string, account *ids.UUID, at time.Time) error
	// Tidy really deletes what has expired.
	Tidy(ctx context.Context, now time.Time) error
}
