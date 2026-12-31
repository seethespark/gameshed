package messages_test

import (
	"errors"
	"strings"
	"testing"

	"gameshed/internal/code"
	_ "gameshed/internal/members"
	"gameshed/internal/messages"
	"gameshed/internal/settings"
	"gameshed/internal/setup"
	_ "gameshed/internal/site"
)

func TestEveryCodeHasWords(t *testing.T) {
	codes := code.Registered()
	if len(codes) < 15 {
		t.Fatalf("only %d codes found: is a package missing from this test's imports?", len(codes))
	}
	for _, c := range codes {
		if !messages.Has(c) {
			t.Errorf("en-GB.json has no words for %s", c)
		}
	}
	for _, d := range setup.Registry().Declared() {
		parts := []string{"name", "description"}
		if d.HasConsequence {
			parts = append(parts, "consequence")
		}
		for _, part := range parts {
			if id := d.MessageID(part); !messages.Has(id) {
				t.Errorf("en-GB.json has no words for %s", id)
			}
		}
	}
}

func TestForError(t *testing.T) {
	got := messages.ForError(settings.ErrUnknownKey.With("key", "colour"))
	if !strings.Contains(got, "colour") || strings.ContainsAny(got, "{}") {
		t.Errorf("got %q", got)
	}
	if got := messages.ForError(errors.New("pq: secret detail")); strings.Contains(got, "secret") {
		t.Errorf("an uncoded error leaks: %q", got)
	}
}
