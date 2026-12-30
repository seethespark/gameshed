package ticket

// testdata/tickets.json holds the samples both servers test against. This file makes it
// (go test ./ticket -update) and checks it has not drifted.

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "write testdata/tickets.json again")

const file = "../testdata/tickets.json"

// The test key's seed is a sentence, so that nobody mistakes it for a secret.
const testSeed = "gameshed test key, not a secret!"

type fields struct {
	Room     string `json:"room_hex"`
	Seat     uint8  `json:"seat"`
	Seats    uint8  `json:"seats"`
	Keep     uint32 `json:"keep"`
	Expires  uint32 `json:"expires"`
	Game     string `json:"game"`
	Nickname string `json:"nickname"`
}

type held struct {
	Room  string `json:"room_hex"`
	Seat  uint8  `json:"seat"`
	Seats uint8  `json:"seats"`
	Game  string `json:"game"`
}

type sample struct {
	Name   string  `json:"name"`
	Why    string  `json:"why"`
	Expect string  `json:"expect"` // accept, bad_ticket or expired_ticket
	Now    int64   `json:"now"`
	Held   *held   `json:"already_connected_as,omitempty"`
	Fields *fields `json:"fields,omitempty"`
	Hex    string  `json:"ticket_hex"`
	Base64 string  `json:"ticket_base64url"`
}

type samples struct {
	About string `json:"about"`
	Key   struct {
		Seed     string `json:"TEST_ONLY_seed_published_on_purpose_hex"`
		Public   string `json:"public_hex"`
		Public64 string `json:"public_base64url"`
	} `json:"TEST_ONLY_key_pair_public_by_design"`
	Prefix  string   `json:"signature_prefix_hex"`
	Samples []sample `json:"samples"`
}

const now = 1_800_000_000 // January 2027

