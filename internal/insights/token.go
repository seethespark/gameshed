package insights

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"time"

	"gameshed/internal/ids"
)

// prefix lets a secret scanner, and a person, tell what a leaked one is.
const prefix = "gsi_"

var agentName = regexp.MustCompile(`^agent(\.[a-z0-9-]+){1,3}$`)

// Tokens makes and ends them.
type Tokens struct {
	Store Store
	Now   func() time.Time
}

// Make gives an agent a new token, ending any it had. The token is returned this once.
func (s *Tokens) Make(ctx context.Context, agent string, by ids.UUID) (string, error) {
	if !agentName.MatchString(agent) || len(agent) > 60 {
		return "", ErrAgent
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails
	secret := prefix + base64.RawURLEncoding.EncodeToString(b)
	now := s.Now()
	return secret, s.Store.Add(ctx, Token{ID: ids.New(), Agent: agent, Hash: sha256.Sum256([]byte(secret)), MadeBy: by, Made: now, Expires: now.Add(Life)})
}

// List is every token, newest first.
func (s *Tokens) List(ctx context.Context) ([]Token, error) { return s.Store.Tokens(ctx) }

// Revoke ends one.
func (s *Tokens) Revoke(ctx context.Context, id ids.UUID) error {
	return s.Store.Revoke(ctx, id, s.Now())
}
