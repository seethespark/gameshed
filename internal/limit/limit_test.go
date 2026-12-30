package limit_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gameshed/internal/code"
	"gameshed/internal/limit"
	"gameshed/internal/pgtest"
)

func TestMem(t *testing.T) { suite(t, &limit.Mem{}) }
func TestPG(t *testing.T)  { suite(t, limit.PG{Pool: pgtest.New(t).Pool}) }

func suite(t *testing.T, c limit.Counter) {
	ctx, now := context.Background(), time.Now().UTC().Truncate(time.Millisecond)
	l := &limit.Limiter{Counter: c, Key: []byte("k"), Now: func() time.Time { return now }}
	r := limit.Rule{Name: "sign_in", Max: 3, Window: 15 * time.Minute}
	for i := range 3 {
		if err := l.Allow(ctx, r, "a"); err != nil {
			t.Fatalf("try %d: %v", i+1, err)
		}
	}
	now = now.Add(5 * time.Minute)
	err := l.Allow(ctx, r, "a")
	var ce *code.Error
	if !errors.Is(err, limit.ErrTooMany) || !errors.As(err, &ce) || ce.Params["minutes"] != "10" {
		t.Errorf("the fourth try = %v", err)
	}
	if err := l.Allow(ctx, r, "b"); err != nil {
		t.Errorf("somebody else = %v", err)
	}
	if err := l.Allow(ctx, limit.Rule{Name: "other", Max: 1, Window: time.Hour}, "a"); err != nil {
		t.Errorf("another rule = %v", err)
	}
	if err := l.Forget(ctx, r, "a"); err != nil {
		t.Fatal(err)
	}
	if err := l.Allow(ctx, r, "a"); err != nil {
		t.Errorf("after Forget = %v", err)
	}
	for range 5 {
		l.Allow(ctx, r, "a")
	}
	now = now.Add(15 * time.Minute)
	if err := l.Allow(ctx, r, "a"); err != nil {
		t.Errorf("a new window = %v", err)
	}

	// Many at once: exactly Max get through.
	var through atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Allow(ctx, r, "crowd") == nil {
				through.Add(1)
			}
		}()
	}
	wg.Wait()
	if through.Load() != 3 {
		t.Errorf("%d of 20 got through together, want 3", through.Load())
	}
}
