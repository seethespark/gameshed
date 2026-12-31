package insights

import (
	_ "embed"
	"regexp"
	"strings"
	"unicode"
)

// A list of names to take out could never be whole, so it is the other way round: a comment keeps
// only the words on a list of everyday ones, and everything else goes (specs/insights.md).
//
//go:embed words.txt
var wordList string

var everyday = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(wordList) {
		m[w] = true
	}
	return m
}()

const (
	gone        = "[x]"
	mostComment = 300 // characters kept of one
	// kept is the only punctuation a comment keeps.
	kept = ".,!?;:()"
)

// Whole things that go before anything is looked at word by word, as their parts may be everyday
// words.
var wholly = []*regexp.Regexp{
	regexp.MustCompile(`\S+@\S+`), // email addresses and handles
	regexp.MustCompile(`(?i)\b(https?://|www\.)\S+`),
	regexp.MustCompile(`(?i)\b[a-z0-9-]+(\.[a-z0-9-]+)*\.(com|co|uk|net|org|io|fun|gg|me|tv)\b\S*`),
	regexp.MustCompile(`(?i)\b[a-z]{1,2}[0-9][a-z0-9]?\s*[0-9][a-z]{2}\b`), // postcodes
	// A house number and what follows it, or what comes before a kind of street.
	regexp.MustCompile(`(?i)\b[0-9]+[a-z]?,?(\s+[\pL'-]+){0,3}\s+(street|st|road|rd|lane|avenue|ave|close|drive|way|crescent|court|place|gardens|terrace|grove|hill|walk)\b`),
	regexp.MustCompile(`(?i)\b([\pL'-]+\s+){1,2}(street|road|lane|avenue|crescent|terrace|grove|gardens)\b`),
}

var token = regexp.MustCompile(`\[x\]|[\pL\pN_'-]+|\S`)

// Redact makes a comment safe to answer: names, addresses, numbers and anything else not on the
// list become [x]. It is empty if nothing of the comment would be left.
func Redact(comment string) string {
	s := strings.NewReplacer("’", "'", "‘", "'").Replace(comment)
	for _, re := range wholly {
		s = re.ReplaceAllString(s, " "+gone+" ")
	}
	var out strings.Builder
	start, last, words, length := true, "", 0, 0
	for _, t := range token.FindAllString(s, -1) {
		if len(t) == 1 && strings.Contains(kept, t) {
			out.WriteString(t)
			start = start || t == "." || t == "!" || t == "?"
			last = t
			continue
		}
		word, isWord := gone, t != gone && strings.ContainsFunc(t, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) })
		if !isWord && t != gone {
			continue // a symbol or a picture
		}
		if isWord && allowed(t, start) {
			word = strings.ToLower(t)
			if word == "i" || strings.HasPrefix(word, "i'") {
				word = "I" + word[1:]
			}
		}
		start = false
		// "one one one" is a number read out.
		if word == "one" && (last == "one" || last == gone) {
			word = gone
		}
		if word == gone && last == gone {
			continue
		}
		if length+len(word) > mostComment {
			break
		}
		if out.Len() > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(word)
		length, last = out.Len(), word
		if word != gone {
			words++
		}
	}
	if words == 0 {
		return ""
	}
	return out.String()
}

// allowed says whether a word may stay. A capital in the middle of a sentence is likely a name,
// even of an everyday word such as Will.
func allowed(t string, start bool) bool {
	lower := strings.ToLower(t)
	first := []rune(t)[0]
	if unicode.IsUpper(first) && !start && lower != "i" && !strings.HasPrefix(lower, "i'") {
		return false
	}
	lower = strings.Trim(lower, "'-")
	if everyday[lower] {
		return true
	}
	parts := strings.Split(lower, "-")
	for _, p := range parts {
		if !everyday[p] {
			return false
		}
	}
	return len(parts) == 2 // "well-done", but not letters strung together
}
