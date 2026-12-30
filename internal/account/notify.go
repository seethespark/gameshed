package account

import (
	"context"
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

// Notify emails the owner of an account, at the address they sign in with. It is after the change,
// and a failure to send doesn't undo it.
func (s *Service) Notify(ctx context.Context, id ids.UUID, template string) {
	if s.Mail == nil {
		return
	}
	email := ""
	if m, err := s.Store.MethodOf(ctx, id); err == nil && m.VerifiedAt != nil {
		email = m.Email
	} else if g, err := s.Store.GoogleOf(ctx, id); err == nil {
		email = g.Email
	}
	if email == "" {
		return
	}
	if err := s.Mail.Send(ctx, template, email, id, ""); err != nil {
		slog.Error("telling somebody their account changed", "template", template, "err", err)
	}
}
