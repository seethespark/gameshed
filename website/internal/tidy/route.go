package tidy

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"gameshed/internal/code"
	"gameshed/internal/settings"
)

// Path is where a scheduler starts a run.
const Path = "/cron/tidy"

// KeySecret is the setting whoever starts a run over the web must know.
const KeySecret = "tidy_secret"

const secretLength = 32

// ErrSecretShort is a secret too short to be one.
var ErrSecretShort = code.New("tidy.secret_short", "min", "32")

// Declaration declares the secret. Empty, as it starts, means the route doesn't exist.
var Declaration = settings.Declaration{Key: KeySecret, Scope: settings.ScopeWeb, Kind: settings.KindString, Sensitive: true,
	Validate: func(v string) error {
		if v != "" && len(v) < secretLength {
			return ErrSecretShort.With("min", "32")
		}
		return nil
	}}

// Route starts a run for whoever sends the secret. To anybody else there is nothing here: the site
// answers as it does for any address that doesn't exist.
type Route struct {
	Job interface {
		Run(context.Context) (Run, error)
	}
	Secret func(context.Context) string
}

// Has reports whether this is a request to run, with the right secret.
func (t *Route) Has(r *http.Request) bool {
	if r.URL.Path != Path || r.Method != http.MethodGet && r.Method != http.MethodPost {
		return false
	}
	given, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return false
	}
	secret := t.Secret(r.Context())
	// Hashed first, so the comparison takes the same time whatever the lengths.
	a, b := sha256.Sum256([]byte(given)), sha256.Sum256([]byte(secret))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1 && secret != ""
}

func (t *Route) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	run, err := t.Job.Run(r.Context())
	status := http.StatusOK
	switch {
	case errors.Is(err, ErrBusy):
		status = http.StatusConflict
	case err != nil:
		slog.Error("deleting old records", "err", err)
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"finished": run.Finished != nil, "counts": run.Counts})
}
