package server

import (
	"encoding/hex"
	"time"

	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/room"
	"gameshed/multiplayer/ticket"
)

const (
	evJoin = iota
	evMessage
	evRenew
	evDrop
)

// event is one thing for a room to hear. It is passed by value, so a cast allocates nothing.
type event struct {
	kind  uint8
	c     *conn
	m     protocol.ClientMessage
	buf   *buffer
	claim *ticket.Claims // join and renew
	err   error          // renew
	ack   chan struct{}  // join: closed once the room has heard it
}

// actor is the one goroutine that owns a room.
type actor struct {
	s     *Server
	room  *room.Room
	name  string // the room's id, for logs
	inbox chan event
	done  chan struct{}
	wake  chan struct{}
	conns map[room.Conn]*conn
	out   room.Out
	timer Timer
	armed time.Time
}

func (s *Server) newActor(r *room.Room) *actor {
	id := r.ID()
	a := &actor{
		s: s, room: r, name: hex.EncodeToString(id[:]),
		inbox: make(chan event, 32), done: make(chan struct{}), wake: make(chan struct{}, 1),
		conns: map[room.Conn]*conn{},
	}
	a.timer = s.clock.NewTimer(func() {
		select {
		case a.wake <- struct{}{}:
		default:
		}
	})
	return a
}

func (a *actor) run() {
	defer close(a.done)
	defer a.timer.Stop()
	a.arm()
	for !a.room.Over() {
		select {
		case e := <-a.inbox:
			a.handle(e)
		case <-a.wake:
			a.armed = time.Time{}
			a.room.Tick(a.s.clock.Now(), &a.out)
			a.apply(time.Time{})
		case <-a.s.stopping:
			for len(a.inbox) > 0 && !a.room.Over() {
				a.handle(<-a.inbox)
			}
			if a.room.Over() {
				return
			}
			now := a.s.clock.Now()
			a.room.Shutdown(now, &a.out)
			a.out.Save = false
			a.apply(time.Time{})
			a.s.store.Put(a.room.Record(now))
			return
		}
		a.arm()
	}
}

func (a *actor) arm() {
	if next := a.room.Next(); !next.Equal(a.armed) {
		a.armed = next
		if next.IsZero() {
			a.timer.Stop()
		} else {
			a.timer.At(next)
		}
	}
}

func (a *actor) handle(e event) {
	now := a.s.clock.Now()
	var at time.Time
	switch e.kind {
	case evJoin:
		a.conns[e.c.id] = e.c
		a.room.Join(now, e.c.id, *e.claim, e.m.Build, e.m.Have, &a.out)
		if seat := a.room.Seat(e.c.id); seat >= 0 {
			a.s.log.Info("joined", "room", a.name, "seat", seat, "connection", e.c.id)
		}
		close(e.ack)
	case evMessage:
		at = e.buf.at
		if seat := a.room.Seat(e.c.id); seat >= 0 && e.m.Type == protocol.Leave {
			a.s.log.Info("left", "room", a.name, "seat", seat)
		}
		removing := e.m.Type == protocol.Remove && !a.room.Gone(int(e.m.To))
		a.room.Message(now, e.c.id, e.m, e.buf.msg, &a.out)
		if removing && a.room.Gone(int(e.m.To)) {
			a.s.log.Info("removed", "room", a.name, "seat", e.m.To)
		}
	case evRenew:
		a.room.Renew(now, e.c.id, *e.claim, e.err, &a.out)
	case evDrop:
		if seat := a.room.Seat(e.c.id); seat >= 0 {
			a.s.log.Info("disconnected", "room", a.name, "seat", seat, "connection", e.c.id)
		}
		a.room.Drop(now, e.c.id, &a.out)
		delete(a.conns, e.c.id)
	}
	for _, to := range a.out.CastTo[:a.out.Casts] {
		if c := a.conns[to]; c != nil {
			c.pushCast(a.out.From, a.out.Cast, e.buf)
		}
	}
	a.apply(at)
	e.buf.release() // nil, and nothing to do, for all but a message
}

// apply does what the room asked, apart from casts.
func (a *actor) apply(at time.Time) {
	for _, send := range a.out.Sends {
		if c := a.conns[send.To]; c != nil {
			c.push(send.Data, at)
		}
	}
	for _, id := range a.out.Close {
		if c := a.conns[id]; c != nil {
			c.finish()
			delete(a.conns, id)
		}
	}
	if a.out.Save {
		a.s.store.Put(a.room.Record(a.s.clock.Now()))
	}
	if a.out.Delete {
		a.s.store.Delete(a.room.ID())
		a.s.remove(a)
		a.s.log.Info("room ended", "room", a.name)
	}
	a.out.Reset()
}
