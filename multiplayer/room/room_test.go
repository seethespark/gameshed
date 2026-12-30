package room

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/ticket"
)

// harness drives one room by hand: a clock that moves only when told, and everything each
// connection was sent.
type harness struct {
	t     *testing.T
	r     *Room
	now   time.Time
	out   Out
	got   map[Conn][]protocol.ServerMessage
	shut  map[Conn]bool
	saved *Record
	dead  bool
	next  Conn
}

var roomID = [16]byte{1, 2, 3}

func claims(seat uint8) ticket.Claims {
	return ticket.Claims{Room: roomID, Seat: seat, Seats: 4, Keep: 3600, Game: "heliumhigh", Nickname: []string{"Ann", "Bo", "Cy", "Di"}[seat]}
}

var build = [8]byte{'b', 'u', 'i', 'l', 'd', '0', '0', '1'}

func newHarness(t *testing.T) *harness {
	h := &harness{t: t, now: time.Unix(1_800_000_000, 0), got: map[Conn][]protocol.ServerMessage{}, shut: map[Conn]bool{}}
	h.r = New(claims(0))
	return h
}

func (h *harness) apply() {
	h.t.Helper()
	read := func(c Conn, b []byte) {
		if h.shut[c] {
			h.t.Fatalf("sent to closed connection %d", c)
		}
		m, err := protocol.DecodeServer(append([]byte(nil), b...))
		if err != nil {
			h.t.Fatalf("the room sent something unreadable: % x", b)
		}
		h.got[c] = append(h.got[c], m)
	}
	for _, s := range h.out.Sends {
		read(s.To, s.Data)
	}
	for _, c := range h.out.CastTo[:h.out.Casts] {
		read(c, h.out.Cast)
	}
	for _, c := range h.out.Close {
		h.shut[c] = true
	}
	if h.out.Save {
		rec := h.r.Record(h.now)
		h.saved = &rec
	}
	h.dead = h.dead || h.out.Delete
	h.out.Reset()
}

func (h *harness) joinWith(c ticket.Claims, b [8]byte, have uint64) Conn {
	h.next++
	h.r.Join(h.now, h.next, c, b, have, &h.out)
	h.apply()
	return h.next
}

func (h *harness) join(seat uint8) Conn { return h.joinWith(claims(seat), build, 0) }

func (h *harness) send(c Conn, m protocol.ClientMessage) {
	raw := protocol.AppendClient(nil, m)
	decoded, err := protocol.DecodeClient(raw)
	if err != nil {
		h.t.Fatal(err)
	}
	h.r.Message(h.now, c, decoded, raw, &h.out)
	h.apply()
}

func (h *harness) act(c Conn, id uint64, data string) {
	h.send(c, protocol.ClientMessage{Type: protocol.Act, ID: id, Data: []byte(data)})
}

func (h *harness) cast(c Conn, to uint8, data string) {
	h.send(c, protocol.ClientMessage{Type: protocol.Cast, To: to, Data: []byte(data)})
}

func (h *harness) save(c Conn, epoch, seq uint64, data string) {
	h.send(c, protocol.ClientMessage{Type: protocol.Save, Epoch: epoch, Seq: seq, Data: []byte(data)})
}

func (h *harness) restore(c Conn, seq uint64, data string) {
	h.send(c, protocol.ClientMessage{Type: protocol.Restore, Seq: seq, Data: []byte(data)})
}

func (h *harness) simple(c Conn, kind uint8) { h.send(c, protocol.ClientMessage{Type: kind}) }

func (h *harness) drop(c Conn) {
	h.r.Drop(h.now, c, &h.out)
	h.apply()
}

// pass moves the clock on, ticking at every deadline on the way.
func (h *harness) pass(d time.Duration) {
	end := h.now.Add(d)
	for i := 0; ; i++ {
		next := h.r.Next()
		if next.IsZero() || next.After(end) || h.dead {
			break
		}
		if next.After(h.now) {
			h.now = next
		}
		h.r.Tick(h.now, &h.out)
		h.apply()
		if i > 10000 {
			h.t.Fatal("the room asks to be woken for ever")
		}
	}
	h.now = end
}

// take returns and forgets what a connection has been sent of one type.
func (h *harness) take(c Conn, kind uint8) []protocol.ServerMessage {
	var found, rest []protocol.ServerMessage
	for _, m := range h.got[c] {
		if m.Type == kind {
			found = append(found, m)
		} else {
			rest = append(rest, m)
		}
	}
	h.got[c] = rest
	return found
}

func (h *harness) one(c Conn, kind uint8) protocol.ServerMessage {
	h.t.Helper()
	found := h.take(c, kind)
	if len(found) != 1 {
		h.t.Fatalf("connection %d: got %d messages of type %d, want 1 (also holding %+v)", c, len(found), kind, h.got[c])
	}
	return found[0]
}

func (h *harness) none(c Conn, kind uint8) {
	h.t.Helper()
	if found := h.take(c, kind); len(found) != 0 {
		h.t.Fatalf("connection %d: unexpected %+v", c, found[0])
	}
}

func (h *harness) reason(c Conn, kind uint8, want protocol.Reason) {
	h.t.Helper()
	if got := h.one(c, kind).Reason; got != want {
		h.t.Fatalf("connection %d: %s, want %s", c, got, want)
	}
}

func (h *harness) welcome(c Conn) *protocol.WelcomeMessage {
	h.t.Helper()
	return h.one(c, protocol.Welcome).Welcome
}

func (h *harness) forget() {
	for c := range h.got {
		h.got[c] = nil
	}
}

func actions(ms []protocol.ServerMessage) string {
	var s []string
	for _, m := range ms {
		s = append(s, string(m.Data))
	}
	return strings.Join(s, " ")
}

func TestActionsAreNumberedInArrivalOrderForEveryone(t *testing.T) {
	h := newHarness(t)
	a, b := h.join(0), h.join(1)
	if w := h.welcome(b); w.Seat != 1 || w.Host != 0 || len(w.Players) != 2 || w.Seq != 0 || len(w.Actions) != 0 {
		t.Fatalf("welcome: %+v", w)
	}
	if p := h.one(a, protocol.Players); len(p.Players) != 1 && len(h.take(a, protocol.Players)) > 1 {
		t.Fatalf("players: %+v", p)
	}
	h.act(a, 1, "a1")
	h.act(b, 1, "b1")
	h.act(a, 2, "a2")
	for _, c := range []Conn{a, b} {
		got := h.take(c, protocol.ActOut)
		if actions(got) != "a1 b1 a2" || got[0].Seq != 1 || got[2].Seq != 3 || got[1].From != 1 || got[2].ID != 2 {
			t.Fatalf("connection %d: %+v", c, got)
		}
	}
}

func TestRepeatedAndOutOfTurnActions(t *testing.T) {
	h := newHarness(t)
	a := h.join(0)
	h.act(a, 1, "x")
	h.act(a, 1, "x")
	if actions(h.take(a, protocol.ActOut)) != "x" {
		t.Fatal("repeat was applied")
	}
	h.act(a, 3, "gap")
	h.none(a, protocol.ActOut)
	h.drop(a)
	b := h.join(0)
	if w := h.welcome(b); w.ID != 1 || len(w.Actions) != 1 {
		t.Fatalf("welcome: %+v", w)
	}
	h.act(b, 1, "x")
	h.act(b, 7, "later") // a new connection may skip: a crash can lose some
	h.act(b, 9, "gap")
	h.act(b, 8, "next")
	if got := actions(h.take(b, protocol.ActOut)); got != "later next" {
		t.Fatalf("got %q", got)
	}
}

func TestARefusedActionIsNotOvertaken(t *testing.T) {
	h := newHarness(t)
	a := h.join(0)
	for i := uint64(1); i <= 20; i++ {
		h.act(a, i, "x")
	}
	h.take(a, protocol.ActOut)
	h.act(a, 21, "refused")
	h.reason(a, protocol.ErrorReply, protocol.SlowDown)
	h.pass(100 * time.Millisecond) // one more token
	h.act(a, 22, "overtaking")
	h.none(a, protocol.ActOut)
	h.none(a, protocol.ErrorReply)
	h.act(a, 21, "first")
	h.pass(100 * time.Millisecond)
	h.act(a, 22, "second")
	if got := actions(h.take(a, protocol.ActOut)); got != "first second" {
		t.Fatalf("got %q", got)
	}
}

