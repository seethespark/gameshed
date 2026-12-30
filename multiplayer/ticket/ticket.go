// Package ticket checks the signed tickets that get a browser into a room (SPEC.md §3).
//
// The web server signs them. The service holds only the public key. Sign is here for tests,
// samples and the load test.
package ticket

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// What a ticket is made of.
const (
	Version     = 1
	Prefix      = "gameshed ticket\x00" // goes in front of what is signed
	MaxGame     = 40
	MaxNickname = 96
	MinSeats    = 2
	MaxSeats    = 8
	MaxKeep     = 7 * 24 * 60 * 60

	fixed = 1 + 16 + 1 + 1 + 4 + 4
	// MaxSize is the longest a good ticket can be.
	MaxSize = fixed + 1 + MaxGame + 1 + MaxNickname + ed25519.SignatureSize
)

// Claims is what a ticket says.
type Claims struct {
	Room     [16]byte
	Seat     uint8
	Seats    uint8
	Keep     uint32 // seconds an empty room lasts
	Expires  uint32 // Unix time; the last second it gets you in
	Game     string
	Nickname string
}

var (
	// ErrBad is a ticket that is altered, forged, malformed or for something else.
	ErrBad = errors.New("bad ticket")
	// ErrExpired is a genuine ticket that has run out.
	ErrExpired = errors.New("expired ticket")
)

// Valid says whether the fields are ones a ticket may carry.
func (c Claims) Valid() bool {
	if c.Seats < MinSeats || c.Seats > MaxSeats || c.Seat >= c.Seats || c.Keep > MaxKeep {
		return false
	}
	if len(c.Game) < 1 || len(c.Game) > MaxGame || len(c.Nickname) < 1 || len(c.Nickname) > MaxNickname || !utf8.ValidString(c.Nickname) {
		return false
	}
	for _, r := range c.Game {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// Append writes the signed part of a ticket. It does not check the fields.
func Append(dst []byte, c Claims) []byte {
	dst = append(dst, Version)
	dst = append(dst, c.Room[:]...)
	dst = append(dst, c.Seat, c.Seats)
	dst = binary.BigEndian.AppendUint32(dst, c.Keep)
	dst = binary.BigEndian.AppendUint32(dst, c.Expires)
	dst = append(append(dst, byte(len(c.Game))), c.Game...)
	return append(append(dst, byte(len(c.Nickname))), c.Nickname...)
}

// SignBody signs whatever it is given as a ticket's signed part. Tests use it to make bad ones.
func SignBody(key ed25519.PrivateKey, body []byte) []byte {
	sig := ed25519.Sign(key, append([]byte(Prefix), body...))
	return append(append([]byte(nil), body...), sig...)
}

// Sign makes a ticket.
func Sign(key ed25519.PrivateKey, c Claims) ([]byte, error) {
	if !c.Valid() {
		return nil, ErrBad
	}
	return SignBody(key, Append(nil, c)), nil
}

// parse reads the signed part, which must be exactly used up.
func parse(body []byte) (Claims, bool) {
	var c Claims
	if len(body) < fixed+2 || body[0] != Version {
		return c, false
	}
	copy(c.Room[:], body[1:17])
	c.Seat, c.Seats = body[17], body[18]
	c.Keep = binary.BigEndian.Uint32(body[19:23])
	c.Expires = binary.BigEndian.Uint32(body[23:27])
	rest := body[fixed:]
	for _, field := range []*string{&c.Game, &c.Nickname} {
		if len(rest) < 1 || len(rest)-1 < int(rest[0]) {
			return Claims{}, false
		}
		end := 1 + int(rest[0]) // as an int: 1+255 is nothing in a byte
		*field, rest = string(rest[1:end]), rest[end:]
	}
	return c, len(rest) == 0 && c.Valid()
}

// Verify checks a ticket at a given time. Nothing in an error comes from the ticket.
func Verify(key ed25519.PublicKey, b []byte, now time.Time) (Claims, error) {
	if len(key) != ed25519.PublicKeySize || len(b) > MaxSize || len(b) < fixed+2+ed25519.SignatureSize {
		return Claims{}, ErrBad
	}
	body, sig := b[:len(b)-ed25519.SignatureSize], b[len(b)-ed25519.SignatureSize:]
	signed := make([]byte, 0, len(Prefix)+MaxSize)
	if !ed25519.Verify(key, append(append(signed, Prefix...), body...), sig) {
		return Claims{}, ErrBad
	}
	c, ok := parse(body)
	if !ok {
		return Claims{}, ErrBad
	}
	if now.Unix() > int64(c.Expires) {
		return Claims{}, ErrExpired
	}
	return c, nil
}

// ParsePublicKey reads MULTIPLAYER_TICKET_KEY: the 32 bytes as base64url or base64, with or
// without padding, or as hex.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	s = strings.TrimSpace(s)
	if len(s) == 2*ed25519.PublicKeySize {
		if b, err := hex.DecodeString(s); err == nil {
			return b, nil
		}
	}
	s = strings.TrimRight(s, "=")
	for _, enc := range []*base64.Encoding{base64.RawURLEncoding, base64.RawStdEncoding} {
		if b, err := enc.DecodeString(s); err == nil && len(b) == ed25519.PublicKeySize {
			return b, nil
		}
	}
	return nil, errors.New("not an Ed25519 public key: want 32 bytes as base64url or hex")
}
