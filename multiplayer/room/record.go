package room

import (
	"errors"
	"time"
	"unicode/utf8"

	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/ticket"
)

// Record is what is kept of a room on disk. Its byte slices are never changed once made, so it
// can be written while the room carries on.
type Record struct {
	ID         [16]byte
	Game       string
	Seats      uint8
	Keep       time.Duration
	Build      [protocol.BuildSize]byte
	Snapshot   []byte
	Seq        uint64 // what the snapshot covers
	Actions    []Action
	Players    []Player
	Host       int
	Epoch      uint64
	Recovering bool
	TimeLeft   time.Duration // before expiry; downtime doesn't count against it
}

// Player is a seat somebody has had.
type Player struct {
	Seat     uint8
	Left     bool
	Nickname string
	LastID   uint64
}

// Record copies what should be written now.
func (r *Room) Record(now time.Time) Record {
	rec := Record{
		ID: r.id, Game: r.game, Seats: r.seats, Keep: r.keep, Build: r.build,
		Snapshot: r.snapshot, Seq: r.snapSeq, Actions: append([]Action(nil), r.log...),
		Host: r.host, Epoch: r.epoch, Recovering: r.recovering, TimeLeft: r.keep,
	}
	if !r.emptySince.IsZero() {
		rec.TimeLeft = max(0, r.emptyFor-now.Sub(r.emptySince))
	}
	for i := range r.players {
		if p := &r.players[i]; p.known {
			rec.Players = append(rec.Players, Player{uint8(i), p.left, p.nickname, p.lastID})
		}
	}
	return rec
}

var errRecord = errors.New("not a room this service could have written")

// Load makes a room from its record. After a crash it starts by recovering.
func Load(rec Record, crashed bool, now time.Time) (*Room, error) {
	if rec.Game == "" || len(rec.Game) > ticket.MaxGame || rec.Seats < ticket.MinSeats || rec.Seats > ticket.MaxSeats ||
		rec.Keep < 0 || rec.Keep > ticket.MaxKeep*time.Second || rec.TimeLeft < 0 || rec.TimeLeft > ticket.MaxKeep*time.Second ||
		len(rec.Snapshot) > protocol.MaxSnapshot || len(rec.Actions) > LogActions || rec.Host < -1 || rec.Host >= int(rec.Seats) {
		return nil, errRecord
	}
	r := &Room{
		id: rec.ID, game: rec.Game, seats: rec.Seats, keep: rec.Keep, build: rec.Build, hasBuild: true,
		host: rec.Host, epoch: rec.Epoch, snapshot: rec.Snapshot, snapSeq: rec.Seq,
		log: append([]Action(nil), rec.Actions...), recovering: rec.Recovering || crashed, asked: -1,
		emptySince: now, emptyFor: rec.TimeLeft, written: now,
	}
	for _, a := range rec.Actions {
		if a.From >= rec.Seats || len(a.Data) > protocol.MaxMessage {
			return nil, errRecord
		}
		r.logBytes += len(a.Data)
	}
	if r.logBytes > LogBytes {
		return nil, errRecord
	}
	for _, p := range rec.Players {
		if p.Seat >= rec.Seats || r.players[p.Seat].known || len(p.Nickname) > ticket.MaxNickname || !utf8.ValidString(p.Nickname) {
			return nil, errRecord
		}
		r.players[p.Seat] = seat{known: true, left: p.Left, nickname: p.Nickname, lastID: p.LastID}
	}
	if r.host >= 0 && !r.players[r.host].known {
		return nil, errRecord
	}
	// The crash, if there was one, must be remembered even if there is another before this ends.
	r.dirty = crashed && !rec.Recovering
	return r, nil
}
