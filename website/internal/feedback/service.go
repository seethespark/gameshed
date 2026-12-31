package feedback

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gameshed/internal/account"
	"gameshed/internal/ids"
	"gameshed/internal/rooms"
)

// The emails. None of them holds a name.
const (
	MailConcernAdmin  = "concern_admin"
	MailConcernParent = "concern_parent"
)

// People is what is needed to know whom to tell, and to tell them.
type People interface {
	Family(ctx context.Context, id ids.UUID) (account.Family, error)
	Tell(ctx context.Context, id ids.UUID, template, link string) error
}

// Service is what is done with them.
type Service struct {
	Store  Store
	People People
	// Room finds the newest room with a code that somebody has been in or asked to join, even one
	// that has ended. Optional.
	Room func(ctx context.Context, code string, who ids.UUID) (rooms.Room, bool, error)
	// Admins are those who hold the permission to deal with concerns.
	Admins func(context.Context) ([]ids.UUID, error)
	Now    func() time.Time
}

// tidyText makes typed words safe to keep.
func tidyText(s string) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}

// Give keeps what somebody signed in said. A child's comment is dropped, whatever sent it.
func (s *Service) Give(ctx context.Context, a account.Account, f Feedback) error {
	f.ID, f.Account, f.Child, f.At = ids.New(), a.ID, a.Child, s.Now()
	f.Comment = tidyText(f.Comment)
	if a.Child {
		f.Comment = ""
	}
	if f.Score < 1 || f.Score > 5 {
		f.Score = 0
	}
	if utf8.RuneCountInString(f.Comment) > MaxComment {
		return ErrLong
	}
	if f.Score == 0 && f.Comment == "" {
		return ErrEmpty
	}
	return s.Store.Add(ctx, f)
}

// Scrub removes comments that have had their time. The daily job calls it.
func (s *Service) Scrub(ctx context.Context) error {
	return s.Store.Scrub(ctx, s.Now().AddDate(-KeepYears, 0, 0))
}

// Raise keeps a concern, and then tells the administrators and, for a child, their parents. It is
// kept even if nobody can be told: the only errors are those of keeping it.
func (s *Service) Raise(ctx context.Context, a account.Account, kind, room string) error {
	if !slices.Contains(Kinds, kind) {
		return ErrKind
	}
	c := Concern{ID: ids.New(), By: a.ID, ByName: a.Nickname, ByChild: a.Child, Kind: kind, At: s.Now()}
	if room != "" && s.Room != nil {
		r, ok, err := s.Room(ctx, strings.ToUpper(room), a.ID)
		if err != nil {
			slog.Error("a concern's room couldn't be read, so it is kept without it", "err", err)
		} else if ok {
			c.Room, c.Game, c.RoomMade = r.ID, r.Game, &r.Made
			for _, p := range r.Players {
				seat := -1
				if p.Admitted != nil {
					seat = p.Seat
				}
				c.Players = append(c.Players, Present{Account: p.Account, Name: p.Nickname, Seat: seat,
					Maker: !p.Account.IsZero() && p.Account == r.Maker, Asked: p.Asked, Admitted: p.Admitted, Left: p.Left})
			}
		}
	}
	if err := s.Store.Raise(ctx, c); err != nil {
		return err
	}
	// Whoever said it may close the page at once, and the emails must still go.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	var parents, admins *time.Time
	if a.Child {
		f, err := s.People.Family(ctx, a.ID)
		if err != nil {
			slog.Error("a concern's parents couldn't be found", "err", err)
		}
		for _, g := range f.Guardians(a.ID) {
			parents = s.tell(ctx, g.Guardian, MailConcernParent, "/family", parents)
		}
	}
	all, err := s.Admins(ctx)
	if err != nil {
		slog.Error("a concern's administrators couldn't be found", "err", err)
	}
	for _, id := range all {
		admins = s.tell(ctx, id, MailConcernAdmin, "/admin/concerns", admins)
	}
	if parents != nil || admins != nil {
		if err := s.Store.Told(ctx, c.ID, parents, admins); err != nil {
			slog.Error("a concern's emails couldn't be noted", "err", err)
		}
	}
	return nil
}

// tell emails one person, and gives the time if this or an earlier one got away.
func (s *Service) tell(ctx context.Context, id ids.UUID, template, link string, earlier *time.Time) *time.Time {
	if err := s.People.Tell(ctx, id, template, link); err != nil {
		slog.Error("somebody couldn't be told of a concern", "template", template, "err", err)
		return earlier
	}
	at := s.Now()
	return &at
}

// Resolve marks a concern dealt with, saying what was done.
func (s *Service) Resolve(ctx context.Context, id, by ids.UUID, note string) error {
	note = tidyText(note)
	if utf8.RuneCountInString(note) > MaxNote {
		return ErrLong
	}
	if note == "" {
		return ErrEmpty
	}
	return s.Store.Resolve(ctx, id, by, s.Now(), note)
}

// Given is feedback as somebody downloading what we hold sees it.
type Given struct {
	On      string `json:"on"`
	Game    string `json:"game,omitempty"`
	Face    int    `json:"face_out_of_5,omitempty"`
	Comment string `json:"comment,omitempty"`
}

// Said is a concern as whoever raised it sees it downloaded. Nobody else's name is in it.
type Said struct {
	On       string `json:"on"`
	What     string `json:"what"`
	Resolved bool   `json:"dealt_with"`
}

// Held is what is kept that one account said.
func (s *Service) Held(ctx context.Context, id ids.UUID) (given []Given, said []Said, err error) {
	fs, err := s.Store.Of(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	cs, err := s.Store.RaisedBy(ctx, []ids.UUID{id})
	given, said = []Given{}, []Said{}
	for _, f := range fs {
		given = append(given, Given{f.At.Format(time.DateOnly), f.Game, f.Score, f.Comment})
	}
	for _, c := range cs {
		said = append(said, Said{c.At.Format(time.DateOnly), c.Kind, c.Resolved != nil})
	}
	return given, said, err
}
