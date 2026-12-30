// Package server is the sockets, goroutines and disk around the rooms (SPEC.md §7).
package server

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/room"
	"gameshed/multiplayer/store"
	"gameshed/multiplayer/ticket"
)

// The limits of SPEC.md §8 that are not a room's or an address's.
const (
	HelloWithin = 5 * time.Second
	PingEvery   = 15 * time.Second
	MaxRooms    = 1000
	MaxConns    = 10000
)

// Config is what a server is made from. Zero values take the spec's.
type Config struct {
	Key     ed25519.PublicKey
	Origins []string // such as https://gameshed.fun
	Data    string   // folder for room files
	Log     *slog.Logger

	// For tests.
	Clock      Clock
	PingEvery  time.Duration
	MaxRooms   int
	MaxConns   int
	SendBuffer int // each socket's, so that a test's slow player is felt quickly
}

// Server is the multiplayer service.
type Server struct {
	config Config
	log    *slog.Logger
	clock  Clock
	store  *store.Store
	http   *http.Server

	mu       sync.Mutex
	rooms    map[[16]byte]*actor
	conns    map[*conn]struct{}
	closing  bool
	stopping chan struct{} // closed to stop every room
	handlers sync.WaitGroup
	actors   sync.WaitGroup

	nextConn  atomic.Uint64
	addresses addresses
	stats     stats
}

type socketKey struct{}

// New loads the rooms on disk. The server is ready for Serve once it returns.
func New(config Config) (*Server, error) {
	if len(config.Key) != ed25519.PublicKeySize {
		return nil, errors.New("a ticket key is required")
	}
	if len(config.Origins) == 0 {
		return nil, errors.New("at least one origin is required")
	}
	if config.Log == nil {
		config.Log = slog.Default()
	}
	if config.Clock == nil {
		config.Clock = realClock{}
	}
	if config.PingEvery == 0 {
		config.PingEvery = PingEvery
	}
	if config.MaxRooms == 0 {
		config.MaxRooms = MaxRooms
	}
	if config.MaxConns == 0 {
		config.MaxConns = MaxConns
	}
	s := &Server{
		config: config, log: config.Log, clock: config.Clock,
		rooms: map[[16]byte]*actor{}, conns: map[*conn]struct{}{}, stopping: make(chan struct{}),
	}
	s.addresses.all = map[netipAddr]*address{}
	st, err := store.Open(config.Data, config.Log)
	if err != nil {
		return nil, err
	}
	s.store = st
	var loaded []*room.Room
	crashed, err := st.Load(func(rec room.Record, crashed bool) error {
		r, err := room.Load(rec, crashed, s.clock.Now())
		if err == nil {
			loaded = append(loaded, r)
		}
		return err
	})
	if err != nil {
		st.Close()
		return nil, err
	}
	for _, r := range loaded {
		s.start(r)
	}
	s.log.Info("rooms loaded", "rooms", len(loaded), "after_crash", crashed && len(loaded) > 0)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1", s.socket)
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /stats", s.statsPage)
	s.http = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: HelloWithin,
		IdleTimeout:       time.Minute,
		MaxHeaderBytes:    8 * 1024,
		// The library's own messages can carry addresses, so none of their text is kept.
		ErrorLog: slogDiscarding(s.log),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, socketKey{}, c)
		},
	}
	go s.stats.measure(s.stopping)
	return s, nil
}

// start runs a room. The caller holds no lock, or is New.
func (s *Server) start(r *room.Room) *actor {
	a := s.newActor(r)
	s.rooms[r.ID()] = a
	s.actors.Go(a.run)
	return a
}

func (s *Server) remove(a *actor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rooms[a.room.ID()] == a {
		delete(s.rooms, a.room.ID())
	}
}

// Serve answers on a listener until Shutdown.
func (s *Server) Serve(l net.Listener) error {
	if err := s.http.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown is the planned restart: stop taking connections, say goodbye, write every room and
// mark the files complete.
func (s *Server) Shutdown() error {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return nil
	}
	s.closing = true
	s.mu.Unlock()
	s.http.Close() // the listener; sockets already open are not its to close
	close(s.stopping)
	s.actors.Wait()

	// Give the goodbyes a moment to go.
	gone := make(chan struct{})
	go func() {
		s.mu.Lock()
		for c := range s.conns {
			if !c.joined.Load() {
				c.bye(protocol.Restarting)
			}
		}
		s.mu.Unlock()
		s.handlers.Wait()
		close(gone)
	}()
	select {
	case <-gone:
	case <-time.After(2 * time.Second):
		s.mu.Lock()
		for c := range s.conns {
			c.kill()
		}
		s.mu.Unlock()
	}

	if err := s.store.Close(); err != nil {
		return err
	}
	return s.store.MarkClean()
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	w.Write([]byte("ok\n"))
}

// Stats is the figures as they stand.
func (s *Server) Stats() Stats {
	s.mu.Lock()
	rooms := len(s.rooms)
	s.mu.Unlock()
	out := Stats{
		Rooms: rooms, Connections: s.addresses.count(), Messages: s.stats.perSecond.Load(),
		Median: milliseconds(s.stats.percentile(0.5)), P99: milliseconds(s.stats.percentile(0.99)),
		Worst: milliseconds(time.Duration(s.stats.worst.Load())),
	}
	if last := s.store.LastSave(); !last.IsZero() {
		out.LastSave = &last
	}
	return out
}

