package usage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"regexp"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"gameshed/internal/ids"
)

// Service is what is done with visits and faults.
type Service struct {
	Store Store
	Now   func() time.Time

	mu     sync.Mutex
	tidied time.Time // the last day it was done on a visit
}

// Today is the day it is in the UK.
func (s *Service) Today() time.Time { return UKDay(s.Now()) }

// Visit notes a visit's running total. v.Day is set here. A new one is added only if mayAdd allows,
// which is how made-up visits are limited.
func (s *Service) Visit(ctx context.Context, v Visit, mayAdd func() error) error {
	v.ActiveSeconds = min(max(v.ActiveSeconds, 0), MaxSeconds)
	if v.ReadyMS < 0 || v.ReadyMS > MaxReadyMS {
		v.ReadyMS = 0
	}
	if v.Audience != Player {
		v.Account = ids.UUID{}
	}
	err := s.Store.Update(ctx, v)
	if !errors.Is(err, ErrNotFound) {
		return err
	}
	if err := mayAdd(); err != nil {
		return err
	}
	v.Day, v.ActiveSeconds = s.Today(), min(v.ActiveSeconds, MaxRise)
	if err := s.Store.Add(ctx, v); err != nil {
		return err
	}
	// Little and often, so that old visits go whether or not anything else remembers to.
	s.mu.Lock()
	due := !s.tidied.Equal(v.Day)
	s.tidied = v.Day
	s.mu.Unlock()
	if due {
		if err := s.Tidy(ctx); err != nil {
			slog.Error("usage totals couldn't be worked out", "err", err)
		}
	}
	return nil
}

// Tidy works out the totals from the visits held, keeps them, and then deletes what has had its
// time. It can be run again at any moment. The daily job should call it.
func (s *Service) Tidy(ctx context.Context) error {
	today := s.Today()
	held := today.AddDate(0, 0, 1-KeepDays)
	visits, err := s.Store.Visits(ctx, held, today.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	totals, err := s.stillOpen(ctx, Totals(visits, held), held, today)
	if err != nil {
		return err
	}
	if err := s.Store.Keep(ctx, totals); err != nil {
		return err // nothing is deleted unless its totals are kept
	}
	return s.Store.Forget(ctx, held, today.AddDate(0, 0, -KeepDays))
}

// stillOpen drops the totals that must not be worked out again. Once some of the period before has
// been deleted, who came back can no longer be told, so what was kept stands, unless it is behind: it
// has fewer visits than there now are.
func (s *Service) stillOpen(ctx context.Context, totals []Total, held, today time.Time) ([]Total, error) {
	type key struct {
		game, period string
		start        time.Time
	}
	kept := map[key]int{}
	for _, p := range []string{Day, Week, Month} {
		have, err := s.Store.Totals(ctx, p, held, today.AddDate(0, 0, 1))
		if err != nil {
			return nil, err
		}
		for _, t := range have {
			if t.Audience == All {
				kept[key{t.Game, p, t.Start.UTC()}] = t.Visits
			}
		}
	}
	done := map[key]bool{}
	for _, t := range totals {
		if t.Audience == All && Step(t.Period, t.Start, -1).Before(held) && kept[key{t.Game, t.Period, t.Start}] == t.Visits {
			done[key{t.Game, t.Period, t.Start}] = true
		}
	}
	return slices.DeleteFunc(totals, func(t Total) bool { return done[key{t.Game, t.Period, t.Start}] }), nil
}

// Report is the totals for some periods, up to date.
func (s *Service) Report(ctx context.Context, period string, from, to time.Time) ([]Total, error) {
	if err := s.Tidy(ctx); err != nil {
		return nil, err
	}
	return s.Store.Totals(ctx, period, from, to)
}

// Faults are what has broken, the latest first.
func (s *Service) Faults(ctx context.Context) ([]Known, error) {
	if err := s.Tidy(ctx); err != nil {
		return nil, err
	}
	return s.Store.Faults(ctx)
}

// Break counts a fault. Its message must already be clean.
func (s *Service) Break(ctx context.Context, f Fault) error {
	h := sha256.Sum256([]byte(f.Game + "\x00" + f.Message + "\x00" + f.Position))
	return s.Store.Break(ctx, f, hex.EncodeToString(h[:16]), s.Today())
}

// Played is a visit as somebody downloading what we hold sees it.
type Played struct {
	Game    string `json:"game"`
	On      string `json:"on"`
	Seconds int    `json:"seconds_played"`
}

// Of are the visits linked to an account.
func (s *Service) Of(ctx context.Context, account ids.UUID) ([]Played, error) {
	visits, err := s.Store.Of(ctx, account)
	out := []Played{}
	for _, v := range visits {
		out = append(out, Played{v.Game, v.Day.Format(time.DateOnly), v.ActiveSeconds})
	}
	return out, err
}

var folder = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// Builds says which games there are, and a short hash of each one's page, which changes when the
// game does.
func Builds(games fs.FS) func(string) (string, bool) {
	return func(game string) (string, bool) {
		if !folder.MatchString(game) {
			return "", false
		}
		page, err := fs.ReadFile(games, game+"/index.html")
		if err != nil {
			return "", false
		}
		return hash(page), true
	}
}

func hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:6])
}

// serverBuild is the commit the server was built from, if it knows.
var serverBuild = func() string {
	if b, ok := debug.ReadBuildInfo(); ok {
		for _, s := range b.Settings {
			if s.Key == "vcs.revision" {
				return s.Value[:min(12, len(s.Value))]
			}
		}
	}
	return ""
}()
