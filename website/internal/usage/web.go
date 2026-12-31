package usage

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
)

//go:embed lib/shed.js
var script []byte

//go:embed pages/privacy.html
var privacyPage string

// Script is the one line the site adds to a game's page.
const Script = `<script src="/lib/shed.js" defer></script>`

// The limits, for each address. A classroom behind one address, all playing for an hour, sends about
// 4,000 visit messages.
var (
	visitFrom  = limit.Rule{Name: "visit_from", Max: 6000, Window: time.Hour}
	newFrom    = limit.Rule{Name: "visit_new_from", Max: 600, Window: time.Hour}
	errorFrom  = limit.Rule{Name: "error_from", Max: 60, Window: time.Hour}
	playerFrom = limit.Rule{Name: "player_from", Max: 6000, Window: time.Hour}
)

const maxBody = 2 << 10

// Pages are the script and what it talks to. Like everything about people, the site serves them only
// while collecting is allowed. All are public.
type Pages struct {
	Service *Service
	Limits  *limit.Limiter
	// Who is somebody signed in. Asking counts as their using the account. ok is false for a visitor.
	Who func(http.ResponseWriter, *http.Request) (a account.Account, ok bool, err error)
	// From is who is asking, for limits only.
	From func(*http.Request) string
	// Build says whether there is such a game, and which build of it.
	Build func(game string) (string, bool)
	// Features are the names of the feature gates open to who is asking.
	Features func(*http.Request) []string
	// Says are the words for what the script draws, for who is asking. Optional.
	Says func(signedIn bool, features []string) map[string]string
	// Corner is where a game would have the script's button. Optional.
	Corner func(game string) string
}

var routes = []string{"/lib/shed.js", "/api/player", "/api/visit", "/api/error", "/privacy"}

// Has reports whether a request is for one of these.
func (p *Pages) Has(r *http.Request) bool {
	for _, path := range routes {
		if r.URL.Path == path {
			return true
		}
	}
	return false
}

func (p *Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	get := r.Method == http.MethodGet || r.Method == http.MethodHead
	post := r.Method == http.MethodPost
	switch {
	case r.URL.Path == "/lib/shed.js" && get:
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=0, s-maxage=60, must-revalidate")
		w.Header().Set("ETag", scriptTag)
		http.ServeContent(w, r, "shed.js", time.Time{}, bytes.NewReader(script))
	case r.URL.Path == "/privacy" && get:
		p.privacy(w)
	case r.URL.Path == "/api/player" && get:
		p.player(w, r)
	case r.URL.Path == "/api/visit" && post:
		p.take(w, r, visitFrom, p.visit)
	case r.URL.Path == "/api/error" && post:
		p.take(w, r, errorFrom, p.fault)
	default:
		http.Error(w, messages.Text("site.method_not_allowed", nil), http.StatusMethodNotAllowed)
	}
}

var scriptTag = `"` + hash(script) + `"`

func (p *Pages) privacy(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	t := template.Must(template.New("privacy").Funcs(template.FuncMap{
		"t": func(id string) string { return messages.Text(id, nil) },
	}).Parse(privacyPage))
	if err := t.Execute(w, template.HTML(Script)); err != nil {
		slog.Error("drawing the privacy page", "err", err)
	}
}

func (p *Pages) player(w http.ResponseWriter, r *http.Request) {
	var answer struct {
		Player *struct {
			Nickname string `json:"nickname"`
		} `json:"player"`
		Features []string          `json:"features"`
		Says     map[string]string `json:"says,omitempty"`
		Corner   string            `json:"corner,omitempty"`
	}
	answer.Features = []string{}
	if err := p.Limits.Allow(r.Context(), playerFrom, p.From(r)); err == nil {
		a, ok, err := p.Who(w, r)
		if err != nil {
			slog.Warn("can't tell who is playing", "err", err)
		} else if ok {
			answer.Player = &struct {
				Nickname string `json:"nickname"`
			}{a.Nickname}
		}
		if p.Features != nil {
			answer.Features = append(answer.Features, p.Features(r)...)
		}
	}
	if p.Says != nil {
		answer.Says = p.Says(answer.Player != nil, answer.Features)
	}
	if p.Corner != nil {
		answer.Corner = p.Corner(r.URL.Query().Get("g"))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(answer)
}

// message is everything a page may send. Anything else in it is ignored.
type message struct {
	Visit   string `json:"v"`
	Game    string `json:"g"`
	Seconds int    `json:"s"`
	Ready   int    `json:"r"`
	Broke   bool   `json:"e"`
	Message string `json:"m"`
	File    string `json:"f"`
	Line    int    `json:"l"`
	Column  int    `json:"c"`
}

// take answers 204 whatever happens, so that nothing can be learnt by sending things. A message is
// acted on only if it comes from this site, is small, is within the limit and its sender hasn't asked
// not to be counted.
func (p *Pages) take(w http.ResponseWriter, r *http.Request, rule limit.Rule, do func(http.ResponseWriter, *http.Request, message) error) {
	defer w.WriteHeader(http.StatusNoContent)
	w.Header().Set("Cache-Control", "no-store")
	if http.NewCrossOriginProtection().Check(r) != nil || r.Header.Get("Sec-GPC") == "1" {
		return
	}
	var m message
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&m) != nil {
		return
	}
	err := p.Limits.Allow(r.Context(), rule, p.From(r))
	if err == nil {
		err = do(w, r, m)
	}
	if err != nil && !errors.Is(err, limit.ErrTooMany) && !errors.Is(err, ErrNotFound) {
		// Says nothing about who, or what they sent.
		slog.Error("a usage message couldn't be kept", "err", err)
	}
}

func (p *Pages) visit(w http.ResponseWriter, r *http.Request, m message) error {
	id, err := ids.ParseUUID(m.Visit)
	build, known := p.Build(m.Game)
	if err != nil || !known {
		return ErrNotFound
	}
	v := Visit{ID: id, Game: m.Game, Build: build, Audience: Visitor, ActiveSeconds: m.Seconds, ReadyMS: m.Ready, HadError: m.Broke}
	// The session alone says who this is. If it can't be read they are counted as a visitor, linked
	// to nothing.
	if a, ok, err := p.Who(w, r); err == nil && ok {
		if a.Child {
			v.Audience = Child
		} else {
			v.Audience, v.Account = Player, a.ID
		}
	}
	return p.Service.Visit(r.Context(), v, func() error { return p.Limits.Allow(context.WithoutCancel(r.Context()), newFrom, p.From(r)) })
}

func (p *Pages) fault(_ http.ResponseWriter, r *http.Request, m message) error {
	build, known := p.Build(m.Game)
	text := Clean(m.Message)
	if !known || text == "" {
		return ErrNotFound
	}
	return p.Service.Break(r.Context(), Fault{Game: m.Game, Message: text, Position: Position(m.Game, m.File, m.Line, m.Column),
		Browser: Browser(r.UserAgent()), Build: build})
}
