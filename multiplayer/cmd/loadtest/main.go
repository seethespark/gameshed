// Command loadtest plays many Helium High rooms at once, at the sizes and rates SPEC.md budgets,
// and prints how long messages took to get through.
//
//	go run ./cmd/loadtest -rooms 100 -duration 60s
//
// It starts its own copy of the service with a throwaway key, as a separate process, so that the
// memory and processor figures are the service's alone. The delays are from one player sending to
// the other receiving, so they include the work of this program, which shares the machine.
package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"gameshed/multiplayer/internal/client"
	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/room"
	"gameshed/multiplayer/server"
	"gameshed/multiplayer/ticket"
)

const origin = "https://loadtest.invalid"

// What one two-player Helium High room sends, each message counted whole.
const (
	skySize      = 512 // the host's world, 20 times a second
	controlsSize = 16  // the guest's controls, 30 times a second
	actionSize   = 32  // each player, every 2 seconds
	snapshotSize = 1024
	skyEvery     = time.Second / 20
	controlEvery = time.Second / 30
	actionEvery  = 2 * time.Second
	saveEvery    = 5 * time.Second
)

func main() {
	if os.Getenv("LOADTEST_SERVE") != "" {
		if err := serve(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	rooms := flag.Int("rooms", 100, "rooms, each with two players")
	duration := flag.Duration("duration", time.Minute, "how long to measure")
	warmup := flag.Duration("warmup", 3*time.Second, "left out of the figures")
	flag.Parse()
	if err := run(*rooms, *warmup, *duration); err != nil {
		fmt.Fprintln(os.Stderr, "loadtest:", err)
		os.Exit(1)
	}
}

// serve is the child process: the service, and nothing else.
func serve() error {
	key, err := ticket.ParsePublicKey(os.Getenv("MULTIPLAYER_TICKET_KEY"))
	if err != nil {
		return err
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	s, err := server.New(server.Config{Key: key, Origins: []string{origin}, Data: os.Getenv("MULTIPLAYER_DATA"),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))})
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	fmt.Println(l.Addr())
	go s.Serve(l)
	<-stop
	return s.Shutdown()
}

type tally struct {
	mu          sync.Mutex
	casts, acts []time.Duration
	sent, got   atomic.Int64 // messages
	sentB, gotB atomic.Int64 // bytes, WebSocket framing included
	castsSent   atomic.Int64 // while measuring
	refused     atomic.Int64
	faults      atomic.Int64
}

// frame is what a WebSocket adds to a message (from a browser it also carries a 4-byte mask).
func frame(n int, masked bool) int {
	size := 2
	if n > 125 {
		size = 4
	}
	if masked {
		size += 4
	}
	return n + size
}

var began = time.Now()

func run(rooms int, warmup, duration time.Duration) error {
	if warmup+duration >= room.RenewWithin {
		return fmt.Errorf("this program does not renew its tickets: measure for less than %s", room.RenewWithin)
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	data, err := os.MkdirTemp("", "loadtest")
	if err != nil {
		return err
	}
	defer os.RemoveAll(data)
	self, err := os.Executable()
	if err != nil {
		return err
	}
	child := exec.Command(self)
	child.Env = append(os.Environ(), "LOADTEST_SERVE=1", "MULTIPLAYER_DATA="+data, "MULTIPLAYER_TICKET_KEY="+base64.RawURLEncoding.EncodeToString(public))
	child.Stderr = os.Stderr
	out, err := child.StdoutPipe()
	if err != nil {
		return err
	}
	if err := child.Start(); err != nil {
		return err
	}
	defer child.Process.Kill()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		return errors.New("the service did not start")
	}
	addr := strings.TrimSpace(line)

	t := &tally{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var measuring atomic.Bool
	var senders, readers sync.WaitGroup
	var clients []*client.Client
	for r := range rooms {
		var id [16]byte
		binary.BigEndian.PutUint64(id[8:], uint64(r+1))
		for seat := range uint8(2) {
			// A different address each, as real players have, so that the limit by address holds.
			c, _, err := client.Dial(ctx, "ws://"+addr+"/v1", client.Options{Origin: origin, Forwarded: net.IPv4(10, byte(r>>8), byte(r), seat).String()})
			if err != nil {
				return fmt.Errorf("connecting: %w", err)
			}
			clients = append(clients, c)
			b, err := ticket.Sign(private, ticket.Claims{Room: id, Seat: seat, Seats: 2, Keep: 3600, Expires: uint32(time.Now().Unix() + 60), Game: "heliumhigh", Nickname: "Load"})
			if err != nil {
				return err
			}
			if err := c.Hello(ctx, [8]byte{1}, 0, b); err != nil {
				return err
			}
			if m, _, err := c.Next(ctx); err != nil || m.Type != protocol.Welcome {
				return fmt.Errorf("no welcome: %v %v", m.Reason, err)
			}
			p := &player{t: t, c: c, seat: seat, measuring: &measuring}
			readers.Go(func() { p.read(ctx) })
			// Rooms start out of step with each other, as they would be.
			offset := time.Duration(r*2+int(seat)) * skyEvery / time.Duration(rooms*2)
			senders.Go(func() { p.play(ctx, offset, warmup+duration) })
		}
	}

	time.Sleep(warmup)
	sent, got, sentB, gotB := t.sent.Load(), t.got.Load(), t.sentB.Load(), t.gotB.Load()
	cpu := cpuTime(child.Process.Pid)
	measuring.Store(true)
	start := time.Now()
	var peak int
	for time.Since(start) < duration {
		time.Sleep(min(time.Second, duration))
		peak = max(peak, memory(child.Process.Pid, "VmRSS:"))
	}
	measuring.Store(false)
	seconds := time.Since(start).Seconds()
	sent, got, sentB, gotB = t.sent.Load()-sent, t.got.Load()-got, t.sentB.Load()-sentB, t.gotB.Load()-gotB
	cpu = cpuTime(child.Process.Pid) - cpu
	high := max(peak, memory(child.Process.Pid, "VmHWM:"))

	var own server.Stats
	if response, err := http.Get("http://" + addr + "/stats"); err == nil {
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		json.Unmarshal(body, &own)
	}
	senders.Wait()
	child.Process.Signal(syscall.SIGTERM)
	stopping := time.Now()
	if err := child.Wait(); err != nil {
		return fmt.Errorf("the service: %w", err)
	}
	stopped := time.Since(stopping)
	cancel()
	for _, c := range clients {
		c.Close()
	}
	readers.Wait()

	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Printf("%d rooms, %d connections, measured for %.0f s, %d processors (shared with this program)\n", rooms, rooms*2, seconds, runtime.NumCPU())
	fmt.Printf("sent to the service:  %6.0f messages/s  %7.1f KB/s\n", float64(sent)/seconds, float64(sentB)/seconds/1000)
	fmt.Printf("sent by the service:  %6.0f messages/s  %7.1f KB/s\n", float64(got)/seconds, float64(gotB)/seconds/1000)
	report("casts, player to player", t.casts)
	report("actions, there and back", t.acts)
	fmt.Printf("the service's own delay, arrival to written: median %.2f ms, 99th %.2f ms, worst %.2f ms\n", own.Median, own.P99, own.Worst)
	// A cast or so a connection can cross the start or end of the measuring.
	fmt.Printf("casts sent %d, delivered %d; refused: %d; faults: %d\n", t.castsSent.Load(), len(t.casts), t.refused.Load(), t.faults.Load())
	fmt.Printf("the service's memory: %.1f MB at most; processor: %.0f%% of one; stopped in %s\n", float64(high)/1024, 100*cpu.Seconds()/seconds, stopped.Round(time.Millisecond))
	if t.faults.Load() > 0 {
		return errors.New("some connections failed")
	}
	return nil
}

func report(name string, d []time.Duration) {
	if len(d) == 0 {
		fmt.Printf("%s: none\n", name)
		return
	}
	slices.Sort(d)
	at := func(p float64) float64 {
		return float64(d[min(len(d)-1, int(p*float64(len(d))))].Microseconds()) / 1000
	}
	fmt.Printf("%s (%d): median %.2f ms, 95th %.2f ms, 99th %.2f ms, 99.9th %.2f ms\n", name, len(d), at(0.5), at(0.95), at(0.99), at(0.999))
}

type player struct {
	t         *tally
	c         *client.Client
	seat      uint8
	measuring *atomic.Bool
	mu        sync.Mutex // one writer at a time
	lastSeq   atomic.Uint64
}

func (p *player) send(ctx context.Context, m protocol.ClientMessage) {
	b := protocol.AppendClient(nil, m)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.c.SendRaw(ctx, b); err != nil {
		if ctx.Err() == nil {
			p.t.faults.Add(1)
		}
		return
	}
	p.t.sent.Add(1)
	p.t.sentB.Add(int64(frame(len(b), true)))
}

// stamped is game bytes of a length, starting with the time.
func stamped(n int) []byte {
	b := make([]byte, n)
	binary.BigEndian.PutUint64(b, uint64(time.Since(began)))
	return b
}

func (p *player) play(ctx context.Context, offset, length time.Duration) {
	time.Sleep(offset)
	every, size, to := skyEvery, skySize, uint8(protocol.Everyone)
	if p.seat == 1 {
		every, size = controlEvery, controlsSize
	}
	casts, acts, saves := time.NewTicker(every), time.NewTicker(actionEvery), time.NewTicker(saveEvery)
	defer casts.Stop()
	defer acts.Stop()
	defer saves.Stop()
	end := time.After(length - offset)
	id := uint64(0)
	for {
		select {
		case <-end:
			return
		case <-casts.C:
			if p.measuring.Load() {
				p.t.castsSent.Add(1)
			}
			p.send(ctx, protocol.ClientMessage{Type: protocol.Cast, To: to, Data: stamped(size - 1)})
		case <-acts.C:
			id++
			p.send(ctx, protocol.ClientMessage{Type: protocol.Act, ID: id, Data: stamped(actionSize - 2)})
		case <-saves.C:
			if p.seat == 0 {
				p.send(ctx, protocol.ClientMessage{Type: protocol.Save, Seq: p.lastSeq.Load(), Data: make([]byte, snapshotSize)})
			}
		}
	}
}

func (p *player) read(ctx context.Context) {
	for {
		m, b, err := p.c.Next(ctx)
		if err != nil {
			return
		}
		now := time.Since(began)
		p.t.got.Add(1)
		p.t.gotB.Add(int64(frame(len(b), false)))
		switch m.Type {
		case protocol.CastOut, protocol.ActOut:
			if m.Type == protocol.ActOut {
				p.lastSeq.Store(m.Seq)
				if m.From != p.seat {
					continue
				}
			}
			if !p.measuring.Load() || len(m.Data) < 8 {
				continue
			}
			took := now - time.Duration(binary.BigEndian.Uint64(m.Data))
			p.t.mu.Lock()
			if m.Type == protocol.CastOut {
				p.t.casts = append(p.t.casts, took)
			} else {
				p.t.acts = append(p.t.acts, took)
			}
			p.t.mu.Unlock()
		case protocol.ErrorReply:
			p.t.refused.Add(1)
		case protocol.Bye:
			if m.Reason != protocol.Restarting {
				p.t.faults.Add(1)
			}
		}
	}
}

// memory reads a figure in kB from /proc, or 0 where there is none.
func memory(pid int, field string) int {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(b)) {
		if rest, ok := strings.CutPrefix(line, field); ok {
			n, _ := strconv.Atoi(strings.Fields(rest)[0])
			return n
		}
	}
	return 0
}

// cpuTime is the processor time a process has used, on Linux.
func cpuTime(pid int) time.Duration {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0
	}
	s := string(b)
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(f) < 13 {
		return 0
	}
	user, _ := strconv.Atoi(f[11])
	system, _ := strconv.Atoi(f[12])
	return time.Duration(user+system) * time.Second / 100
}
