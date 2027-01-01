// Package site serves the shed, its games and the privacy page.
package site

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gameshed/internal/gate"
	"gameshed/internal/messages"
	"gameshed/internal/votes"
)

const (
	// CacheNever makes an edited game show up on refresh.
	CacheNever = "no-cache"
	// CacheDay lets the host's CDN keep a copy for a day, while browsers check each time. Vercel
	// starts each deployment with an empty cache, so none goes stale.
	CacheDay = "public, max-age=0, s-maxage=86400, must-revalidate"
	// CacheMinute is for a site with a database: turning collecting off must reach every page
	// within about a minute, and a copy in a CDN would keep the old rules.
	CacheMinute = "public, max-age=0, s-maxage=60, must-revalidate"
)

// cacheNobody is for anything that depends on who is asking.
const cacheNobody = "private, no-store"

// Options is what the site is made of.
type Options struct {
	Games   fs.FS  // folders, each a game if it has an index.html
	Home    string // the shed: a template given the games for its shelves
	Icons   fs.FS  // favicon.ico and favicon.svg
	Privacy []byte
	Cache   string
	// Members serves the pages for joining, signing in and looking after the site.
	Members []Pages
	// Script is added to each game's page while collecting is allowed: the shared script
	// (specs/usage.md). The game's file is never changed.
	Script string
	// Together is added after Script to games for two or more: the library for playing together
	// (specs/multiplayer-library.md).
	Together string
	// Always are served whether or not collecting is on: what must go on happening when it stops.
	Always []Pages
	// Gates decide who may open each game. Nil opens every game to everybody, for a developer's
	// machine with no database.
	Gates *gate.Live
	// Viewer is who is asking, once collecting is allowed. Nil, or an error, is a visitor.
	Viewer func(*http.Request) (gate.Viewer, error)
	// Collecting reports whether anything about people may be collected. Nil means never.
	Collecting func(context.Context) bool
	// Stars are the votes on games, which order the shelf (specs/shelf.md). Nil means none.
	Stars *votes.Service
	// Multiplayer is the multiplayer service's address, as set now: the one other place a page
	// may connect to while collecting is on. Nil, or empty, is none.
	Multiplayer func(context.Context) string
	// Development allows that address to be ws:// on this machine.
	Development bool
}

// Pages are pages that hold something about people, so they exist only while collecting is allowed.
type Pages interface {
	http.Handler
	Has(*http.Request) bool
}

// shed is what the home page is drawn from.
type shed struct {
	Games   []shelved
	Members bool
	// SignedIn shows the way to say that something is wrong, and Feedback the way to say what you
	// think (specs/feedback.md).
	SignedIn, Feedback bool
	// Stars gives each game that can be played a button for one.
	Stars bool
	// Script is the shared script, only for somebody friends is open to.
	Script template.HTML
}

// Layout is how the inside of the shed is arranged, for the number of games on its shelves
// (specs/shelf.md). Stars need more height, so with them the shelves scroll sooner.
func (s shed) Layout() string {
	var out []string
	n := len(s.Games)
	if n > 2 {
		out = append(out, "rows")
	}
	switch {
	case n > 5 || s.Stars && n > 2:
		out = append(out, "many")
	case n == 5:
		out = append(out, "five")
	}
	if s.Stars {
		out = append(out, "starry")
	}
	return strings.Join(out, " ")
}

// shelved is a game as one visitor sees it on the shelf.
type shelved struct {
	Game
	Locked string // why it can't be opened, in words, if it can't
	// Starred is whether this player has given it their star. StarWord is what the button says
	// and StarLabel what it is called, when the shed has Stars.
	Starred             bool
	StarWord, StarLabel string
}

type membersOpen struct{}

// Game is one game on the shelf.
type Game struct {
	Folder string
	Title  string
	HasArt bool // has a shed.svg to stand on the shelf in place of a plain box
	About
}

// About is a game's game.json. Without one, a game isn't released.
type About struct {
	Description string `json:"description"`
	Released    bool   `json:"released"` // whether its gate starts open
	Button      string `json:"button"`   // the corner the feedback button should try first
	Players     struct {
		Min int `json:"min"`
		Max int `json:"max"`
		// KeepHours is how long a game played with friends waits for somebody to come back.
		KeepHours int `json:"keep_hours"`
	} `json:"players"`
}

var titleTag = regexp.MustCompile(`(?is)<title>(.*?)</title>`)

// FindGames lists the top-level folders under root that hold an index.html.
func FindGames(root fs.FS) ([]Game, error) {
	entries, err := fs.ReadDir(root, ".")
	if err != nil {
		return nil, err
	}
	var games []Game
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		page, err := fs.ReadFile(root, path.Join(e.Name(), "index.html"))
		if err != nil {
			continue // no page yet, so not playable
		}
		title := e.Name()
		if m := titleTag.FindSubmatch(page); m != nil {
			if t := strings.TrimSpace(html.UnescapeString(string(m[1]))); t != "" {
				title = t
			}
		}
		_, err = fs.Stat(root, path.Join(e.Name(), "shed.svg"))
		g := Game{Folder: e.Name(), Title: title, HasArt: err == nil}
		if b, err := fs.ReadFile(root, path.Join(e.Name(), "game.json")); err == nil {
			if err := json.Unmarshal(b, &g.About); err != nil {
				slog.Error("a game.json can't be read, so its game isn't released", "game", g.Folder, "err", err)
				g.About = About{}
			}
		}
		games = append(games, g)
	}
	return games, nil
}

