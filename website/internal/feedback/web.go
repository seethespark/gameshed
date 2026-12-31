package feedback

import (
	"embed"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/actor"
	"gameshed/internal/code"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
)

//go:embed pages/*.html
var files embed.FS

// Gate is the feature that must be open for faces and comments. Saying that something is wrong
// has no gate.
const Gate = "feature.feedback"

// The limits, for each account.
var (
	feedbackBy = limit.Rule{Name: "feedback_by", Max: 10, Window: time.Hour}
	concernBy  = limit.Rule{Name: "concern_by", Max: 10, Window: time.Hour}
)

// Web is the two forms: /feedback and /concern. They are pages of their own, plain forms with no
// script, which the shared script also shows over a game in a frame, so that nothing typed there
// reaches the game. Like everything about people, the site serves them only while collecting is on.
type Web struct {
	Service *Service
	Limits  *limit.Limiter
	// Who is somebody signed in. ok is false for a visitor.
	Who func(http.ResponseWriter, *http.Request) (a account.Account, ok bool, err error)
	// Open says whether the feedback gate is open to who is asking.
	Open func(*http.Request) bool
	// Build says whether there is such a game, and which build of it.
	Build func(game string) (string, bool)

	layout map[string]*template.Template
	guard  http.Handler
}

// NewWeb prepares the pages.
func NewWeb(w Web) *Web {
	w.layout = map[string]*template.Template{}
	funcs := template.FuncMap{"t": func(id string) string { return messages.Text(id, nil) }}
	for _, name := range []string{"feedback", "concern", "note"} {
		w.layout[name] = template.Must(template.New("layout.html").Funcs(funcs).ParseFS(files, "pages/layout.html", "pages/"+name+".html"))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /feedback", w.signedIn(w.askFeedback))
	mux.HandleFunc("POST /feedback", w.signedIn(w.giveFeedback))
	mux.HandleFunc("GET /concern", w.signedIn(w.askConcern))
	mux.HandleFunc("POST /concern", w.signedIn(w.raiseConcern))
	cross := http.NewCrossOriginProtection()
	cross.SetDenyHandler(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.note(rw, r, http.StatusForbidden, "members.elsewhere")
	}))
	w.guard = cross.Handler(mux)
	return &w
}

// Has reports whether a request is for one of these.
func (w *Web) Has(r *http.Request) bool {
	return r.URL.Path == "/feedback" || r.URL.Path == "/concern"
}

func (w *Web) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	h := rw.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'self'; base-uri 'none'")
	// A comment of 4,000 characters, each of four bytes, sent as a form.
	r.Body = http.MaxBytesReader(rw, r.Body, 64<<10)
	w.guard.ServeHTTP(rw, r)
}

type view struct {
	Title, Problem, Body, Extra string
	Framed                      bool // shown over a game
	Done                        bool
	Child, SignIn               bool
	Game, Comment, Room         string
	Score, Max                  int
	Faces                       []int
	Kinds                       []string
	Kind                        string
}

func (w *Web) render(rw http.ResponseWriter, r *http.Request, status int, page string, v view) {
	v.Framed = r.Header.Get("Sec-Fetch-Dest") == "iframe"
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.WriteHeader(status)
	if err := w.layout[page].Execute(rw, v); err != nil {
		slog.Error("drawing a page", "page", page, "err", err)
	}
}

func (w *Web) note(rw http.ResponseWriter, r *http.Request, status int, id string) {
	w.render(rw, r, status, "note", view{Title: messages.Text(id+".title", nil), Body: messages.Text(id+".body", nil)})
}

// problem words an error for a visitor and picks its status.
func problem(err error) (int, string) {
	var c *code.Error
	switch {
	case errors.Is(err, limit.ErrTooMany):
		return http.StatusTooManyRequests, messages.ForError(err)
	case errors.As(err, &c) && (errors.Is(err, ErrEmpty) || errors.Is(err, ErrLong) || errors.Is(err, ErrKind) || errors.Is(err, ErrNotFound)):
		return http.StatusUnprocessableEntity, messages.ForError(err)
	}
	slog.Error("feedback couldn't be kept", "err", err)
	return http.StatusInternalServerError, messages.Text("error.unexpected", nil)
}

