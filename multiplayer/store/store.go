// Package store keeps rooms on disk (SPEC.md §6): one file a room, written whole.
//
// A write goes to a temporary file, is flushed, then renamed over the old one. Writing happens in
// the background, and a newer copy of a room replaces one still waiting.
package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gameshed/multiplayer/room"
)

const (
	magic    = "gameshed room 1\n"
	suffix   = ".room"
	clean    = "clean"
	badDir   = "bad"
	maxFile  = 1 << 20
	workers  = 4
	badKept  = 7 * 24 * time.Hour // damaged files hold nicknames too
	retryGap = time.Second
)

// Store is a folder of rooms.
type Store struct {
	dir   string
	log   *slog.Logger
	lanes [workers]*lane
	wg    sync.WaitGroup
	last  atomic.Int64 // when something was last written, as Unix nanoseconds
}

// lane writes a share of the rooms, so that each room's writes stay in order.
type lane struct {
	mu      sync.Mutex
	pending map[[16]byte]*room.Record // nil means delete
	wake    chan struct{}
	closing bool
	failed  bool
}

// Open makes the folder if need be and starts writing.
func Open(dir string, log *slog.Logger) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, badDir), 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, log: log}
	for i := range s.lanes {
		s.lanes[i] = &lane{pending: map[[16]byte]*room.Record{}, wake: make(chan struct{}, 1)}
		s.wg.Go(func() { s.run(s.lanes[i]) })
	}
	return s, nil
}

// Put writes a room soon.
func (s *Store) Put(rec room.Record) { s.queue(rec.ID, &rec) }

// Delete removes a room soon.
func (s *Store) Delete(id [16]byte) { s.queue(id, nil) }

func (s *Store) queue(id [16]byte, rec *room.Record) {
	l := s.lanes[int(id[15])%workers]
	l.mu.Lock()
	l.pending[id] = rec
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// LastSave is when something was last written, or zero.
func (s *Store) LastSave() time.Time {
	if n := s.last.Load(); n != 0 {
		return time.Unix(0, n)
	}
	return time.Time{}
}

func (s *Store) run(l *lane) {
	for range l.wake {
		for {
			l.mu.Lock()
			var id [16]byte
			var rec *room.Record
			found := false
			for id, rec = range l.pending {
				delete(l.pending, id)
				found = true
				break
			}
			closing := l.closing
			l.mu.Unlock()
			if !found {
				if closing {
					return
				}
				break
			}
			if err := s.apply(id, rec); err != nil {
				s.log.Error("room not written", "room", hex.EncodeToString(id[:]), "problem", err)
				l.mu.Lock()
				if _, newer := l.pending[id]; !newer && !l.closing {
					l.pending[id] = rec
					l.mu.Unlock()
					time.Sleep(retryGap)
					continue
				}
				l.failed = l.failed || l.closing
				l.mu.Unlock()
			}
		}
	}
}

func (s *Store) path(id [16]byte) string {
	return filepath.Join(s.dir, hex.EncodeToString(id[:])+suffix)
}

func (s *Store) apply(id [16]byte, rec *room.Record) error {
	if rec == nil {
		if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return s.syncDir()
	}
	b, err := Encode(*rec)
	if err != nil {
		return err
	}
	if err := s.write(s.path(id), b); err != nil {
		return err
	}
	s.last.Store(time.Now().UnixNano())
	return nil
}

func (s *Store) write(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return s.syncDir()
}

// syncDir makes renames and removals last through a power cut.
func (s *Store) syncDir() error {
	d, err := os.Open(s.dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// Close writes everything still waiting. It reports whether all of it was written.
func (s *Store) Close() error {
	for _, l := range s.lanes {
		l.mu.Lock()
		l.closing = true
		l.mu.Unlock()
		select {
		case l.wake <- struct{}{}:
		default:
		}
	}
	s.wg.Wait()
	for _, l := range s.lanes {
		if l.failed {
			return errors.New("some rooms were not written")
		}
	}
	return nil
}

// MarkClean records that every room is written. Call it after Close.
func (s *Store) MarkClean() error { return s.write(filepath.Join(s.dir, clean), nil) }

// Load reads every room, setting aside any that can't be read, and takes the clean marker.
// Without the marker the last run ended without warning, so rooms may be behind.
func (s *Store) Load(accept func(rec room.Record, crashed bool) error) (crashed bool, err error) {
	marker := filepath.Join(s.dir, clean)
	_, err = os.Stat(marker)
	crashed = errors.Is(err, fs.ErrNotExist)
	if err != nil && !crashed {
		return false, err
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return false, err
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasSuffix(name, ".tmp"):
			os.Remove(filepath.Join(s.dir, name)) // a write that never finished
		case strings.HasSuffix(name, suffix):
			rec, err := s.read(name)
			if err == nil {
				err = accept(rec, crashed)
			}
			if err != nil {
				s.log.Error("room file set aside", "file", name, "problem", err)
				if err := os.Rename(filepath.Join(s.dir, name), filepath.Join(s.dir, badDir, name)); err != nil {
					s.log.Error("room file not moved", "file", name, "problem", err)
				}
			}
		}
	}
	s.sweepBad()
	if !crashed {
		if err := os.Remove(marker); err != nil {
			return false, err
		}
		if err := s.syncDir(); err != nil {
			return false, err
		}
	}
	return crashed, nil
}

func (s *Store) sweepBad() {
	entries, _ := os.ReadDir(filepath.Join(s.dir, badDir))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > badKept {
			os.Remove(filepath.Join(s.dir, badDir, e.Name()))
		}
	}
}

func (s *Store) read(name string) (room.Record, error) {
	f, err := os.Open(filepath.Join(s.dir, name))
	if err != nil {
		return room.Record{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return room.Record{}, err
	}
	rec, err := Decode(b)
	if err == nil && hex.EncodeToString(rec.ID[:])+suffix != name {
		err = errors.New("holds another room")
	}
	return rec, err
}

// Encode makes a room file: a line naming the format, a checksum, then the room as JSON.
func Encode(rec room.Record) ([]byte, error) {
	body, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	return append(append([]byte(magic), sum[:]...), body...), nil
}

// Decode reads a room file. Its errors never quote the file.
func Decode(b []byte) (room.Record, error) {
	var rec room.Record
	if len(b) > maxFile || len(b) < len(magic)+sha256.Size || !bytes.HasPrefix(b, []byte(magic)) {
		return rec, errors.New("not a room file")
	}
	body := b[len(magic)+sha256.Size:]
	if sum := sha256.Sum256(body); !bytes.Equal(sum[:], b[len(magic):len(magic)+sha256.Size]) {
		return rec, errors.New("checksum does not match")
	}
	if err := json.Unmarshal(body, &rec); err != nil {
		return room.Record{}, fmt.Errorf("unreadable room (%T)", err)
	}
	return rec, nil
}