func TestActionRate(t *testing.T) {
	h := newHarness(t)
	a := h.join(0)
	id := uint64(1)
	count := func(n int) (accepted int) {
		for range n {
			h.act(a, id, "x")
			if len(h.take(a, protocol.ActOut)) == 1 {
				id++
				accepted++
			}
		}
		return
	}
	if got := count(25); got != 20 {
		t.Fatalf("burst: %d", got)
	}
	h.pass(time.Second)
	if got := count(25); got != 10 {
		t.Fatalf("after a second: %d", got)
	}
}

func TestLogFull(t *testing.T) {
	for _, test := range []struct {
		name  string
		size  int
		takes int
	}{{"256 actions", 1, 256}, {"32 KB", 1000, 32}} {
		h := newHarness(t)
		a := h.join(0)
		id := uint64(1)
		data := strings.Repeat("x", test.size)
		for range test.takes {
			h.act(a, id, data)
			h.one(a, protocol.ActOut)
			id++
			h.pass(100 * time.Millisecond)
		}
		h.act(a, id, data)
		h.reason(a, protocol.ErrorReply, protocol.LogFull)
		h.save(a, 0, uint64(test.takes), "state")
		h.act(a, id, data)
		if len(h.take(a, protocol.ActOut)) != 1 {
			t.Fatal(test.name, "a save did not make room")
		}
	}
}

func TestSaveRules(t *testing.T) {
	h := newHarness(t)
	a, b := h.join(0), h.join(1)
	h.act(a, 1, "one")
	h.act(a, 2, "two")
	h.save(b, 0, 2, "no")
	h.reason(b, protocol.ErrorReply, protocol.NotHost)
	h.save(a, 1, 2, "no")
	h.reason(a, protocol.ErrorReply, protocol.Stale)
	h.save(a, 0, 3, "no")
	h.reason(a, protocol.ErrorReply, protocol.Stale)
	h.save(a, 0, 1, "at one")
	h.save(a, 0, 0, "no")
	h.reason(a, protocol.ErrorReply, protocol.Stale)
	h.forget()
	c := h.join(2)
	w := h.welcome(c)
	if string(w.Snapshot) != "at one" || w.Seq != 1 || len(w.Actions) != 1 || string(w.Actions[0].Data) != "two" {
		t.Fatalf("welcome: %+v", w)
	}
}

func TestCasts(t *testing.T) {
	h := newHarness(t)
	a, b, c := h.join(0), h.join(1), h.join(2)
	h.forget()
	h.cast(a, protocol.Everyone, "all")
	for _, other := range []Conn{b, c} {
		if m := h.one(other, protocol.CastOut); m.From != 0 || string(m.Data) != "all" {
			t.Fatalf("%+v", m)
		}
	}
	h.none(a, protocol.CastOut)
	h.cast(b, 2, "to c")
	h.one(c, protocol.CastOut)
	h.none(a, protocol.CastOut)
	h.cast(b, 1, "to self")
	h.cast(b, 3, "to nobody")
	h.none(b, protocol.CastOut)
	for range 100 {
		h.cast(a, 1, "x")
	}
	if got := len(h.take(b, protocol.CastOut)); got != 29 { // one of the 30 went on "all"
		t.Fatalf("burst of casts: %d", got)
	}
	h.pass(time.Second)
	for range 100 {
		h.cast(a, 1, "x")
	}
	if got := len(h.take(b, protocol.CastOut)); got != 30 {
		t.Fatalf("casts after a second: %d", got)
	}
}

