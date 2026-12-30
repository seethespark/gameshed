// Package protocol is the multiplayer messages, byte for byte, as SPEC.md §4 sets them out.
//
// The first byte is the type in its high 4 bits and a seat in its low 4. Decoding is strict: a
// message that is not laid out exactly as the table says is refused, and every length is bounded
// before it is used. Decoded byte slices point into the message they came from.
package protocol

import (
	"encoding/binary"
	"errors"
	"unicode/utf8"
)

// Types sent by the browser.
const (
	Hello   = 1
	Act     = 2
	Cast    = 3
	Save    = 4
	Restore = 5
	Leave   = 6
	Check   = 7
	Resync  = 8
	Renew   = 9
	Remove  = 10
)

// Types sent by the service.
const (
	Welcome    = 1
	ActOut     = 2
	CastOut    = 3
	Players    = 4
	Host       = 5
	Want       = 6
	CheckOut   = 7
	Bye        = 8
	ErrorReply = 9
)

// Reason says why something was refused or a connection closed (SPEC.md §8).
type Reason uint8

// The reasons. Their numbers are on the wire and never change.
const (
	BadTicket     Reason = 1
	ExpiredTicket Reason = 2
	WrongBuild    Reason = 3
	Recovering    Reason = 4
	NotHost       Reason = 5
	Stale         Reason = 6
	SlowDown      Reason = 7
	LogFull       Reason = 8
	TooBig        Reason = 9
	Busy          Reason = 10
	RenewNeeded   Reason = 11
	Replaced      Reason = 12
	Restarting    Reason = 13
	Left          Reason = 14
	Malformed     Reason = 15
)

var names = [...]string{"", "bad_ticket", "expired_ticket", "wrong_build", "recovering", "not_host", "stale", "slow_down",
	"log_full", "too_big", "busy", "renew", "replaced", "restarting", "left", "malformed"}

// String is the reason's code, safe to log.
func (r Reason) String() string {
	if int(r) < len(names) && r > 0 {
		return names[r]
	}
	return "unknown"
}

// Retry says whether a browser told bye with this reason should try again.
func (r Reason) Retry() bool {
	return r == ExpiredTicket || r == Busy || r == RenewNeeded || r == Restarting
}

// Player states, as in a players message.
const (
	Away = 0
	Here = 1
	Gone = 2 // left for good
)

// Sizes. A message is the whole WebSocket message, its first byte included.
const (
	MaxMessage   = 1024
	MaxSnapshot  = 32 * 1024 // save and restore
	MaxSeats     = 8
	Everyone     = 15 // a cast's low bits: everyone else
	MaxNickname  = 96
	BuildSize    = 8
	ChecksumSize = 4
)

var (
	// ErrMalformed is a message that is not laid out as its type says.
	ErrMalformed = errors.New("malformed message")
	// ErrTooBig is a message over its type's limit.
	ErrTooBig = errors.New("message too big")
	// ErrUnknown is a type nobody knows. It is ignored, so either end can be updated first.
	ErrUnknown = errors.New("unknown message type")
)

// Header is a message's first byte.
func Header(kind, low uint8) byte { return kind<<4 | low&0x0f }

// Limit is the longest a browser's message starting with this byte may be.
func Limit(first byte) int {
	if k := first >> 4; k == Save || k == Restore {
		return MaxSnapshot
	}
	return MaxMessage
}

// ClientMessage is a message from a browser. Which fields are set depends on Type.
type ClientMessage struct {
	Type  uint8
	To    uint8              // cast; the seat to remove
	Build [BuildSize]byte    // hello
	Have  uint64             // hello
	ID    uint64             // act
	Epoch uint64             // save
	Seq   uint64             // save, restore, check
	Sum   [ChecksumSize]byte // check
	Data  []byte             // act, cast, save, restore: the game's bytes. hello, renew: the ticket
}

type reader struct {
	b   []byte
	bad bool
}

// uvarint reads a number in its shortest form, as binary.AppendUvarint writes it.
func (r *reader) uvarint() uint64 {
	v, n := binary.Uvarint(r.b)
	if n <= 0 || (n > 1 && r.b[n-1] == 0) {
		r.bad, r.b = true, nil
		return 0
	}
	r.b = r.b[n:]
	return v
}

func (r *reader) take(n uint64) []byte {
	if n > uint64(len(r.b)) {
		r.bad, r.b = true, nil
		return nil
	}
	out := r.b[:n:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) octet() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) rest() []byte {
	out := r.b
	r.b = nil
	return out
}

