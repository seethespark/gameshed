package main

// Tests 6 and 7 of SPEC.md §12: the real program, in its own process, stopped and started again.
// The test binary is the program when MULTIPLAYER_TEST_RUN is set.

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"gameshed/multiplayer/internal/client"
	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/room"
	"gameshed/multiplayer/store"
	"gameshed/multiplayer/ticket"
)

func TestMain(m *testing.M) {
	if os.Getenv("MULTIPLAYER_TEST_RUN") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

var testKey = ed25519.NewKeyFromSeed([]byte("gameshed test key, not a secret!"))

// The site answers at two names, so the list has two.
const (
	origin = "https://gameshed.test"
	www    = "https://www.gameshed.test"
)

type service struct {
	t      *testing.T
	data   string
	addr   string
	cmd    *exec.Cmd
	output chan string // everything it logged, once it has gone
}

// start starts the program and waits until it says it is listening.
func start(t *testing.T, data string) *service {
	t.Helper()
	s := &service{t: t, data: data, cmd: exec.Command(os.Args[0]), output: make(chan string, 1)}
	s.cmd.Env = append(os.Environ(), "MULTIPLAYER_TEST_RUN=1", "MULTIPLAYER_ADDR=127.0.0.1:0", "MULTIPLAYER_DATA="+data,
		"MULTIPLAYER_ORIGINS="+origin+","+www, "MULTIPLAYER_TICKET_KEY="+base64.RawURLEncoding.EncodeToString(testKey.Public().(ed25519.PublicKey)))
	stderr, err := s.cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.cmd.Process.Kill() })
	listening := make(chan string, 1)
	go func() {
		var all strings.Builder
		lines := bufio.NewScanner(stderr)
		for lines.Scan() {
			line := lines.Text()
			all.WriteString(line + "\n")
			if _, addr, ok := strings.Cut(line, "msg=listening address="); ok {
				listening <- addr
			}
		}
		s.output <- all.String()
	}()
	select {
	case s.addr = <-listening:
	case all := <-s.output:
		t.Fatal("it stopped:", all)
	case <-time.After(20 * time.Second):
		t.Fatal("it never listened")
	}
	return s
}

// stop sends a signal and returns what was logged and how long it took.
func (s *service) stop(signal os.Signal) (string, time.Duration) {
	s.t.Helper()
	began := time.Now()
	if err := s.cmd.Process.Signal(signal); err != nil {
		s.t.Fatal(err)
	}
	var all string
	select {
	case all = <-s.output:
	case <-time.After(20 * time.Second):
		s.t.Fatal("it did not stop")
	}
	err := s.cmd.Wait()
	if signal != os.Kill && err != nil {
		s.t.Fatal(err, all)
	}
	return all, time.Since(began)
}

type player struct {
	t *testing.T
	c *client.Client
}

func ctx(t *testing.T) context.Context {
	c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return c
}

func (s *service) hello(roomByte, seat uint8, have uint64) player {
	s.t.Helper()
	c, _, err := client.Dial(ctx(s.t), "ws://"+s.addr+"/v1", client.Options{Origin: origin, Forwarded: net.IPv4(10, 0, roomByte, seat).String()})
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(c.Close)
	claims := ticket.Claims{Room: [16]byte{15: roomByte}, Seat: seat, Seats: 4, Keep: 3600, Expires: uint32(time.Now().Unix() + 60), Game: "tacticalcommand", Nickname: "Player"}
	b, err := ticket.Sign(testKey, claims)
	if err != nil {
		s.t.Fatal(err)
	}
	if err := c.Hello(ctx(s.t), [8]byte{1}, have, b); err != nil {
		s.t.Fatal(err)
	}
	return player{s.t, c}
}

func TestEveryListedOriginAndNoOther(t *testing.T) {
	t.Parallel()
	s := start(t, t.TempDir())
	for o, allowed := range map[string]bool{origin: true, www: true, "https://other.gameshed.test": false, origin + "," + www: false} {
		c, _, err := client.Dial(ctx(t), "ws://"+s.addr+"/v1", client.Options{Origin: o})
		if (err == nil) != allowed {
			t.Errorf("%q: allowed %v", o, err == nil)
		}
		if err == nil {
			c.Close()
		}
	}
	s.stop(syscall.SIGTERM)
}

// wait reads until a message of a type, discarding others.
func (p player) wait(kind uint8) protocol.ServerMessage {
	p.t.Helper()
	for {
		m, _, err := p.c.Next(ctx(p.t))
		if err != nil {
			p.t.Fatal("waiting for type", kind, err)
		}
		if m.Type == kind {
			return m
		}
	}
}

func (p player) welcome() *protocol.WelcomeMessage {
	p.t.Helper()
	return p.wait(protocol.Welcome).Welcome
}

func (p player) act(id uint64, data string) {
	p.t.Helper()
	if err := p.c.Send(ctx(p.t), protocol.ClientMessage{Type: protocol.Act, ID: id, Data: []byte(data)}); err != nil {
		p.t.Fatal(err)
	}
	// Another player's action can carry the same id, so the data is checked too.
	for m := p.wait(protocol.ActOut); m.ID != id || string(m.Data) != data; m = p.wait(protocol.ActOut) {
	}
}

func (p player) save(seq uint64, data string) {
	p.t.Helper()
	if err := p.c.Send(ctx(p.t), protocol.ClientMessage{Type: protocol.Save, Seq: seq, Data: []byte(data)}); err != nil {
		p.t.Fatal(err)
	}
}

