package passphrase

import (
	"math"
	"regexp"
	"strings"
	"testing"

	"gameshed/internal/nickname"
	"gameshed/internal/password"
)

func TestWords(t *testing.T) {
	seen := map[string]bool{}
	for _, w := range words {
		if seen[w] || !regexp.MustCompile(`^[a-z]{3,10}$`).MatchString(w) {
			t.Errorf("%q is repeated, or hard to type", w)
		}
		seen[w] = true
		if _, err := nickname.Clean(w); err != nil {
			t.Errorf("%q isn't fit for a nickname, so it isn't fit for this", w)
		}
	}
	if bits := 4 * math.Log2(float64(len(words))); bits < 36 {
		t.Errorf("only %.1f bits in a passphrase", bits)
	}
}

func TestNew(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		p := New()
		if seen[p] || strings.Count(p, "-") != 3 || len(p) < password.MinLength {
			t.Fatalf("New() = %q", p)
		}
		seen[p] = true
	}
}
