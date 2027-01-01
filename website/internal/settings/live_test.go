package settings_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/settings"
	"gameshed/internal/settings/mem"
)

var bg = context.Background()

// flaky is a store that can be told to break.
type flaky struct {
	settings.Store
	broken bool
	reads  int
}

func (f *flaky) Settings(ctx context.Context) ([]settings.Row, error) {
	f.reads++
	if f.broken {
		return nil, errors.New("the database is unreachable")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f.Store.Settings(ctx)
}

var liveKey = bytes.Repeat([]byte{3}, settings.EncryptionKeyBytes)

// cipherOf is the cipher live uses.
func cipherOf(t *testing.T) *settings.Cipher {
	t.Helper()
	c, err := settings.NewCipher(liveKey)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func live(t *testing.T) (*settings.Live, *flaky, *time.Time) {
	t.Helper()
	c := cipherOf(t)
	st, now := &flaky{Store: mem.New()}, time.Now()
	return settings.NewLive(registry(), st, c, func() time.Time { return now }), st, &now
}

func TestReconcileIsIdempotent(t *testing.T) {
	l, _, _ := live(t)
	if n, err := l.Reconcile(bg); err != nil || n != len(registry().Declared()) {
		t.Fatalf("first reconcile added %d, %v", n, err)
	}
	if _, err := l.Set(bg, kSweep, "5m"); err != nil {
		t.Fatal(err)
	}
	if n, err := l.Reconcile(bg); err != nil || n != 0 {
		t.Fatalf("second reconcile added %d, %v: a default would overwrite on every start", n, err)
	}
	if s, err := l.Snapshot(bg); err != nil || s.String(kSweep) != "5m" {
		t.Errorf("after a second reconcile: %q, %v", s.String(kSweep), err)
	}
}

func TestSnapshotIsReadOnceAMinute(t *testing.T) {
	l, st, now := live(t)
	for range 3 {
		l.Snapshot(bg)
	}
	if st.reads != 1 {
		t.Errorf("%d reads in the first minute, want 1", st.reads)
	}
	*now = now.Add(settings.RefreshInterval)
	if l.Snapshot(bg); st.reads != 2 {
		t.Errorf("%d reads after a minute, want 2", st.reads)
	}
}

func TestAFailedReadIsReportedAndRetried(t *testing.T) {
	l, st, now := live(t)
	l.Reconcile(bg)
	l.Set(bg, kSweep, "5m")
	st.broken = true
	*now = now.Add(settings.RefreshInterval)
	if s, err := l.Snapshot(bg); err == nil || s.String(kSweep) != "5m" {
		t.Errorf("while broken: %q, %v; want the last good value and an error", s.String(kSweep), err)
	}
	st.broken = false
	if _, err := l.Snapshot(bg); err == nil {
		t.Error("the error was forgotten before a new read succeeded")
	}
	*now = now.Add(settings.RetryInterval)
	if _, err := l.Snapshot(bg); err != nil {
		t.Errorf("after recovery: %v", err)
	}
}

// A visitor who leaves mid-request must not turn the settings off for everyone else.
func TestACancelledRequestDoesNotFailTheRead(t *testing.T) {
	l, _, _ := live(t)
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if _, err := l.Snapshot(ctx); err != nil {
		t.Error(err)
	}
}

func TestAValueUnderAnotherKeyIsAnError(t *testing.T) {
	l, st, _ := live(t)
	other, _ := settings.NewCipher(make([]byte, settings.EncryptionKeyBytes))
	sealed, _ := other.Encrypt("5m")
	st.InsertSetting(bg, settings.Row{Key: kSweep, Value: sealed})
	if _, err := l.Snapshot(bg); !errors.Is(err, settings.ErrUndecryptable) {
		t.Errorf("err = %v", err)
	}
}

func TestSetRefusesWhatItMust(t *testing.T) {
	l, _, _ := live(t)
	l.Reconcile(bg)
	if _, err := l.Set(bg, "nonsense", "x"); !errors.Is(err, settings.ErrUnknownKey) {
		t.Errorf("an unknown key = %v", err)
	}
	if _, err := l.Set(bg, kSweep, "soon"); !errors.Is(err, settings.ErrNotDuration) {
		t.Errorf("a bad value = %v", err)
	}
	if _, err := l.Set(bg, kProvider, "real"); !errors.Is(err, settings.ErrIncoherent) {
		t.Errorf("an incoherent value = %v", err)
	}
	if s, _ := l.Snapshot(bg); s.String(kProvider) != "" {
		t.Error("a refused write was kept")
	}
	if ps, err := l.Set(bg, kFrom, "a@example.com"); err != nil || len(ps) != 1 {
		t.Errorf("a half-finished pair = %v, %v; want it saved with a warning", ps, err)
	}
}

func TestEnding(t *testing.T) {
	for value, want := range map[string]string{
		"": "", "true": "", "0123456789": "", "0123456789a": "789a", "a long name with £é": "h £é",
	} {
		if got := settings.Ending(value); got != want {
			t.Errorf("Ending(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestTheEndingIsStoredWithTheValue(t *testing.T) {
	l, st, _ := live(t)
	l.Reconcile(bg)
	ending := func() string {
		rows, _ := st.Settings(bg)
		for _, r := range rows {
			if r.Key == kToken {
				return r.Ending
			}
		}
		return "no row"
	}
	l.Set(bg, kToken, "a-token-ending-7d2e")
	if got := ending(); got != "7d2e" {
		t.Errorf("ending = %q", got)
	}
	// A shorter value must not keep the last one's ending.
	l.Set(bg, kToken, "short")
	if got := ending(); got != "" {
		t.Errorf("after a short value, ending = %q", got)
	}
}
