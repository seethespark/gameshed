// Package room is one game in progress: who is in it, what has happened, and who hosts.
//
// It has no goroutines, clock or IO. Each call takes the time and one thing that happened, and
// fills an Out with what to send, close, save or delete. Next says when it wants a Tick. The
// rules are SPEC.md §3 to §8.
//
// A Room is not safe for use by two goroutines. The server gives each its own.
package room

import (
	"time"

	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/ticket"
)

// The times and limits of SPEC.md.
const (
	HostWait     = 10 * time.Second // a dropped host keeps the role this long
	RenewWithin  = 15 * time.Minute
	SaveEvery    = 5 * time.Second
	EmptyRewrite = 10 * time.Minute // so that an empty room's saved time left stays near the truth
	RecoverWait  = 10 * time.Second // for everyone to come back after a crash
	AnswerWait   = 5 * time.Second  // for a want to be answered

	LogActions = 256
	LogBytes   = 32 * 1024
)

type rate struct{ each, burst float64 } // tokens a second, and the most held

var (
	actRate    = rate{10, 20}
	castRate   = rate{30, 30}
	otherRate  = rate{20, 40} // save, restore, check and renew
	resyncRate = rate{0.5, 1}
)

type bucket struct {
	spent float64 // zero is a full bucket
	at    time.Time
}

func (b *bucket) take(now time.Time, r rate) bool {
	if d := now.Sub(b.at); d > 0 {
		b.spent = max(0, b.spent-d.Seconds()*r.each)
		b.at = now
	}
	if b.spent > r.burst-1 {
		return false
	}
	b.spent++
	return true
}

// Conn names one connection. Zero is none.
type Conn uint64

// Send is a message that must arrive, in order.
type Send struct {
	To   Conn
	Data []byte
}

// Out is what a call asks to be done. The caller reuses it, after Reset.
type Out struct {
	Sends []Send
	// Cast is one message for several receivers, of which only the newest from a seat matters.
	// It is the bytes that arrived, with the first one rewritten.
	Cast   []byte
	From   uint8
	CastTo [protocol.MaxSeats]Conn
	Casts  int
	// Close is connections to close once what was sent to them has gone.
	Close  []Conn
	Save   bool // write Record
	Delete bool // the room is over
}

// Reset empties an Out, keeping its memory.
func (o *Out) Reset() {
	clear(o.Sends)
	o.Sends, o.Close = o.Sends[:0], o.Close[:0]
	o.Cast, o.Casts, o.Save, o.Delete = nil, 0, false, false
}

func (o *Out) send(to Conn, data []byte) { o.Sends = append(o.Sends, Send{to, data}) }

type seat struct {
	known    bool // somebody has had this seat
	left     bool // and given it up for good
	nickname string
	lastID   uint64 // the newest action accepted

	conn     Conn
	welcomed bool
	expect   uint64 // the next action id this connection may send; 0 before its first
	have     uint64 // from hello, for recovery
	tried    bool   // asked for a snapshot in this recovery
	resync   bool   // waiting for a fresh welcome
	renewed  time.Time

	acts, casts, others, resyncs bucket
}

// Action is one numbered action since the snapshot.
type Action struct {
	From uint8
	Data []byte
}

// Room is one room.
type Room struct {
	id    [16]byte
	game  string
	seats uint8
	keep  time.Duration

	build    [protocol.BuildSize]byte
	hasBuild bool
	players  [protocol.MaxSeats]seat

	host  int // -1 before anybody
	epoch uint64

	snapshot []byte
	snapSeq  uint64
	log      []Action // numbered snapSeq+1 onwards
	logBytes int

	moveHost time.Time // when the role moves; zero if the host is here or nobody else is

	emptySince time.Time // zero while anyone is connected
	emptyFor   time.Duration

	dirty   bool
	written time.Time

	recovering bool
	recoverBy  time.Time // when to choose, or to give up on the one asked
	asked      int       // the seat asked for a snapshot, or -1
	wanted     uint64    // the seq asked for

	resyncBy time.Time // zero unless a want is out for a resync

	over bool
}

// New makes the room a ticket names.
func New(c ticket.Claims) *Room {
	return &Room{id: c.Room, game: c.Game, seats: c.Seats, keep: time.Duration(c.Keep) * time.Second, host: -1, asked: -1}
}

// ID is the room's id.
func (r *Room) ID() [16]byte { return r.id }

// Over says whether the room has ended.
func (r *Room) Over() bool { return r.over }

