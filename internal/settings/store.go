package settings

import (
	"context"

	"gameshed/internal/code"
)

// ErrNotFound is a key with no stored row.
var ErrNotFound = code.New("settings.not_found")

// Row is a row of the setting table. Ciphertext in, ciphertext out: the store never encrypts or
// decrypts, so its tests are about storage rather than cryptography.
type Row struct {
	Key    string
	Value  []byte
	Ending string // see Ending
	Secret bool
}

// Store persists settings. Writes are attributed to actor.From(ctx).
type Store interface {
	// Settings returns every live row, sorted by key, whether or not anything still declares it.
	Settings(ctx context.Context) ([]Row, error)
	// InsertSetting adds a key that isn't stored yet. It never overwrites, so a default applies
	// once and an administrator's value outranks it.
	InsertSetting(ctx context.Context, r Row) error
	// SetSetting replaces one value and its ending, or returns ErrNotFound for a key that isn't
	// stored.
	SetSetting(ctx context.Context, key string, value []byte, ending string) error
}
