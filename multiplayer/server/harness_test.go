package server

// The tests run a real server on a real port, with a clock that moves only when a test says so.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"gameshed/multiplayer/internal/client"
	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/ticket"
)

// patience is how long a test waits, in real time, for something that should happen at once.
const patience = 10 * time.Second

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers map[*fakeTimer]struct{}
}

type fakeTimer struct {
	c  *fakeClock
	at time.Time
	f  func()
}

func newClock() *fakeClock {
	return &fakeClock{now: time.Unix(1_800_000_000, 0), timers: map[*fakeTimer]struct{}{}}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) NewTimer(f func()) Timer { return &fakeTimer{c: c, f: f} }

func (t *fakeTimer) At(at time.Time) {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	if !at.After(t.c.now) {
		delete(t.c.timers, t)
		go t.f()
		return
	}
	t.at = at
	t.c.timers[t] = struct{}{}
}

func (t *fakeTimer) Stop() {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	delete(t.c.timers, t)
}

// Advance moves time on and fires what has become due.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	for t := range c.timers {
		if !t.at.After(c.now) {
			delete(c.timers, t)
			go t.f()
		}
	}
}

// waitTimer waits until something is due at exactly d from now.
func (c *fakeClock) waitTimer(t *testing.T, d time.Duration) {
	t.Helper()
	eventually(t, "a timer due in "+d.String(), func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		for timer := range c.timers {
			if timer.at.Equal(c.now.Add(d)) {
				return true
			}
		}
		return false
	})
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(patience); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never happened: " + what)
		}
	}
}

type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

const origin = "https://gameshed.test"

var testKey = ed25519.NewKeyFromSeed([]byte("gameshed test key, not a secret!"))

type world struct {
	t      *testing.T
	s      *Server
	clock  *fakeClock
	log    *logBuffer
	url    string
	addr   string
	config Config
}

