package protocol

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// These are the wire, byte for byte, as SPEC.md §4 has it. The browser library must agree.
var clientGolden = []struct {
	name string
	m    ClientMessage
	wire []byte
}{
	{"hello", ClientMessage{Type: Hello, Build: [8]byte{1, 2, 3, 4, 5, 6, 7, 8}, Have: 300, Data: []byte("T")}, []byte{0x10, 1, 2, 3, 4, 5, 6, 7, 8, 0xac, 0x02, 'T'}},
	{"act", ClientMessage{Type: Act, ID: 1, Data: []byte("d")}, []byte{0x20, 1, 'd'}},
	{"cast to all", ClientMessage{Type: Cast, To: Everyone, Data: []byte("d")}, []byte{0x3f, 'd'}},
	{"cast to one", ClientMessage{Type: Cast, To: 7, Data: []byte{}}, []byte{0x37}},
	{"save", ClientMessage{Type: Save, Epoch: 2, Seq: 128, Data: []byte("s")}, []byte{0x40, 2, 0x80, 1, 's'}},
	{"restore", ClientMessage{Type: Restore, Seq: 5, Data: []byte("s")}, []byte{0x50, 5, 's'}},
	{"leave", ClientMessage{Type: Leave}, []byte{0x60}},
	{"check", ClientMessage{Type: Check, Seq: 9, Sum: [4]byte{0xde, 0xad, 0xbe, 0xef}}, []byte{0x70, 9, 0xde, 0xad, 0xbe, 0xef}},
	{"resync", ClientMessage{Type: Resync}, []byte{0x80}},
	{"renew", ClientMessage{Type: Renew, Data: []byte("T")}, []byte{0x90, 'T'}},
	{"remove", ClientMessage{Type: Remove, To: 3}, []byte{0xa3}},
}

func TestClientWire(t *testing.T) {
	for _, test := range clientGolden {
		if got := AppendClient(nil, test.m); !bytes.Equal(got, test.wire) {
			t.Errorf("%s: wrote % x", test.name, got)
		}
		got, err := DecodeClient(test.wire)
		if err != nil || !reflect.DeepEqual(got, test.m) {
			t.Errorf("%s: read %+v %v", test.name, got, err)
		}
	}
}

var serverGolden = []struct {
	name string
	wire []byte
	want ServerMessage
	made []byte
}{
	{name: "welcome", wire: []byte{0x11, 0, 3, 4, 5, 1, 1, 1, 2, 'A', 'n', 1, 'S', 0, 1, 'x'},
		made: AppendWelcome(nil, WelcomeMessage{Seat: 1, Host: 0, Epoch: 3, ID: 4, Seq: 5, Players: []Player{{1, Here, "An"}}, Snapshot: []byte("S"), Actions: []Action{{0, []byte("x")}}}),
		want: ServerMessage{Type: Welcome, Welcome: &WelcomeMessage{Seat: 1, Epoch: 3, ID: 4, Seq: 5, Players: []Player{{1, Here, "An"}}, Snapshot: []byte("S"), Actions: []Action{{0, []byte("x")}}}}},
	{name: "act", wire: []byte{0x23, 7, 2, 'd'}, made: AppendAct(nil, 3, 7, 2, []byte("d")), want: ServerMessage{Type: ActOut, From: 3, Seq: 7, ID: 2, Data: []byte("d")}},
	{name: "cast", wire: []byte{0x32, 'd'}, made: AppendCast(nil, 2, []byte("d")), want: ServerMessage{Type: CastOut, From: 2, Data: []byte("d")}},
	{name: "players", wire: []byte{0x40, 1, 0, 2, 1, 'B'}, made: AppendPlayersMessage(nil, []Player{{0, Gone, "B"}}), want: ServerMessage{Type: Players, Players: []Player{{0, Gone, "B"}}}},
	{name: "host", wire: []byte{0x52, 6}, made: AppendHost(nil, 2, 6), want: ServerMessage{Type: Host, From: 2, Epoch: 6}},
	{name: "want", wire: []byte{0x60, 8}, made: AppendWant(nil, 8), want: ServerMessage{Type: Want, Seq: 8}},
	{name: "check", wire: []byte{0x71, 9, 1, 2, 3, 4}, made: AppendCheck(nil, 1, 9, [4]byte{1, 2, 3, 4}), want: ServerMessage{Type: CheckOut, From: 1, Seq: 9, Sum: [4]byte{1, 2, 3, 4}}},
	{name: "bye", wire: []byte{0x80, 13, 1}, made: AppendBye(nil, Restarting), want: ServerMessage{Type: Bye, Reason: Restarting, Retry: true}},
	{name: "error", wire: []byte{0x90, 7}, made: AppendError(nil, SlowDown), want: ServerMessage{Type: ErrorReply, Reason: SlowDown}},
}

