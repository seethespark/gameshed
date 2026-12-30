package server

import (
	"sync"
	"sync/atomic"
	"time"

	"gameshed/multiplayer/protocol"
)

// buffer holds one message as it arrived. A cast is sent on from the same bytes to every
// receiver, so the buffer is counted and goes back to the pool when the last has finished.
type buffer struct {
	refs  atomic.Int32
	small [protocol.MaxMessage + 1]byte // one more, to see that a message is too long
	msg   []byte
	at    time.Time // when it arrived, for the delay figures
}

var buffers = sync.Pool{New: func() any { return new(buffer) }}

func getBuffer() *buffer {
	b := buffers.Get().(*buffer)
	b.refs.Store(1)
	return b
}

func (b *buffer) release() {
	if b != nil && b.refs.Add(-1) == 0 {
		b.msg = nil // a snapshot's larger slice is not kept
		buffers.Put(b)
	}
}