func start(t *testing.T, change ...func(*Config)) *world {
	t.Helper()
	w := &world{t: t, clock: newClock(), log: &logBuffer{}}
	w.config = Config{
		Key: testKey.Public().(ed25519.PublicKey), Origins: []string{origin}, Data: t.TempDir(),
		Clock: w.clock, Log: slog.New(slog.NewTextHandler(w.log, nil)),
		PingEvery: time.Minute, // real time: tests of pinging shorten it
	}
	for _, f := range change {
		f(&w.config)
	}
	s, err := New(w.config)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error)
	go func() { served <- s.Serve(l) }()
	w.s, w.addr, w.url = s, l.Addr().String(), "ws://"+l.Addr().String()+"/v1"
	t.Cleanup(func() {
		if err := s.Shutdown(); err != nil {
			t.Error(err)
		}
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	return w
}

func roomID(n byte) [16]byte { return [16]byte{0: 0x5a, 15: n} }

func (w *world) claims(room byte, seat uint8) ticket.Claims {
	return ticket.Claims{
		Room: roomID(room), Seat: seat, Seats: 8, Keep: 3600, Expires: uint32(w.clock.Now().Unix() + 60),
		Game: "heliumhigh", Nickname: "Nickname" + string('A'+rune(seat)),
	}
}

func sign(c ticket.Claims) []byte {
	b, err := ticket.Sign(testKey, c)
	if err != nil {
		panic(err)
	}
	return b
}

var testBuild = [8]byte{'t', 'e', 's', 't', 0, 0, 0, 1}

// player is one connection, read all the time, as a browser reads.
type player struct {
	t     *testing.T
	c     *client.Client
	in    chan protocol.ServerMessage
	held  []protocol.ServerMessage
	done  chan struct{}
	close func()
}

func ctx() context.Context {
	c, cancel := context.WithTimeout(context.Background(), patience)
	_ = cancel // it ends by itself
	return c
}

var testAddresses struct {
	sync.Mutex
	n int
}

// newAddress is an address nobody else has used, so that the limits by address don't bite.
func newAddress() string {
	testAddresses.Lock()
	defer testAddresses.Unlock()
	testAddresses.n++
	n := testAddresses.n
	return net.IPv4(10, byte(n>>16), byte(n>>8), byte(n)).String()
}

func (w *world) dialAs(o client.Options) (*client.Client, *http.Response, error) {
	if o.Origin == "" {
		o.Origin = origin
	}
	if o.Forwarded == "" {
		o.Forwarded = newAddress()
	}
	return client.Dial(ctx(), w.url, o)
}

func (w *world) dial() *player {
	w.t.Helper()
	c, _, err := w.dialAs(client.Options{})
	if err != nil {
		w.t.Fatal(err)
	}
	return listen(w.t, c)
}

func listen(t *testing.T, c *client.Client) *player {
	p := &player{t: t, c: c, in: make(chan protocol.ServerMessage, 4096), done: make(chan struct{})}
	go func() {
		defer close(p.done)
		defer close(p.in)
		for {
			m, _, err := c.Next(context.Background())
			if err != nil {
				return
			}
			p.in <- m
		}
	}()
	t.Cleanup(c.Close)
	return p
}

// hello connects and says hello, without waiting for an answer.
func (w *world) hello(c ticket.Claims, have uint64) *player {
	w.t.Helper()
	p := w.dial()
	if err := p.c.Hello(ctx(), testBuild, have, sign(c)); err != nil {
		w.t.Fatal(err)
	}
	return p
}

// join connects a seat and waits for its welcome.
func (w *world) join(room byte, seat uint8) *player {
	w.t.Helper()
	p := w.hello(w.claims(room, seat), 0)
	p.welcome()
	return p
}

// wait returns the next message of a type, keeping others for later.
func (p *player) wait(kind uint8) protocol.ServerMessage {
	p.t.Helper()
	for i, m := range p.held {
		if m.Type == kind {
			p.held = append(p.held[:i:i], p.held[i+1:]...)
			return m
		}
	}
	timeout := time.After(patience)
	for {
		select {
		case m, ok := <-p.in:
			if !ok {
				p.t.Fatalf("closed while waiting for type %d, holding %+v", kind, p.held)
			}
			if m.Type == kind {
				return m
			}
			p.held = append(p.held, m)
		case <-timeout:
			p.t.Fatalf("no message of type %d, holding %+v", kind, p.held)
		}
	}
}

func (p *player) welcome() *protocol.WelcomeMessage {
	p.t.Helper()
	return p.wait(protocol.Welcome).Welcome
}

// states waits for a players message in which a seat has a state.
func (p *player) states(seat, state uint8) {
	p.t.Helper()
	for {
		for _, x := range p.wait(protocol.Players).Players {
			if x.Seat == seat && x.State == state {
				return
			}
		}
	}
}

func (p *player) refused(kind uint8, why protocol.Reason) {
	p.t.Helper()
	if got := p.wait(kind).Reason; got != why {
		p.t.Fatalf("refused with %s, want %s", got, why)
	}
}

// bye expects the goodbye and then the close.
func (p *player) bye(why protocol.Reason) {
	p.t.Helper()
	m := p.wait(protocol.Bye)
	if m.Reason != why || m.Retry != why.Retry() {
		p.t.Fatalf("bye %s retry %v, want %s", m.Reason, m.Retry, why)
	}
	p.closed()
}

func (p *player) closed() {
	p.t.Helper()
	select {
	case <-p.done:
	case <-time.After(patience):
		p.t.Fatal("not closed")
	}
}

func (p *player) send(m protocol.ClientMessage) {
	p.t.Helper()
	if err := p.c.Send(ctx(), m); err != nil {
		p.t.Fatal(err)
	}
}

func (p *player) act(id uint64, data string) {
	p.send(protocol.ClientMessage{Type: protocol.Act, ID: id, Data: []byte(data)})
}

func (p *player) cast(to uint8, data string) {
	p.send(protocol.ClientMessage{Type: protocol.Cast, To: to, Data: []byte(data)})
}

func (p *player) save(epoch, seq uint64, data string) {
	p.send(protocol.ClientMessage{Type: protocol.Save, Epoch: epoch, Seq: seq, Data: []byte(data)})
}

// acts reads n actions and joins their data.
func (p *player) acts(n int) string {
	p.t.Helper()
	var s []string
	for range n {
		s = append(s, string(p.wait(protocol.ActOut).Data))
	}
	return strings.Join(s, " ")
}

// sync waits until the service has dealt with everything this player sent: an action comes back
// only after all that went before it.
func (p *player) sync(id uint64) {
	p.t.Helper()
	p.act(id, "sync")
	for p.wait(protocol.ActOut).ID != id {
	}
}

func (w *world) logged(text string, times int) {
	w.t.Helper()
	eventually(w.t, text, func() bool { return strings.Count(w.log.String(), text) >= times })
}

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }
