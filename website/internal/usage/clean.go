package usage

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const messageLength = 200

var (
	// Addresses of every kind: web, email and internet.
	addresses = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://\S+`),
		regexp.MustCompile(`(?i)\b(?:www\.|data:|blob:)\S+`),
		regexp.MustCompile(`\S+@\S+`),
		regexp.MustCompile(`(?i)\b[0-9a-f]{0,4}(?::[0-9a-f]{0,4}){3,}`), // IPv6
	}
	digits = regexp.MustCompile(`[0-9]+(?:[.:,][0-9]+)*`)
)

// Clean makes an error's message safe to keep: one short line with quoted words, numbers and
// addresses taken out, as any of them may be what a player typed.
func Clean(message string) string {
	message = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, message)), " ")
	message = unquote([]rune(message))
	for _, a := range addresses {
		message = a.ReplaceAllString(message, "…")
	}
	message = digits.ReplaceAllString(message, "#")
	if r := []rune(message); len(r) > messageLength {
		message = string(r[:messageLength])
	}
	return message
}

// unquote replaces whatever is inside quotation marks. An apostrophe between two letters isn't
// one, and a mark that never closes takes the rest of the line with it.
func unquote(r []rune) string {
	closes := map[rune]rune{'\'': '\'', '"': '"', '`': '`', '‘': '’', '“': '”', '«': '»'}
	apostrophe := func(i int) bool {
		return (r[i] == '\'' || r[i] == '’') && i > 0 && i+1 < len(r) && unicode.IsLetter(r[i-1]) && unicode.IsLetter(r[i+1])
	}
	var out strings.Builder
	for i := 0; i < len(r); i++ {
		end, quote := closes[r[i]]
		if !quote || apostrophe(i) {
			out.WriteRune(r[i])
			continue
		}
		j := i + 1
		for j < len(r) && (r[j] != end || apostrophe(j)) {
			j++
		}
		out.WriteString("‘…’")
		i = j
	}
	return out.String()
}

// Position is where in our own code a fault was, or nothing. A game is one page, so anything else
// a browser names is not ours to keep.
func Position(game, file string, line, column int) string {
	switch file {
	case "/" + game + "/", "/" + game + "/index.html":
		file = "index.html"
	case "/lib/shed.js", "/lib/multiplayer.js":
		file = file[1:]
	default:
		return ""
	}
	if line < 0 || line > 10_000_000 || column < 0 || column > 10_000_000 {
		return ""
	}
	return fmt.Sprintf("%s:%d:%d", file, line, column)
}

// Browser is the family a User-Agent belongs to, which is all that is kept of it.
func Browser(userAgent string) string {
	for _, f := range [][2]string{
		{"Edg", "Edge"}, {"SamsungBrowser", "Samsung"}, {"OPR/", "Opera"}, {"Firefox", "Firefox"}, {"FxiOS", "Firefox"},
		{"Chrome", "Chrome"}, {"CriOS", "Chrome"}, {"Safari", "Safari"},
	} {
		if strings.Contains(userAgent, f[0]) {
			return f[1]
		}
	}
	return "other"
}
