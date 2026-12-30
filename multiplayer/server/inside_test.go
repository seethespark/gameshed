package server

import (
	"sync"
	"testing"
	"time"

	"gameshed/multiplayer/protocol"
)

// A room can end just as somebody joins it. They get a new one, never silence.
func TestJoiningARoomAsItEnds(t *testing.T) {
	w := start(t)
	var both sync.WaitGroup
	for seat := range uint8(4) {
		both.Go(func() {
			for range 25 {
				p := w.hello(w.claims(1, seat), 0)
				for {
					m, ok := <-p.in
					if !ok {
						t.Error("closed without a welcome")
						return
					}
					if m.Type == protocol.Welcome {
						break
					}
					if m.Type == protocol.Bye {
						// Its own seat left last time, and the room has not ended since.
						if m.Reason != protocol.Left {
							t.Error(m.Reason)
						}
						break
					}
				}
				p.c.Send(ctx(), protocol.ClientMessage{Type: protocol.Leave})
				p.closed()
			}
		})
	}
	both.Wait()
}

func TestDelayBuckets(t *testing.T) {
	var s stats
	for d := time.Microsecond; d < time.Minute; d += d/7 + time.Microsecond {
		i := bucketOf(d)
		if top := bucketTop(i); d > top || (i > 0 && d <= bucketTop(i-1)) {
			t.Fatalf("%s is in bucket %d, which holds up to %s", d, i, top)
		}
	}
	for range 99 {
		s.delay(time.Millisecond)
	}
	s.delay(time.Second)
	if p := s.percentile(0.99); p < time.Millisecond || p > 2*time.Millisecond {
		t.Fatal(p)
	}
	if p := s.percentile(0.999); p < time.Second {
		t.Fatal(p)
	}
}
