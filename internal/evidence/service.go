package evidence

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"gameshed/internal/feedback"
	"gameshed/internal/ids"
)

// Service takes and looks after holds.
type Service struct {
	Store    Store
	People   Source
	Concerns interface {
		Concern(ctx context.Context, id ids.UUID) (feedback.Concern, error)
	}
	// Cipher encrypts each copy, bound to its own row.
	Cipher interface {
		EncryptFor(context, plaintext string) ([]byte, error)
		DecryptFor(context string, stored []byte) (string, error)
	}
	Now func() time.Time
}

// Candidate is somebody in a concern whose details could be copied.
type Candidate struct {
	Account ids.UUID
	Name    string // as it was
}

// In is everybody in a concern who still had an account when it was raised, once each, whoever
// raised it first.
func In(c feedback.Concern) (out []Candidate) {
	add := func(id ids.UUID, name string) {
		if !id.IsZero() && !slices.ContainsFunc(out, func(x Candidate) bool { return x.Account == id }) {
			out = append(out, Candidate{id, strings.TrimSpace(name)})
		}
	}
	add(c.By, c.ByName)
	for _, p := range c.Players {
		add(p.Account, p.Name)
	}
	return out
}

// bound is the context a copy is encrypted to.
func bound(id ids.UUID) string { return "evidence_hold " + id.String() }

// Take copies a concern, and what is held about those of its people who were chosen. Choosing
// somebody who isn't in it does nothing.
func (s *Service) Take(ctx context.Context, concern, by ids.UUID, chosen []ids.UUID) (ids.UUID, error) {
	c, err := s.Concerns.Concern(ctx, concern)
	if err != nil {
		return ids.UUID{}, err
	}
	now := s.Now().UTC().Truncate(time.Microsecond)
	cp := Copy{Taken: now, From: c.At.Add(-Window), To: c.At, Concern: Concern{ID: ID{c.ID}, Kind: c.Kind, Raised: c.At, By: ID{c.By}, ByName: c.ByName, ByChild: c.ByChild,
		Room: ID{c.Room}, Game: c.Game, RoomMade: c.RoomMade, ParentsTold: c.ParentsTold, AdminsTold: c.AdminsTold, Resolved: c.Resolved, ResolvedBy: ID{c.ResolvedBy}, Note: c.Note}}
	for _, p := range c.Players {
		cp.Concern.Present = append(cp.Concern.Present, Present{Account: ID{p.Account}, Name: p.Name, Seat: p.Seat, Maker: p.Maker, Asked: p.Asked, Admitted: p.Admitted, Left: p.Left})
	}
	for _, who := range In(c) {
		if !slices.Contains(chosen, who.Account) {
			continue
		}
		p, err := s.People.Person(ctx, who.Account, cp.From, cp.To)
		if err != nil {
			return ids.UUID{}, err
		}
		p.NicknameThen = who.Name
		cp.People = append(cp.People, p)
	}
	plain, err := json.Marshal(cp)
	if err != nil {
		return ids.UUID{}, err
	}
	id := ids.New()
	sealed, err := s.Cipher.EncryptFor(bound(id), string(plain))
	if err != nil {
		return ids.UUID{}, err
	}
	return id, s.Store.Add(ctx, Hold{ID: id, Concern: c.ID, TakenBy: by, Taken: now, Expires: now.AddDate(1, 0, 0), Last: Taken, Copy: sealed})
}

// Download is a copy in the clear, as JSON. That it was opened is recorded first: a copy that
// can't be recorded isn't handed over.
func (s *Service) Download(ctx context.Context, id ids.UUID) ([]byte, error) {
	now := s.Now()
	h, err := s.Store.Hold(ctx, id, now)
	if err != nil {
		return nil, err
	}
	plain, err := s.Cipher.DecryptFor(bound(h.ID), h.Copy)
	if err != nil {
		return nil, err
	}
	if err := s.Store.Opened(ctx, id, now); err != nil {
		return nil, err
	}
	return []byte(plain), nil
}

var referenceShape = regexp.MustCompile(`^[A-Za-z0-9-]{1,40}$`)

// SetReference keeps an outside body's number for the report.
func (s *Service) SetReference(ctx context.Context, id ids.UUID, reference string) error {
	reference = strings.TrimSpace(reference)
	if !referenceShape.MatchString(reference) {
		return ErrReference
	}
	return s.Store.SetReference(ctx, id, reference, s.Now())
}

// Extend keeps a hold for a year past from, which is where it ends now.
func (s *Service) Extend(ctx context.Context, id ids.UUID, reason string, from time.Time) error {
	if !slices.Contains(Reasons, reason) {
		return ErrReason
	}
	return s.Store.Extend(ctx, id, reason, from, from.AddDate(1, 0, 0), s.Now())
}

// End deletes a hold before its time.
func (s *Service) End(ctx context.Context, id ids.UUID) error {
	return s.Store.End(ctx, id, s.Now())
}
