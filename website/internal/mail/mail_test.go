package mail_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gameshed/internal/account"
	"gameshed/internal/ids"
	"gameshed/internal/mail"
	"gameshed/internal/messages"
	"gameshed/internal/pgtest"
	"gameshed/internal/settings"
)

type conf map[string]string

func (c conf) Snapshot(context.Context) (settings.Snapshot, error) {
	var rows []settings.State
	for k, v := range c {
		rows = append(rows, settings.State{Key: k, Value: v})
	}
	return settings.NewRegistry().Declare(mail.Declarations...).Snapshot(rows), nil
}

func TestSend(t *testing.T) {
	var got map[string]any
	var token string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token = r.Header.Get("X-Postmark-Server-Token")
		got = nil
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
		w.Write([]byte(`{"MessageID":"m-1","ErrorCode":406,"Message":"inactive sam@example.com"}`))
	}))
	defer srv.Close()
	var recorded []string
	s := &mail.Sender{Settings: conf{mail.KeyToken: "tok", mail.KeyAddress: "https://gameshed.fun/"}, URL: srv.URL,
		Record: func(_ context.Context, _ ids.UUID, template, ref string) error {
			recorded = append(recorded, template+" "+ref)
			return nil
		}}
	if err := s.Send(context.Background(), account.MailReset, "sam@example.com", ids.New(), "/reset?link=abc"); err != nil {
		t.Fatal(err)
	}
	if token != "tok" || got["To"] != "sam@example.com" || got["From"] != "gameshed@seethespark.com" || !strings.Contains(got["TextBody"].(string), "https://gameshed.fun/reset?link=abc") {
		t.Errorf("sent %v with token %q", got, token)
	}
	if got["TrackOpens"] != false || got["TrackLinks"] != "None" || got["HtmlBody"] != nil {
		t.Errorf("the email can be tracked: %v", got)
	}
	if len(recorded) != 1 || recorded[0] != "reset_password m-1" {
		t.Errorf("recorded %v", recorded)
	}
	status = http.StatusUnprocessableEntity
	err := s.Send(context.Background(), account.MailReset, "sam@example.com", ids.New(), "/reset")
	if !errors.Is(err, mail.ErrNotSent) || strings.Contains(err.Error(), "sam@") {
		t.Errorf("a refusal = %v; want ErrNotSent without the address", err)
	}
}

func TestWithoutAToken(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(old)
	s := &mail.Sender{Settings: conf{}}
	if err := s.Send(context.Background(), account.MailConfirm, "sam@example.com", ids.New(), "/confirm?link=abc"); !errors.Is(err, mail.ErrNotSent) {
		t.Errorf("in production = %v, want ErrNotSent", err)
	}
	if strings.Contains(log.String(), "sam@") {
		t.Errorf("production logged an address: %s", &log)
	}
	s.Development = true
	if err := s.Send(context.Background(), account.MailConfirm, "sam@example.com", ids.New(), "/confirm?link=abc"); err != nil || !strings.Contains(log.String(), "/confirm?link=abc") {
		t.Errorf("in development: %v, log %s", err, &log)
	}
}

func TestEveryEmailHasWords(t *testing.T) {
	for _, template := range []string{account.MailConfirm, account.MailAlready, account.MailReset} {
		for _, part := range []string{".subject", ".body"} {
			if !messages.Has("email." + template + part) {
				t.Errorf("no words for email.%s%s", template, part)
			}
		}
		if !strings.Contains(messages.Text("email."+template+".body", nil), "{link}") {
			t.Errorf("email.%s.body has no link", template)
		}
	}
}

func TestRecorder(t *testing.T) {
	d := pgtest.New(t)
	if err := mail.Recorder(d.Pool)(context.Background(), ids.New(), "reset_password", ""); err == nil {
		t.Error("recorded an email for an account that doesn't exist")
	}
}
