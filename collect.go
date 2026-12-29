package main

import (
	_ "embed"
	"net/http"
)

// collectNothing keeps the promise on the privacy page: nothing about anyone is
// collected. It wraps everything, always, until there is a database to hold the
// collect_data setting (GS5). From then on it is lifted only when that setting is
// read and is true: no database, no row or any error means it stays.
//
// It holds even if a page or a later feature gets it wrong. The server accepts no
// data and sets no cookies, and the browser is told to let pages send nothing: no
// fetches, sockets, beacons, forms or outside files.
func collectNothing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self' 'unsafe-inline' data: blob:; connect-src 'none'; form-action 'none'")
		next.ServeHTTP(&cookieless{ResponseWriter: w}, r)
	})
}

// cookieless drops any cookie just before the headers go out.
type cookieless struct{ http.ResponseWriter }

func (c *cookieless) WriteHeader(status int) {
	c.Header().Del("Set-Cookie")
	c.ResponseWriter.WriteHeader(status)
}

func (c *cookieless) Write(b []byte) (int, error) {
	c.Header().Del("Set-Cookie") // no effect once the headers have gone
	return c.ResponseWriter.Write(b)
}

// privacyPage describes the site while it collects nothing. Collecting must not be
// turned on until docs/privacy is signed off and this page says what is collected.
//
//go:embed privacy.html
var privacyPage []byte
