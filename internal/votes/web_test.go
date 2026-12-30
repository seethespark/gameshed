package votes_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/gate"
	gates "gameshed/internal/gate/mem"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
	"gameshed/internal/site"
	"gameshed/internal/votes"
	"gameshed/internal/votes/mem"
)

// shed is the real site, with games "aye", "bee" and "cee" on it and "dee" needing an account.
type shed struct {
	t          *testing.T
	h          http.Handler
	store      *mem.Store
	doors      *gates.Store
	live       *gate.Live
	collecting bool
	clock      time.Time
	who        map[string]account.Account
}

func openShed(t *testing.T) *shed {
	home, err := os.ReadFile("../../home.html")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	w := &shed{t: t, collecting: true, clock: now, doors: gates.New(), who: map[string]account.Account{}}
	clock := func() time.Time { return w.clock }
	w.store = &mem.Store{Games: map[string]*time.Time{"aye": ago(100), "bee": ago(100), "cee": ago(100), "dee": ago(100)}, Now: clock}
	games := fstest.MapFS{}
	for _, f := range []string{"aye", "bee", "cee", "dee"} {
		games[f+"/index.html"] = &fstest.MapFile{Data: []byte("<title>Game " + f + "</title>")}
		games[f+"/game.json"] = &fstest.MapFile{Data: []byte(`{"released":true}`)}
	}
	for _, name := range []string{"Sam", "Kit"} {
		a := account.Account{ID: ids.New(), Nickname: name, Child: name == "Kit"}
		w.who[name] = a
		w.doors.Account(a.ID, a.Child)
	}
	w.live = &gate.Live{Store: w.doors, Now: clock, Declared: []gate.Declaration{{Key: votes.Gate}, {Key: "game.dee", Open: true}}}
	w.live.For(ctx, gate.Viewer{})
	w.set(gate.Gate{Key: "game.dee", Open: true, Tier: 2})

	service := &votes.Service{Store: w.store, Now: clock}
	signedIn := func(r *http.Request) (account.Account, bool) {
		a, ok := w.who[r.Header.Get("X-Who")]
		return a, ok
	}
	viewer := func(r *http.Request) (gate.Viewer, error) {
		a, ok := signedIn(r)
		if !ok {
			return gate.Viewer{}, nil
		}
		return w.doors.Viewer(r.Context(), a.ID)
	}
	web := votes.NewWeb(votes.Web{Service: service, Limits: &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: clock},
		Who: func(_ http.ResponseWriter, r *http.Request) (account.Account, bool, error) {
			a, ok := signedIn(r)
			return a, ok, nil
		},
		May: func(r *http.Request, game string, on bool) bool {
			v, err := viewer(r)
			if err != nil {
				return false
			}
			answer := w.live.For(r.Context(), v)
			return answer(votes.Gate, false).Answer == gate.Open && (!on || answer(gate.GameKey(game), true).Answer == gate.Open)
		}})
	w.h = site.New(site.Options{Games: games, Home: string(home), Privacy: []byte("p"), Cache: site.CacheMinute,
		Members: []site.Pages{web}, Gates: w.live, Viewer: viewer, Stars: service,
		Collecting: func(context.Context) bool { return w.collecting }})
	return w
}

func (w *shed) set(g gate.Gate) {
	w.t.Helper()
	if err := w.doors.SetGate(context.Background(), g); err != nil {
		w.t.Fatal(err)
	}
	w.live.Changed()
}

// opened opens the gate to anybody signed in.
func (w *shed) opened() *shed { w.set(gate.Gate{Key: votes.Gate, Open: true, Tier: 1}); return w }

func (w *shed) do(method, path, who string, form ...string) (int, string, http.Header) {
	values := url.Values{}
	for i := 0; i+1 < len(form); i += 2 {
		values.Set(form[i], form[i+1])
	}
	r := httptest.NewRequest(method, path, strings.NewReader(values.Encode()))
	r.Header.Set("X-Who", who)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	out := httptest.NewRecorder()
	w.h.ServeHTTP(out, r)
	return out.Code, out.Body.String(), out.Header()
}

func (w *shed) star(who, game, want string) int {
	w.t.Helper()
	code, _, h := w.do("POST", "/star", who, "game", game, "star", want)
	if code == http.StatusSeeOther && h.Get("Location") != "/#star-"+game {
		w.t.Errorf("sent on to %q", h.Get("Location"))
	}
	return code
}

var onShelf = regexp.MustCompile(`<a href="/([a-z]+)/"`)

func (w *shed) order(who string) string {
	w.t.Helper()
	code, body, _ := w.do("GET", "/", who)
	if code != 200 {
		w.t.Fatalf("the shed = %d", code)
	}
	var out []string
	for _, m := range onShelf.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return strings.Join(out, " ")
}

var form = regexp.MustCompile(`name="game" value="([a-z]+)"><input type="hidden" name="star" value="(yes|no)"`)

