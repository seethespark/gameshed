package collect_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"gameshed/internal/collect"
	"gameshed/internal/settings"
	"gameshed/internal/settings/mem"
)

type flaky struct {
	settings.Store
	broken bool
}

func (f *flaky) Settings(ctx context.Context) ([]settings.Row, error) {
	if f.broken {
		return nil, errors.New("unreachable")
	}
	return f.Store.Settings(ctx)
}

// Only one path leads to yes. Everything else, one step at a time, is a no.
func TestAllowed(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	c, _ := settings.NewCipher(make([]byte, settings.EncryptionKeyBytes))
	st := &flaky{Store: mem.New()}
	live := settings.NewLive(settings.NewRegistry().Declare(collect.Declaration), st, c, func() time.Time { return now })
	var notReady error = errors.New("migrations pending")
	g := collect.NewGate(live, func(context.Context) error { return notReady })
	want := func(what string, yes bool) {
		t.Helper()
		if got := g.Allowed(ctx); got != yes {
			t.Errorf("%s: allowed = %v, want %v", what, got, yes)
		}
	}

	if (*collect.Gate)(nil).Allowed(ctx) {
		t.Error("allowed with no database")
	}
	want("no row", false)
	if _, err := live.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	now = now.Add(settings.RefreshInterval)
	want("the default", false)
	if _, err := live.Set(ctx, collect.Key, "true"); err != nil {
		t.Fatal(err)
	}
	want("on, but the database isn't ready", false)
	notReady = nil
	want("on and ready", true)

	st.broken = true
	want("on, and read within the minute", true)
	now = now.Add(settings.RefreshInterval)
	want("the database went away", false)
	st.broken = false
	now = now.Add(settings.RetryInterval)
	want("it came back", true)

	if _, err := live.Set(ctx, collect.Key, "false"); err != nil {
		t.Fatal(err)
	}
	want("turned off", false)
	if _, err := live.Set(ctx, collect.Key, ""); err != nil {
		t.Fatal(err)
	}
	want("blank", false)

	other, _ := settings.NewCipher(append(make([]byte, 31), 1))
	sealed, _ := other.Encrypt("true")
	st.SetSetting(ctx, collect.Key, sealed, "")
	now = now.Add(settings.RefreshInterval)
	want("sealed with another key", false)
}

// The server counts its own errors, and asks the gate whether it may. So the gate must not be holding
// anything when it logs one, or the question would wait on itself for ever.
func TestAskingAgainWhileItLogsDoesNotHang(t *testing.T) {
	ctx := context.Background()
	c, _ := settings.NewCipher(make([]byte, settings.EncryptionKeyBytes))
	live := settings.NewLive(settings.NewRegistry().Declare(collect.Declaration), mem.New(), c, time.Now)
	if _, err := live.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := live.Set(ctx, collect.Key, "true"); err != nil {
		t.Fatal(err)
	}
	g := collect.NewGate(live, func(context.Context) error { return errors.New("migrations pending") })
	old := slog.Default()
	defer slog.SetDefault(old)
	asked := false
	slog.SetDefault(slog.New(onRecord(func() {
		if !asked {
			asked = true
			g.Allowed(ctx)
		}
	})))
	done := make(chan bool)
	go func() { done <- g.Allowed(ctx) }()
	select {
	case yes := <-done:
		if yes || !asked {
			t.Errorf("allowed = %v, asked again = %v", yes, asked)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it hung")
	}
}

type onRecord func()

func (onRecord) Enabled(context.Context, slog.Level) bool    { return true }
func (f onRecord) Handle(context.Context, slog.Record) error { f(); return nil }
func (f onRecord) WithAttrs([]slog.Attr) slog.Handler        { return f }
func (f onRecord) WithGroup(string) slog.Handler             { return f }
