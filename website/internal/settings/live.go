package settings

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"gameshed/internal/code"
)

const (
	// RefreshInterval bounds how stale a setting can be.
	RefreshInterval = time.Minute
	// RetryInterval is how soon to try again after a failed read.
	RetryInterval = 10 * time.Second
	readTimeout   = 2 * time.Second
)

// ErrMisplaced is a stored value that belongs to another setting: it has been moved in the
// database. It carries "key", where it is, and "from", whose it is.
var ErrMisplaced = code.New("settings.misplaced")

// Bound is the context a setting's value is encrypted for, so that it opens under its own name
// and no other (EncryptFor).
func Bound(key string) string { return "setting " + key }

// ErrIncoherent is a write a rule refuses. It carries "key" and "problem", the problem's code.
var ErrIncoherent = code.New("settings.incoherent")

// Live is the configuration in use. It is re-read when somebody asks and the copy is over a
// minute old, with no background timer, because a Vercel function can be paused between requests.
type Live struct {
	reg    *Registry
	store  Store
	cipher *Cipher
	now    func() time.Time

	mu   sync.Mutex
	snap Snapshot
	err  error
	next time.Time
}

func NewLive(reg *Registry, store Store, cipher *Cipher, now func() time.Time) *Live {
	return &Live{reg: reg, store: store, cipher: cipher, now: now, snap: reg.Snapshot(nil)}
}

// Registry is what may be set.
func (l *Live) Registry() *Registry { return l.reg }

// Snapshot returns the configuration, read within the last minute. On an error it returns the
// last good configuration, or the defaults, with the error: the caller decides whether a
// possibly stale answer will do. For anything about collecting information, it won't.
func (l *Live) Snapshot(ctx context.Context) (Snapshot, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.now().Before(l.next) {
		l.refresh(ctx)
	}
	return l.snap, l.err
}

func (l *Live) refresh(ctx context.Context) {
	// Not the visitor's own deadline: one who leaves mustn't make the read fail for everyone.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readTimeout)
	defer cancel()
	rows, err := l.read(ctx)
	if l.err = err; err != nil {
		slog.Warn("settings could not be read", "err", err)
		l.next = l.now().Add(RetryInterval)
		return
	}
	l.snap, l.next = l.reg.Snapshot(rows), l.now().Add(RefreshInterval)
}

// Reconcile stores the declared keys that aren't stored yet, at their defaults, and reports how
// many. It never changes a stored value, so it is safe on every deployment.
func (l *Live) Reconcile(ctx context.Context) (int, error) {
	rows, err := l.store.Settings(ctx)
	if err != nil {
		return 0, err
	}
	stored := make([]State, len(rows))
	for i, r := range rows {
		stored[i] = State{Key: r.Key}
	}
	missing := l.reg.Reconcile(stored)
	for _, m := range missing {
		sealed, err := l.cipher.EncryptFor(Bound(m.Key), m.Value)
		if err != nil {
			return 0, err
		}
		d, _ := l.reg.Lookup(m.Key)
		if err := l.store.InsertSetting(ctx, Row{Key: m.Key, Value: sealed, Ending: Ending(m.Value), Secret: d.Sensitive}); err != nil {
			return 0, err
		}
	}
	return len(missing), nil
}

// Set checks and writes one value. It returns the problems the new configuration still has. A
// refused write changes nothing.
func (l *Live) Set(ctx context.Context, key, value string) ([]Problem, error) {
	d, ok := l.reg.Lookup(key)
	if !ok {
		return nil, ErrUnknownKey.With("key", key)
	}
	if err := ParseValue(d, value); err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.refresh(ctx); l.err != nil {
		return nil, l.err
	}
	next := l.snap.With(key, value)
	problems := l.reg.Validate(ctx, l.snap, next)
	if p, fatal := FirstFatal(problems); fatal {
		return problems, ErrIncoherent.With("key", p.Key).With("problem", p.Err.Code)
	}
	sealed, err := l.cipher.EncryptFor(Bound(key), value)
	if err != nil {
		return nil, err
	}
	if err := l.store.SetSetting(ctx, key, sealed, Ending(value)); err != nil {
		return nil, err
	}
	l.snap = next
	return problems, nil
}

// Bind resaves each declared setting still in the older, unbound form, bound to its name, and
// returns how many. It is all or none: one that can't be read stops it with nothing changed. It
// can be run again at any time. Whatever a row holds now is what is bound to it, so it can't
// undo a swap made before.
func (l *Live) Bind(ctx context.Context) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.store.Rewrite(ctx, func(r Row) ([]byte, error) {
		if _, declared := l.reg.Lookup(r.Key); !declared {
			return nil, nil
		}
		if _, err := l.cipher.DecryptFor(Bound(r.Key), r.Value); err == nil {
			return nil, nil
		}
		value, err := l.open(r.Key, r.Value)
		if err != nil {
			return nil, err
		}
		sealed, err := l.cipher.EncryptFor(Bound(r.Key), value)
		if err != nil {
			return nil, err
		}
		// Nothing is written that hasn't been read back.
		if again, err := l.cipher.DecryptFor(Bound(r.Key), sealed); err != nil || again != value {
			return nil, ErrUndecryptable.With("key", r.Key).With("fingerprint", l.cipher.Fingerprint())
		}
		return sealed, nil
	})
}

// read decrypts the stored rows of declared keys. One that won't decrypt fails the whole read:
// carrying on would run on a default nobody chose.
func (l *Live) read(ctx context.Context) ([]State, error) {
	rows, err := l.store.Settings(ctx)
	if err != nil {
		return nil, err
	}
	var out []State
	for _, r := range rows {
		if _, declared := l.reg.Lookup(r.Key); !declared {
			continue
		}
		v, err := l.open(r.Key, r.Value)
		if err != nil {
			return nil, err
		}
		out = append(out, State{Key: r.Key, Value: v})
	}
	return out, nil
}

// open reads a stored value: bound to its name, or in the older form bound to nothing. An older
// one can't be told from another's, so it opens wherever it is.
func (l *Live) open(key string, stored []byte) (string, error) {
	if v, err := l.cipher.DecryptFor(Bound(key), stored); err == nil {
		return v, nil
	}
	if v, err := l.cipher.Decrypt(stored); err == nil {
		return v, nil
	}
	for _, other := range l.reg.Declared() {
		if _, err := l.cipher.DecryptFor(Bound(other.Key), stored); err == nil {
			return "", ErrMisplaced.With("key", key).With("from", other.Key)
		}
	}
	return "", ErrUndecryptable.With("key", key).With("fingerprint", l.cipher.Fingerprint())
}