func makeSamples() samples {
	key := ed25519.NewKeyFromSeed([]byte(testSeed))
	other := ed25519.NewKeyFromSeed([]byte("another test key, also published"))
	var s samples
	s.About = "Sample multiplayer tickets (SPEC.md §3). Made by `go test ./ticket -update` in multiplayer/. " +
		"Check each at the time `now`. Where `already_connected_as` is given, the ticket is sent as a renewal on that connection."
	s.Key.Seed = hex.EncodeToString(key.Seed())
	pub := key.Public().(ed25519.PublicKey)
	s.Key.Public = hex.EncodeToString(pub)
	s.Key.Public64 = base64.RawURLEncoding.EncodeToString(pub)
	s.Prefix = hex.EncodeToString([]byte(Prefix))

	room := [16]byte{0x01, 0x8f, 0x3a, 0x11, 0x22, 0x33, 0x70, 0x44, 0x80, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb}
	otherRoom := room
	otherRoom[15] = 0xbc
	good := Claims{Room: room, Seat: 0, Seats: 2, Keep: 3600, Expires: now + 60, Game: "heliumhigh", Nickname: "Sam"}
	show := func(c Claims) *fields {
		return &fields{hex.EncodeToString(c.Room[:]), c.Seat, c.Seats, c.Keep, c.Expires, c.Game, c.Nickname}
	}
	add := func(name, why, expect string, c *Claims, h *held, b []byte) {
		x := sample{Name: name, Why: why, Expect: expect, Now: now, Held: h, Hex: hex.EncodeToString(b), Base64: base64.RawURLEncoding.EncodeToString(b)}
		if c != nil {
			x.Fields = show(*c)
		}
		s.Samples = append(s.Samples, x)
	}
	signed := func(name, why, expect string, change func(*Claims), h *held) {
		c := good
		change(&c)
		add(name, why, expect, &c, h, SignBody(key, Append(nil, c)))
	}
	heliumSeat0 := &held{Room: hex.EncodeToString(room[:]), Seat: 0, Seats: 2, Game: "heliumhigh"}

	signed("maker", "the room's maker", "accept", func(c *Claims) {}, nil)
	signed("friend", "seat 1, with letters outside ASCII", "accept", func(c *Claims) { c.Seat, c.Nickname = 1, "Zoë ✨" }, nil)
	signed("largest", "every field at its limit", "accept", func(c *Claims) {
		c.Seat, c.Seats, c.Keep, c.Game, c.Nickname = 7, 8, MaxKeep, strings.Repeat("g", MaxGame), strings.Repeat("é", MaxNickname/2)
	}, nil)
	signed("last second", "expires is now, which still gets in", "accept", func(c *Claims) { c.Expires = now }, nil)
	signed("renewal", "a fresh ticket for the seat already held", "accept", func(c *Claims) {}, heliumSeat0)

	signed("expired", "one second late", "expired_ticket", func(c *Claims) { c.Expires = now - 1 }, nil)
	signed("seat out of range", "seat 2 of 2", "bad_ticket", func(c *Claims) { c.Seat = 2 }, nil)
	signed("one seat", "a room has at least 2", "bad_ticket", func(c *Claims) { c.Seats = 1 }, nil)
	signed("nine seats", "a room has at most 8", "bad_ticket", func(c *Claims) { c.Seats = 9 }, nil)
	signed("kept too long", "keep is a second over 7 days", "bad_ticket", func(c *Claims) { c.Keep = MaxKeep + 1 }, nil)
	signed("no game", "empty folder name", "bad_ticket", func(c *Claims) { c.Game = "" }, nil)
	signed("game with a path", "a folder name has only a-z, 0-9, - and _", "bad_ticket", func(c *Claims) { c.Game = "../secrets" }, nil)
	signed("game too long", "41 bytes", "bad_ticket", func(c *Claims) { c.Game = strings.Repeat("g", MaxGame+1) }, nil)
	signed("no nickname", "empty nickname", "bad_ticket", func(c *Claims) { c.Nickname = "" }, nil)
	signed("nickname too long", "97 bytes", "bad_ticket", func(c *Claims) { c.Nickname = strings.Repeat("n", MaxNickname+1) }, nil)

	whole := SignBody(key, Append(nil, good))
	bad := func(name, why string, b []byte) { add(name, why, "bad_ticket", nil, nil, b) }
	latin := good
	latin.Nickname = "Zo\xeb"
	bad("nickname not UTF-8", "the nickname's bytes are Latin-1", SignBody(key, Append(nil, latin)))
	body := Append(nil, good)
	body[0] = 2
	bad("version 2", "correctly signed, unknown version", SignBody(key, body))
	bad("trailing byte", "correctly signed, with a byte after the nickname", SignBody(key, append(Append(nil, good), 0)))
	altered := bytes.Clone(whole)
	altered[17] = 1
	bad("altered seat", "the seat was changed after signing", altered)
	altered = bytes.Clone(whole)
	altered[len(altered)-1] ^= 1
	bad("altered signature", "one bit of the signature flipped", altered)
	bad("another key", "signed by a different private key", SignBody(other, Append(nil, good)))
	unprefixed := Append(nil, good)
	bad("no prefix", "signed without the prefix in front", append(unprefixed, ed25519.Sign(key, unprefixed)...))
	bad("cut short", "the last byte is missing", whole[:len(whole)-1])
	bad("extra byte", "a byte after the signature", append(bytes.Clone(whole), 0))
	bad("empty", "nothing at all", nil)

	signed("wrong room", "genuine, but renews a connection in another room", "bad_ticket", func(c *Claims) { c.Room = otherRoom }, heliumSeat0)
	signed("wrong seat", "genuine, but renews another seat's connection", "bad_ticket", func(c *Claims) { c.Seat = 1 }, heliumSeat0)
	signed("wrong game", "genuine, but the room is another game", "bad_ticket", func(c *Claims) { c.Game = "shedgolf" }, heliumSeat0)
	signed("wrong seat count", "genuine, but the room has 2 seats", "bad_ticket", func(c *Claims) { c.Seats = 4 }, heliumSeat0)
	return s
}

// Matches says whether a renewal is for what a connection already holds. The service's room
// does the same; this states the rule for the samples.
func matches(c Claims, h *held) bool {
	return h == nil || (hex.EncodeToString(c.Room[:]) == h.Room && c.Seat == h.Seat && c.Seats == h.Seats && c.Game == h.Game)
}

func TestSamples(t *testing.T) {
	want, err := json.MarshalIndent(makeSamples(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if *update {
		if err := os.WriteFile(file, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("testdata/tickets.json is out of date: run go test ./ticket -update")
	}

	var s samples
	if err := json.Unmarshal(got, &s); err != nil {
		t.Fatal(err)
	}
	pub, err := ParsePublicKey(s.Key.Public64)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range s.Samples {
		b, err := hex.DecodeString(x.Hex)
		if err != nil {
			t.Fatal(x.Name, err)
		}
		if b64, err := base64.RawURLEncoding.DecodeString(x.Base64); err != nil || !bytes.Equal(b, b64) {
			t.Error(x.Name, "the two spellings differ")
		}
		claims, err := Verify(pub, b, time.Unix(x.Now, 0))
		result := "accept"
		switch {
		case errors.Is(err, ErrExpired):
			result = "expired_ticket"
		case errors.Is(err, ErrBad) || (err == nil && !matches(claims, x.Held)):
			result = "bad_ticket"
		}
		if result != x.Expect {
			t.Errorf("%s: got %s, want %s", x.Name, result, x.Expect)
		}
		if result == "accept" {
			signed, err := Sign(ed25519.NewKeyFromSeed([]byte(testSeed)), claims)
			if err != nil || !bytes.Equal(signed, b) {
				t.Error(x.Name, "signing the fields again gives other bytes")
			}
		}
	}
}
