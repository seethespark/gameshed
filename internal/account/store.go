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
}

// Method is an email address and password, the way of signing in that GS6 brings.
type Method struct {
	ID         ids.UUID
	AccountID  ids.UUID
	Email      string
	VerifiedAt *time.Time
	SecretHash string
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

	// Create adds a player on the free tier and their method. It is ErrTaken if the address is
	// already somebody's.
	Create(ctx context.Context, a Account, m Method) error
	Account(ctx context.Context, id ids.UUID) (Account, error)
	SetNickname(ctx context.Context, id ids.UUID, nickname string) error
	SetUsed(ctx context.Context, id ids.UUID, day time.Time) error
	// Erase deletes a player and everything personal about them, in the log too.
	Erase(ctx context.Context, id ids.UUID, at time.Time) error

	MethodByEmail(ctx context.Context, email string) (Method, error)
	MethodOf(ctx context.Context, account ids.UUID) (Method, error)
	Method(ctx context.Context, id ids.UUID) (Method, error)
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

	// Record notes what happened, and to whom if anyone.
	Record(ctx context.Context, kind string, account *ids.UUID, at time.Time) error
	// Tidy really deletes what has expired.
	Tidy(ctx context.Context, now time.Time) error
}