// New serves the shed at /, its icons, /privacy, and each game at /<folder>/. Nothing else is
// reachable: not the repository root, and not dotfiles.
func New(o Options) http.Handler {
	files := http.FileServerFS(o.Games)
	landing := template.Must(template.New("home").Parse(o.Home))

	pages := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuseMethod(w, r) {
			return
		}
		games, err := FindGames(o.Games)
		if err != nil {
			slog.Error("listing the games", "err", err)
			fail(w, http.StatusInternalServerError, "site.games_unavailable")
			return
		}
		signedInPossible := r.Context().Value(membersOpen{}) != nil
		decide := func(Game) gate.Decision { return gate.Decision{Answer: gate.Open} }
		var viewer gate.Viewer
		var feedbackOpen, friendsOpen bool
		var starring, ordered bool
		if o.Gates != nil {
			viewer = o.viewer(r, signedInPossible)
			answer := o.Gates.For(r.Context(), viewer)
			feedbackOpen = !viewer.Account.IsZero() && answer("feature.feedback", false).Answer == gate.Open
			friendsOpen = !viewer.Account.IsZero() && answer("feature.friends", false).Answer == gate.Open
			decide = func(g Game) gate.Decision { return answer(gate.GameKey(g.Folder), g.Released) }
			if o.Stars != nil && signedInPossible {
				// The order is the same for everybody the stars aren't hidden from, visitors
				// included. Only those signed in may give one.
				votesAre := answer(votes.Gate, false).Answer
				ordered = votesAre != gate.Closed
				starring = votesAre == gate.Open && !viewer.Account.IsZero()
			}
		}
		switch {
		case r.URL.Path == "/":
			w.Header().Set("Cache-Control", o.Cache)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if signedInPossible {
				w.Header().Set("Cache-Control", cacheNobody) // what is on the shelf depends on who is looking
			}
			view := shed{Members: signedInPossible, SignedIn: !viewer.Account.IsZero(), Feedback: feedbackOpen}
			if signedInPossible && friendsOpen {
				// So that a friend's invitation shows here too (specs/friends.md).
				view.Script = template.HTML(o.Script)
			}
			if ordered {
				games = o.inOrder(r.Context(), games)
			}
			var starred map[string]bool
			if starring {
				var err error
				if starred, err = o.Stars.Starred(r.Context(), viewer.Account); err != nil {
					slog.Warn("a player's stars can't be read, so there are no buttons", "err", err)
				}
				view.Stars = starred != nil
			}
			for _, g := range games {
				switch d := decide(g); d.Answer {
				case gate.Open:
					x := shelved{Game: g}
					if view.Stars {
						x.Starred = starred[g.Folder]
						word, label := "votes.word", "votes.give"
						if x.Starred {
							word, label = "votes.word.starred", "votes.take"
						}
						x.StarWord = messages.Text(word, nil)
						x.StarLabel = messages.Text(label, map[string]string{"game": g.Title})
					}
					view.Games = append(view.Games, x)
				case gate.Locked:
					view.Games = append(view.Games, shelved{Game: g, Locked: why(d.Needs)})
				}
			}
			if err := landing.Execute(w, view); err != nil {
				slog.Error("rendering the shed", "err", err)
			}
		case r.URL.Path == "/favicon.ico" || r.URL.Path == "/favicon.svg":
			w.Header().Set("Cache-Control", o.Cache)
			http.ServeFileFS(w, r, o.Icons, path.Base(r.URL.Path))
		case r.URL.Path == "/privacy":
			w.Header().Set("Cache-Control", o.Cache)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if signedInPossible {
				// Only a test copy can get here: gameshed-admin won't turn collecting on in
				// production until the real page is written and signed off (GS4).
				io.WriteString(w, messages.Text("site.privacy_testing", nil))
				return
			}
			w.Write(o.Privacy)
		default:
			g, ok := gameAt(r.URL.Path, games)
			if !ok {
				fail(w, http.StatusNotFound, "site.not_found")
				return
			}
			// Only what every visitor may have goes in a shared cache.
			cache := o.Cache
			if o.Gates != nil && o.Gates.For(r.Context(), gate.Viewer{})(gate.GameKey(g.Folder), g.Released).Answer != gate.Open {
				cache = cacheNobody
			}
			w.Header().Set("Cache-Control", cache)
			switch d := decide(g); {
			case d.Answer == gate.Open && signedInPossible && o.Script != "" && r.URL.Path == "/"+g.Folder+"/":
				o.serveWithScript(w, r, g)
			case d.Answer == gate.Open, d.Answer == gate.Locked && r.URL.Path == "/"+g.Folder+"/shed.svg":
				files.ServeHTTP(w, r)
			case d.Answer == gate.Locked:
				lockedPage(w, g, why(d.Needs), signedInPossible)
			default:
				fail(w, http.StatusNotFound, "site.not_found")
			}
		}
	})

	nothing := collectNothing(pages)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, a := range o.Always {
			if a.Has(r) {
				a.ServeHTTP(w, r)
				return
			}
		}
		if o.Collecting != nil && o.Collecting(r.Context()) {
			// Pages with a policy of their own replace this one.
			w.Header().Set("Content-Security-Policy", o.policy(r.Context()))
			for _, m := range o.Members {
				if m.Has(r) {
					m.ServeHTTP(w, r)
					return
				}
			}
			if len(o.Members) > 0 {
				r = r.WithContext(context.WithValue(r.Context(), membersOpen{}, true))
			}
			pages.ServeHTTP(w, r)
			return
		}
		nothing.ServeHTTP(w, r)
	})
}

