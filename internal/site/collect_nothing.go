package site

import "net/http"

// collectNothing keeps the promise on the privacy page: nothing about anyone is collected. It
// wraps the whole site unless collect.Gate says otherwise.
//
// It holds even if a page or a later feature gets it wrong. The server accepts no data and sets
// no cookies, and the browser is told to let pages send nothing: no fetches, sockets, beacons,
// forms or outside files.
func collectNothing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuseMethod(w, r) {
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
