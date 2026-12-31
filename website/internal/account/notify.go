package account

import (
	"context"
	"errors"
	"log/slog"

	"gameshed/internal/ids"
)

// Emails that tell somebody how their account can be got into has changed, in case it wasn't them
// who changed it. Their only link is the site's own address.
const (
	MailPasswordAdded      = "password_added"
	MailGoogleConnected    = "google_connected"
	MailGoogleDisconnected = "google_disconnected"
)

// Tell emails somebody with an address, with a link to a page of this site, and reports whether it
// went. A child has no address, and is ErrNotFound.
func (s *Service) Tell(ctx context.Context, id ids.UUID, template, link string) error {
	email := ""
	if m, err := s.Store.MethodOf(ctx, id); err == nil && m.VerifiedAt != nil {
		email = m.Email
	} else if g, err := s.Store.GoogleOf(ctx, id); err == nil {
		email = g.Email
	}
	if email == "" || s.Mail == nil {
		return ErrNotFound
	}
	return s.Mail.Send(ctx, template, email, id, link)
}

// Notify emails the owner of an account, at the address they sign in with. It is after the change,
// and a failure to send doesn't undo it.
func (s *Service) Notify(ctx context.Context, id ids.UUID, template string) {
	if err := s.Tell(ctx, id, template, ""); err != nil && !errors.Is(err, ErrNotFound) {
		slog.Error("telling somebody their account changed", "template", template, "err", err)
	}
}
