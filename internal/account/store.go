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
	// SetActive lets somebody sign in, or stops them. It is ErrLastAdmin if nobody would be left to
	// give out roles.
	SetActive(ctx context.Context, id ids.UUID, active bool) error
	// People finds up to limit accounts, newest first: by email address or username if name is
	// exactly that, or by nickname if it holds name. An empty name finds everyone.
	People(ctx context.Context, name string, limit int) ([]Person, error)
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
	EndGuardian(ctx context.Context, guardian, child ids.UUID) error

	// AddInvitation adds a link, and stops any earlier one to that family.
	AddInvitation(ctx context.Context, i Invitation) error
	// Invitation finds one that is live at the given time.
	Invitation(ctx context.Context, hash [32]byte, now time.Time) (Invitation, error)
	// UseInvitation spends one, and is ErrNotFound if somebody else just did.
	UseInvitation(ctx context.Context, hash [32]byte, by ids.UUID) error

	Held(ctx context.Context, id ids.UUID) (Held, error)

	// Record notes what happened, and to whom if anyone.
	Record(ctx context.Context, kind string, account *ids.UUID, at time.Time) error
	// Tidy really deletes what has expired.
	Tidy(ctx context.Context, now time.Time) error
}