func (w *Web) signedIn(h func(http.ResponseWriter, *http.Request, account.Account)) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		a, ok, err := w.Who(rw, r)
		switch {
		case err != nil:
			status, words := problem(err)
			w.render(rw, r, status, "note", view{Title: messages.Text("feedback.failed.title", nil), Body: words})
		case !ok:
			w.render(rw, r, http.StatusUnauthorized, "note", view{Title: messages.Text("feedback.sign_in.title", nil), Body: messages.Text("feedback.sign_in.body", nil), SignIn: true})
		default:
			h(rw, r.WithContext(actor.With(r.Context(), a.ID)), a)
		}
	}
}

var folder = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// about checks the gate and the game, and writes the answer if either won't do.
func (w *Web) about(rw http.ResponseWriter, r *http.Request, game string) (build string, ok bool) {
	ok = w.Open(r)
	if ok && game != "" {
		ok = folder.MatchString(game)
		if ok {
			build, ok = w.Build(game)
		}
	}
	if !ok {
		w.note(rw, r, http.StatusNotFound, "feedback.closed")
	}
	return build, ok
}

func (w *Web) feedbackView(a account.Account, game string) view {
	title := "feedback.title"
	if game == "" {
		title = "feedback.title.shed"
	}
	return view{Title: messages.Text(title, nil), Game: game, Child: a.Child, Max: MaxComment, Faces: []int{1, 2, 3, 4, 5}}
}

func (w *Web) askFeedback(rw http.ResponseWriter, r *http.Request, a account.Account) {
	game := r.URL.Query().Get("game")
	if _, ok := w.about(rw, r, game); !ok {
		return
	}
	if r.URL.Query().Get("done") != "" {
		w.render(rw, r, http.StatusOK, "note", view{Title: messages.Text("feedback.done.title", nil), Body: messages.Text("feedback.done.body", nil)})
		return
	}
	w.render(rw, r, http.StatusOK, "feedback", w.feedbackView(a, game))
}

func (w *Web) giveFeedback(rw http.ResponseWriter, r *http.Request, a account.Account) {
	err := r.ParseForm()
	game := r.PostFormValue("game")
	build, ok := w.about(rw, r, game)
	if !ok {
		return
	}
	score, _ := strconv.Atoi(r.PostFormValue("score"))
	path := "/"
	if game != "" {
		path = "/" + game + "/"
	}
	comment := r.PostFormValue("comment")
	if a.Child {
		comment = ""
	}
	if err != nil {
		err = ErrLong
	} else {
		err = w.Limits.Allow(r.Context(), feedbackBy, a.ID.String())
	}
	if err == nil {
		err = w.Service.Give(r.Context(), a, Feedback{Game: game, Score: score, Comment: comment, Path: path, Build: build})
	}
	if err != nil {
		v := w.feedbackView(a, game)
		var status int
		status, v.Problem = problem(err)
		v.Comment, v.Score = comment, score
		w.render(rw, r, status, "feedback", v)
		return
	}
	http.Redirect(rw, r, "/feedback?done=1&game="+game, http.StatusSeeOther)
}

// room is a room code as it may be passed on. Anything else is dropped.
var room = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)

func (w *Web) concernView(a account.Account, code string) view {
	if !room.MatchString(code) {
		code = ""
	}
	return view{Title: messages.Text("concern.title", nil), Child: a.Child, Room: strings.ToUpper(code), Kinds: Kinds}
}

func (w *Web) askConcern(rw http.ResponseWriter, r *http.Request, a account.Account) {
	if r.URL.Query().Get("done") != "" {
		v := view{Title: messages.Text("concern.done.title", nil), Body: messages.Text("concern.done.body", nil), Extra: messages.Text("concern.danger", nil)}
		if a.Child {
			v.Body = messages.Text("concern.done.child", nil)
		}
		w.render(rw, r, http.StatusOK, "note", v)
		return
	}
	w.render(rw, r, http.StatusOK, "concern", w.concernView(a, r.URL.Query().Get("room")))
}

func (w *Web) raiseConcern(rw http.ResponseWriter, r *http.Request, a account.Account) {
	kind, code := r.PostFormValue("kind"), r.PostFormValue("room")
	v := w.concernView(a, code)
	err := w.Limits.Allow(r.Context(), concernBy, a.ID.String())
	if err == nil {
		err = w.Service.Raise(r.Context(), a, kind, v.Room)
	}
	if err != nil {
		var status int
		status, v.Problem = problem(err)
		if errors.Is(err, limit.ErrTooMany) {
			v.Problem = messages.Text("concern.too_many", nil)
		}
		w.render(rw, r, status, "concern", v)
		return
	}
	http.Redirect(rw, r, "/concern?done=1", http.StatusSeeOther)
}