func TestOtherMessagesAreLimited(t *testing.T) {
	h := newHarness(t)
	a, b := h.join(0), h.join(1)
	h.forget()
	for range 100 {
		h.send(a, protocol.ClientMessage{Type: protocol.Check, Seq: 1, Sum: [4]byte{1, 2, 3, 4}})
	}
	if got := h.take(b, protocol.CheckOut); len(got) != 40 || got[0].Seq != 1 || got[0].Sum != [4]byte{1, 2, 3, 4} {
		t.Fatalf("checks: %d", len(got))
	}
	h.none(a, protocol.CheckOut)
}

func TestHostMoves(t *testing.T) {
	t.Run("leaving moves it at once", func(t *testing.T) {
		h := newHarness(t)
		a, b := h.join(0), h.join(1)
		c := h.join(2)
		h.forget()
		h.simple(a, protocol.Leave)
		h.reason(a, protocol.Bye, protocol.Left)
		if !h.shut[a] {
			t.Fatal("left open")
		}
		for _, x := range []Conn{b, c} {
			if p := h.one(x, protocol.Players); p.Players[0].State != protocol.Gone {
				t.Fatalf("%+v", p)
			}
			if m := h.one(x, protocol.Host); m.From != 1 || m.Epoch != 1 {
				t.Fatalf("%+v", m)
			}
		}
		again := h.join(0)
		h.reason(again, protocol.Bye, protocol.Left)
	})
	t.Run("dropping moves it after 10 seconds, once", func(t *testing.T) {
		h := newHarness(t)
		a, b := h.join(0), h.join(1)
		c := h.join(2)
		h.drop(a)
		h.forget()
		h.pass(9999 * time.Millisecond)
		h.none(b, protocol.Host)
		h.pass(2 * time.Millisecond)
		if m := h.one(b, protocol.Host); m.From != 1 || m.Epoch != 1 {
			t.Fatalf("%+v", m)
		}
		h.one(c, protocol.Host)
		a = h.join(0)
		if w := h.welcome(a); w.Host != 1 || w.Epoch != 1 {
			t.Fatalf("%+v", w)
		}
		h.pass(time.Minute)
		h.none(b, protocol.Host)
		h.save(a, 0, 0, "old host")
		h.reason(a, protocol.ErrorReply, protocol.NotHost)
		h.save(b, 0, 0, "old epoch")
		h.reason(b, protocol.ErrorReply, protocol.Stale)
	})
	t.Run("back in time keeps it", func(t *testing.T) {
		h := newHarness(t)
		a, b := h.join(0), h.join(1)
		h.drop(a)
		h.pass(9 * time.Second)
		h.join(0)
		h.pass(time.Minute)
		h.none(b, protocol.Host)
	})
	t.Run("alone, the role stays", func(t *testing.T) {
		h := newHarness(t)
		a := h.join(0)
		b := h.join(1)
		h.drop(b)
		h.drop(a)
		h.pass(time.Minute)
		b = h.join(1)
		if w := h.welcome(b); w.Host != 0 {
			t.Fatalf("%+v", w)
		}
		h.pass(9 * time.Second)
		h.none(b, protocol.Host)
		h.pass(2 * time.Second)
		h.one(b, protocol.Host)
	})
	t.Run("a friend who arrives first hosts", func(t *testing.T) {
		h := newHarness(t)
		b := h.join(1)
		if w := h.welcome(b); w.Host != 1 || w.Epoch != 0 {
			t.Fatalf("%+v", w)
		}
	})
}

func TestReplacedAndMismatchedConnections(t *testing.T) {
	h := newHarness(t)
	a, b := h.join(0), h.join(1)
	again := h.join(0)
	h.reason(a, protocol.Bye, protocol.Replaced)
	h.welcome(again)
	h.forget()
	h.drop(a) // the old one going must not mark the seat away
	h.act(a, 1, "from the old one")
	h.none(b, protocol.Players)
	h.none(b, protocol.ActOut)

	other := claims(2)
	other.Game = "shedgolf"
	c := h.joinWith(other, build, 0)
	h.reason(c, protocol.Bye, protocol.BadTicket)
	other = claims(2)
	other.Seats = 8
	c = h.joinWith(other, build, 0)
	h.reason(c, protocol.Bye, protocol.BadTicket)
}

