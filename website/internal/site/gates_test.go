package site

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gameshed/internal/gate"
	"gameshed/internal/gate/mem"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
)

// A game somebody may not open must look exactly like one that isn't there, and nothing made for
// one person may be kept where another could get it.
func TestGates(t *testing.T) {
	home, err := os.ReadFile("../../home.html")
	if err != nil {
		t.Fatal(err)
	}
	page := func(title string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("<title>" + title + "</title>")}
	}
	games := fstest.MapFS{
		"old/index.html": page("Old One"), "old/game.json": {Data: []byte(`{"released": true, "description": "It's old."}`)},
		"new/index.html": page("New One"), "new/shed.svg": {Data: []byte("<svg/>")},
		"members/index.html": page("Members One"), "members/shed.svg": {Data: []byte("<svg/>")}, "members/game.json": {Data: []byte(`{"released": true}`)},
		"broken/index.html": page("Broken One"), "broken/game.json": {Data: []byte(`{"released": tru`)},
	}
	ctx, store, staff, group := context.Background(), mem.New(), ids.New(), ids.New()
	store.Account(staff, false)
	live := &gate.Live{Store: store, Now: time.Now}
	found, err := FindGames(games)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range found {
		live.Declared = append(live.Declared, gate.Declaration{Key: gate.GameKey(g.Folder), Title: g.Title, Open: g.Released})
	}
	live.For(ctx, gate.Viewer{})
	for _, err := range []error{store.SetGate(ctx, gate.Gate{Key: "game.members", Open: true, Tier: 1}), store.AddGroup(ctx, group, "Staff"),
		store.AddMember(ctx, group, staff), store.SetGrant(ctx, gate.Grant{Key: "game.new", Group: group}, true)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	live.Changed()

	collecting, broken := true, false
	h := New(Options{Games: games, Home: string(home), Privacy: []byte("nothing"), Cache: CacheMinute, Members: []Pages{none{}}, Gates: live,
		Collecting: func(context.Context) bool { return collecting },
		Viewer: func(r *http.Request) (gate.Viewer, error) {
			if broken {
				return gate.Viewer{}, errors.New("down")
			}
			if r.Header.Get("X-Staff") == "" {
				return gate.Viewer{}, nil
			}
			return store.Viewer(r.Context(), staff)
		}})
	get := func(path string, asStaff bool) (int, string, string) {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if asStaff {
			r.Header.Set("X-Staff", "yes")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String(), w.Header().Get("Cache-Control")
	}
	needs, missing := messages.Text("site.needs.1", nil), messages.Text("site.not_found", nil)
	const private = "private, no-store"
	for _, c := range []struct {
		path  string
		staff bool
		code  int
		words string
		cache string
	}{
		{"/old/", false, 200, "Old One", CacheMinute},
		{"/old/", true, 200, "Old One", CacheMinute},
		{"/new/", false, 404, missing, private},
		{"/new/shed.svg", false, 404, missing, private},
		{"/new/", true, 200, "New One", private},
		{"/broken/", false, 404, missing, private},
		{"/members/", false, 403, needs, private},
		{"/members/shed.svg", false, 200, "<svg/>", private},
		{"/members/", true, 200, "Members One", private},
		{"/", false, 200, needs, private},
	} {
		code, body, cache := get(c.path, c.staff)
		if code != c.code || !strings.Contains(body, c.words) || cache != c.cache {
			t.Errorf("%s, staff %v: %d %q, want %d %q with %q\n%.200s", c.path, c.staff, code, cache, c.code, c.cache, c.words, body)
		}
	}
	shelf := func(staff bool) string {
		_, body, _ := get("/", staff)
		var out []string
		for _, n := range []string{"Old One", "New One", "Members One", "Broken One"} {
			if strings.Contains(body, n) {
				out = append(out, n)
			}
		}
		return strings.Join(out, ", ")
	}
	if got := shelf(false); got != "Old One, Members One" {
		t.Errorf("a visitor's shelf: %s", got)
	}
	if got := shelf(true); got != "Old One, New One, Members One" {
		t.Errorf("staff's shelf: %s", got)
	}
	broken = true
	if got := shelf(true); got != "Old One, Members One" {
		t.Errorf("when we can't tell who it is: %s", got)
	}
	broken, collecting = false, false
	if code, _, _ := get("/new/", true); code != 404 {
		t.Errorf("staff with collecting off, when nobody is signed in: %d", code)
	}
	if _, _, cache := get("/", false); cache != CacheMinute {
		t.Errorf("the shed with collecting off, the same for everybody: %q", cache)
	}
}

type none struct{ http.Handler }

func (none) Has(*http.Request) bool { return false }

// Every game that is on the live site says it is released, and says what it is.
func TestGamesDescribeThemselves(t *testing.T) {
	games, err := FindGames(os.DirFS("../../games"))
	if err != nil || len(games) < 5 {
		t.Fatalf("%d games, %v", len(games), err)
	}
	for _, g := range games {
		if g.Description == "" || g.Players.Min < 1 || g.Players.Max < g.Players.Min {
			t.Errorf("%s/game.json = %+v", g.Folder, g.About)
		}
	}
}

// The shelf has the shared script only for somebody friends is open to, so that an invitation can
// show there (specs/friends.md). Nobody else's shelf changes.
func TestTheShelfHasTheScriptOnlyForFriends(t *testing.T) {
	home, err := os.ReadFile("../../home.html")
	if err != nil {
		t.Fatal(err)
	}
	ctx, store, me := context.Background(), mem.New(), ids.New()
	store.Account(me, false)
	live := &gate.Live{Store: store, Now: time.Now, Declared: []gate.Declaration{{Key: "feature.friends"}}}
	live.For(ctx, gate.Viewer{})
	const script = `<script src="/lib/shed.js" defer></script>`
	h := New(Options{Games: fstest.MapFS{}, Home: string(home), Privacy: []byte("nothing"), Members: []Pages{none{}}, Gates: live, Script: script,
		Collecting: func(context.Context) bool { return true },
		Viewer: func(r *http.Request) (gate.Viewer, error) {
			if r.Header.Get("X-Me") == "" {
				return gate.Viewer{}, nil
			}
			return store.Viewer(r.Context(), me)
		}})
	has := func(signedIn bool) bool {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if signedIn {
			r.Header.Set("X-Me", "yes")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return strings.Contains(w.Body.String(), script)
	}
	if has(true) || has(false) {
		t.Error("the script is there while friends is closed")
	}
	if err := store.SetGate(ctx, gate.Gate{Key: "feature.friends", Open: true}); err != nil {
		t.Fatal(err)
	}
	live.Changed()
	if !has(true) || has(false) {
		t.Error("the script should be there for somebody signed in, and nobody else")
	}
}
