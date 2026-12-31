// Package admin is the pages for running the site (spec.md §5). Like the pages for accounts, they
// exist only while collecting is allowed.
//
// Every route names the permission it needs. Anything somebody may not see is "not found", in the
// same words as an address that doesn't exist. And no page opens until its visitor has used a
// passkey in this browser in the last 12 hours.
package admin

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/actor"
	"gameshed/internal/audit"
	"gameshed/internal/code"
	"gameshed/internal/evidence"
	"gameshed/internal/feedback"
	"gameshed/internal/gate"
	"gameshed/internal/ids"
	"gameshed/internal/insights"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
	"gameshed/internal/passkey"
	"gameshed/internal/rbac"
	"gameshed/internal/settings"
	"gameshed/internal/tidy"
	"gameshed/internal/usage"
	"gameshed/internal/votes"
)

//go:embed pages/*
var files embed.FS

// proof limits recovery codes and passkeys, tried by one account.
var proof = limit.Rule{Name: "admin_proof", Max: 20, Window: 15 * time.Minute}

// Pages serves them.
type Pages struct {
	// Who is somebody signed in and their session. ok is false for a visitor.
	Who      func(r *http.Request) (a account.Account, session string, ok bool, err error)
	Accounts *account.Service
	Roles    *rbac.Service
	Passkeys *passkey.Service
	Settings *settings.Live
	Changes  interface {
		Recent(ctx context.Context, everything bool, before ids.UUID, limit int) ([]audit.Change, error)
	}
	Limits *limit.Limiter
	Gates  *gate.Live
	Usage  *usage.Service
	// Feedback is what players say, and what they say is wrong.
	Feedback *feedback.Service
	// Evidence keeps copies of what a serious report needs.
	Evidence *evidence.Service
	// Insights are the tokens agents read production with.
	Insights *insights.Tokens
	// Stars are counted beside the feedback figures, and nowhere else. Optional.
	Stars *votes.Service
	// Runs are what the daily deleting did. Optional.
	Runs interface {
		Recent(ctx context.Context, limit int) ([]tidy.Run, error)
	}
	// Fixed are settings that can only be turned off here.
	Fixed []string

	mux    *http.ServeMux
	guard  http.Handler
	routes map[string]route
	layout map[string]*template.Template
}

// visit is one request from somebody allowed to make it.
type visit struct {
	w       http.ResponseWriter
	r       *http.Request
	who     account.Account
	session string
	may     []string // their permissions
}

func (v *visit) form(name string) string { return v.r.PostFormValue(name) }

type route struct {
	permission string // empty: anyone with a role
	open       bool   // before a passkey has been used, which is how one gets to be
	do         func(*visit) error
}

// Route is a route and what it needs, for the test that tries them all.
type Route struct {
	Pattern, Permission string
	Open                bool
}

// Section is a page in the menu.
type section struct{ Path, Permission string }

// The menu, in the standard's order.
var sections = []section{{"accounts", AccountsManage}, {"roles", rbac.RolesAssign}, {"gates", GatesManage}, {"groups", GroupsManage}, {"settings", SettingsManage}, {"concerns", ConcernsManage}, {"evidence", EvidenceManage}, {"feedback", FeedbackRead}, {"usage", UsageRead}, {"errors", ErrorsRead}, {"insights", InsightsRead}, {"audit", AuditRead}}