func TestServerWire(t *testing.T) {
	for _, test := range serverGolden {
		if !bytes.Equal(test.made, test.wire) {
			t.Errorf("%s: wrote % x", test.name, test.made)
		}
		got, err := DecodeServer(test.wire)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: read %+v %v", test.name, got, err)
		}
	}
}

func TestStrict(t *testing.T) {
	for name, test := range map[string]struct {
		wire []byte
		want error
	}{
		"empty":                 {nil, ErrMalformed},
		"type 0":                {[]byte{0x00}, ErrUnknown},
		"type 11":               {[]byte{0xb0, 1}, ErrUnknown},
		"remove seat 8":         {[]byte{0xa8}, ErrMalformed},
		"remove seat 15":        {[]byte{0xaf}, ErrMalformed},
		"bytes after remove":    {[]byte{0xa1, 0}, ErrMalformed},
		"low bits on an act":    {[]byte{0x21, 1}, ErrMalformed},
		"cast to seat 8":        {[]byte{0x38}, ErrMalformed},
		"cast to 14":            {[]byte{0x3e}, ErrMalformed},
		"short hello":           {[]byte{0x10, 1, 2, 3}, ErrMalformed},
		"hello with no have":    {[]byte{0x10, 1, 2, 3, 4, 5, 6, 7, 8}, ErrMalformed},
		"no id":                 {[]byte{0x20}, ErrMalformed},
		"unfinished number":     {[]byte{0x20, 0x80}, ErrMalformed},
		"number too long":       {[]byte{0x20, 0x81, 0x00}, ErrMalformed},
		"number over 64 bits":   {append([]byte{0x20}, bytes.Repeat([]byte{0xff}, 11)...), ErrMalformed},
		"bytes after leave":     {[]byte{0x60, 0}, ErrMalformed},
		"bytes after resync":    {[]byte{0x80, 0}, ErrMalformed},
		"short checksum":        {[]byte{0x70, 1, 1, 2, 3}, ErrMalformed},
		"long checksum":         {[]byte{0x70, 1, 1, 2, 3, 4, 5}, ErrMalformed},
		"over 1 KB":             {append([]byte{0x3f}, make([]byte, 1024)...), ErrTooBig},
		"unknown and over 1 KB": {append([]byte{0xf0}, make([]byte, 1024)...), ErrTooBig},
		"over 32 KB":            {append([]byte{0x40}, make([]byte, MaxSnapshot)...), ErrTooBig},
	} {
		if _, err := DecodeClient(test.wire); !errors.Is(err, test.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, wire := range map[string][]byte{
		"nine players":          {0x40, 9},
		"name longer than rest": {0x40, 1, 0, 1, 5, 'a'},
		"name not UTF-8":        {0x40, 1, 0, 1, 1, 0xff},
		"name over 96 bytes":    append([]byte{0x40, 1, 0, 1, 97}, strings.Repeat("a", 97)...),
		"snapshot past the end": {0x10, 0, 0, 0, 0, 0, 9},
		"action past the end":   {0x10, 0, 0, 0, 0, 0, 0, 1, 9},
		"retry neither 0 nor 1": {0x80, 1, 2},
		"bytes after an error":  {0x90, 1, 0},
	} {
		if _, err := DecodeServer(wire); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Budgets (SPEC.md §4): what the service adds to a game's bytes.
func TestHeaderSizes(t *testing.T) {
	if n := len(AppendAct(nil, 7, 100_000, 100_000, nil)); n > 8 {
		t.Error("an action's header is", n)
	}
	if n := len(AppendCast(nil, 7, nil)); n != 1 {
		t.Error("a cast's header is", n)
	}
}

// Test 12: no bytes break the decoder, and what it accepts it would write the same way.
func FuzzDecodeClient(f *testing.F) {
	for _, test := range clientGolden {
		f.Add(test.wire)
	}
	f.Fuzz(func(t *testing.T, wire []byte) {
		m, err := DecodeClient(wire)
		if err != nil {
			return
		}
		if len(wire) > Limit(wire[0]) {
			t.Fatal("over the limit")
		}
		if got := AppendClient(nil, m); !bytes.Equal(got, wire) {
			t.Fatalf("% x became % x", wire, got)
		}
	})
}

func FuzzDecodeServer(f *testing.F) {
	for _, test := range serverGolden {
		f.Add(test.wire)
	}
	f.Fuzz(func(t *testing.T, wire []byte) { _, _ = DecodeServer(wire) })
}
