package limit

import (
	"context"
	"strconv"
	"sync"
	"time"
)

// Mem counts in memory, for tests.
type Mem struct {
	mu   sync.Mutex
	seen map[[32]byte]count
}

type count struct {
	n    int
	ends time.Time
}

func (m *Mem) Hit(_ context.Context, b [32]byte, window time.Duration, now time.Time) (int, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil {
		m.seen = map[[32]byte]count{}
	}
	c := m.seen[b]
	if !now.Before(c.ends) {
		c = count{ends: now.Add(window)}
	}
	c.n++
	m.seen[b] = c
	return c.n, c.ends, nil
}

func (m *Mem) Forget(_ context.Context, b [32]byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.seen, b)
	return nil
}

func minutes(d time.Duration) string { return strconv.Itoa(max(1, int((d+time.Minute-1)/time.Minute))) }
