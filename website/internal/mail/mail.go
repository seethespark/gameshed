// Package mail sends Game Shed's few emails through Postmark. They are plain text, with nothing
// that tells anybody whether they were opened or followed (spec.md §3).
package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/code"
	"gameshed/internal/db"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
	"gameshed/internal/settings"
)

// The settings it needs.
const (
	KeyToken   = "postmark_token"
	KeyFrom    = "email_from"
	KeyAddress = "site_address"
)

// Declarations declares them.
var Declarations = []settings.Declaration{
	{Key: KeyToken, Scope: settings.ScopeWeb, Kind: settings.KindString, Sensitive: true},
	{Key: KeyFrom, Scope: settings.ScopeWeb, Kind: settings.KindString, Default: "gameshed@seethespark.com", Validate: settings.ValidAddress(KeyFrom)},
	{Key: KeyAddress, Scope: settings.ScopeWeb, Kind: settings.KindURL, Default: defaultAddress, HasConsequence: true},
}

// ErrNotSent is an email that couldn't be sent. The reason is in the log.
var ErrNotSent = code.New("mail.not_sent")

const (
	defaultAddress = "https://gameshed.fun"
	postmarkURL    = "https://api.postmarkapp.com/email"
)

// Sender sends email with whatever the settings say at the time.
type Sender struct {
	Settings interface {
		Snapshot(context.Context) (settings.Snapshot, error)
	}
	// Record notes that an email went, without its address or words.
	Record func(ctx context.Context, account ids.UUID, template, reference string) error
	// Development writes emails to the log instead, when there is no token.
	Development bool
	URL         string // for tests; empty means Postmark
	Client      *http.Client
}

// Address is this site's own, without a slash at the end. It comes from the settings, never from the
// request, which a stranger could forge to have a link point at them.
func (s *Sender) Address(ctx context.Context) (string, error) {
	conf, err := s.Settings.Snapshot(ctx)
	if err != nil {
		return "", fmt.Errorf("%w: reading the settings: %v", ErrNotSent, err)
	}
	address := conf.String(KeyAddress)
	if s.Development && address == defaultAddress {
		address = "http://localhost:8080"
	}
	base, err := url.Parse(address)
	if err != nil || base.Host == "" {
		return "", fmt.Errorf("%w: %s isn't set", ErrNotSent, KeyAddress)
	}
	return strings.TrimSuffix(base.String(), "/"), nil
}

// Send sends a template from the message catalogue. link is a path on this site.
func (s *Sender) Send(ctx context.Context, template, to string, account ids.UUID, link string) error {
	conf, err := s.Settings.Snapshot(ctx)
	if err != nil {
		return fmt.Errorf("%w: reading the settings: %v", ErrNotSent, err)
	}
	address, err := s.Address(ctx)
	if err != nil {
		return err
	}
	link = address + link
	subject := messages.Text("email."+template+".subject", nil)
	body := messages.Text("email."+template+".body", map[string]string{"link": link}) + "\n\n" + messages.Text("email.footer", nil)

	token := conf.String(KeyToken)
	if token == "" {
		if s.Development {
			slog.Info("an email, which would be sent if there were a Postmark token", "to", to, "subject", subject, "link", link)
			return s.record(ctx, account, template, "")
		}
		return fmt.Errorf("%w: %s isn't set", ErrNotSent, KeyToken)
	}
	reference, err := s.post(ctx, token, map[string]any{
		"From": conf.String(KeyFrom), "To": to, "Subject": subject, "TextBody": body,
		"MessageStream": "outbound", "TrackOpens": false, "TrackLinks": "None",
	})
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotSent, err)
	}
	return s.record(ctx, account, template, reference)
}

// record is best effort: the email has gone, and saying it hadn't would only bring another.
func (s *Sender) record(ctx context.Context, account ids.UUID, template, reference string) error {
	if s.Record != nil {
		if err := s.Record(ctx, account, template, reference); err != nil {
			slog.Error("an email was sent but not recorded", "template", template, "err", err)
		}
	}
	return nil
}

func (s *Sender) post(ctx context.Context, token string, msg map[string]any) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	body, err := json.Marshal(msg)
	if err != nil {
		return "", err
	}
	to, client := s.URL, s.Client
	if to == "" {
		to = postmarkURL
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Postmark-Server-Token", token)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var reply struct {
		MessageID string
		ErrorCode int
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&reply)
	if resp.StatusCode != http.StatusOK {
		// Postmark's own words can repeat the address, so only its numbers are kept.
		return "", fmt.Errorf("postmark answered %d, error %d", resp.StatusCode, reply.ErrorCode)
	}
	return reply.MessageID, nil
}

// Recorder records in the email_sent table.
func Recorder(pool *pgxpool.Pool) func(context.Context, ids.UUID, string, string) error {
	return func(ctx context.Context, account ids.UUID, template, reference string) error {
		return db.Run(ctx, pool, func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO email_sent (account_id, template, provider_reference) VALUES (nullif($1, '00000000-0000-0000-0000-000000000000'::uuid), $2, nullif($3, ''))`, account, template, reference)
			return err
		})
	}
}
