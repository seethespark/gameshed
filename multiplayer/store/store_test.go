package store

import (
	"log/slog"
	"os"
	"reflect"
	"testing"
	"time"

	"gameshed/multiplayer/room"
)

var sample = room.Record{ID: [16]byte{1}, Game: "g", Seats: 2, Keep: time.Hour, Snapshot: []byte("s"), Seq: 3,
	Actions: []room.Action{{From: 1, Data: []byte("a")}}, Players: []room.Player{{Seat: 0, Nickname: "n", LastID: 2}}, Host: 0, Epoch: 1, TimeLeft: time.Minute}

func TestWritesTheNewestAndDeletes(t *testing.T) {
	dir := t.TempDir()
	log := slog.New(slog.DiscardHandler)
	s, err := Open(dir, log)
	if err != nil {
		t.Fatal(err)
	}
	other := sample
	other.ID = [16]byte{2}
	s.Put(other)
	for seq := range uint64(100) {
		rec := sample
		rec.Seq = seq
		s.Put(rec)
	}
	s.Delete(other.ID)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var got []room.Record
	s, _ = Open(dir, log)
	defer s.Close()
	crashed, err := s.Load(func(rec room.Record, _ bool) error { got = append(got, rec); return nil })
	want := sample
	want.Seq = 99
	if err != nil || !crashed || len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("%v %v %+v", err, crashed, got)
	}
	info, err := os.Stat(s.path(sample.ID))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("others can read it", info.Mode())
	}
}

func TestAFailedWriteMeansNoCleanStop(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	// A folder where the temporary file should go.
	if err := os.Mkdir(s.path(sample.ID)+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	s.Put(sample)
	if err := s.Close(); err == nil {
		t.Fatal("said all was written")
	}
}

// Test 12: no file breaks the reader.
func FuzzDecode(f *testing.F) {
	good, err := Encode(sample)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(good)
	f.Add(good[:40])
	f.Fuzz(func(t *testing.T, b []byte) {
		rec, err := Decode(b)
		if err == nil {
			_, _ = room.Load(rec, true, time.Unix(0, 0))
		}
	})
}