func TestBuilds(t *testing.T) {
	h := newHarness(t)
	a := h.join(0)
	newer := [8]byte{'n', 'e', 'w'}
	b := h.joinWith(claims(1), newer, 0)
	h.reason(b, protocol.Bye, protocol.WrongBuild)
	// Its own old connection doesn't count.
	a2 := h.joinWith(claims(0), newer, 0)
	h.welcome(a2)
	h.reason(a, protocol.Bye, protocol.Replaced)
	h.drop(a2)
	c := h.join(1) // nobody else: the room takes this build
	h.welcome(c)
}

func TestRenewing(t *testing.T) {
	h := newHarness(t)
	a, b := h.join(0), h.join(1)
	h.forget()
	h.pass(10 * time.Minute)
	renewed := claims(0)
	renewed.Nickname = "Annie"
	h.r.Renew(h.now, a, renewed, nil, &h.out)
	h.apply()
	if p := h.one(b, protocol.Players); p.Players[0].Nickname != "Annie" {
		t.Fatalf("%+v", p)
	}
	other := claims(1)
	other.Room[0]++
	h.r.Renew(h.now, b, other, nil, &h.out)
	h.apply()
	h.reason(b, protocol.ErrorReply, protocol.BadTicket)
	h.r.Renew(h.now, b, claims(0), nil, &h.out)
	h.apply()
	h.reason(b, protocol.ErrorReply, protocol.BadTicket)
	h.r.Renew(h.now, b, ticket.Claims{}, ticket.ErrExpired, &h.out)
	h.apply()
	h.reason(b, protocol.ErrorReply, protocol.ExpiredTicket)
	h.pass(5 * time.Minute)
	h.reason(b, protocol.Bye, protocol.RenewNeeded)
	h.none(a, protocol.Bye)
	h.pass(10 * time.Minute)
	h.reason(a, protocol.Bye, protocol.RenewNeeded)
}

func TestExpiry(t *testing.T) {
	h := newHarness(t)
	a := h.join(0)
	h.pass(14 * time.Minute)
	h.drop(a)
	h.pass(59 * time.Minute)
	a = h.join(0)
	h.drop(a)
	h.pass(59 * time.Minute)
	if h.dead {
		t.Fatal("expired early")
	}
	if left := h.saved.TimeLeft; left > 11*time.Minute {
		t.Fatalf("an empty room's saved time left is stale: %s", left)
	}
	h.pass(2 * time.Minute)
	if !h.dead {
		t.Fatal("never expired")
	}

	h = newHarness(t)
	a, b := h.join(0), h.join(1)
	h.simple(a, protocol.Leave)
	if h.dead {
		t.Fatal("expired with a player in")
	}
	h.simple(b, protocol.Leave)
	if !h.dead {
		t.Fatal("everyone left")
	}
}

func TestSavesAtMostEveryFiveSeconds(t *testing.T) {
	h := newHarness(t)
	a := h.join(0)
	if h.saved == nil {
		t.Fatal("a new room is written at once")
	}
	h.saved = nil
	h.act(a, 1, "x")
	h.pass(4 * time.Second)
	if h.saved != nil {
		t.Fatal("written too soon")
	}
	h.pass(time.Second)
	if h.saved == nil || len(h.saved.Actions) != 1 {
		t.Fatal("not written")
	}
	h.saved = nil
	h.pass(time.Minute)
	if h.saved != nil {
		t.Fatal("written with nothing changed")
	}
}

