// Package nickname decides which names people may go by. It is the only name others see, and many
// of those others are children.
package nickname

import (
	_ "embed"
	"strings"
	"unicode"

	"gameshed/internal/code"
)

// Max is the longest nickname, in characters. MaxDigits leaves room for a year, and none for a phone
// number: a name must not carry a message.
const (
	Max       = 24
	MaxDigits = 4
)

var (
	// ErrShape is an empty or over-long name, or one with characters that aren't allowed.
	ErrShape = code.New("nickname.shape", "max", "24")
	// ErrDigits is a name with too many numbers in it.
	ErrDigits = code.New("nickname.digits", "max", "4")
	// ErrBlocked is a name with a word we don't allow.
	ErrBlocked = code.New("nickname.blocked")
)

//go:embed blocked.txt
var list string

var words, phrases = func() (map[string]bool, []string) {
	w, p := map[string]bool{}, []string{}
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		joined := squash(line)
		w[joined] = true
		if len(joined) >= 6 {
			p = append(p, joined)
		}
	}
	return w, p
}()

// Clean trims a name and checks it. Letters of any language, digits, spaces and - ' . _ are
// allowed: no emoji, as they look different everywhere, and nothing that could pass for markup.
func Clean(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := len([]rune(name)); n < 1 || n > Max {
		return "", ErrShape
	}
	letters, digits := false, 0
	for _, r := range name {
		if unicode.IsDigit(r) {
			digits++
		}
		letters = letters || unicode.IsLetter(r) || unicode.IsDigit(r)
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && !strings.ContainsRune(" -'._", r) {
			return "", ErrShape
		}
	}
	if !letters {
		return "", ErrShape
	}
	if digits > MaxDigits {
		return "", ErrDigits
	}
	if Blocked(name) {
		return "", ErrBlocked
	}
	return name, nil
}

// Blocked reports whether a name has a word we don't allow, for a nickname or a username. It looks for a word on its own, the whole name with its spaces and dots removed, and longer
// words anywhere. Short words are only matched whole: otherwise nobody could be from Scunthorpe.
func Blocked(name string) bool {
	all := squash(name)
	if words[all] {
		return true
	}
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if words[squash(w)] {
			return true
		}
	}
	for _, p := range phrases {
		if strings.Contains(all, p) {
			return true
		}
	}
	return false
}

var lookalike = strings.NewReplacer("0", "o", "1", "i", "3", "e", "4", "a", "5", "s", "7", "t")

// squash reduces a name to bare letters, with digits read as the letters they stand in for.
func squash(s string) string {
	s = lookalike.Replace(strings.ToLower(s))
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}