// DecodeClient reads a message from a browser.
func DecodeClient(msg []byte) (ClientMessage, error) {
	var m ClientMessage
	if len(msg) == 0 {
		return m, ErrMalformed
	}
	if len(msg) > Limit(msg[0]) {
		return m, ErrTooBig
	}
	m.Type = msg[0] >> 4
	low := msg[0] & 0x0f
	if m.Type < Hello || m.Type > Remove {
		return m, ErrUnknown
	}
	switch {
	case m.Type == Cast && (low < MaxSeats || low == Everyone), m.Type == Remove && low < MaxSeats:
		m.To = low
	case m.Type == Cast || m.Type == Remove || low != 0:
		return m, ErrMalformed
	}
	r := reader{b: msg[1:]}
	switch m.Type {
	case Hello:
		copy(m.Build[:], r.take(BuildSize))
		m.Have = r.uvarint()
		m.Data = r.rest()
	case Act:
		m.ID = r.uvarint()
		m.Data = r.rest()
	case Cast:
		m.Data = r.rest()
	case Save:
		m.Epoch = r.uvarint()
		m.Seq = r.uvarint()
		m.Data = r.rest()
	case Restore:
		m.Seq = r.uvarint()
		m.Data = r.rest()
	case Check:
		m.Seq = r.uvarint()
		copy(m.Sum[:], r.take(ChecksumSize))
	case Renew:
		m.Data = r.rest()
	case Leave, Resync, Remove:
	}
	if r.bad || len(r.b) != 0 {
		return ClientMessage{Type: m.Type}, ErrMalformed
	}
	return m, nil
}

// AppendClient writes a message as a browser would. It is for tests, samples and the load test.
func AppendClient(dst []byte, m ClientMessage) []byte {
	low := uint8(0)
	if m.Type == Cast || m.Type == Remove {
		low = m.To
	}
	dst = append(dst, Header(m.Type, low))
	switch m.Type {
	case Hello:
		dst = append(dst, m.Build[:]...)
		dst = binary.AppendUvarint(dst, m.Have)
	case Act:
		dst = binary.AppendUvarint(dst, m.ID)
	case Save:
		dst = binary.AppendUvarint(dst, m.Epoch)
		dst = binary.AppendUvarint(dst, m.Seq)
	case Restore:
		dst = binary.AppendUvarint(dst, m.Seq)
	case Check:
		dst = binary.AppendUvarint(dst, m.Seq)
		return append(dst, m.Sum[:]...)
	case Leave, Resync, Remove:
		return dst
	}
	return append(dst, m.Data...)
}

// Player is one seat in a players or welcome message.
type Player struct {
	Seat     uint8
	State    uint8
	Nickname string
}

// Action is one action in a welcome.
type Action struct {
	From uint8
	Data []byte
}

// WelcomeMessage is everything a browser needs to join or catch up.
type WelcomeMessage struct {
	Seat     uint8
	Host     uint8
	Epoch    uint64
	ID       uint64 // the last action id accepted from this seat
	Seq      uint64 // what the snapshot covers
	Players  []Player
	Snapshot []byte
	Actions  []Action // numbered Seq+1 onwards
}

func appendPlayers(dst []byte, players []Player) []byte {
	dst = append(dst, byte(len(players)))
	for _, p := range players {
		dst = append(dst, p.Seat, p.State, byte(len(p.Nickname)))
		dst = append(dst, p.Nickname...)
	}
	return dst
}

// AppendWelcome writes a welcome.
func AppendWelcome(dst []byte, w WelcomeMessage) []byte {
	dst = append(dst, Header(Welcome, w.Seat), w.Host)
	dst = binary.AppendUvarint(dst, w.Epoch)
	dst = binary.AppendUvarint(dst, w.ID)
	dst = binary.AppendUvarint(dst, w.Seq)
	dst = appendPlayers(dst, w.Players)
	dst = binary.AppendUvarint(dst, uint64(len(w.Snapshot)))
	dst = append(dst, w.Snapshot...)
	for _, a := range w.Actions {
		dst = append(dst, a.From)
		dst = binary.AppendUvarint(dst, uint64(len(a.Data)))
		dst = append(dst, a.Data...)
	}
	return dst
}

// AppendAct writes a numbered action.
func AppendAct(dst []byte, from uint8, seq, id uint64, data []byte) []byte {
	dst = append(dst, Header(ActOut, from))
	dst = binary.AppendUvarint(dst, seq)
	dst = binary.AppendUvarint(dst, id)
	return append(dst, data...)
}