func TestResync(t *testing.T) {
	h := newHarness(t)
	a, b := h.join(0), h.join(1)
	h.act(a, 1, "one")
	h.forget()
	h.simple(b, protocol.Resync)
	if m := h.one(a, protocol.Want); m.Seq != 1 {
		t.Fatalf("%+v", m)
	}
	h.none(b, protocol.Welcome)
	h.restore(a, 0, "too old")
	h.reason(a, protocol.ErrorReply, protocol.Stale)
	h.restore(a, 2, "from the future")
	h.reason(a, protocol.ErrorReply, protocol.Stale)
	h.restore(a, 1, "good")
	if w := h.welcome(b); string(w.Snapshot) != "good" || w.Seq != 1 {
		t.Fatalf("%+v", w)
	}
	h.restore(a, 1, "unasked")
	h.reason(a, protocol.ErrorReply, protocol.Stale)

	h.pass(2 * time.Second)
	h.simple(b, protocol.Resync)
	h.one(a, protocol.Want)
	h.simple(b, protocol.Resync) // within 2 seconds
	h.pass(5 * time.Second)
	if w := h.welcome(b); string(w.Snapshot) != "good" {
		t.Fatalf("%+v", w)
	}

	h.pass(2 * time.Second)
	h.simple(a, protocol.Resync) // the host itself
	h.welcome(a)
}

func (h *harness) remove(c Conn, seat uint8) {
	h.send(c, protocol.ClientMessage{Type: protocol.Remove, To: seat})
}

func TestRemove(t *testing.T) {
	t.Run("only the maker, whoever hosts", func(t *testing.T) {
		h := newHarness(t)
		a, b := h.join(0), h.join(1)
		c := h.join(2)
		h.drop(a)
		h.pass(HostWait) // seat 1 hosts now
		h.forget()
		h.remove(b, 2)
		h.reason(b, protocol.ErrorReply, protocol.NotHost)
		h.none(c, protocol.Bye)
		a = h.join(0)
		h.forget()
		h.saved = nil
		h.remove(a, 1) // the host
		h.reason(b, protocol.Bye, protocol.Left)
		if !h.shut[b] {
			t.Fatal("left open")
		}
		for _, x := range []Conn{a, c} {
			if p := h.one(x, protocol.Players); p.Players[1].State != protocol.Gone {
				t.Fatalf("%+v", p)
			}
			if m := h.one(x, protocol.Host); m.From != 0 || m.Epoch != 2 {
				t.Fatalf("%+v", m)
			}
		}
		if h.saved == nil || !h.saved.Players[1].Left {
			t.Fatal("not written at once: a crash would let them back")
		}
		h.reason(h.join(1), protocol.Bye, protocol.Left)
	})
	t.Run("someone who is away, then the seat that was never taken, and the maker", func(t *testing.T) {
		h := newHarness(t)
		a, b := h.join(0), h.join(1)
		h.drop(b)
		h.forget()
		h.remove(a, 1)
		if p := h.one(a, protocol.Players); p.Players[1].State != protocol.Gone {
			t.Fatalf("%+v", p)
		}
		for _, seat := range []uint8{0, 1, 3, 7} { // the maker, gone already, empty, past the room's seats
			h.remove(a, seat)
		}
		if len(h.got[a]) != 0 || h.shut[a] || h.dead {
			t.Fatalf("not ignored: %+v", h.got[a])
		}
		h.welcome(h.join(3)) // an empty seat is still free
	})
	t.Run("while recovering", func(t *testing.T) {
		h := recovered(t)
		b := h.joinWith(claims(1), build, 9)
		a := h.joinWith(claims(0), build, 3)
		h.one(b, protocol.Want)
		h.forget()
		h.remove(a, 1) // the one being asked: recovery ends with the disk copy
		h.reason(b, protocol.Bye, protocol.Left)
		w := h.welcome(a)
		if string(w.Snapshot) != "disk" || w.Players[1].State != protocol.Gone {
			t.Fatalf("%+v", w)
		}
		h.reason(h.join(1), protocol.Bye, protocol.Left)
	})
}

// recovered makes a room as it would be loaded after a crash: two seats, a snapshot and an action.
func recovered(t *testing.T) *harness {
	h := newHarness(t)
	a, b := h.join(0), h.join(1)
	h.act(a, 1, "one")
	h.save(a, 0, 1, "disk")
	h.act(b, 1, "two")
	rec := h.r.Record(h.now)
	fresh := newHarness(t)
	r, err := Load(rec, true, fresh.now)
	if err != nil {
		t.Fatal(err)
	}
	fresh.r = r
	return fresh
}