func state(w *protocol.WelcomeMessage) string {
	s := []string{string(w.Snapshot)}
	for _, a := range w.Actions {
		s = append(s, string(a.Data))
	}
	return strings.Join(s, ",")
}

// 6. Planned restart: every room returns with nothing lost.
func TestPlannedRestart(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	s := start(t, data)
	const rooms = 25
	var waiting []player
	for r := range uint8(rooms) {
		a := s.hello(r, 0, 0)
		a.welcome()
		b := s.hello(r, 1, 0)
		b.welcome()
		a.act(1, "one")
		a.save(1, "snapshot")
		b.act(1, "two")
		a.act(2, "three") // none of this has had time to be written by the 5-second rule
		waiting = append(waiting, a, b)
	}
	// Every player is told to come back, while the service is still finishing.
	done := make(chan string)
	for _, p := range waiting {
		go func() {
			defer func() { done <- "" }()
			for {
				m, _, err := p.c.Next(context.Background())
				if err != nil {
					t.Error("no goodbye:", err)
					return
				}
				if m.Type == protocol.Bye {
					if m.Reason != protocol.Restarting || !m.Retry {
						t.Error(m.Reason, m.Retry)
					}
					p.c.Next(context.Background()) // the close
					return
				}
			}
		}()
	}
	log, took := s.stop(syscall.SIGTERM)
	for range waiting {
		<-done
	}
	if took > 5*time.Second {
		t.Error("took", took)
	}
	t.Logf("%d rooms written and stopped in %s", rooms, took.Round(time.Millisecond))
	if _, err := os.Stat(filepath.Join(data, "clean")); err != nil {
		t.Fatal("no clean marker:", log)
	}

	s = start(t, data)
	if _, err := os.Stat(filepath.Join(data, "clean")); err == nil {
		t.Fatal("the marker was not taken")
	}
	for r := range uint8(rooms) {
		// have says a newer game is held, which only a recovering room would ask about.
		w := s.hello(r, 1, 99).welcome()
		if state(w) != "snapshot,two,three" || w.Seq != 1 || w.ID != 1 || w.Host != 0 || len(w.Players) != 2 {
			t.Fatalf("room %d: %+v %s", r, w, state(w))
		}
	}
	s.stop(syscall.SIGTERM)
}

// onDisk waits for a room's file to satisfy something.
func onDisk(t *testing.T, data string, roomByte uint8, ok func(room.Record) bool) {
	t.Helper()
	id := [16]byte{15: roomByte}
	path := filepath.Join(data, hex.EncodeToString(id[:])+".room")
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(path); err == nil {
			if rec, err := store.Decode(b); err == nil && ok(rec) {
				return
			}
		}
		if time.Now().After(end) {
			t.Fatal("the file never caught up")
		}
	}
}

// 7. Killed without warning: the newest browser's state wins, and the disk copy is used if nobody
// answers.
func TestKilledWithoutWarning(t *testing.T) {
	t.Parallel()
	data := t.TempDir()
	s := start(t, data)
	for _, r := range []uint8{1, 2} {
		a := s.hello(r, 0, 0)
		a.welcome()
		b := s.hello(r, 1, 0)
		b.welcome()
		a.act(1, "one")
		a.save(1, "disk")
		b.act(1, "two")
	}
	// Wait for the 5-second write, so that the disk holds something worth falling back to.
	for _, r := range []uint8{1, 2} {
		onDisk(t, data, r, func(rec room.Record) bool { return string(rec.Snapshot) == "disk" && len(rec.Actions) == 1 })
	}
	s.stop(os.Kill)
	if _, err := os.Stat(filepath.Join(data, "clean")); err == nil {
		t.Fatal("a killed service left a clean marker")
	}

	s = start(t, data)
	// Room 1: the browser that got furthest is asked, and answers.
	a := s.hello(1, 0, 4)
	if why := a.wait(protocol.ErrorReply).Reason; why != protocol.Recovering {
		t.Fatal(why)
	}
	b := s.hello(1, 1, 6)
	want := b.wait(protocol.Want)
	if want.Seq != 5 {
		t.Fatal(want.Seq)
	}
	b.c.Send(ctx(t), protocol.ClientMessage{Type: protocol.Restore, Seq: 5, Data: []byte("the newest")})
	for _, p := range []player{a, b} {
		if w := p.welcome(); state(w) != "the newest" || w.Seq != 5 {
			t.Fatalf("%+v", w)
		}
	}
	a.act(2, "after")

	// Room 2: the one asked says nothing, and nobody else is ahead: the disk copy.
	a = s.hello(2, 0, 2) // holds action 1: behind the disk
	b = s.hello(2, 1, 9)
	b.wait(protocol.Want)
	began := time.Now()
	for _, p := range []player{a, b} {
		if w := p.welcome(); state(w) != "disk,two" {
			t.Fatalf("%+v %s", w, state(w))
		}
	}
	if took := time.Since(began); took < 4*time.Second || took > 9*time.Second {
		t.Error("gave up after", took)
	}
	s.stop(syscall.SIGTERM)
}

func TestSettings(t *testing.T) {
	t.Setenv("MULTIPLAYER_TICKET_KEY", "")
	t.Setenv("MULTIPLAYER_ORIGINS", "")
	if err := run(nil, false); err == nil {
		t.Error("started with no key or origins")
	}
	t.Setenv("MULTIPLAYER_ADDR", "0.0.0.0:0")
	if err := run(nil, true); err == nil {
		t.Error("development mode listened to the world")
	}
}