// Connected is how many seats are connected.
func (r *Room) Connected() int {
	n := 0
	for i := range r.players {
		if r.players[i].conn != 0 {
			n++
		}
	}
	return n
}

// Gone says whether a seat has been given up for good.
func (r *Room) Gone(seat int) bool { return r.players[seat].left }

// Seat is the seat a connection holds, or -1.
func (r *Room) Seat(c Conn) int {
	if c != 0 {
		for i := range r.players {
			if r.players[i].conn == c {
				return i
			}
		}
	}
	return -1
}

func (r *Room) latest() uint64 { return r.snapSeq + uint64(len(r.log)) }

// refuse turns away a connection that holds no seat.
func refuse(o *Out, c Conn, why protocol.Reason) {
	o.send(c, protocol.AppendBye(nil, why))
	o.Close = append(o.Close, c)
}

// Join is a hello with a good ticket for this room.
func (r *Room) Join(now time.Time, conn Conn, c ticket.Claims, build [protocol.BuildSize]byte, have uint64, o *Out) {
	if r.over {
		refuse(o, conn, protocol.Busy)
		return
	}
	if c.Room != r.id || c.Game != r.game || c.Seats != r.seats || c.Seat >= r.seats {
		refuse(o, conn, protocol.BadTicket)
		return
	}
	p := &r.players[c.Seat]
	if p.left {
		refuse(o, conn, protocol.Left)
		return
	}
	others := r.Connected()
	if p.conn != 0 {
		others--
	}
	if r.hasBuild && build != r.build && others > 0 {
		refuse(o, conn, protocol.WrongBuild)
		return
	}
	if p.conn != 0 {
		refuse(o, p.conn, protocol.Replaced)
	}
	if !p.known || p.nickname != c.Nickname || !r.hasBuild || r.build != build || r.keep != time.Duration(c.Keep)*time.Second {
		r.dirty = true
	}
	r.build, r.hasBuild = build, true
	r.keep = time.Duration(c.Keep) * time.Second
	p.known, p.nickname, p.conn, p.renewed = true, c.Nickname, conn, now
	p.welcomed, p.expect, p.have, p.tried, p.resync = false, 0, have, false, false
	r.emptySince = time.Time{}

	moved := false
	if r.host < 0 {
		r.host, r.dirty = int(c.Seat), true
	} else {
		moved = r.settleHost(now)
	}

	if r.recovering {
		o.send(conn, protocol.AppendError(nil, protocol.Recovering))
		if r.recoverBy.IsZero() {
			r.recoverBy = now.Add(RecoverWait)
		}
		if r.asked == int(c.Seat) { // it came back on a new connection
			o.send(conn, protocol.AppendWant(nil, r.wanted))
		}
	} else {
		r.welcome(int(c.Seat), o)
	}
	r.tellPlayers(int(c.Seat), o)
	if moved {
		r.tellHost(int(c.Seat), o)
	}
	r.recover(now, o)
	r.finish(now, o)
}

func (r *Room) list() []protocol.Player {
	var players []protocol.Player
	for i := range r.players {
		p := &r.players[i]
		if !p.known {
			continue
		}
		state := uint8(protocol.Away)
		if p.left {
			state = protocol.Gone
		} else if p.conn != 0 {
			state = protocol.Here
		}
		players = append(players, protocol.Player{Seat: uint8(i), State: state, Nickname: p.nickname})
	}
	return players
}

func (r *Room) welcome(i int, o *Out) {
	p := &r.players[i]
	actions := make([]protocol.Action, len(r.log))
	for j, a := range r.log {
		actions[j] = protocol.Action{From: a.From, Data: a.Data}
	}
	b := make([]byte, 0, 64+len(r.snapshot)+r.logBytes+4*len(r.log)+protocol.MaxSeats*(3+protocol.MaxNickname))
	o.send(p.conn, protocol.AppendWelcome(b, protocol.WelcomeMessage{
		Seat: uint8(i), Host: uint8(r.host), Epoch: r.epoch, ID: p.lastID, Seq: r.snapSeq,
		Players: r.list(), Snapshot: r.snapshot, Actions: actions,
	}))
	p.welcomed, p.resync = true, false
}

// toWelcomed sends one message to everyone who has been welcomed, but for one seat.
func (r *Room) toWelcomed(except int, data []byte, o *Out) {
	for i := range r.players {
		if p := &r.players[i]; i != except && p.conn != 0 && p.welcomed {
			o.send(p.conn, data)
		}
	}
}

func (r *Room) tellPlayers(except int, o *Out) {
	r.toWelcomed(except, protocol.AppendPlayersMessage(nil, r.list()), o)
}

func (r *Room) tellHost(except int, o *Out) {
	r.toWelcomed(except, protocol.AppendHost(nil, uint8(r.host), r.epoch), o)
}

func (r *Room) lowest() int {
	for i := range r.players {
		if r.players[i].conn != 0 {
			return i
		}
	}
	return -1
}

func (r *Room) setHost(i int) {
	r.host, r.moveHost, r.dirty = i, time.Time{}, true
	r.epoch++
}

// settleHost starts, stops or acts on the wait for a missing host, after anyone comes or goes.
// It says whether the role moved.
func (r *Room) settleHost(now time.Time) bool {
	if r.host < 0 {
		return false
	}
	h, next := &r.players[r.host], r.lowest()
	switch {
	case h.conn != 0 || next < 0:
		r.moveHost = time.Time{}
	case h.left:
		r.setHost(next)
		return true
	case r.moveHost.IsZero():
		r.moveHost = now.Add(HostWait)
	}
	return false
}

// gone is a connection that has ended, by dropping or leaving.
func (r *Room) gone(now time.Time, i int, o *Out) {
	p := &r.players[i]
	p.conn, p.welcomed, p.resync = 0, false, false
	if r.Connected() == 0 {
		r.emptySince, r.emptyFor, r.dirty = now, r.keep, true
		r.recoverBy, r.asked, r.resyncBy = time.Time{}, -1, time.Time{}
		for j := range r.players {
			r.players[j].tried = false
		}
	}
	moved := r.settleHost(now)
	r.tellPlayers(i, o)
	if moved {
		r.tellHost(i, o)
		r.answerResyncs(o) // the old host won't
	}
	if r.asked == i {
		p.tried, r.asked = true, -1
		r.choose(now, o)
	} else {
		r.recover(now, o)
	}
	if !r.resyncBy.IsZero() && i == r.host {
		r.answerResyncs(o)
	}
}

// Drop is a connection that closed without leaving.
func (r *Room) Drop(now time.Time, conn Conn, o *Out) {
	if i := r.Seat(conn); i >= 0 && !r.over {
		r.gone(now, i, o)
		r.finish(now, o)
	}
}

// Message is anything after hello but renew. raw is the message as it arrived, which a cast
// sends on after rewriting its first byte.
func (r *Room) Message(now time.Time, conn Conn, m protocol.ClientMessage, raw []byte, o *Out) {
	i := r.Seat(conn)
	if i < 0 || r.over {
		return // a connection that has been replaced or closed
	}
	p := &r.players[i]
	switch m.Type {
	case protocol.Cast:
		if r.recovering || !p.welcomed || !p.casts.take(now, castRate) {
			return
		}
		raw[0] = protocol.Header(protocol.CastOut, uint8(i))
		o.Cast, o.From = raw, uint8(i)
		for j := range r.players {
			if q := &r.players[j]; j != i && q.welcomed && (m.To == protocol.Everyone || int(m.To) == j) {
				o.CastTo[o.Casts] = q.conn
				o.Casts++
			}
		}
		return // a cast changes nothing, so there is nothing to finish

	case protocol.Act:
		r.act(now, i, m, o)

	case protocol.Save:
		switch {
		case !p.others.take(now, otherRate):
		case r.recovering:
			o.send(conn, protocol.AppendError(nil, protocol.Recovering))
		case i != r.host:
			o.send(conn, protocol.AppendError(nil, protocol.NotHost))
		case m.Epoch != r.epoch || m.Seq < r.snapSeq || m.Seq > r.latest():
			o.send(conn, protocol.AppendError(nil, protocol.Stale))
		default:
			r.keepSnapshot(m.Seq, m.Data)
		}

	case protocol.Restore:
		switch {
		case !p.others.take(now, otherRate):
		case r.recovering && i == r.asked && m.Seq >= r.wanted && m.Seq-r.wanted <= LogActions:
			r.snapshot, r.snapSeq = append([]byte(nil), m.Data...), m.Seq
			r.log, r.logBytes = nil, 0
			r.recovered(o)
		case !r.recovering && !r.resyncBy.IsZero() && i == r.host && m.Seq >= r.wanted && m.Seq >= r.snapSeq && m.Seq <= r.latest():
			r.keepSnapshot(m.Seq, m.Data)
			r.answerResyncs(o)
		default:
			o.send(conn, protocol.AppendError(nil, protocol.Stale))
		}

	case protocol.Check:
		if !r.recovering && p.welcomed && p.others.take(now, otherRate) {
			r.toWelcomed(i, protocol.AppendCheck(nil, uint8(i), m.Seq, m.Sum), o)
		}

	case protocol.Resync:
		if r.recovering || !p.welcomed || !p.resyncs.take(now, resyncRate) {
			break
		}
		h := &r.players[r.host]
		if i == r.host || !h.welcomed {
			r.welcome(i, o)
			break
		}
		p.resync = true
		if r.resyncBy.IsZero() {
			r.wanted, r.resyncBy = r.latest(), now.Add(AnswerWait)
			o.send(h.conn, protocol.AppendWant(nil, r.wanted))
		}

	case protocol.Leave:
		r.putOut(now, i, o)
		if r.allLeft() {
			r.end(o)
			return
		}

	case protocol.Remove:
		// Only the room's maker, whoever hosts. It works while recovering too, and isn't rate
		// limited: it is there for safety, and must not be quietly dropped.
		seat := int(m.To)
		switch {
		case i != 0:
			o.send(conn, protocol.AppendError(nil, protocol.NotHost))
		case seat != 0 && r.players[seat].known && !r.players[seat].left:
			r.putOut(now, seat, o) // the maker is still in, so the room goes on
		}
	}
	r.finish(now, o)
}