// New prepares the pages.
func New(p Pages) *Pages {
	p.routes = map[string]route{
		"GET /admin":                          {"", false, p.index},
		"GET /admin/passkey":                  {"", true, p.askPasskey},
		"POST /admin/passkey":                 {"", true, p.usePasskey},
		"GET /admin/passkey/add":              {"", true, p.askToAdd},
		"POST /admin/passkey/add":             {"", true, p.addPasskey},
		"GET /admin/passkeys":                 {"", false, p.passkeys},
		"POST /admin/passkeys/remove":         {"", false, p.removePasskey},
		"POST /admin/passkeys/codes":          {"", false, p.newCodes},
		"GET /admin/accounts":                 {AccountsManage, false, p.accounts},
		"POST /admin/accounts":                {AccountsManage, false, p.accounts}, // a search: names don't belong in addresses, which are logged
		"POST /admin/accounts/stop":           {AccountsManage, false, p.account("stop", p.Accounts.Stop)},
		"POST /admin/accounts/allow":          {AccountsManage, false, p.account("allow", p.Accounts.Allow)},
		"POST /admin/accounts/keep-out":       {AccountsManage, false, p.account("kept_out", p.Accounts.StopAndKeepOut)},
		"POST /admin/accounts/lift":           {AccountsManage, false, p.liftAddress},
		"POST /admin/accounts/nickname":       {AccountsManage, false, p.account("nickname", p.Accounts.ResetNickname)},
		"POST /admin/accounts/nickname/allow": {AccountsManage, false, p.account("nickname_allowed", p.Accounts.AllowNickname)},
		"GET /admin/roles":                    {rbac.RolesAssign, false, p.roles},
		"POST /admin/roles/give":              {rbac.RolesAssign, false, p.giveRole},
		"POST /admin/roles/take":              {rbac.RolesAssign, false, p.takeRole},
		"POST /admin/roles/make":              {rbac.RolesManage, false, p.makeRole},
		"POST /admin/roles/delete":            {rbac.RolesManage, false, p.deleteRole},
		"GET /admin/gates":                    {GatesManage, false, p.gates},
		"POST /admin/gates":                   {GatesManage, false, p.setGate},
		"POST /admin/gates/name":              {GatesManage, false, p.nameAtGate},
		"POST /admin/gates/unname":            {GatesManage, false, p.unnameAtGate},
		"POST /admin/gates/group":             {GatesManage, false, p.groupAtGate},
		"GET /admin/groups":                   {GroupsManage, false, p.groups},
		"POST /admin/groups/make":             {GroupsManage, false, p.makeGroup},
		"POST /admin/groups/tier":             {GroupsManage, false, p.tierGroup},
		"POST /admin/groups/delete":           {GroupsManage, false, p.endGroup},
		"POST /admin/groups/add":              {GroupsManage, false, p.addMember},
		"POST /admin/groups/remove":           {GroupsManage, false, p.endMember},
		"GET /admin/settings":                 {SettingsManage, false, p.settings},
		"POST /admin/settings":                {SettingsManage, false, p.changeSetting},
		"GET /admin/feedback":                 {FeedbackRead, false, p.feedback},
		"GET /admin/concerns":                 {ConcernsManage, false, p.concerns},
		"POST /admin/concerns/resolve":        {ConcernsManage, false, p.resolveConcern},
		"GET /admin/concerns/keep":            {EvidenceManage, false, p.askToKeep},
		"POST /admin/concerns/keep":           {EvidenceManage, false, p.keepEvidence},
		"GET /admin/evidence":                 {EvidenceManage, false, p.evidence},
		"POST /admin/evidence/download":       {EvidenceManage, false, p.downloadEvidence},
		"POST /admin/evidence/reference":      {EvidenceManage, false, p.referEvidence},
		"POST /admin/evidence/extend":         {EvidenceManage, false, p.extendEvidence},
		"POST /admin/evidence/end":            {EvidenceManage, false, p.endEvidence},
		"GET /admin/usage":                    {UsageRead, false, p.usage},
		"GET /admin/errors":                   {ErrorsRead, false, p.errors},
		"GET /admin/insights":                 {InsightsRead, false, p.insights},
		"POST /admin/insights/tokens":         {InsightsRead, false, p.makeToken},
		"POST /admin/insights/revoke":         {InsightsRead, false, p.revokeToken},
		"GET /admin/audit":                    {AuditRead, false, p.audit},
	}
	p.layout = map[string]*template.Template{}
	funcs := template.FuncMap{
		"t":   func(id string) string { return messages.Text(id, nil) },
		"day": func(t time.Time) string { return t.Format("2 Jan 2006") },
		"at":  func(t time.Time) string { return t.In(london).Format("2 Jan 2006, 15:04") },
	}
	for _, name := range []string{"index", "passkey", "passkey-add", "passkeys", "once", "accounts", "roles", "settings", "audit", "gates", "groups", "usage", "errors", "feedback", "concerns", "insights", "evidence", "evidence-keep", "evidence-end"} {
		p.layout[name] = template.Must(template.New("layout.html").Funcs(funcs).ParseFS(files, "pages/layout.html", "pages/evidence-rules.html", "pages/"+name+".html"))
	}
	p.mux = http.NewServeMux()
	for pattern, rt := range p.routes {
		p.mux.Handle(pattern, p.need(rt))
	}
	script, err := files.ReadFile("pages/passkey.js")
	if err != nil {
		panic(err)
	}
	p.mux.HandleFunc("GET /admin/passkey.js", func(w http.ResponseWriter, r *http.Request) { // no secret in it
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(script)
	})
	p.mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) { notFound(w) })
	cross := http.NewCrossOriginProtection()
	cross.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { notFound(w) }))
	p.guard = cross.Handler(p.mux)
	return &p
}

