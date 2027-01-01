package rooms

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"net/url"
	"regexp"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/settings"
)

// The settings that join this site to the multiplayer service.
const (
	KeyAddress = "multiplayer_address"
	KeyTickets = "multiplayer_ticket_key"
)

var (
	// ErrAddress is an address that isn't a WebSocket's.
	ErrAddress = code.New("rooms.address")
	// ErrKey is a signing key that isn't one.
	ErrKey = code.New("rooms.key")
)

// Declarations declares them. The key is made by gameshed-admin multiplayer-keys.
var Declarations = []settings.Declaration{
	{Key: KeyAddress, Scope: settings.ScopeWeb, Kind: settings.KindString, Validate: func(v string) error {
		if v == "" {
			return nil
		}
		u, err := url.Parse(v)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			u.Scheme != "wss" && !(u.Scheme == "ws" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")) {
			return ErrAddress
		}
		return nil
	}},
	{Key: KeyTickets, Scope: settings.ScopeWeb, Kind: settings.KindString, Sensitive: true, HasConsequence: true, Validate: func(v string) error {
		if v == "" {
			return nil
		}
		_, err := decodeSeed(v)
		return err
	}},
}

// hostAndPort is a host as a content security policy can name it, with any port. Nothing in it can
// end a directive or stand for more than one host.
var hostAndPort = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*(:[0-9]{1,5})?$`)

// Origin is the scheme, host and port of the service's address, as a page's policy names it, or
// empty if the address is missing or isn't one to allow. ws:// is only for a developer's machine.
func Origin(address string, development bool) string {
	u, err := url.Parse(address)
	if err != nil || u.User != nil || !hostAndPort.MatchString(u.Host) {
		return ""
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "wss" && !(u.Scheme == "ws" && local && development) {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// Service is how to reach the multiplayer service, and the key it knows our tickets by.
type Service struct {
	Address string
	Key     ed25519.PrivateKey
}

// FromSettings is the service, and whether both halves of it are set.
func FromSettings(s settings.Snapshot) (Service, bool) {
	key, err := decodeSeed(s.String(KeyTickets))
	return Service{Address: s.String(KeyAddress), Key: key}, err == nil && s.String(KeyAddress) != ""
}

// PublicKey is the public half of the key in the settings, if there is one.
func PublicKey(s settings.Snapshot) (string, bool) {
	key, err := decodeSeed(s.String(KeyTickets))
	if err != nil {
		return "", false
	}
	return base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)), true
}

func decodeSeed(v string) (ed25519.PrivateKey, error) {
	seed, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, ErrKey
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// NewKeys makes a pair: the private half for our setting, and the public for the service.
func NewKeys() (private, public string, err error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.RawURLEncoding.EncodeToString(key.Seed()), base64.RawURLEncoding.EncodeToString(pub), nil
}

// TicketFor is how long a ticket gets somebody through the door.
const TicketFor = time.Minute

// Ticket is leave to take one seat in one room (multiplayer/SPEC.md §3).
type Ticket struct {
	Room     ids.UUID
	Seat     int
	Seats    int
	Keep     time.Duration // how long the room lasts with nobody in it
	Expires  time.Time
	Game     string
	Nickname string
}

var errTicket = errors.New("rooms: a ticket field is out of range")

// Sign writes the ticket as the service reads it.
func (t Ticket) Sign(key ed25519.PrivateKey) ([]byte, error) {
	keep, expires := int64(t.Keep/time.Second), t.Expires.Unix()
	if t.Seats < 2 || t.Seats > MostSeats || t.Seat < 0 || t.Seat >= t.Seats || keep < 0 || keep > int64(MostKeep/time.Second) ||
		expires < 0 || expires > 1<<32-1 || len(t.Game) < 1 || len(t.Game) > 40 || len(t.Nickname) < 1 || len(t.Nickname) > 96 {
		return nil, errTicket
	}
	b := append([]byte{1}, t.Room[:]...)
	b = append(b, byte(t.Seat), byte(t.Seats))
	b = binary.BigEndian.AppendUint32(b, uint32(keep))
	b = binary.BigEndian.AppendUint32(b, uint32(expires))
	b = append(append(b, byte(len(t.Game))), t.Game...)
	b = append(append(b, byte(len(t.Nickname))), t.Nickname...)
	return append(b, ed25519.Sign(key, append([]byte("gameshed ticket\x00"), b...))...), nil
}