// putOut gives up a seat for good, whether its player left or was removed.
func (r *Room) putOut(now time.Time, i int, o *Out) {
	p := &r.players[i]
	p.left, r.dirty = true, true
	r.written = time.Time{} // written at once: a crash mustn't let them back in
	if p.conn != 0 {
		refuse(o, p.conn, protocol.Left)
	}
	r.gone(now, i, o)
}

func (r *Room) act(now time.Time, i int, m protocol.ClientMessage, o *Out) {
	p := &r.players[i]
	// Actions are taken in turn, so that a refused one is never overtaken by the next.
	if m.ID <= p.lastID || (p.expect != 0 && m.ID != p.expect) {
		return
	}
	p.expect = m.ID
	why := protocol.Reason(0)
	switch {
	case r.recovering || !p.welcomed:
		why = protocol.Recovering
	case !p.acts.take(now, actRate):
		why = protocol.SlowDown
	case len(r.log) >= LogActions || r.logBytes+len(m.Data) > LogBytes:
		why = protocol.LogFull
	}
	if why != 0 {
		o.send(p.conn, protocol.AppendError(nil, why))
		return
	}
	data := append([]byte(nil), m.Data...)
	r.log = append(r.log, Action{uint8(i), data})
	r.logBytes += len(data)
	p.lastID, p.expect, r.dirty = m.ID, m.ID+1, true
	b := make([]byte, 0, 1+2*10+len(data))
	r.toWelcomed(-1, protocol.AppendAct(b, uint8(i), r.latest(), m.ID, data), o)
}

// keepSnapshot takes a snapshot covering everything up to seq, and drops the actions it covers.
// seq is between snapSeq and latest.
func (r *Room) keepSnapshot(seq uint64, data []byte) {
	covered := int(seq - r.snapSeq)
	for _, a := range r.log[:covered] {
		r.logBytes -= len(a.Data)
	}
	r.log = append([]Action(nil), r.log[covered:]...)
	r.snapshot, r.snapSeq, r.dirty = append([]byte(nil), data...), seq, true
}

func (r *Room) answerResyncs(o *Out) {
	r.resyncBy = time.Time{}
	for i := range r.players {
		if p := &r.players[i]; p.resync && p.conn != 0 {
			r.welcome(i, o)
		}
	}
}

// Renew is a fresh ticket, checked, on a connection. err is what checking it found.
func (r *Room) Renew(now time.Time, conn Conn, c ticket.Claims, err error, o *Out) {
	i := r.Seat(conn)
	if i < 0 || r.over {
		return
	}
	p := &r.players[i]
	if !p.others.take(now, otherRate) {
		return
	}
	switch {
	case err == ticket.ErrExpired:
		o.send(conn, protocol.AppendError(nil, protocol.ExpiredTicket))
	case err != nil || c.Room != r.id || int(c.Seat) != i || c.Seats != r.seats || c.Game != r.game:
		o.send(conn, protocol.AppendError(nil, protocol.BadTicket))
	default:
		p.renewed = now
		if keep := time.Duration(c.Keep) * time.Second; keep != r.keep {
			r.keep, r.dirty = keep, true
		}
		if c.Nickname != p.nickname {
			p.nickname, r.dirty = c.Nickname, true
			r.tellPlayers(-1, o)
		}
	}
	r.finish(now, o)
}

// recover chooses, once everyone is back or the wait is over.
func (r *Room) recover(now time.Time, o *Out) {
	if !r.recovering || r.asked >= 0 || r.Connected() == 0 {
		return
	}
	for i := range r.players {
		if p := &r.players[i]; p.known && !p.left && p.conn == 0 && now.Before(r.recoverBy) {
			return
		}
	}
	r.choose(now, o)
}

// choose asks whoever holds the newest game newer than the disk's, or settles for the disk.
func (r *Room) choose(now time.Time, o *Out) {
	if !r.recovering || r.Connected() == 0 {
		return
	}
	best := -1
	for i := range r.players {
		p := &r.players[i]
		if p.conn != 0 && !p.tried && p.have > 0 && p.have-1 > r.latest() && (best < 0 || p.have > r.players[best].have) {
			best = i
		}
	}
	if best < 0 {
		r.recovered(o)
		return
	}
	r.asked, r.wanted, r.recoverBy = best, r.players[best].have-1, now.Add(AnswerWait)
	o.send(r.players[best].conn, protocol.AppendWant(nil, r.wanted))
}

func (r *Room) recovered(o *Out) {
	r.recovering, r.recoverBy, r.asked, r.dirty = false, time.Time{}, -1, true
	for i := range r.players {
		if r.players[i].conn != 0 {
			r.welcome(i, o)
		}
	}
}

// Tick does whatever is due.
func (r *Room) Tick(now time.Time, o *Out) {
	if r.over {
		return
	}
	for i := range r.players {
		if p := &r.players[i]; p.conn != 0 && !now.Before(p.renewed.Add(RenewWithin)) {
			refuse(o, p.conn, protocol.RenewNeeded)
			r.gone(now, i, o)
		}
	}
	if !r.moveHost.IsZero() && !now.Before(r.moveHost) {
		if next := r.lowest(); next >= 0 {
			r.setHost(next)
			r.tellHost(-1, o)
			r.answerResyncs(o)
		}
		r.moveHost = time.Time{}
	}
	if r.recovering && !r.recoverBy.IsZero() && !now.Before(r.recoverBy) {
		if r.asked >= 0 {
			r.players[r.asked].tried, r.asked = true, -1
		}
		r.choose(now, o)
	}
	if !r.resyncBy.IsZero() && !now.Before(r.resyncBy) {
		r.answerResyncs(o)
	}
	if !r.emptySince.IsZero() {
		if !now.Before(r.emptySince.Add(r.emptyFor)) {
			r.end(o)
			return
		}
		if !now.Before(r.written.Add(EmptyRewrite)) {
			r.dirty = true
		}
	}
	r.finish(now, o)
}

// Next is when the room next needs a Tick, or zero.
func (r *Room) Next() time.Time {
	var next time.Time
	soonest := func(t time.Time) {
		if !t.IsZero() && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	if r.over {
		return next
	}
	for i := range r.players {
		if p := &r.players[i]; p.conn != 0 {
			soonest(p.renewed.Add(RenewWithin))
		}
	}
	soonest(r.moveHost)
	if r.recovering {
		soonest(r.recoverBy)
	}
	soonest(r.resyncBy)
	if !r.emptySince.IsZero() {
		soonest(r.emptySince.Add(r.emptyFor))
		soonest(r.written.Add(EmptyRewrite))
	}
	if r.dirty {
		soonest(r.written.Add(SaveEvery))
	}
	return next
}

func (r *Room) allLeft() bool {
	for i := range r.players {
		if p := &r.players[i]; p.known && !p.left {
			return false
		}
	}
	return true
}

func (r *Room) end(o *Out) {
	r.over = true
	o.Save, o.Delete = false, true
}

// finish asks for a write if one is due.
func (r *Room) finish(now time.Time, o *Out) {
	if r.over {
		return
	}
	if r.dirty && !now.Before(r.written.Add(SaveEvery)) {
		r.dirty, r.written, o.Save = false, now, true
	}
}

// Shutdown says goodbye to everyone before a planned restart. It changes nothing, so that Record
// still describes the game as it was.
func (r *Room) Shutdown(_ time.Time, o *Out) {
	bye := protocol.AppendBye(nil, protocol.Restarting)
	for i := range r.players {
		if c := r.players[i].conn; c != 0 {
			o.send(c, bye)
			o.Close = append(o.Close, c)
		}
	}
}
