package nickname

import (
	"errors"
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"  Sir   Quacks-a-lot ": "Sir Quacks-a-lot",
		"Zoë":                   "Zoë",
		"Łukasz 99":             "Łukasz 99",
		"Scunthorpe Sam":        "Scunthorpe Sam",
		"Essex Bassist":         "Essex Bassist",
		"Moth":                  "Moth",
	} {
		if got, err := Clean(in); err != nil || got != want {
			t.Errorf("Clean(%q) = %q, %v", in, got, err)
		}
	}
	for in, want := range map[string]error{
		"": ErrShape, "   ": ErrShape, "...": ErrShape, "<b>x</b>": ErrShape, "duck🦆": ErrShape, "a\nb\x00": ErrShape,
		strings.Repeat("a", 25): ErrShape,
		"Admin":                 ErrBlocked, "The Adm1n": ErrBlocked, "g.a.m.e shed": ErrBlocked, "m0derator99": ErrBlocked,
	} {
		if _, err := Clean(in); !errors.Is(err, want) {
			t.Errorf("Clean(%q) = %v, want %v", in, err, want)
		}
	}
	if len(words) < 200 {
		t.Errorf("only %d blocked words were read", len(words))
	}
}