// buttons are the stars offered to somebody, as game=what a press would do.
func (w *shed) buttons(who string) string {
	_, body, _ := w.do("GET", "/", who)
	var out []string
	for _, m := range form.FindAllStringSubmatch(body, -1) {
		out = append(out, m[1]+"="+m[2])
	}
	return strings.Join(out, " ")
}

func is[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestTheGateStartsShut(t *testing.T) {
	w := openShed(t)
	is(t, "Sam's buttons", w.buttons("Sam"), "")
	is(t, "a star", w.star("Sam", "bee", "yes"), http.StatusNotFound)
	is(t, "the order", w.order("Sam"), "aye bee cee dee")
}

func TestStarsAndTheirOrder(t *testing.T) {
	w := openShed(t).opened()
	is(t, "a visitor's buttons", w.buttons(""), "")
	is(t, "Sam's buttons: none for a locked game", w.buttons("Sam"), "aye=yes bee=yes cee=yes")

	is(t, "a child's star", w.star("Kit", "cee", "yes"), http.StatusSeeOther)
	is(t, "Sam's star", w.star("Sam", "cee", "yes"), http.StatusSeeOther)
	is(t, "Sam's other", w.star("Sam", "bee", "yes"), http.StatusSeeOther)
	is(t, "Sam's buttons at once, in the order kept for a minute", w.buttons("Sam"), "aye=yes bee=no cee=no")
	w.clock = w.clock.Add(2 * time.Minute)
	for _, who := range []string{"", "Sam", "Kit"} {
		is(t, who+"'s order", w.order(who), "cee bee aye dee")
	}
	// The counts are never on the shelf.
	_, body, _ := w.do("GET", "/", "")
	if strings.Contains(body, "name=\"star\"") {
		t.Error("a visitor was offered a star")
	}

	is(t, "taking it back", w.star("Sam", "bee", "no"), http.StatusSeeOther)
	is(t, "Sam's buttons then", w.buttons("Sam"), "cee=no bee=yes aye=yes")

	// A newly released game goes to the front.
	w.store.Games["aye"] = ago(2)
	w.clock = w.clock.Add(2 * time.Minute)
	is(t, "with a new game", w.order(""), "aye cee bee dee")
}

func TestWhoMayStarWhat(t *testing.T) {
	w := openShed(t).opened()
	is(t, "a visitor", w.star("", "bee", "yes"), http.StatusUnauthorized)
	is(t, "a locked game", w.star("Sam", "dee", "yes"), http.StatusNotFound)
	is(t, "no such game", w.star("Sam", "zed", "yes"), http.StatusNotFound)
	is(t, "neither yes nor no", w.star("Sam", "bee", ""), http.StatusNotFound)
	code, _, _ := w.do("GET", "/star", "Sam")
	is(t, "a GET", code, http.StatusMethodNotAllowed)

	r := httptest.NewRequest("POST", "/star", strings.NewReader("game=bee&star=yes"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set("X-Who", "Sam")
	out := httptest.NewRecorder()
	w.h.ServeHTTP(out, r)
	is(t, "from another site", out.Code, http.StatusForbidden)

	if mine, err := w.store.Of(context.Background(), w.who["Sam"].ID); err != nil || len(mine) != 0 {
		t.Errorf("Sam's stars = %v, %v", mine, err)
	}
}

func TestWhileNothingIsCollected(t *testing.T) {
	w := openShed(t).opened()
	w.star("Sam", "cee", "yes")
	w.collecting = false
	w.clock = w.clock.Add(2 * time.Minute)
	is(t, "the order", w.order("Sam"), "aye bee cee dee")
	is(t, "buttons", w.buttons("Sam"), "")
	code, _, _ := w.do("POST", "/star", "Sam", "game", "bee", "star", "yes")
	is(t, "a star", code, http.StatusMethodNotAllowed)
}

func TestTheShelfStaysUpWithNoDatabase(t *testing.T) {
	w := openShed(t).opened()
	w.star("Sam", "cee", "yes")
	w.clock = w.clock.Add(2 * time.Minute)
	is(t, "the order", w.order(""), "cee aye bee dee")
	w.store.Err = errors.New("down")
	w.clock = w.clock.Add(2 * time.Minute)
	is(t, "with no database", w.order(""), "aye bee cee dee")
	// Somebody signed in gets no buttons, as what they have starred isn't known.
	is(t, "Sam's buttons", w.buttons("Sam"), "")
	is(t, "Sam's order", w.order("Sam"), "aye bee cee dee")
	code, body, _ := w.do("POST", "/star", "Sam", "game", "bee", "star", "yes")
	is(t, "a star", code, http.StatusInternalServerError)
	if !strings.Contains(body, messages.Text("error.unexpected", nil)) {
		t.Error("no words for the failure")
	}
}
