package password

import (
	"bufio"
	"context"
	"crypto/sha1"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"gameshed/internal/code"
)

// ErrKnown is a password attackers already have on their lists.
var ErrKnown = code.New("password.known")

// common is every password of 8 characters or more in the NCSC's list of the 100,000 most used,
// lower-cased. Taken from SecLists (MIT licence).
//
//go:embed common.txt
var common string

// It is read the first time it is wanted, as most copies of the server never need it.
var commonSet = sync.OnceValue(func() map[string]bool {
	m := map[string]bool{}
	for _, p := range strings.Fields(common) {
		m[p] = true
	}
	return m
})

// Checker refuses known passwords, asking Have I Been Pwned about breaches.
type Checker struct {
	URL    string // for tests; empty means the real one
	Client *http.Client
}

const pwnedURL = "https://api.pwnedpasswords.com/range/"

// Check returns ErrTooShort or ErrKnown, or nil. personal is what the person just told us, such
// as their address, which makes a poor password too.
//
// Only the first five characters of the password's SHA-1 leave the server, and the reply is
// padded, so neither the service nor anyone watching learns which password it was. If the service
// can't be reached, the built-in list stands alone: a breach check that is down must not stop
// people joining.
func (c Checker) Check(ctx context.Context, password string, personal ...string) error {
	if len([]rune(password)) < MinLength {
		return errWeak
	}
	lower := strings.ToLower(strings.TrimSpace(password))
	if commonSet()[lower] || repetitive(lower) {
		return ErrKnown
	}
	for _, p := range personal {
		if p != "" && lower == strings.ToLower(strings.TrimSpace(p)) {
			return ErrKnown
		}
	}
	found, err := c.pwned(ctx, password)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err // without the address, which holds part of the hash
		}
		slog.Warn("the breached-password service can't be reached; using the built-in list", "err", err)
		return nil
	}
	if found {
		return ErrKnown
	}
	return nil
}

// repetitive reports a short piece repeated to make up the length: "passwordpassword", "aaaa…".
func repetitive(p string) bool {
	for n := 1; n <= len(p)/2 && n <= 8; n++ {
		if strings.HasPrefix(strings.Repeat(p[:n], len(p)/n+1), p) {
			return true
		}
	}
	return false
}

func (c Checker) pwned(ctx context.Context, password string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	sum := sha1.Sum([]byte(password))
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	base, client := c.URL, c.Client
	if base == "" {
		base = pwnedURL
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+hash[:5], nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Add-Padding", "true")
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, &statusError{resp.Status}
	}
	lines := bufio.NewScanner(io.LimitReader(resp.Body, 1<<20))
	for lines.Scan() {
		suffix, count, _ := strings.Cut(strings.TrimSpace(lines.Text()), ":")
		if suffix == hash[5:] && count != "0" { // padding lines have a count of 0
			return true, nil
		}
	}
	return false, lines.Err()
}

type statusError struct{ status string }

func (e *statusError) Error() string { return "it answered " + e.status }
