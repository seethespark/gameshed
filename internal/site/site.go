// Package site serves the shed, its games and the privacy page.
package site

import (
	"context"
	"html"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"

	"gameshed/internal/messages"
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

// Options is what the site is made of.
type Options struct {
	Games   fs.FS  // folders, each a game if it has an index.html
	Home    string // the shed: a template given the games for its shelves
	Icons   fs.FS  // favicon.ico and favicon.svg
	Privacy []byte
	Cache   string
	// Members serves the pages for joining, signing in and looking after the site.
	Members []Pages
	// Collecting reports whether anything about people may be collected. Nil means never.
	Collecting func(context.Context) bool
}

// Pages are pages that hold something about people, so they exist only while collecting is allowed.
type Pages interface {
	http.Handler
	Has(*http.Request) bool
}

// shed is what the home page is drawn from.
type shed struct {
	Games   []Game
	Members bool
}

type membersOpen struct{}

// Game is one game on the shelf.
type Game struct {
	Folder string
	Title  string
	HasArt bool // has a shed.svg to stand on the shelf in place of a plain box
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
		games = append(games, Game{Folder: e.Name(), Title: title, HasArt: err == nil})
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
		switch {
		case r.URL.Path == "/":
			w.Header().Set("Cache-Control", o.Cache)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if err := landing.Execute(w, shed{games, r.Context().Value(membersOpen{}) != nil}); err != nil {
				slog.Error("rendering the shed", "err", err)
			}
		case r.URL.Path == "/favicon.ico" || r.URL.Path == "/favicon.svg":
			w.Header().Set("Cache-Control", o.Cache)
			http.ServeFileFS(w, r, o.Icons, path.Base(r.URL.Path))
		case r.URL.Path == "/privacy":
			w.Header().Set("Cache-Control", o.Cache)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if r.Context().Value(membersOpen{}) != nil {
				// Only a test copy can get here: gameshed-admin won't turn collecting on in
				// production until the real page is written and signed off (GS4).
				io.WriteString(w, messages.Text("site.privacy_testing", nil))
				return
			}
			w.Write(o.Privacy)
		case servable(r.URL.Path, games):
			w.Header().Set("Cache-Control", o.Cache)
			files.ServeHTTP(w, r)
		default:
			fail(w, http.StatusNotFound, "site.not_found")
		}
	})

	nothing := collectNothing(pages)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o.Collecting != nil && o.Collecting(r.Context()) {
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

// servable reports whether urlPath is inside a game folder and has no dotfiles.
func servable(urlPath string, games []Game) bool {
	parts := strings.Split(strings.TrimPrefix(urlPath, "/"), "/")
	for _, p := range parts {
		if strings.HasPrefix(p, ".") {
			return false
		}
	}
	for _, g := range games {
		if parts[0] == g.Folder {
			return true
		}
	}
	return false
}
