package server

// The numbered tests are SPEC.md §12's. Tests 6 and 7 restart the real program, so they are in
// cmd/multiplayer.

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gameshed/multiplayer/internal/client"
	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/ticket"
)

// 1. Two players act at once, and both receive the same order.
func TestBothSeeTheSameOrder(t *testing.T) {
	w := start(t)
	a, b := w.join(1, 0), w.join(1, 1)
	const each = 20
	var both sync.WaitGroup
	for i, p := range []*player{a, b} {
		both.Go(func() {
			for id := range each {
				p.act(uint64(id+1), fmt.Sprintf("%d-%d", i, id))
			}
		})
	}
	both.Wait()
	first, second := a.acts(2*each), b.acts(2*each)
	if first != second {
		t.Fatalf("different orders:\n%s\n%s", first, second)
	}
}

// 2. A player drops mid-game, returns, and has exactly the same state as the other.
func TestComingBackGivesTheSameState(t *testing.T) {
	w := start(t)
	a, b := w.join(1, 0), w.join(1, 1)
	a.act(1, "one")
	a.acts(1) // before the other acts, so that "one" is first
	a.save(0, 1, "after one")
	b.act(1, "two")
	b.acts(2)
	b.c.Close()
	a.states(1, protocol.Away)
	a.act(2, "three")
	a.acts(2)

	b = w.hello(w.claims(1, 1), 3)
	got := b.welcome()
	if string(got.Snapshot) != "after one" || got.Seq != 1 || got.ID != 1 {
		t.Fatalf("welcome: %+v", got)
	}
	state := []string{string(got.Snapshot)}
	for _, x := range got.Actions {
		state = append(state, string(x.Data))
	}
	if strings.Join(state, ", ") != "after one, two, three" {
		t.Fatal(state)
	}
}

// 3. An action repeated after a break is applied once.
func TestARepeatedActionIsAppliedOnce(t *testing.T) {
	w := start(t)
	a := w.join(1, 0)
	a.act(1, "only")
	a.acts(1)
	again := w.join(1, 0) // the old connection is still open: a phone changing networks
	a.bye(protocol.Replaced)
	again.act(1, "only")
	again.act(2, "next")
	if got := again.acts(1); got != "next" {
		t.Fatal(got)
	}
	got := w.hello(w.claims(1, 1), 0).welcome()
	if len(got.Actions) != 2 {
		t.Fatalf("%+v", got.Actions)
	}
}

