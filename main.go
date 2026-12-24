// Command gameshed serves the games in this repository.
//
// Every top-level folder containing an index.html is a game. New games appear
// on the landing page as soon as their folder exists, with no restart needed.
//
//	go run .                      # http://localhost:8080
//	go run . -addr :8080          # also reachable from other devices, e.g. a phone
//
// Hosts such as Vercel set PORT. The server then listens on that port and
// serves the copies of the games built into the binary, not the disk.
package main

import (
	"embed"
	"flag"
	"html"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

// builtIn holds every game's page, so a deployed binary needs no other files.
// A game that adds separate images or scripts must be added to this pattern.
//
//go:embed */index.html
var builtIn embed.FS

const (
	// Always revalidate, so an edited game shows up on refresh.
	cacheLocal = "no-cache"
	// Browsers revalidate, but the host's CDN may keep a copy for a day.
	// Vercel starts each deployment with an empty cache, so none goes stale.
	cacheHosted = "public, max-age=0, s-maxage=86400, must-revalidate"
)

type game struct {
	Folder string
	Title  string
}

var titleTag = regexp.MustCompile(`(?is)<title>(.*?)</title>`)

// findGames lists the top-level folders under root that hold an index.html.
func findGames(root fs.FS) ([]game, error) {
	entries, err := fs.ReadDir(root, ".")
	if err != nil {
		return nil, err
	}
	var games []game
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
		games = append(games, game{Folder: e.Name(), Title: title})
	}
	return games, nil
}

// newHandler serves the landing page at / and each game at /<folder>/.
// Only game folders are reachable: not the repository root, and not dotfiles.
func newHandler(root fs.FS, cacheControl string) http.Handler {
	files := http.FileServerFS(root)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		games, err := findGames(root)
		if err != nil {
			log.Printf("listing games: %v", err)
			http.Error(w, "could not list games", http.StatusInternalServerError)
			return
		}

		if r.URL.Path == "/" {
			w.Header().Set("Cache-Control", cacheControl)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if err := landing.Execute(w, games); err != nil {
				log.Printf("rendering landing page: %v", err)
			}
			return
		}

		if !servable(r.URL.Path, games) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", cacheControl)
		files.ServeHTTP(w, r)
	})
}

// servable reports whether urlPath is inside a game folder and has no dotfiles.
func servable(urlPath string, games []game) bool {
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

var landing = template.Must(template.New("landing").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Gameshed</title>
<style>
  body { margin: 0; min-height: 100vh; font: 18px/1.5 system-ui, sans-serif; color: #17363b; background: #d5ece8; }
  main { max-width: 36rem; margin: 0 auto; padding: 4rem 1.5rem; }
  h1 { margin: 0 0 1.5rem; font-size: 2.5rem; }
  ul { list-style: none; margin: 0; padding: 0; display: grid; gap: .75rem; }
  a { display: block; padding: 1rem 1.25rem; border-radius: .75rem; background: #fff; color: inherit; font-weight: 600; text-decoration: none; }
  a:hover, a:focus-visible { background: #17363b; color: #fff; }
</style>
</head>
<body>
<main>
<h1>Gameshed</h1>
{{if .}}<ul>
{{range .}}<li><a href="/{{.Folder}}/">{{.Title}}</a></li>
{{end}}</ul>{{else}}<p>No games yet. Add a folder with an index.html and refresh.</p>{{end}}
</main>
</body>
</html>
`))

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	root := flag.String("root", ".", "folder that holds the games")
	flag.Parse()

	handler := newHandler(os.DirFS(*root), cacheLocal)
	if port := os.Getenv("PORT"); port != "" {
		*addr = ":" + port
		handler = newHandler(builtIn, cacheHosted)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Gameshed listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