var headEnd = regexp.MustCompile(`(?i)</head>`)

// inOrder is the games as the stars arrange them.
func (o Options) inOrder(ctx context.Context, games []Game) []Game {
	folders, by := make([]string, len(games)), map[string]Game{}
	for i, g := range games {
		folders[i], by[g.Folder] = g.Folder, g
	}
	for i, folder := range o.Stars.Order(ctx, folders) {
		games[i] = by[folder]
	}
	return games
}

// serveWithScript is a game's page with the script added, on an existing line so that the lines
// of an error stay right. It has an ETag of what is sent and no date: a browser holding the page
// with the script, or without it, is then never told that the other is unchanged.
func (o Options) serveWithScript(w http.ResponseWriter, r *http.Request, g Game) {
	page, err := fs.ReadFile(o.Games, path.Join(g.Folder, "index.html"))
	if err != nil {
		slog.Error("reading a game", "game", g.Folder, "err", err)
		fail(w, http.StatusNotFound, "site.not_found")
		return
	}
	at := len(page)
	if m := headEnd.FindIndex(page); m != nil {
		at = m[0]
	}
	script := o.Script
	if g.Players.Max >= 2 {
		script += o.Together
	}
	out := slices.Concat(page[:at], []byte(script), page[at:])
	// The policy is part of the tag, so that a browser holding the page is sent it afresh, with
	// its new header, when the multiplayer address changes.
	sum := sha256.Sum256(slices.Concat(out, []byte(w.Header().Get("Content-Security-Policy"))))
	w.Header().Set("ETag", `"`+hex.EncodeToString(sum[:8])+`"`)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(out))
}

func (o Options) viewer(r *http.Request, signedInPossible bool) gate.Viewer {
	if !signedInPossible || o.Viewer == nil {
		return gate.Viewer{}
	}
	v, err := o.Viewer(r)
	if err != nil {
		slog.Warn("can't tell who this is, so they are a visitor", "err", err)
		return gate.Viewer{}
	}
	return v
}

// Tiers' names are in the catalogue, by position.
func why(tier int) string { return messages.Text("site.needs."+strconv.Itoa(tier), nil) }

var locked = template.Must(template.New("locked").Parse(`<!DOCTYPE html>
<html lang="en-GB"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}} · Game Shed</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;color:#2b1710;background:#7d5231;font:1.125rem/1.5 "Trebuchet MS",Verdana,sans-serif}
main{max-width:22rem;margin:1rem;padding:2rem 1.5rem;text-align:center;background:#f7ecd6;border:3px solid #2b1710;border-radius:.25rem}
h1{margin:0 0 .5rem;font-size:1.5rem}a{color:#7a2e12;display:inline-block;padding:.75rem}</style></head>
<body><main><h1>{{.Title}}</h1><p>{{.Why}}</p>{{if .SignIn}}<a href="/sign-in">{{.SignIn}}</a>{{end}}<a href="/">{{.Back}}</a></main></body></html>
`))

func lockedPage(w http.ResponseWriter, g Game, why string, signedInPossible bool) {
	v := struct{ Title, Why, SignIn, Back string }{Title: g.Title, Why: why, Back: messages.Text("members.back", nil)}
	if signedInPossible {
		v.SignIn = messages.Text("members.sign-in.go", nil)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_ = locked.Execute(w, v)
}

// refuseMethod answers anything but a plain page request, and reports whether it did.
func refuseMethod(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return false
	}
	w.Header().Set("Allow", "GET, HEAD")
	fail(w, http.StatusMethodNotAllowed, "site.method_not_allowed")
	return true
}

func fail(w http.ResponseWriter, status int, message string) {
	http.Error(w, messages.Text(message, nil), status)
}

// gameAt is the game whose folder a path is in. Dotfiles are nobody's.
func gameAt(urlPath string, games []Game) (Game, bool) {
	parts := strings.Split(strings.TrimPrefix(urlPath, "/"), "/")
	for _, p := range parts {
		if strings.HasPrefix(p, ".") {
			return Game{}, false
		}
	}
	for _, g := range games {
		if parts[0] == g.Folder {
			return g, true
		}
	}
	return Game{}, false
}