func TestRecovery(t *testing.T) {
	t.Run("the newest wins", func(t *testing.T) {
		h := recovered(t)
		a := h.joinWith(claims(0), build, 5) // holds action 4
		h.reason(a, protocol.ErrorReply, protocol.Recovering)
		h.none(a, protocol.Welcome)
		h.act(a, 2, "too early")
		h.reason(a, protocol.ErrorReply, protocol.Recovering)
		h.restore(a, 4, "unasked")
		h.reason(a, protocol.ErrorReply, protocol.Stale)
		b := h.joinWith(claims(1), build, 7) // everyone is back: no wait
		h.none(a, protocol.Want)
		if m := h.one(b, protocol.Want); m.Seq != 6 {
			t.Fatalf("%+v", m)
		}
		h.restore(b, 6, "browser b")
		for _, c := range []Conn{a, b} {
			if w := h.welcome(c); string(w.Snapshot) != "browser b" || w.Seq != 6 || len(w.Actions) != 0 {
				t.Fatalf("%+v", w)
			}
		}
		h.act(a, 2, "after")
		if m := h.one(b, protocol.ActOut); m.Seq != 7 {
			t.Fatalf("%+v", m)
		}
	})
	t.Run("10 seconds after the first, then the next highest, then the disk", func(t *testing.T) {
		h := recovered(t)
		r := claims(2)
		a := h.joinWith(claims(0), build, 9)
		c := h.joinWith(r, build, 8)
		h.pass(9 * time.Second)
		h.none(a, protocol.Want)
		h.pass(time.Second)
		h.one(a, protocol.Want)
		h.pass(5 * time.Second)
		if m := h.one(c, protocol.Want); m.Seq != 7 {
			t.Fatalf("%+v", m)
		}
		h.pass(5 * time.Second)
		for _, x := range []Conn{a, c} {
			if w := h.welcome(x); string(w.Snapshot) != "disk" || w.Seq != 1 || len(w.Actions) != 1 {
				t.Fatalf("%+v", w)
			}
		}
	})
	t.Run("the chosen one drops", func(t *testing.T) {
		h := recovered(t)
		a := h.joinWith(claims(0), build, 9)
		b := h.joinWith(claims(1), build, 8)
		h.one(a, protocol.Want)
		h.drop(a)
		h.one(b, protocol.Want)
		h.restore(b, 7, "b")
		h.welcome(b)
	})
	t.Run("nobody is ahead of the disk", func(t *testing.T) {
		h := recovered(t)
		a := h.joinWith(claims(0), build, 3) // holds action 2, as the disk does
		b := h.joinWith(claims(1), build, 0)
		h.none(a, protocol.Want)
		h.welcome(a)
		h.welcome(b)
	})
	t.Run("a second crash is still recovering", func(t *testing.T) {
		h := recovered(t)
		if !h.r.Record(h.now).Recovering {
			t.Fatal("not recorded")
		}
		r, err := Load(h.r.Record(h.now), false, h.now)
		if err != nil || !r.Record(h.now).Recovering {
			t.Fatal("forgotten after a clean restart")
		}
	})
}

func TestShutdownAndLoad(t *testing.T) {
	h := newHarness(t)
	a, b := h.join(0), h.join(1)
	h.act(a, 1, "one")
	h.save(a, 0, 1, "snap")
	h.act(b, 1, "two")
	h.drop(a)
	h.pass(11 * time.Second)
	h.forget()
	h.r.Shutdown(h.now, &h.out)
	h.apply()
	h.reason(b, protocol.Bye, protocol.Restarting)
	rec := h.r.Record(h.now)
	if rec.TimeLeft != time.Hour {
		t.Fatal("time left:", rec.TimeLeft)
	}

	g := newHarness(t)
	g.now = h.now.Add(48 * time.Hour) // downtime doesn't count
	r, err := Load(rec, false, g.now)
	if err != nil {
		t.Fatal(err)
	}
	g.r = r
	g.pass(59 * time.Minute)
	if g.dead {
		t.Fatal("expired early")
	}
	b = g.join(1)
	w := g.welcome(b)
	if string(w.Snapshot) != "snap" || w.Seq != 1 || w.ID != 1 || w.Host != 1 || w.Epoch != 1 || len(w.Actions) != 1 || len(w.Players) != 2 {
		t.Fatalf("%+v", w)
	}
}

