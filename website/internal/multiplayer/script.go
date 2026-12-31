// Package multiplayer serves the browser library for playing together (specs/multiplayer-library.md).
// It holds nothing about anyone, and like the shared script it is served only while collecting is on.
package multiplayer

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"net/http"
	"time"

	"gameshed/internal/messages"
)

// Only the library: pretend.js beside it is for tests.
//
//go:embed lib/multiplayer.js
var library []byte

const path = "/lib/multiplayer.js"

// Script is the line the site adds, after the shared script, to a game for two or more.
const Script = `<script src="` + path + `" defer></script>`

var tag = func() string {
	sum := sha256.Sum256(library)
	return `"` + hex.EncodeToString(sum[:8]) + `"`
}()

// Pages is the library's address.
type Pages struct{}

// Has reports whether a request is for the library.
func (Pages) Has(r *http.Request) bool { return r.URL.Path == path }

func (Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, messages.Text("site.method_not_allowed", nil), http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=0, s-maxage=60, must-revalidate")
	w.Header().Set("ETag", tag)
	http.ServeContent(w, r, "multiplayer.js", time.Time{}, bytes.NewReader(library))
}
