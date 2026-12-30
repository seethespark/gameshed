package server

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"gameshed/multiplayer/protocol"
	"gameshed/multiplayer/room"
)

// The most waiting for one player, casts apart (SPEC.md §8).
const (
	queueMessages = 64
	queueBytes    = 256 * 1024
)

type outgoing struct {
	data []byte
	buf  *buffer // set for a cast, to release once written
	at   time.Time
}

// conn is one WebSocket. Anything may queue for it without waiting; one goroutine writes.
type conn struct {
	s  *Server
	ws *websocket.Conn
	id room.Conn

	mu      sync.Mutex
	queue   [queueMessages]outgoing // a ring
	head, n int
	bytes   int
	casts   [protocol.MaxSeats]outgoing // the newest from each seat
	waiting int                         // how many casts
	turn    int
	closing bool // close once the queue is sent
	dead    bool // closed

	wake    chan struct{}
	stopped chan struct{} // closed once the connection is finished with
	once    sync.Once
	joined  atomic.Bool // its room will say goodbye to it
}

func (c *conn) signal() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// push queues a message that must arrive. A player too far behind is disconnected, and catches
// up by coming back.
func (c *conn) push(data []byte, at time.Time) {
	c.mu.Lock()
	switch {
	case c.closing || c.dead:
		c.mu.Unlock()
		return
	case c.n == queueMessages || c.bytes+len(data) > queueBytes:
		c.mu.Unlock()
		c.s.log.Warn("player too far behind, disconnected", "connection", c.id)
		c.kill()
		return
	}
	c.queue[(c.head+c.n)%queueMessages] = outgoing{data: data, at: at}
	c.n++
	c.bytes += len(data)
	c.mu.Unlock()
	c.signal()
}

// pushCast puts a cast in its sender's slot, replacing one not yet sent. It takes a reference
// to the buffer.
func (c *conn) pushCast(from uint8, data []byte, buf *buffer) {
	c.mu.Lock()
	if c.closing || c.dead {
		c.mu.Unlock()
		return
	}
	buf.refs.Add(1)
	old := c.casts[from].buf
	if old == nil {
		c.waiting++
	}
	c.casts[from] = outgoing{data: data, buf: buf, at: buf.at}
	c.mu.Unlock()
	old.release()
	c.signal()
}

// finish closes the connection once what is queued has gone.
func (c *conn) finish() {
	c.mu.Lock()
	c.closing = true
	c.mu.Unlock()
	c.signal()
}

// bye says why, then closes.
func (c *conn) bye(why protocol.Reason) {
	c.push(protocol.AppendBye(nil, why), time.Time{})
	c.finish()
}

// kill closes the socket at once, dropping anything queued.
func (c *conn) kill() {
	c.mu.Lock()
	c.dead = true
	c.mu.Unlock()
	c.once.Do(func() {
		close(c.stopped)
		// Not waited for: the caller may be a room, which never waits for a connection.
		go c.ws.CloseNow()
	})
}

// next takes the next message to write: the queue first, then a cast from each seat in turn.
func (c *conn) next() (out outgoing, closing, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n > 0 {
		out = c.queue[c.head]
		c.queue[c.head] = outgoing{}
		c.head = (c.head + 1) % queueMessages
		c.n--
		c.bytes -= len(out.data)
		return out, false, true
	}
	if c.closing {
		return out, true, false
	}
	if c.waiting > 0 {
		for i := range protocol.MaxSeats {
			seat := (c.turn + i) % protocol.MaxSeats
			if c.casts[seat].buf != nil {
				out, c.casts[seat] = c.casts[seat], outgoing{}
				c.waiting--
				c.turn = seat + 1
				return out, false, true
			}
		}
	}
	return out, false, false
}

func (c *conn) write() {
	defer c.drain()
	for {
		out, closing, ok := c.next()
		switch {
		case ok:
			// A context that can't be cancelled costs nothing; kill closes the socket instead.
			err := c.ws.Write(context.Background(), websocket.MessageBinary, out.data)
			if err == nil && !out.at.IsZero() {
				c.s.stats.delay(time.Since(out.at))
			}
			out.buf.release()
			if err != nil {
				c.kill()
				return
			}
		case closing:
			c.ws.Close(websocket.StatusNormalClosure, "")
			c.kill()
			return
		default:
			select {
			case <-c.wake:
			case <-c.stopped:
				return
			}
		}
	}
}

// drain releases the casts that will never be sent.
func (c *conn) drain() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dead = true
	for i := range c.casts {
		c.casts[i].buf.release()
		c.casts[i] = outgoing{}
	}
	c.waiting = 0
}

// ping closes a connection that has missed two replies in a row.
func (c *conn) ping(every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	missed := 0
	for {
		select {
		case <-c.stopped:
			return
		case <-ticker.C:
		}
		ctx, cancel := context.WithTimeout(context.Background(), every)
		err := c.ws.Ping(ctx)
		cancel()
		if err == nil {
			missed = 0
		} else if missed++; missed >= 2 {
			c.kill()
			return
		}
	}
}

var (
	errTooBig = errors.New("too big")
	errText   = errors.New("not binary")
)

// read reads one message into a pooled buffer. Only save and restore may be over 1 KB.
func (c *conn) read() (*buffer, error) {
	kind, r, err := c.ws.Reader(context.Background())
	if err != nil {
		return nil, err
	}
	if kind != websocket.MessageBinary {
		return nil, errText
	}
	b := getBuffer()
	space, n := b.small[:], 0
	for {
		if n == len(space) {
			if n > protocol.MaxSnapshot || protocol.Limit(space[0]) == protocol.MaxMessage {
				b.release()
				return nil, errTooBig
			}
			space = make([]byte, protocol.MaxSnapshot+1)
			copy(space, b.small[:])
		}
		k, err := r.Read(space[n:])
		n += k
		if err == io.EOF {
			break
		}
		if err != nil {
			b.release()
			return nil, err
		}
	}
	// A snapshot between 1 KB and the limit, or anything else.
	if n > 0 && n > protocol.Limit(space[0]) {
		b.release()
		return nil, errTooBig
	}
	b.msg, b.at = space[:n], time.Now()
	return b, nil
}