func TestLoadRefusesNonsense(t *testing.T) {
	good := newHarness(t)
	good.join(0)
	for name, spoil := range map[string]func(*Record){
		"seats":     func(r *Record) { r.Seats = 99 },
		"seat":      func(r *Record) { r.Players[0].Seat = 9 },
		"host":      func(r *Record) { r.Host = 8 },
		"snapshot":  func(r *Record) { r.Snapshot = make([]byte, protocol.MaxSnapshot+1) },
		"actions":   func(r *Record) { r.Actions = make([]Action, 300) },
		"nickname":  func(r *Record) { r.Players[0].Nickname = strings.Repeat("x", 200) },
		"time left": func(r *Record) { r.TimeLeft = 1000 * time.Hour },
		"game":      func(r *Record) { r.Game = "" },
	} {
		rec := good.r.Record(good.now)
		spoil(&rec)
		if _, err := Load(rec, false, good.now); err == nil {
			t.Error(name, "was accepted")
		}
	}
}

func TestACastAllocatesNothing(t *testing.T) {
	h := newHarness(t)
	a := h.join(0)
	h.join(1)
	h.join(2)
	raw := protocol.AppendClient(nil, protocol.ClientMessage{Type: protocol.Cast, To: protocol.Everyone, Data: make([]byte, 500)})
	m, _ := protocol.DecodeClient(raw)
	h.out.Reset()
	now := h.now
	if n := testing.AllocsPerRun(1000, func() {
		now = now.Add(time.Second)
		h.r.Message(now, a, m, raw, &h.out)
		_ = h.r.Next()
		if h.out.Casts != 2 {
			t.Fatal("not sent")
		}
		h.out.Reset()
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

// Test 12, for the room alone: anything, in any order, at any time, never crashes it, and what it
// saves can always be loaded again.
func TestRandomEvents(t *testing.T) {
	for seed := range uint64(300) {
		random := rand.New(rand.NewPCG(seed, 1))
		h := newHarness(t)
		var conns []Conn
		for step := 0; step < 400 && !h.dead; step++ {
			var c Conn
			if len(conns) > 0 {
				c = conns[random.IntN(len(conns))]
			}
			closed := h.shut[c]
			switch random.IntN(9) {
			case 0:
				cl := claims(uint8(random.IntN(4)))
				conns = append(conns, h.joinWith(cl, [8]byte{byte(random.IntN(2))}, random.Uint64N(20)))
			case 1:
				h.drop(c)
			case 2:
				h.pass(time.Duration(random.IntN(20000)) * time.Millisecond)
			case 3:
				if random.IntN(50) == 0 {
					h.pass(20 * time.Minute)
				}
			case 4:
				r, err := Load(h.r.Record(h.now), random.IntN(2) == 0, h.now)
				if err != nil {
					t.Fatalf("seed %d: cannot load what was saved: %v", seed, err)
				}
				h.r, conns = r, nil
			default:
				if c == 0 || closed {
					continue
				}
				kinds := []uint8{protocol.Act, protocol.Cast, protocol.Save, protocol.Restore, protocol.Check, protocol.Resync, protocol.Act}
				if random.IntN(40) == 0 {
					kinds = []uint8{protocol.Leave, protocol.Remove}
				}
				kind, to := kinds[random.IntN(len(kinds))], []uint8{0, 1, 2, 3, 15}[random.IntN(5)]
				if kind == protocol.Remove {
					to %= 8
				}
				h.send(c, protocol.ClientMessage{Type: kind, To: to,
					ID: random.Uint64N(30), Epoch: random.Uint64N(3), Seq: random.Uint64N(30), Data: make([]byte, random.IntN(200))})
			}
			// A connection the room closed is gone; the shell tells it so.
		}
	}
}