// AppendCast writes a cast. The service itself only rewrites the first byte of what arrived.
func AppendCast(dst []byte, from uint8, data []byte) []byte {
	return append(append(dst, Header(CastOut, from)), data...)
}

// AppendPlayersMessage writes a players message.
func AppendPlayersMessage(dst []byte, players []Player) []byte {
	return appendPlayers(append(dst, Header(Players, 0)), players)
}

// AppendHost writes a change of host.
func AppendHost(dst []byte, host uint8, epoch uint64) []byte {
	return binary.AppendUvarint(append(dst, Header(Host, host)), epoch)
}

// AppendWant asks for a snapshot.
func AppendWant(dst []byte, seq uint64) []byte {
	return binary.AppendUvarint(append(dst, Header(Want, 0)), seq)
}

// AppendCheck passes a checksum on.
func AppendCheck(dst []byte, from uint8, seq uint64, sum [ChecksumSize]byte) []byte {
	dst = binary.AppendUvarint(append(dst, Header(CheckOut, from)), seq)
	return append(dst, sum[:]...)
}

// AppendBye says the connection is about to close.
func AppendBye(dst []byte, why Reason) []byte {
	retry := byte(0)
	if why.Retry() {
		retry = 1
	}
	return append(dst, Header(Bye, 0), byte(why), retry)
}

// AppendError refuses something and keeps the connection.
func AppendError(dst []byte, why Reason) []byte {
	return append(dst, Header(ErrorReply, 0), byte(why))
}

// ServerMessage is a message from the service. Which fields are set depends on Type.
type ServerMessage struct {
	Type    uint8
	From    uint8 // act, cast, check; the host for a host message
	Epoch   uint64
	Seq     uint64
	ID      uint64
	Sum     [ChecksumSize]byte
	Data    []byte
	Players []Player
	Welcome *WelcomeMessage
	Reason  Reason
	Retry   bool
}

func (r *reader) players() []Player {
	count := int(r.octet())
	if count > MaxSeats {
		r.bad, r.b = true, nil
		return nil
	}
	players := make([]Player, 0, count)
	for range count {
		p := Player{Seat: r.octet(), State: r.octet()}
		name := r.take(uint64(r.octet()))
		if p.Seat >= MaxSeats || p.State > Gone || len(name) > MaxNickname || !utf8.Valid(name) {
			r.bad = true
		}
		p.Nickname = string(name)
		players = append(players, p)
	}
	return players
}

// DecodeServer reads a message from the service, as the browser library does. It is for tests and
// the load test.
func DecodeServer(msg []byte) (ServerMessage, error) {
	var m ServerMessage
	if len(msg) == 0 {
		return m, ErrMalformed
	}
	m.Type = msg[0] >> 4
	low := msg[0] & 0x0f
	r := reader{b: msg[1:]}
	switch m.Type {
	case Welcome:
		w := &WelcomeMessage{Seat: low, Host: r.octet()}
		w.Epoch, w.ID, w.Seq = r.uvarint(), r.uvarint(), r.uvarint()
		w.Players = r.players()
		w.Snapshot = r.take(r.uvarint())
		for len(r.b) > 0 && !r.bad {
			a := Action{From: r.octet()}
			a.Data = r.take(r.uvarint())
			w.Actions = append(w.Actions, a)
		}
		if w.Seat >= MaxSeats || w.Host >= MaxSeats {
			r.bad = true
		}
		m.Welcome = w
	case ActOut:
		m.From = low
		m.Seq, m.ID = r.uvarint(), r.uvarint()
		m.Data = r.rest()
	case CastOut:
		m.From = low
		m.Data = r.rest()
	case Players:
		m.Players = r.players()
	case Host:
		m.From = low
		m.Epoch = r.uvarint()
	case Want:
		m.Seq = r.uvarint()
	case CheckOut:
		m.From = low
		m.Seq = r.uvarint()
		copy(m.Sum[:], r.take(ChecksumSize))
	case Bye:
		m.Reason = Reason(r.octet())
		retry := r.octet()
		r.bad = r.bad || retry > 1
		m.Retry = retry == 1
	case ErrorReply:
		m.Reason = Reason(r.octet())
	default:
		return m, ErrUnknown
	}
	if r.bad || len(r.b) != 0 {
		return ServerMessage{Type: m.Type}, ErrMalformed
	}
	return m, nil
}
