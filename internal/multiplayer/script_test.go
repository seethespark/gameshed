package multiplayer_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"gameshed/internal/multiplayer"
	"gameshed/internal/site"
	"gameshed/internal/usage"
)

// The library goes to games for two or more, after the shared script, and only while collecting is on.
func TestScript(t *testing.T) {
	const page = "<html><head></head><body></body></html>"
	games := fstest.MapFS{
		"alone/index.html": {Data: []byte(page)}, "alone/game.json": {Data: []byte(`{"released": true, "players": {"min": 1, "max": 1}}`)},
		"pair/index.html": {Data: []byte(page)}, "pair/game.json": {Data: []byte(`{"released": true, "players": {"min": 1, "max": 2}}`)},
		"quiet/index.html": {Data: []byte(page)},
	}
	collecting := true
	h := site.New(site.Options{Games: games, Home: "shed", Privacy: []byte("we collect nothing"), Cache: site.CacheMinute,
		Members: []site.Pages{multiplayer.Pages{}}, Script: usage.Script, Together: multiplayer.Script,
		Collecting: func(context.Context) bool { return collecting }})
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	if got, want := get("/pair/").Body.String(), strings.Replace(page, "</head>", usage.Script+multiplayer.Script+"</head>", 1); got != want {
		t.Errorf("a game for two:\n%s\nwant\n%s", got, want)
	}
	for _, p := range []string{"/alone/", "/quiet/"} {
		if got := get(p).Body.String(); strings.Contains(got, "multiplayer") {
			t.Errorf("%s has the library: %s", p, got)
		}
	}
	lib := get("/lib/multiplayer.js")
	if lib.Code != http.StatusOK || !strings.HasPrefix(lib.Header().Get("Content-Type"), "text/javascript") ||
		lib.Header().Get("ETag") == "" || !strings.Contains(lib.Body.String(), "Shed.multiplayer") {
		t.Errorf("the library: %d %v", lib.Code, lib.Header())
	}
	if got := get("/lib/pretend.js").Code; got != http.StatusNotFound {
		t.Errorf("the pretend network is served: %d", got)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/lib/multiplayer.js", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("a post: %d", w.Code)
	}

	collecting = false
	if got := get("/pair/").Body.String(); got != page {
		t.Errorf("with collecting off: %s", got)
	}
	if got := get("/lib/multiplayer.js").Code; got != http.StatusNotFound {
		t.Errorf("the library with collecting off: %d", got)
	}
}
