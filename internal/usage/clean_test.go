package usage_test

import (
	"strings"
	"testing"

	"gameshed/internal/usage"
)

// Messages can hold what a player typed.
func TestCleaningAMessage(t *testing.T) {
	for in, want := range map[string]string{
		"Uncaught TypeError: Cannot read properties of undefined (reading 'Sam Smith')": "Uncaught TypeError: Cannot read properties of undefined (reading ‘…’)",
		`SyntaxError: Unexpected token 'h', "hello mum" is not valid JSON`:              "SyntaxError: Unexpected token ‘…’, ‘…’ is not valid JSON",
		"can't find the duck's `secret name`":                                           "can't find the duck's ‘…’",
		"bad name 'O'Brien of Acacia Avenue' given":                                     "bad name ‘…’ given",
		"cut off \"my home is":                                                          "cut off ‘…’",
		"a curly “Sam Smith” and ‘Jo’":                                                  "a curly ‘…’ and ‘…’",
		"write to sam.smith+x@example.co.uk now":                                        "write to … now",
		"failed to fetch https://example.com/u/sam?q=1":                                 "failed to fetch …",
		"see www.example.com/sam":                                                       "see …",
		"refused by 192.168.1.20:8080 and fe80::1ff:fe23:4567:890a":                     "refused by # and …",
		"index 12345 of -4.5 in layer2":                                                 "index # of -# in layer#",
		"two\nlines\tand\x00controls":                                                   "two lines and controls",
	} {
		if got := usage.Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
	long := usage.Clean(strings.Repeat("é", 1000))
	if n := len([]rune(long)); n != 200 {
		t.Errorf("%d characters kept", n)
	}
}

func TestPositionIsOnlyOurOwnFiles(t *testing.T) {
	for _, c := range []struct {
		file      string
		line, col int
		want      string
	}{
		{"/moth/", 10, 4, "index.html:10:4"},
		{"/moth/index.html", 10, 4, "index.html:10:4"},
		{"/lib/shed.js", 1, 2, "lib/shed.js:1:2"},
		{"/lib/multiplayer.js", 3, 4, "lib/multiplayer.js:3:4"},
		{"/golf/", 10, 4, ""},
		{"/moth/?name=sam", 10, 4, ""},
		{"Sam Smith", 10, 4, ""},
		{"/moth/", -1, 4, ""},
		{"/moth/", 1, 100_000_000, ""},
	} {
		if got := usage.Position("moth", c.file, c.line, c.col); got != c.want {
			t.Errorf("Position(%q, %d, %d) = %q, want %q", c.file, c.line, c.col, got, c.want)
		}
	}
}

func TestBrowserFamily(t *testing.T) {
	for agent, want := range map[string]string{
		"Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36":           "Chrome",
		"Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36 Edg/140.0": "Edge",
		"Mozilla/5.0 (Linux; Android 10) AppleWebKit/537.36 SamsungBrowser/28.0 Chrome/130.0 Mobile Safari/537.36":  "Samsung",
		"Mozilla/5.0 (iPhone) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1":     "Safari",
		"Mozilla/5.0 (iPhone) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/140.0 Mobile Safari/604.1":             "Chrome",
		"Mozilla/5.0 (X11; Linux) Gecko/20100101 Firefox/140.0":                                                     "Firefox",
		"curl/8": "other",
	} {
		if got := usage.Browser(agent); got != want {
			t.Errorf("Browser(%q) = %q, want %q", agent, got, want)
		}
	}
}
