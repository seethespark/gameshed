package server

import "time"

// Clock is the time, so that tests can move it.
type Clock interface {
	Now() time.Time
	// NewTimer makes a stopped timer that calls f when it is due.
	NewTimer(f func()) Timer
}

// Timer fires once at a time it is told.
type Timer interface {
	At(t time.Time) // fire then, replacing any earlier time
	Stop()
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) NewTimer(f func()) Timer {
	t := time.AfterFunc(time.Hour, f)
	t.Stop()
	return realTimer{t}
}

type realTimer struct{ t *time.Timer }

func (r realTimer) At(t time.Time) { r.t.Reset(time.Until(t)) }
func (r realTimer) Stop()          { r.t.Stop() }