var london = func() *time.Location {
	l, err := time.LoadLocation("Europe/London")
	if err != nil {
		return time.UTC
	}
	return l
}()

// Routes lists every route.
func (p *Pages) Routes() (out []Route) {
	for pattern, r := range p.routes {
		out = append(out, Route{pattern, r.permission, r.open})
	}
	return out
}

// Has reports whether a request is for the admin area.
func (p *Pages) Has(r *http.Request) bool {
	return r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/")
}

// HasAny reports whether somebody has any administrator's page to go to.
func (p *Pages) HasAny(ctx context.Context, id ids.UUID) bool {
	may, err := p.Roles.Permissions(ctx, id)
	return err == nil && len(may) > 0
}

func (p *Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'unsafe-inline'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	p.guard.ServeHTTP(w, r)
}

// notFound is word for word what the site says about an address that doesn't exist.
func notFound(w http.ResponseWriter) {
	http.Error(w, messages.Text("site.not_found", nil), http.StatusNotFound)
}

// need lets through only somebody signed in, with the permission, who has used a passkey lately.
func (p *Pages) need(rt route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who, session, ok, err := p.Who(r)
		if err != nil {
			p.broken(w, err)
			return
		}
		if !ok || who.Child {
			notFound(w)
			return
		}
		may, err := p.Roles.Permissions(r.Context(), who.ID)
		if err != nil {
			p.broken(w, err)
			return
		}
		if len(may) == 0 || rt.permission != "" && !slices.Contains(may, rt.permission) {
			notFound(w)
			return
		}
		if !rt.open {
			if ok, err := p.Passkeys.Confirmed(r.Context(), session); err != nil {
				p.broken(w, err)
				return
			} else if !ok {
				http.Redirect(w, r, "/admin/passkey", http.StatusSeeOther)
				return
			}
		}
		v := &visit{w, r.WithContext(actor.With(r.Context(), who.ID)), who, session, may}
		if err := rt.do(v); err != nil {
			p.broken(w, err)
		}
	})
}

func (p *Pages) broken(w http.ResponseWriter, err error) {
	slog.Error("an admin page failed", "err", err)
	http.Error(w, messages.Text("error.unexpected", nil), http.StatusInternalServerError)
}

// page is what every page is drawn from.
type page struct {
	Page    string
	Title   string
	Menu    []item
	Problem string
	Done    string
	Data    any
	// Keep is whether the concerns page offers to keep the evidence.
	Keep bool
}

type item struct {
	Path, Name string
	Here       bool
}

func (p *Pages) draw(v *visit, status int, name string, pg page) error {
	pg.Page = name
	if pg.Title == "" {
		pg.Title = messages.Text("admin."+name+".title", nil)
	}
	if name != "passkey" && name != "passkey-add" {
		for _, s := range sections {
			if slices.Contains(v.may, s.Permission) {
				pg.Menu = append(pg.Menu, item{"/admin/" + s.Path, messages.Text("admin."+s.Path+".title", nil), s.Path == name})
			}
		}
		pg.Menu = append(pg.Menu, item{"/admin/passkeys", messages.Text("admin.passkeys.title", nil), name == "passkeys"})
	}
	if d := v.r.URL.Query().Get("done"); d != "" && pg.Problem == "" && messages.Has("admin.done."+d) {
		pg.Done = messages.Text("admin.done."+d, nil)
	}
	v.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	v.w.WriteHeader(status)
	if err := p.layout[name].Execute(v.w, pg); err != nil {
		slog.Error("drawing a page", "page", name, "err", err)
	}
	return nil
}

// problem words an error the visitor can do something about, and hands back any other.
func problem(err error) (string, error) {
	var c *code.Error
	if errors.As(err, &c) && messages.Has(c.Code) && c.Code != "error.unexpected" {
		return messages.ForError(err), nil
	}
	return "", err
}

func (v *visit) back(path, done string) error {
	http.Redirect(v.w, v.r, "/admin/"+path+"?done="+done, http.StatusSeeOther)
	return nil
}

func (p *Pages) index(v *visit) error { return p.draw(v, http.StatusOK, "index", page{}) }
