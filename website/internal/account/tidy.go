package account

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"gameshed/internal/ids"
)

// The account rules of deleting on time (specs/deletion.md). Everything else that expires is a
// line in migrations.Tables.
const (
	// UnconfirmedFor is how long an account whose address nobody confirmed is kept.
	UnconfirmedFor = 7 * 24 * time.Hour
	// UnusedFor is how long an account nobody uses is kept, WarnAhead how long before that its
	// owner is told, and Notice the least time between telling them and deleting it.
	UnusedFor = 365 * 24 * time.Hour
	WarnAhead = 30 * 24 * time.Hour
	Notice    = 14 * 24 * time.Hour
)

// The warning. The second is for while accounts are closed, and signing in can't save one.
const (
	MailUnused       = "unused_account"
	MailUnusedClosed = "unused_account_closed"
)

// Household is the accounts that are kept or deleted together: a family, or one person.
type Household struct {
	Family   ids.UUID  // zero for one person
	LastUsed time.Time // the latest day anybody in it used theirs
	Members  []Resident
}

// Resident is one account in a household.
type Resident struct {
	ID     ids.UUID
	Email  string     // the address to warn them at, or empty, as a child's always is
	Child  bool       // somebody looks after them
	Exempt bool       // holds a role, so their household is never deleted for being unused
	Warned *time.Time // when they were told
}

// Due reports whether a household may be deleted for being unused: idle for long enough, with
// nobody in it exempt, and everybody warned long enough ago.
func (h Household) Due(now time.Time) bool {
	return len(h.Members) > 0 && !h.LastUsed.After(day(now.Add(-UnusedFor))) && !slices.ContainsFunc(h.Members, func(r Resident) bool {
		// A warning from before they last came is about an earlier absence.
		return r.Exempt || r.Warned == nil || r.Warned.After(now.Add(-Notice)) || !day(*r.Warned).After(h.LastUsed)
	})
}

// DeleteUnconfirmed deletes up to limit accounts that were never confirmed, until stop says to.
// Each goes in its own transaction.
func (s *Service) DeleteUnconfirmed(ctx context.Context, limit int, stop func() bool) (deleted int, err error) {
	found, err := s.Store.Unconfirmed(ctx, s.Now().Add(-UnconfirmedFor), limit)
	if err != nil {
		return 0, err
	}
	var failed []error
	for _, id := range found {
		if stop() {
			break
		}
		gone := false
		if err := s.Store.InTx(ctx, func(ctx context.Context) error {
			m, err := s.Store.MethodOf(ctx, id)
			if errors.Is(err, ErrNotFound) || err == nil && (m.VerifiedAt != nil || m.Username != "") {
				return nil // confirmed since we looked
			} else if err != nil {
				return err
			}
			gone = true
			return s.erase(ctx, id)
		}); err != nil {
			failed = append(failed, err)
		} else if gone {
			deleted++
		}
	}
	return deleted, errors.Join(failed...)
}

// DeleteUnused deletes up to limit households that nobody has used for a year and that were warned.
func (s *Service) DeleteUnused(ctx context.Context, limit int, stop func() bool) (accounts int, err error) {
	now := s.Now()
	// Anybody who came back since their warning gets a new one if they go away again.
	if err := s.Store.ForgetWarnings(ctx); err != nil {
		return 0, err
	}
	heads, err := s.Store.UnusedDue(ctx, day(now.Add(-UnusedFor)), now.Add(-Notice), limit)
	if err != nil {
		return 0, err
	}
	var failed []error
	for _, head := range heads {
		if stop() {
			break
		}
		gone := 0
		if err := s.Store.InTx(ctx, func(ctx context.Context) error {
			h, err := s.Store.Household(ctx, head) // again, and locked: somebody may have come back
			if errors.Is(err, ErrNotFound) || err == nil && !h.Due(now) {
				return nil
			} else if err != nil {
				return err
			}
			// Children first, as they can't be left with nobody.
			for _, child := range []bool{true, false} {
				for _, r := range h.Members {
					if r.Child == child {
						if err := s.erase(ctx, r.ID); err != nil {
							return err
						}
					}
				}
			}
			gone = len(h.Members)
			if h.Family.IsZero() {
				return nil
			}
			return s.Store.EndFamily(ctx, h.Family)
		}); err != nil {
			failed = append(failed, err)
		} else {
			accounts += gone
		}
	}
	return accounts, errors.Join(failed...)
}

// WarnUnused emails up to limit households that will be deleted before long. A warning counts
// only once the email has gone, so one that fails is tried again the next day.
func (s *Service) WarnUnused(ctx context.Context, template string, limit int, stop func() bool) (warned, failed int, err error) {
	now := s.Now()
	heads, err := s.Store.UnusedUnwarned(ctx, day(now.Add(WarnAhead-UnusedFor)), limit)
	if err != nil {
		return 0, 0, err
	}
	for _, head := range heads {
		if stop() {
			break
		}
		h, err := s.Store.Household(ctx, head)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return warned, failed, err
		}
		told := slices.ContainsFunc(h.Members, func(r Resident) bool { return !r.Child && r.Warned != nil })
		for _, r := range h.Members {
			if r.Email == "" || r.Warned != nil {
				continue
			}
			if err := s.Mail.Send(ctx, template, r.Email, r.ID, "/sign-in"); err != nil {
				slog.Error("warning of an unused account", "err", err)
				failed++
				continue
			}
			if err := s.Store.Warn(ctx, r.ID, now); err != nil {
				return warned, failed, err
			}
			told, warned = true, warned+1
		}
		if !told {
			continue
		}
		// Those with no address, children above all, are warned through whoever was.
		for _, r := range h.Members {
			if r.Email == "" && r.Warned == nil {
				if err := s.Store.Warn(ctx, r.ID, now); err != nil {
					return warned, failed, err
				}
			}
		}
	}
	return warned, failed, nil
}