// 4. A slow player loses casts but no actions, and never slows the other.
func TestASlowPlayer(t *testing.T) {
	w := start(t, func(c *Config) { c.SendBuffer = 4096 })
	sender, fast := w.join(1, 0), w.join(1, 1)
	slow, _, err := w.dialAs(client.Options{ReadBuffer: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if err := slow.Hello(ctx(), testBuild, 0, sign(w.claims(1, 2))); err != nil {
		t.Fatal(err)
	}
	sender.states(2, protocol.Here)
	fast.states(2, protocol.Here)

	// The slow one reads nothing while the others play.
	const casts, actions = 900, 30
	began := time.Now()
	padding := strings.Repeat("x", 1000)
	for i := range casts {
		sender.cast(protocol.Everyone, fmt.Sprintf("%04d%s", i, padding))
		if got := fast.wait(protocol.CastOut); string(got.Data[:4]) != fmt.Sprintf("%04d", i) {
			t.Fatalf("the fast player missed cast %d", i)
		}
		if i%30 == 29 {
			id := uint64(i/30 + 1)
			sender.act(id, fmt.Sprint("action", id))
			fast.acts(1)
			w.clock.Advance(time.Second)
		}
	}
	if took := time.Since(began); took > patience {
		t.Fatal("the others were slowed:", took)
	}

	gotCasts, gotActions, last := 0, []string{}, ""
	p := listen(t, slow)
	for len(gotActions) < actions || last != fmt.Sprintf("%04d", casts-1) {
		select {
		case m, ok := <-p.in:
			if !ok {
				t.Fatal("the slow player was disconnected")
			}
			switch m.Type {
			case protocol.CastOut:
				if string(m.Data[:4]) <= last {
					t.Fatal("casts out of order")
				}
				gotCasts, last = gotCasts+1, string(m.Data[:4])
			case protocol.ActOut:
				gotActions = append(gotActions, string(m.Data))
			}
		case <-time.After(patience):
			t.Fatalf("got %d casts to %q and %d actions", gotCasts, last, len(gotActions))
		}
	}
	for i, a := range gotActions {
		if a != fmt.Sprint("action", i+1) {
			t.Fatal(gotActions)
		}
	}
	if gotCasts >= casts/2 {
		t.Fatalf("the slow player got %d of %d casts: nothing was skipped", gotCasts, casts)
	}
	t.Logf("the slow player got %d of %d casts and all %d actions", gotCasts, casts, actions)
}

// 5. The host drops: the role moves once, and the old host's saves are refused.
func TestTheHostDrops(t *testing.T) {
	w := start(t)
	a, b, c := w.join(1, 0), w.join(1, 1), w.join(1, 2)
	a.c.Close()
	b.states(0, protocol.Away)
	w.clock.waitTimer(t, 5*time.Second) // the room's next write
	w.clock.Advance(HostWaitForTest - time.Millisecond)
	b.sync(1)
	for _, m := range b.held {
		if m.Type == protocol.Host {
			t.Fatal("moved too soon")
		}
	}
	w.clock.Advance(time.Millisecond)
	for _, p := range []*player{b, c} {
		if m := p.wait(protocol.Host); m.From != 1 || m.Epoch != 1 {
			t.Fatalf("%+v", m)
		}
	}
	a = w.hello(w.claims(1, 0), 0)
	if got := a.welcome(); got.Host != 1 || got.Epoch != 1 {
		t.Fatalf("%+v", got)
	}
	a.save(0, 1, "old host")
	a.refused(protocol.ErrorReply, protocol.NotHost)
	b.save(0, 1, "old epoch")
	b.refused(protocol.ErrorReply, protocol.Stale)
	w.clock.Advance(time.Minute)
	b.sync(2)
	for _, m := range b.held {
		if m.Type == protocol.Host {
			t.Fatal("moved twice")
		}
	}
}

// The maker can put a player out of the room, and they stay out.
func TestTheMakerRemovesAPlayer(t *testing.T) {
	w := start(t)
	a, b, c := w.join(1, 0), w.join(1, 1), w.join(1, 2)
	c.send(protocol.ClientMessage{Type: protocol.Remove, To: 1})
	c.refused(protocol.ErrorReply, protocol.NotHost)
	a.send(protocol.ClientMessage{Type: protocol.Remove, To: 1})
	b.bye(protocol.Left)
	a.states(1, protocol.Gone)
	c.states(1, protocol.Gone)
	w.hello(w.claims(1, 1), 0).bye(protocol.Left)
	w.logged("msg=removed", 1)
}

// 8. A damaged room file is set aside and the rest load.
func TestDamagedRoomFiles(t *testing.T) {
	w := start(t)
	for room := range byte(4) {
		p := w.join(room+1, 0)
		p.act(1, "kept")
		p.acts(1)
		p.save(0, 1, "snapshot")
		p.sync(2)
	}
	if err := w.s.Shutdown(); err != nil {
		t.Fatal(err)
	}
	data := w.config.Data
	path := func(room byte) string {
		id := roomID(room)
		return filepath.Join(data, hex.EncodeToString(id[:])+".room")
	}
	spoil := func(room byte, change func([]byte) []byte) {
		b, err := os.ReadFile(path(room))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(path(room), change(b), 0o600)
	}
	spoil(1, func(b []byte) []byte { b[len(b)-10] ^= 1; return b })
	spoil(2, func(b []byte) []byte { return b[:len(b)/2] })
	spoil(3, func([]byte) []byte { return nil })
	os.WriteFile(filepath.Join(data, "junk.room"), []byte("junk"), 0o600)
	os.WriteFile(filepath.Join(data, "half.room.tmp"), []byte("never finished"), 0o600)

	again := start(t, func(c *Config) { c.Data = data })
	if n := again.s.Stats().Rooms; n != 1 {
		t.Fatal("rooms loaded:", n)
	}
	bad, _ := os.ReadDir(filepath.Join(data, "bad"))
	if len(bad) != 4 {
		t.Fatalf("set aside: %v", bad)
	}
	if _, err := os.Stat(filepath.Join(data, "half.room.tmp")); err == nil {
		t.Fatal("temporary file left")
	}
	got := again.hello(again.claims(4, 0), 0).welcome()
	if string(got.Snapshot) != "snapshot" || len(got.Actions) != 1 {
		t.Fatalf("%+v", got)
	}
}

// 9. Bad, expired, altered and wrong-room tickets are refused, against the shared samples.
func TestSharedTicketSamples(t *testing.T) {
	b, err := os.ReadFile("../testdata/tickets.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Samples []struct {
			Name   string
			Expect string
			Now    int64
			Held   *struct {
				Room        string `json:"room_hex"`
				Seat, Seats uint8
				Game        string
			} `json:"already_connected_as"`
			Hex string `json:"ticket_hex"`
		}
	}
	if err := json.Unmarshal(b, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Samples) < 25 {
		t.Fatal("samples missing")
	}
	for _, x := range file.Samples {
		t.Run(x.Name, func(t *testing.T) {
			w := start(t)
			w.clock.now = time.Unix(x.Now, 0)
			sample, err := hex.DecodeString(x.Hex)
			if err != nil {
				t.Fatal(err)
			}
			p := w.dial()
			if x.Held != nil {
				c := ticket.Claims{Seat: x.Held.Seat, Seats: x.Held.Seats, Keep: 3600, Expires: uint32(x.Now + 60), Game: x.Held.Game, Nickname: "Sam"}
				hex.Decode(c.Room[:], []byte(x.Held.Room))
				if err := p.c.Hello(ctx(), testBuild, 0, sign(c)); err != nil {
					t.Fatal(err)
				}
				p.welcome()
				p.send(protocol.ClientMessage{Type: protocol.Renew, Data: sample})
				if x.Expect == "accept" {
					p.sync(1)
					for _, m := range p.held {
						if m.Type == protocol.ErrorReply {
							t.Fatal("refused:", m.Reason)
						}
					}
					return
				}
				p.refused(protocol.ErrorReply, protocol.BadTicket)
				return
			}
			if err := p.c.Hello(ctx(), testBuild, 0, sample); err != nil {
				t.Fatal(err)
			}
			switch x.Expect {
			case "accept":
				p.welcome()
			case "bad_ticket":
				p.bye(protocol.BadTicket)
			case "expired_ticket":
				p.bye(protocol.ExpiredTicket)
			default:
				t.Fatal("unknown expectation", x.Expect)
			}
		})
	}
}

// 10. Every limit in §8 does what the table says.
func TestLimits(t *testing.T) {
	raw := func(first byte, size int) []byte {
		b := make([]byte, size)
		b[0] = first
		return b
	}
	cast := protocol.Header(protocol.Cast, protocol.Everyone)

	t.Run("hello within 5 seconds", func(t *testing.T) {
		w := start(t)
		p := w.dial()
		w.clock.waitTimer(t, 5*time.Second)
		w.clock.Advance(5 * time.Second)
		p.closed()
		q := w.join(1, 0) // one that did say hello stays
		w.clock.Advance(time.Minute)
		q.sync(1)
	})
	t.Run("a message of 1 KB, and one over", func(t *testing.T) {
		w := start(t)
		a, b := w.join(1, 0), w.join(1, 1)
		if err := a.c.SendRaw(ctx(), raw(cast, 1024)); err != nil {
			t.Fatal(err)
		}
		if got := len(b.wait(protocol.CastOut).Data); got != 1023 {
			t.Fatal(got)
		}
		a.c.SendRaw(ctx(), raw(cast, 1025))
		a.bye(protocol.TooBig)
		b.states(0, protocol.Away)
		c := w.join(1, 2)
		c.c.SendRaw(ctx(), raw(cast, 100_000))
		c.bye(protocol.TooBig)
		d := w.dial() // an unknown type has the same limit
		d.c.SendRaw(ctx(), raw(protocol.Header(12, 0), 2000))
		d.bye(protocol.TooBig)
	})
	t.Run("a snapshot of 32 KB, and one over", func(t *testing.T) {
		w := start(t)
		a := w.join(1, 0)
		full := strings.Repeat("s", protocol.MaxSnapshot-3)
		a.save(0, 0, full)
		a.sync(1)
		if snapshot := w.hello(w.claims(1, 2), 0).welcome().Snapshot; string(snapshot) != full {
			t.Fatal("snapshot came back as", len(snapshot), "bytes")
		}
		a.save(0, 0, full+"s")
		a.bye(protocol.TooBig)
	})
	t.Run("10 actions a second, bursts of 20", func(t *testing.T) {
		w := start(t)
		a := w.join(1, 0)
		for id := range 21 {
			a.act(uint64(id+1), "x")
		}
		a.acts(20)
		a.refused(protocol.ErrorReply, protocol.SlowDown)
		w.clock.Advance(100 * time.Millisecond)
		a.act(21, "again")
		if got := a.acts(1); got != "again" {
			t.Fatal(got)
		}
	})
	t.Run("30 casts a second", func(t *testing.T) {
		w := start(t)
		a, b := w.join(1, 0), w.join(1, 1)
		for range 50 {
			a.cast(1, "x")
		}
		a.sync(1)
		b.acts(1)
		// Casts may be replaced while waiting, never added to.
		if got := countCasts(b); got > 30 || got < 1 {
			t.Fatal(got, "casts passed on")
		}
	})
	t.Run("256 actions or 32 KB since the snapshot", func(t *testing.T) {
		w := start(t)
		a := w.join(1, 0)
		data := strings.Repeat("x", 1000)
		for id := range 32 {
			w.clock.Advance(100 * time.Millisecond)
			a.act(uint64(id+1), data)
			a.acts(1)
		}
		w.clock.Advance(time.Second)
		a.act(33, data)
		a.refused(protocol.ErrorReply, protocol.LogFull)
		a.save(0, 32, "state")
		a.act(33, data)
		a.acts(1)
	})
	t.Run("a player too far behind is disconnected", func(t *testing.T) {
		for name, size := range map[string]int{"64 messages": 1, "256 KB": 30_000} {
			t.Run(name, func(t *testing.T) {
				w := start(t, func(c *Config) { c.SendBuffer = 4096 })
				a := w.join(1, 0)
				slow, _, err := w.dialAs(client.Options{ReadBuffer: 4096})
				if err != nil {
					t.Fatal(err)
				}
				slow.Hello(ctx(), testBuild, 0, sign(w.claims(1, 1)))
				a.states(1, protocol.Here)
				if size > 1000 {
					// Make large welcomes: a big snapshot, asked for again and again.
					a.save(0, 0, strings.Repeat("s", size))
					a.sync(1)
					for id := range 20 {
						w.clock.Advance(2 * time.Second)
						slow.Send(ctx(), protocol.ClientMessage{Type: protocol.Resync})
						want := a.wait(protocol.Want)
						a.send(protocol.ClientMessage{Type: protocol.Restore, Seq: want.Seq, Data: []byte(strings.Repeat("s", size))})
						a.sync(uint64(id + 2))
						if strings.Contains(w.log.String(), "too far behind") {
							break
						}
					}
				} else {
					for id := range 200 {
						w.clock.Advance(100 * time.Millisecond)
						a.act(uint64(id+1), strings.Repeat("y", 1000))
						a.acts(1)
						a.save(0, uint64(id+1), "")
						if strings.Contains(w.log.String(), "too far behind") {
							break
						}
					}
				}
				w.logged("too far behind", 1)
				a.states(1, protocol.Away)
				slow.Close()
				w.join(1, 1) // and catches up by coming back
			})
		}
	})
	t.Run("1,000 rooms", func(t *testing.T) {
		if MaxRooms != 1000 {
			t.Fatal(MaxRooms)
		}
		w := start(t, func(c *Config) { c.MaxRooms = 2 })
		w.join(1, 0)
		w.join(2, 0)
		w.hello(w.claims(3, 0), 0).bye(protocol.Busy)
		w.join(2, 1) // rooms there already still take players
	})
	t.Run("connections in all", func(t *testing.T) {
		w := start(t, func(c *Config) { c.MaxConns = 2 })
		w.join(1, 0)
		w.join(1, 1)
		if _, response, err := w.dialAs(client.Options{}); err == nil || response.StatusCode != http.StatusTooManyRequests {
			t.Fatal("a third got in")
		}
	})
	t.Run("20 connections from one address", func(t *testing.T) {
		w := start(t)
		from := client.Options{Forwarded: "203.0.113.7"}
		var open []*client.Client
		for range 20 {
			c, _, err := w.dialAs(from)
			if err != nil {
				t.Fatal(err)
			}
			open = append(open, c)
			t.Cleanup(c.Close)
		}
		if _, response, err := w.dialAs(from); err == nil || response.StatusCode != http.StatusTooManyRequests {
			t.Fatal("a 21st got in")
		}
		w.dial() // other addresses are not affected
		open[0].Close()
		eventually(t, "room for another", func() bool {
			c, _, err := w.dialAs(from)
			if err == nil {
				c.Close()
			}
			return err == nil
		})
	})
	t.Run("20 refused tickets a minute from one address", func(t *testing.T) {
		w := start(t)
		from := client.Options{Forwarded: "2001:db8::1"}
		for i := range 20 {
			c, _, err := w.dialAs(from)
			if err != nil {
				t.Fatal("refused too soon, at", i, err)
			}
			p := listen(t, c)
			c.Hello(ctx(), testBuild, 0, []byte("not a ticket"))
			p.bye(protocol.BadTicket)
		}
		neighbour := client.Options{Forwarded: "2001:db8::ffff"} // the same /64
		if _, response, err := w.dialAs(neighbour); err == nil || response.StatusCode != http.StatusTooManyRequests {
			t.Fatal("not refused")
		}
		w.clock.Advance(time.Minute)
		c, _, err := w.dialAs(from)
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	})
	t.Run("an empty room goes after its keep", func(t *testing.T) {
		w := start(t)
		c := w.claims(1, 0)
		c.Keep = 90
		p := w.hello(c, 0)
		p.welcome()
		p.c.Close()
		w.logged("msg=disconnected", 1)
		w.clock.waitTimer(t, 5*time.Second)
		w.clock.Advance(89 * time.Second)
		if w.s.Stats().Rooms != 1 {
			t.Fatal("gone early")
		}
		w.clock.waitTimer(t, time.Second)
		w.clock.Advance(time.Second)
		w.logged("room ended", 1)
		eventually(t, "the file going", func() bool {
			files, _ := filepath.Glob(filepath.Join(w.config.Data, "*.room"))
			return len(files) == 0
		})
	})
	t.Run("a room everyone has left goes at once", func(t *testing.T) {
		w := start(t)
		a, b := w.join(1, 0), w.join(1, 1)
		a.send(protocol.ClientMessage{Type: protocol.Leave})
		a.bye(protocol.Left)
		b.states(0, protocol.Gone)
		b.wait(protocol.Host)
		b.send(protocol.ClientMessage{Type: protocol.Leave})
		b.bye(protocol.Left)
		w.logged("room ended", 1)
		if w.s.Stats().Rooms != 0 {
			t.Fatal("still there")
		}
		w.join(1, 0) // a new ticket makes it afresh
	})
	t.Run("a connection that stops answering pings", func(t *testing.T) {
		w := start(t, func(c *Config) { c.PingEvery = 50 * time.Millisecond })
		a := w.join(1, 0) // reads, so answers
		dead, _, err := w.dialAs(client.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(dead.Close)
		dead.Hello(ctx(), testBuild, 0, sign(w.claims(1, 1))) // and never reads
		a.states(1, protocol.Here)
		a.states(1, protocol.Away)
		time.Sleep(200 * time.Millisecond)
		a.sync(1)
	})
}

// HostWaitForTest is the spec's figure, written out so that the constant can't drift.
const HostWaitForTest = 10 * time.Second

func countCasts(p *player) int {
	n := 0
	for _, m := range p.held {
		if m.Type == protocol.CastOut {
			n++
		}
	}
	for {
		select {
		case m := <-p.in:
			if m.Type == protocol.CastOut {
				n++
			}
		case <-time.After(100 * time.Millisecond):
			return n
		}
	}
}

// 11. A connection that isn't renewed is closed.
func TestRenewing(t *testing.T) {
	w := start(t)
	a, b := w.join(1, 0), w.join(1, 1)
	w.clock.Advance(10 * time.Minute)
	a.send(protocol.ClientMessage{Type: protocol.Renew, Data: sign(w.claims(1, 0))})
	a.sync(1)
	w.clock.Advance(5*time.Minute - time.Second)
	b.sync(1)
	w.clock.Advance(time.Second)
	b.bye(protocol.RenewNeeded)
	a.states(1, protocol.Away)
	a.sync(2)
}

// 12. Any bytes at all, in any order, never crash it.
func FuzzSocket(f *testing.F) {
	f.Add(true, []byte{2, 0x20, 1})
	f.Add(true, []byte{3, 0x4f, 0, 0, 1, 0x60, 1, 0x80, 4, 0x3f, 1, 2, 3})
	f.Add(false, []byte{9, 0x10, 1, 2, 3, 4, 5, 6, 7, 8})
	f.Add(true, []byte{11, 0x20, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})
	var w *world
	var once sync.Once
	var room byte
	f.Fuzz(func(t *testing.T, joined bool, data []byte) {
		once.Do(func() { w = startForFuzzing(t) })
		room++
		c, _, err := w.dialAs(client.Options{})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		go func() {
			for {
				if _, _, err := c.WS.Read(context.Background()); err != nil {
					return
				}
			}
		}()
		if joined {
			c.Hello(ctx(), testBuild, 0, sign(w.claims(room, 0)))
		}
		// The input is cut into messages: a length, then that many bytes.
		for len(data) > 0 {
			n := min(int(data[0]), len(data)-1)
			if c.SendRaw(ctx(), data[1:1+n]) != nil {
				break
			}
			data = data[1+n:]
		}
		if _, err := http.Get("http://" + w.addr + "/healthz"); err != nil {
			t.Fatal("the server has gone:", err)
		}
	})
}

// startForFuzzing is a world that outlives the input that made it.
func startForFuzzing(t *testing.T) *world {
	w := &world{t: t, clock: newClock(), log: &logBuffer{}}
	dir, err := os.MkdirTemp("", "fuzz")
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(Config{Key: testKey.Public().(ed25519.PublicKey), Origins: []string{origin}, Data: dir, Clock: w.clock, Log: discard()})
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve(l)
	w.s, w.addr, w.url = s, l.Addr().String(), "ws://"+l.Addr().String()+"/v1"
	return w
}

// The same, without the fuzzer: thousands of nearly right messages from several players at once.
func TestRandomMessages(t *testing.T) {
	w := start(t)
	var players sync.WaitGroup
	for seed := range uint64(12) {
		players.Go(func() {
			random := rand.New(rand.NewPCG(seed, 2))
			for range 10 {
				c, _, err := w.dialAs(client.Options{})
				if err != nil {
					t.Error(err)
					return
				}
				go func() {
					for {
						if _, _, err := c.WS.Read(context.Background()); err != nil {
							return
						}
					}
				}()
				claims := w.claims(byte(random.IntN(3)), uint8(random.IntN(4)))
				c.Hello(ctx(), testBuild, random.Uint64N(5), sign(claims))
				for range 40 {
					m := protocol.ClientMessage{Type: uint8(1 + random.IntN(10)), To: []uint8{0, 1, 15}[random.IntN(3)],
						ID: random.Uint64N(20), Epoch: random.Uint64N(3), Seq: random.Uint64N(20), Data: make([]byte, random.IntN(100))}
					if m.Type == protocol.Hello || m.Type == protocol.Leave && random.IntN(5) > 0 {
						m.Type = protocol.Act
					}
					b := protocol.AppendClient(nil, m)
					if random.IntN(200) == 0 {
						b[random.IntN(len(b))] ^= 1 << random.IntN(8)
					}
					if c.SendRaw(ctx(), b) != nil {
						break
					}
				}
				if random.IntN(2) == 0 {
					w.clock.Advance(time.Duration(random.IntN(20)) * time.Second)
				}
				c.Close()
			}
		})
	}
	players.Wait()
	w.clock.Advance(time.Hour)
	w.join(9, 0).sync(1)
}

func TestOriginsHealthAndStats(t *testing.T) {
	w := start(t)
	for _, origin := range []string{"", "https://evil.example", "https://gameshed.test.evil.example", "null"} {
		header := http.Header{"Upgrade": {"websocket"}, "Connection": {"Upgrade"}, "Sec-Websocket-Version": {"13"}, "Sec-Websocket-Key": {"dGhlIHNhbXBsZSBub25jZQ=="}}
		if origin != "" {
			header.Set("Origin", origin)
		}
		request, _ := http.NewRequest("GET", "http://"+w.addr+"/v1", nil)
		request.Header = header
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Errorf("%q: %d", origin, response.StatusCode)
		}
	}
	a, b := w.join(1, 0), w.join(1, 1)
	a.cast(protocol.Everyone, "x")
	b.wait(protocol.CastOut)
	get := func(path string, header ...string) (int, string) {
		request, _ := http.NewRequest("GET", "http://"+w.addr+path, nil)
		if len(header) > 0 {
			request.Header.Set("X-Forwarded-For", header[0])
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return response.StatusCode, string(body)
	}
	if code, _ := get("/healthz"); code != 200 {
		t.Fatal(code)
	}
	eventually(t, "the figures", func() bool {
		var got Stats
		_, body := get("/stats")
		json.Unmarshal([]byte(body), &got)
		return got.Rooms == 1 && got.Connections == 2 && got.P99 > 0 && got.LastSave != nil
	})
	if code, _ := get("/stats", "203.0.113.1"); code != 404 {
		t.Fatal("stats through a proxy:", code)
	}
}

func TestClientAddress(t *testing.T) {
	for _, test := range []struct{ remote, forwarded, want string }{
		{"127.0.0.1:1", "203.0.113.9", "203.0.113.9"},
		{"127.0.0.1:1", "198.51.100.1, 203.0.113.9", "203.0.113.9"}, // only Caddy's own, the last
		{"192.0.2.1:1", "203.0.113.9", "192.0.2.1"},                 // not from this machine
		{"[::1]:1", "2001:db8:1:2:3:4:5:6", "2001:db8:1:2::"},
		{"127.0.0.1:1", "::ffff:203.0.113.9", "203.0.113.9"},
		{"127.0.0.1:1", "nonsense", "127.0.0.1"},
	} {
		r := &http.Request{RemoteAddr: test.remote, Header: http.Header{"X-Forwarded-For": {test.forwarded}}}
		if got := clientOf(r); got != netip.MustParseAddr(test.want) {
			t.Errorf("%+v: %s", test, got)
		}
	}
}

// Logs hold room ids and seats. Never tickets, nicknames, addresses or game data.
func TestNothingPrivateIsLogged(t *testing.T) {
	const nickname, game, address = "Zebediah-the-Nickname", "SECRET-GAME-BYTES", "203.0.113.250"
	w := start(t)
	var tickets [][]byte
	connect := func(seat uint8, change func([]byte)) *player {
		c := w.claims(1, seat)
		c.Nickname = nickname
		b := sign(c)
		if change != nil {
			change(b)
		}
		tickets = append(tickets, b)
		x, _, err := w.dialAs(client.Options{Forwarded: address})
		if err != nil {
			t.Fatal(err)
		}
		p := listen(t, x)
		x.Hello(ctx(), testBuild, 0, b)
		return p
	}
	a := connect(0, nil)
	a.welcome() // first in, so the host
	b := connect(1, nil)
	b.welcome()
	connect(2, func(b []byte) { b[len(b)-1] ^= 1 }).bye(protocol.BadTicket)
	a.act(1, game)
	a.cast(1, game)
	a.save(0, 1, game)
	a.send(protocol.ClientMessage{Type: protocol.Renew, Data: sign(w.claims(2, 0))})
	a.refused(protocol.ErrorReply, protocol.BadTicket)
	b.c.SendRaw(ctx(), []byte(strings.Repeat(game, 100)))
	b.wait(protocol.Bye)
	c := connect(2, nil)
	c.welcome()
	c.c.SendRaw(ctx(), []byte{protocol.Header(protocol.Act, 3), 'S', 'E'})
	c.bye(protocol.Malformed)
	d := connect(3, nil)
	d.welcome()
	d.c.WS.Write(ctx(), 1 /* text */, []byte(game))
	d.bye(protocol.Malformed)
	d = connect(3, nil)
	d.welcome()
	d.send(protocol.ClientMessage{Type: protocol.Leave})
	d.bye(protocol.Left)
	w.clock.Advance(20 * time.Minute)
	a.wait(protocol.Bye)

	// Files that can't be read, and are complained about, are full of the same things.
	if err := w.s.Shutdown(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(w.config.Data, "*.room"))
	for _, f := range files {
		body, _ := os.ReadFile(f)
		os.WriteFile(f, body[:len(body)-3], 0o600)
	}
	again, err := New(w.config)
	if err != nil {
		t.Fatal(err)
	}
	again.Shutdown()

	log := w.log.String()
	if !strings.Contains(log, "ticket refused") || !strings.Contains(log, "set aside") || !strings.Contains(log, "seat=") {
		t.Fatal("the things that should be logged weren't:", log)
	}
	forbidden := []string{nickname, "Nickname", game, hex.EncodeToString([]byte(game)), base64.StdEncoding.EncodeToString([]byte(game))[:16], address, "127.0.0.1:"}
	for _, b := range tickets {
		sig := b[len(b)-64:]
		forbidden = append(forbidden, hex.EncodeToString(sig)[:24], base64.StdEncoding.EncodeToString(sig)[:24],
			base64.RawURLEncoding.EncodeToString(sig)[:24], string(sig[:16]), fmt.Sprint(sig[:8])[1:20])
	}
	for _, s := range forbidden {
		if strings.Contains(log, s) {
			t.Errorf("the log holds %q:\n%s", s, log)
		}
	}
}