func (s *Server) statsPage(w http.ResponseWriter, r *http.Request) {
	// Caddy doesn't forward this. Should it ever, what comes through a proxy is refused.
	if r.Header.Get("X-Forwarded-For") != "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.Stats())
}

func (s *Server) ourOrigin(origin string) bool {
	for _, o := range s.config.Origins {
		if strings.EqualFold(origin, o) {
			return true
		}
	}
	return false
}

func (s *Server) socket(w http.ResponseWriter, r *http.Request) {
	if !s.ourOrigin(r.Header.Get("Origin")) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	from := clientOf(r)
	if !s.addresses.open(from, s.clock.Now(), s.config.MaxConns) {
		http.Error(w, "too many", http.StatusTooManyRequests)
		return
	}
	defer s.addresses.close(from)

	if tcp, ok := r.Context().Value(socketKey{}).(*net.TCPConn); ok && s.config.SendBuffer > 0 {
		tcp.SetWriteBuffer(s.config.SendBuffer)
	}
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		http.Error(w, "restarting", http.StatusServiceUnavailable)
		return
	}
	s.handlers.Add(1)
	s.mu.Unlock()
	defer s.handlers.Done()

	// The origin is checked above, more strictly than Accept would.
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	ws.SetReadLimit(-1) // read bounds each message itself, and says why
	c := &conn{s: s, ws: ws, id: room.Conn(s.nextConn.Add(1)), wake: make(chan struct{}, 1), stopped: make(chan struct{})}
	s.mu.Lock()
	s.conns[c] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.conns, c)
		s.mu.Unlock()
	}()

	written := make(chan struct{})
	go func() {
		defer close(written)
		c.write()
	}()
	go c.ping(s.config.PingEvery)

	s.converse(c, from)

	c.mu.Lock()
	closing := c.closing
	c.mu.Unlock()
	if !closing {
		c.kill()
	}
	<-written
	c.kill()
}

// converse reads from a connection until it ends.
func (s *Server) converse(c *conn, from netipAddr) {
	hello := s.clock.NewTimer(c.kill)
	hello.At(s.clock.Now().Add(HelloWithin))
	defer hello.Stop()

	var a *actor
	var renewals float64 // each costs a signature check, so they are limited before it
	var renewedAt time.Time
	defer func() {
		if a != nil {
			select {
			case a.inbox <- event{kind: evDrop, c: c}:
			case <-a.done:
			}
		}
	}()

	for {
		b, err := c.read()
		if err != nil {
			switch {
			case errors.Is(err, errTooBig):
				c.bye(protocol.TooBig)
			case errors.Is(err, errText):
				c.bye(protocol.Malformed)
			}
			return
		}
		s.stats.messages.Add(1)
		m, err := protocol.DecodeClient(b.msg)
		if errors.Is(err, protocol.ErrUnknown) {
			b.release()
			continue
		}
		if errors.Is(err, protocol.ErrTooBig) {
			c.bye(protocol.TooBig)
			b.release()
			return
		}
		if err != nil || (a == nil) != (m.Type == protocol.Hello) {
			c.bye(protocol.Malformed)
			b.release()
			return
		}
		e := event{kind: evMessage, c: c, m: m, buf: b}
		switch m.Type {
		case protocol.Hello:
			hello.Stop()
			claims, err := s.verify(m.Data, from)
			m.Data = nil
			b.release()
			if err != nil {
				c.bye(reasonFor(err))
				return
			}
			if a = s.join(c, event{kind: evJoin, c: c, m: m, claim: &claims}); a == nil {
				return
			}
			c.joined.Store(true)
			continue
		case protocol.Renew:
			now := s.clock.Now()
			renewals = max(0, renewals-now.Sub(renewedAt).Seconds()*20)
			renewedAt = now
			if renewals > 39 {
				b.release()
				continue
			}
			renewals++
			claims, err := s.verify(m.Data, from)
			b.release()
			e = event{kind: evRenew, c: c, claim: &claims, err: err}
		}
		select {
		case a.inbox <- e:
		case <-a.done:
			e.buf.release()
			return
		}
	}
}

func (s *Server) verify(b []byte, from netipAddr) (ticket.Claims, error) {
	now := s.clock.Now()
	claims, err := ticket.Verify(s.config.Key, b, now)
	if err != nil {
		s.addresses.refused(from, now)
		s.log.Info("ticket refused", "why", reasonFor(err).String())
	}
	return claims, err
}

func reasonFor(err error) protocol.Reason {
	if errors.Is(err, ticket.ErrExpired) {
		return protocol.ExpiredTicket
	}
	return protocol.BadTicket
}

// join finds or makes the ticket's room and waits until it has heard. A room can end as it is
// being joined, and then a new one is made.
func (s *Server) join(c *conn, e event) *actor {
	for {
		s.mu.Lock()
		if s.closing {
			s.mu.Unlock()
			c.bye(protocol.Restarting)
			return nil
		}
		a := s.rooms[e.claim.Room]
		if a == nil {
			if len(s.rooms) >= s.config.MaxRooms {
				s.mu.Unlock()
				c.bye(protocol.Busy)
				return nil
			}
			a = s.start(room.New(*e.claim))
			s.log.Info("room made", "room", a.name)
		}
		s.mu.Unlock()

		e.ack = make(chan struct{})
		select {
		case a.inbox <- e:
		case <-a.done:
			continue
		}
		select {
		case <-e.ack:
			return a
		case <-a.done:
		}
		select {
		case <-e.ack:
			return a
		default:
		}
	}
}
