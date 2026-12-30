package votes

import (
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/actor"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
)

// The limit, for each account: far more than anybody means to do.
var votesBy = limit.Rule{Name: "votes_by", Max: 120, Window: time.Hour}

// Web is POST /star: the shelf's own plain form, which works with no script. Like everything about
// people, the site serves it only while collecting is on.
type Web struct {
	Service *Service
	Limits  *limit.Limiter
	// Who is somebody signed in. ok is false for a visitor.
	Who func(http.ResponseWriter, *http.Request) (a account.Account, ok bool, err error)
	// May says whether who is asking may give (on) or take back a star on a game: the gate
	// feature.votes is open to them, and to give one they can play it.
	May func(r *http.Request, game string, on bool) bool

	guard http.Handler
}

// NewWeb prepares the route.
func NewWeb(w Web) *Web {
	cross := http.NewCrossOriginProtection()
	cross.SetDenyHandler(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		note(rw, http.StatusForbidden, "members.elsewhere", false)
	}))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /star", w.star)
	w.guard = cross.Handler(mux)
	return &w
}

// Has reports whether a request is for this.
func (w *Web) Has(r *http.Request) bool { return r.URL.Path == "/star" }

func (w *Web) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	h := rw.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	r.Body = http.MaxBytesReader(rw, r.Body, 1<<10)
	w.guard.ServeHTTP(rw, r)
}

func (w *Web) star(rw http.ResponseWriter, r *http.Request) {
	a, ok, err := w.Who(rw, r)
	if err != nil {
		slog.Error("a star's giver couldn't be told", "err", err)
		note(rw, http.StatusInternalServerError, "votes.failed", false)
		return
	}
	if !ok {
		note(rw, http.StatusUnauthorized, "votes.sign_in", true)
		return
	}
	r = r.WithContext(actor.With(r.Context(), a.ID))
	game, want := r.PostFormValue("game"), r.PostFormValue("star")
	on := want == "yes"
	if want != "yes" && want != "no" || !w.May(r, game, on) {
		note(rw, http.StatusNotFound, "votes.closed", false)
		return
	}
	err = w.Limits.Allow(r.Context(), votesBy, a.ID.String())
	if err == nil {
		err = w.Service.Set(r.Context(), a.ID, game, on)
	}
	switch {
	case errors.Is(err, limit.ErrTooMany):
		page(rw, http.StatusTooManyRequests, messages.Text("votes.failed.title", nil), messages.ForError(err), false)
	case errors.Is(err, ErrNotFound):
		note(rw, http.StatusNotFound, "votes.closed", false)
	case err != nil:
		slog.Error("a star couldn't be kept", "err", err)
		page(rw, http.StatusInternalServerError, messages.Text("votes.failed.title", nil), messages.Text("error.unexpected", nil), false)
	default:
		// Back to the game on the shelf. May has checked that there is such a game.
		http.Redirect(rw, r, "/#star-"+game, http.StatusSeeOther)
	}
}

var notePage = template.Must(template.New("note").Parse(`<!DOCTYPE html>
<html lang="en-GB"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}} · Game Shed</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;color:#2b1710;background:#7d5231;font:1.125rem/1.5 "Trebuchet MS",Verdana,sans-serif}
main{max-width:22rem;margin:1rem;padding:2rem 1.5rem;text-align:center;background:#f7ecd6;border:3px solid #2b1710;border-radius:.25rem}
h1{margin:0 0 .5rem;font-size:1.5rem}a{color:#7a2e12;display:inline-block;padding:.75rem}</style></head>
<body><main><h1>{{.Title}}</h1><p>{{.Words}}</p>{{if .SignIn}}<a href="/sign-in">{{.SignIn}}</a>{{end}}<a href="/">{{.Back}}</a></main></body></html>
`))

func page(rw http.ResponseWriter, status int, title, words string, signIn bool) {
	v := struct{ Title, Words, SignIn, Back string }{Title: title, Words: words, Back: messages.Text("members.back", nil)}
	if signIn {
		v.SignIn = messages.Text("members.sign-in.go", nil)
	}
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.WriteHeader(status)
	if err := notePage.Execute(rw, v); err != nil {
		slog.Error("drawing a page", "err", err)
	}
}

func note(rw http.ResponseWriter, status int, id string, signIn bool) {
	title, words := id+".title", id+".body"
	page(rw, status, messages.Text(title, nil), messages.Text(words, nil), signIn)
}
