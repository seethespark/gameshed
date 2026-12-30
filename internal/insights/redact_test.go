package insights

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"I love this game, it is really fun!":             "I love this game, it is really fun!",
		"Great game. My friend Priya loves it":            "great game. my friend [x] loves it",
		"my friend priya loves it":                        "my friend [x] loves it",
		"I'm Sam, email me at sam.jones@example.com":      "I'm [x], [x] me at [x]",
		"ring 07700 900123 or 0 7 7 0 0":                  "ring [x] or [x]",
		"we live at 12 Church Lane, Winchester SO23 9AB":  "we live at [x], [x]",
		"we live on church lane near the school":          "we live [x] near the school",
		"I go to Kings School":                            "I go to [x]",
		"see www.example.com/me or find @sparky":          "see [x] or find [x]",
		"Ask Will and May":                                "ask [x] and [x]",
		"my number is one one one":                        "my number is one [x]",
		"the level is well-done but s-a-m-u-e-l is stuck": "the level is well-done but [x] is stuck",
		"Zzyzx":       "",
		"07700900123": "",
		"🎉 👍":         "",
		"":            "",
		"a ＳＡＭ game":  "a [x] game",
	} {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%q) = %q, want %q", in, got, want)
		}
	}
}

// Whatever goes in, only listed words, the mark and a little punctuation come out.
func FuzzRedact(f *testing.F) {
	f.Add("Hi I'm Priya, 14 Acacia Avenue. Call 07700 900123!")
	f.Add("[x][x] Zed’s ] [ <script>alert(1)</script>")
	f.Fuzz(func(t *testing.T, in string) {
		got := Redact(in)
		if len(got) > mostComment+100 {
			t.Errorf("too long: %d", len(got))
		}
		for _, w := range strings.Fields(strings.ReplaceAll(got, gone, " ")) {
			w = strings.ToLower(strings.Trim(w, kept+"'-"))
			for _, part := range strings.FieldsFunc(w, func(r rune) bool { return strings.ContainsRune(kept+"-", r) }) {
				if !everyday[strings.Trim(part, "'")] {
					t.Errorf("Redact(%q) = %q, which keeps %q", in, got, part)
				}
			}
		}
	})
}

func TestIdentify(t *testing.T) {
	const a, b = "0123456789abcdef0123", "fedcba9876543210fedc"
	for _, c := range []struct {
		host, revision, at, want string
		dated                    bool
	}{
		{"", a, "2026-12-30T10:00:00Z", "0123456789ab", true},
		{b, a, "2026-12-30T10:00:00Z", "fedcba987654", false}, // the host's word, and the time is another commit's
		{b, "", "", "fedcba987654", false},
		{"<script>", "", "", "", false},
		{"", "", "", "", false},
	} {
		got, at := identify(c.host, c.revision, c.at)
		if got != c.want || (at != nil) != c.dated {
			t.Errorf("identify(%q, %q) = %q, %v", c.host, c.revision, got, at)
		}
	}
}
