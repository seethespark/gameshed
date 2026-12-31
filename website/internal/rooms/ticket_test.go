package rooms_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/rooms"
	"gameshed/internal/settings"
)

// The multiplayer service checks these same samples, so the two servers can't come to disagree.
func TestTicketsAreWhatTheServiceReads(t *testing.T) {
	b, err := os.ReadFile("testdata/tickets.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Keys struct {
			Seed   string `json:"TEST_ONLY_seed_published_on_purpose_hex"`
			Public string `json:"public_hex"`
		} `json:"TEST_ONLY_key_pair_public_by_design"`
		Samples []struct {
			Name, Expect string
			Fields       struct {
				Room                       string `json:"room_hex"`
				Seat, Seats, Keep, Expires int64
				Game, Nickname             string
			}
			Ticket string `json:"ticket_hex"`
		}
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	seed, _ := hex.DecodeString(file.Keys.Seed)
	key := ed25519.NewKeyFromSeed(seed)
	n := 0
	for _, s := range file.Samples {
		if s.Expect != "accept" {
			continue
		}
		n++
		var room ids.UUID
		raw, _ := hex.DecodeString(s.Fields.Room)
		copy(room[:], raw)
		got, err := rooms.Ticket{Room: room, Seat: int(s.Fields.Seat), Seats: int(s.Fields.Seats), Keep: time.Duration(s.Fields.Keep) * time.Second,
			Expires: time.Unix(s.Fields.Expires, 0), Game: s.Fields.Game, Nickname: s.Fields.Nickname}.Sign(key)
		if err != nil || hex.EncodeToString(got) != s.Ticket {
			t.Errorf("%s: %x, %v\nwant %s", s.Name, got, err, s.Ticket)
		}
	}
	if n < 3 {
		t.Errorf("only %d good samples", n)
	}
}

// Both servers' copies must be the same file.
func TestSamplesMatchTheService(t *testing.T) {
	ours, _ := os.ReadFile("testdata/tickets.json")
	theirs, err := os.ReadFile("../../../multiplayer/testdata/tickets.json")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("the multiplayer service isn't here yet")
	}
	if string(ours) != string(theirs) {
		t.Error("testdata/tickets.json differs from multiplayer/testdata/tickets.json: copy it over")
	}
}

func TestTicketsRefuseWhatTheServiceWould(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(nil)
	good := rooms.Ticket{Room: ids.New(), Seats: 2, Keep: time.Hour, Expires: time.Now(), Game: "golf", Nickname: "Sam"}
	if _, err := good.Sign(key); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*rooms.Ticket){
		"one seat":      func(x *rooms.Ticket) { x.Seats = 1 },
		"nine seats":    func(x *rooms.Ticket) { x.Seats = 9 },
		"a seat past":   func(x *rooms.Ticket) { x.Seat = 2 },
		"kept too long": func(x *rooms.Ticket) { x.Keep = rooms.MostKeep + time.Second },
		"no game":       func(x *rooms.Ticket) { x.Game = "" },
		"no name":       func(x *rooms.Ticket) { x.Nickname = "" },
		"a long name":   func(x *rooms.Ticket) { x.Nickname = string(make([]byte, 97)) },
	} {
		bad := good
		change(&bad)
		if _, err := bad.Sign(key); err == nil {
			t.Errorf("%s was signed", name)
		}
	}
}

func TestSettings(t *testing.T) {
	r := settings.NewRegistry().Declare(rooms.Declarations...)
	private, public, err := rooms.NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	snap := func(address, key string) settings.Snapshot {
		return r.Snapshot([]settings.State{{Key: rooms.KeyAddress, Value: address}, {Key: rooms.KeyTickets, Value: key}})
	}
	s, ok := rooms.FromSettings(snap("wss://play.example/v1", private))
	if !ok || base64.RawURLEncoding.EncodeToString(s.Key.Public().(ed25519.PublicKey)) != public || s.Address != "wss://play.example/v1" {
		t.Errorf("FromSettings = %+v, %v", s, ok)
	}
	for _, x := range [][2]string{{"", private}, {"wss://x", ""}} {
		if _, ok := rooms.FromSettings(snap(x[0], x[1])); ok {
			t.Errorf("ready with half of it missing: %q", x)
		}
	}
	address, _ := r.Lookup(rooms.KeyAddress)
	for v, want := range map[string]bool{"": true, "wss://play.gameshed.fun/v1": true, "ws://localhost:8090/v1": true, "ws://play.gameshed.fun/v1": false,
		"https://play.gameshed.fun": false, "wss://": false, "wss://a:b@x/v1": false, "wss://x/v1?y": false} {
		if got := address.Validate(v) == nil; got != want {
			t.Errorf("address %q: ok = %v, want %v", v, got, want)
		}
	}
	key, _ := r.Lookup(rooms.KeyTickets)
	if key.Validate("short") == nil || key.Validate(private) != nil || !key.Sensitive {
		t.Error("the key isn't checked, or can be read back")
	}
}
