//go:build !race

// The race detector makes sync.Pool drop things at random, so allocations are counted without it.
// make test runs this file on its own.

package server

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"gameshed/multiplayer/protocol"
)

// raw is a WebSocket client that allocates nothing, so that what is counted is the service's.
type raw struct {
	conn  net.Conn
	r     *bufio.Reader
	frame [4096]byte
}

func dialRaw(t *testing.T, w *world) *raw {
	conn, err := net.Dial("tcp", w.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	io.WriteString(conn, "GET /v1 HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\n"+
		"Sec-WebSocket-Key: "+base64.StdEncoding.EncodeToString([]byte("any 16 bytes, ok"))+"\r\nOrigin: "+origin+"\r\nX-Forwarded-For: "+newAddress()+"\r\n\r\n")
	c := &raw{conn: conn, r: bufio.NewReader(conn)}
	response, err := http.ReadResponse(c.r, nil)
	if err != nil || response.StatusCode != 101 {
		t.Fatal(err, response)
	}
	return c
}

// message frames a binary message with a mask of zeros, which leaves the bytes as they are.
func message(payload []byte) []byte {
	b := []byte{0x82}
	if len(payload) < 126 {
		b = append(b, 0x80|byte(len(payload)))
	} else {
		b = binary.BigEndian.AppendUint16(append(b, 0x80|126), uint16(len(payload)))
	}
	return append(append(b, 0, 0, 0, 0), payload...)
}

// next reads one message and returns its first byte.
func (c *raw) next() byte {
	if _, err := io.ReadFull(c.r, c.frame[:2]); err != nil {
		panic(err)
	}
	n := int(c.frame[1])
	if n == 126 {
		io.ReadFull(c.r, c.frame[:2])
		n = int(binary.BigEndian.Uint16(c.frame[:2]))
	}
	if _, err := io.ReadFull(c.r, c.frame[:n]); err != nil {
		panic(err)
	}
	return c.frame[0]
}

func TestACastAllocatesNearlyNothing(t *testing.T) {
	w := start(t)
	join := func(seat uint8) *raw {
		c := dialRaw(t, w)
		hello := protocol.AppendClient(nil, protocol.ClientMessage{Type: protocol.Hello, Build: testBuild, Data: sign(w.claims(1, seat))})
		c.conn.Write(message(hello))
		c.conn.SetReadDeadline(time.Now().Add(time.Minute))
		return c
	}
	a := join(0)
	a.next() // welcome
	b := join(1)
	b.next()
	c := join(2)
	c.next()
	a.next() // two changes of players
	a.next()
	b.next()

	for _, size := range []int{16, 512, 1024} {
		cast := make([]byte, size)
		cast[0] = protocol.Header(protocol.Cast, protocol.Everyone)
		frame := message(cast)
		send := func() {
			w.clock.Advance(100 * time.Millisecond) // enough for the rate limit, and well within a ticket's 15 minutes
			a.conn.Write(frame)
			for _, to := range []*raw{b, c} {
				if first := to.next(); first>>4 != protocol.CastOut {
					panic(fmt.Sprintf("%d bytes: not a cast: % x", size, to.frame[:8]))
				}
			}
		}
		for range 100 {
			send()
		}

		got := testing.AllocsPerRun(200, send)
		t.Logf("%d bytes to 2 players: %v allocations a cast, in the whole process", size, got)
		if got >= 1 {
			t.Errorf("%d bytes: %v allocations a cast", size, got)
		}
	}
}
