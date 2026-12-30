package server

import (
	"math/bits"
	"sync/atomic"
	"time"
)

// stats counts without locks or allocations. Delay is from a message arriving to its being
// written, in buckets a quarter of a doubling wide.
type stats struct {
	messages  atomic.Uint64
	perSecond atomic.Uint64
	buckets   [128]atomic.Uint64
	worst     atomic.Int64
}

func bucketOf(d time.Duration) int {
	us := uint64((max(d, 0) + time.Microsecond - 1) / time.Microsecond) // rounded up, so that a bucket never understates
	if us < 4 {
		return int(us)
	}
	n := bits.Len64(us)
	return min((n-2)*4+int(us>>(n-3))&3, 127)
}

// bucketTop is the largest delay a bucket holds.
func bucketTop(i int) time.Duration {
	if i < 4 {
		return time.Duration(i) * time.Microsecond
	}
	n := i/4 + 2
	return time.Duration(uint64(5+i%4)<<(n-3)-1) * time.Microsecond
}

func (s *stats) delay(d time.Duration) {
	s.buckets[bucketOf(d)].Add(1)
	for {
		w := s.worst.Load()
		if int64(d) <= w || s.worst.CompareAndSwap(w, int64(d)) {
			return
		}
	}
}

// percentile is an upper bound on the delay of that share of messages sent.
func (s *stats) percentile(p float64) time.Duration {
	var counts [128]uint64
	total := uint64(0)
	for i := range counts {
		counts[i] = s.buckets[i].Load()
		total += counts[i]
	}
	seen := uint64(0)
	for i, n := range counts {
		seen += n
		if n > 0 && float64(seen) >= p*float64(total) {
			return bucketTop(i)
		}
	}
	return 0
}

// measure works out messages a second, every 10 seconds.
func (s *stats) measure(stop <-chan struct{}) {
	const every = 10
	ticker := time.NewTicker(every * time.Second)
	defer ticker.Stop()
	last := uint64(0)
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			n := s.messages.Load()
			s.perSecond.Store((n - last) / every)
			last = n
		}
	}
}

// Stats is what GET /stats answers. Delays are in milliseconds.
type Stats struct {
	Rooms       int        `json:"rooms"`
	Connections int        `json:"connections"`
	Messages    uint64     `json:"messages_a_second"`
	Median      float64    `json:"delay_median_ms"`
	P99         float64    `json:"delay_99th_ms"`
	Worst       float64    `json:"delay_worst_ms"`
	LastSave    *time.Time `json:"last_save"`
}

func milliseconds(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
