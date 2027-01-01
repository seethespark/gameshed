// Package members is the pages for joining, signing in and looking after an account. They exist
// only while collecting is allowed: package site doesn't send anybody here otherwise.
//
// The pages are plain forms with no script. Every one is private to its visitor and never cached.
package members

import (
	"context"
	"embed"
	"errors"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/actor"
	"gameshed/internal/code"
	"gameshed/internal/feedback"
	"gameshed/internal/friends"
	"gameshed/internal/google"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/mail"
	"gameshed/internal/messages"
	"gameshed/internal/nickname"
	"gameshed/internal/password"
	"gameshed/internal/rooms"
	"gameshed/internal/usage"
	"gameshed/internal/votes"
)

//go:embed pages/*.html
var files embed.FS

// The limits. The first is what somebody guessing meets. The second stops many computers sharing
// the work, set high enough that nobody can easily lock another person out with it.
var (
	signInHere    = limit.Rule{Name: "sign_in_here", Max: 10, Window: 15 * time.Minute}
	signInAddress = limit.Rule{Name: "sign_in_address", Max: 100, Window: 15 * time.Minute}
	signInFrom    = limit.Rule{Name: "sign_in_from", Max: 50, Window: 15 * time.Minute}
	joinFrom      = limit.Rule{Name: "join_from", Max: 20, Window: time.Hour}
	emailTo       = limit.Rule{Name: "email_to", Max: 4, Window: time.Hour}
	linkFrom      = limit.Rule{Name: "link_from", Max: 30, Window: time.Hour}
	rename        = limit.Rule{Name: "rename", Max: 3, Window: 24 * time.Hour}
	proveAccount  = limit.Rule{Name: "prove_account", Max: 10, Window: 15 * time.Minute}
)

// Pages serves them.
type Pages struct {
	Accounts *account.Service
	Limits   *limit.Limiter
	// Secure is true on a real site: cookies only travel over HTTPS.
	Secure bool
	// BehindProxy is true where the host's own proxy says who is asking, as on Vercel.
	BehindProxy bool
	// Address is this site's own, for a link somebody passes on themselves. It comes from the
	// settings, never from the request.
	Address func(context.Context) (string, error)
	// Google is signing in with it, offered while GoogleConfig says both settings are set. Key,
	// of 32 bytes, encrypts what a sign-in remembers.
	Google       *google.Provider
	GoogleConfig func(context.Context) (google.Config, bool)
	Key          []byte
	// HasAdmin reports whether somebody has any administrator's page to go to. Optional.
	HasAdmin func(ctx context.Context, account ids.UUID) bool
	// Played are the game visits linked to an account, for its download. Optional.
	Played func(ctx context.Context, account ids.UUID) ([]usage.Played, error)
	// Feedback is what they have said, for the family page and downloads. Optional.
	Feedback *feedback.Service
	// Stars are the games they have starred, for their download. Optional.
	Stars *votes.Service
	// Friends are the friends pages, the parent's side and their download. Optional.
	Friends *friends.Friends
	// Invited is when somebody has been asked to play, for their download. Optional.
	Invited func(ctx context.Context, account ids.UUID) ([]rooms.HeldInvitation, error)
	// Settle is the least time joining and asking for a new password take, so that how long the
	// answer took doesn't say whether an email was sent.
	Settle time.Duration

	mux    *http.ServeMux
	paths  map[string]bool
	guard  http.Handler
	layout map[string]*template.Template
}

// New prepares the pages.
func New(p Pages) *Pages {
	p.layout = map[string]*template.Template{}
	funcs := template.FuncMap{"t": func(id string) string { return messages.Text(id, nil) }}
	for _, name := range []string{"join", "note", "confirm", "sign-in", "forgot", "reset", "account", "child", "family", "once", "family-join", "handover", "google-link", "google-join", "friends"} {
		p.layout[name] = template.Must(template.New("layout.html").Funcs(funcs).ParseFS(files, "pages/layout.html", "pages/"+name+".html"))
	}
	p.mux, p.paths = http.NewServeMux(), map[string]bool{}
	for route, h := range map[string]http.HandlerFunc{
		"GET /join": p.show("join"), "POST /join": p.join,
		"GET /confirm": p.openLink("confirm", account.Verify), "POST /confirm": p.confirm,
		"GET /sign-in": p.show("sign-in"), "POST /sign-in": p.signIn,
		"GET /forgot": p.show("forgot"), "POST /forgot": p.forgot,
		"GET /reset": p.openLink("reset", account.Reset), "POST /reset": p.reset,
		"POST /sign-out":                    p.signOut,
		"GET /account":                      p.signedIn(p.account),
		"POST /account/nickname":            p.adult(p.changeNickname),
		"POST /account/password":            p.adult(p.changePassword),
		"POST /account/sign-out-everywhere": p.adult(p.signOutEverywhere),
		"POST /account/delete":              p.adult(p.delete),
		"GET /account/download":             p.adult(p.download),
		"GET /family":                       p.adult(p.family),
		"POST /family/add":                  p.adult(p.addChild),
		"POST /family/nickname":             p.child("nickname", p.renameChild),
		"POST /family/passphrase":           p.adult(p.newPassphrase),
		"POST /family/sign-out":             p.child("sign-out", p.signOutChild),
		"POST /family/friends":              p.child("friends", p.letPlay),
		"POST /family/delete":               p.child("delete", p.deleteChild),
		"POST /family/download":             p.adult(p.downloadChild),
		"POST /family/invite":               p.adult(p.invite),
		"POST /family/remove":               p.adult(p.removeAdult),
		"POST /family/leave":                p.adult(p.leave),
		"POST /family/handover":             p.adult(p.handOver),
		"POST /family/handover/cancel":      p.child("handover_cancelled", p.cancelHandover),
		"POST /family/remove-grown":         p.adult(p.removeGrown),
		"GET /friends":                      p.friendly(p.friendsList),
		"GET /friends/{$}":                  p.friendly(p.friendsList),
		"POST /friends/link":                p.friendly(p.makeFriendLink),
		"POST /friends/link/cancel":         p.friendly(p.cancelFriendLink),
		"POST /friends/open":                p.friendly(p.openFriendLink),
		"POST /friends/answer":              p.friendly(p.answerFriendLink),
		"POST /friends/decide":              p.friendly(p.decideFriend),
		"POST /friends/remove":              p.friendly(p.removeFriend),
		"POST /friends/hide":                p.friendly(p.hideFamily),
		"POST /friends/pause":               p.friendly(p.pauseInvitations),
		"POST /family/friends/remove":       p.adult(p.removeChildFriend),
		"POST /family/friends/pause":        p.adult(p.pauseChild),
		"GET /handover":                     p.openHandover,
		"POST /handover":                    p.takeOver,
		"GET /family/join":                  p.openInvitation,
		"POST /family/join":                 p.adult(p.acceptInvitation),
		"GET /google":                       p.withGoogle(p.startGoogle),
		"GET /google/callback":              p.withGoogle(p.fromGoogle),
		"GET /google/finish":                p.withGoogle(p.finishGoogle),
		"POST /google/link":                 p.withGoogle(p.linkGoogle),
		"POST /google/join":                 p.withGoogle(p.joinWithGoogle),
		"POST /account/google/disconnect":   p.withGoogle(p.adult(p.disconnectGoogle)),
		"POST /account/password/add":        p.withGoogle(p.adult(p.addPassword)),
	} {
		p.mux.HandleFunc(route, h)
		_, path, _ := strings.Cut(route, " ")
		p.paths[strings.TrimSuffix(path, "{$}")] = true
	}
	// Refuses a form posted from any other site.
	cross := http.NewCrossOriginProtection()
	cross.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.note(w, http.StatusForbidden, "members.elsewhere") }))
	p.guard = cross.Handler(p.mux)
	return &p
}

// Has reports whether a request is for one of these pages.
func (p *Pages) Has(r *http.Request) bool { return p.paths[r.URL.Path] }

func (p *Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer") // some of these addresses hold a secret
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	p.guard.ServeHTTP(w, r)
}

// view is what a page is drawn from.
type view struct {
	Page     string
	Problem  string // what went wrong, in words
	Done     string // what went right
	Email    string // or a child's username, at the sign-in page
	Nickname string
	Username string
	Over13   bool
	Link     string
	Title    string
	Body     string
	Min, Max int

	Family   *familyView // on the family page
	Admin    bool        // whether they have an administrator's page to go to
	Children int         // who would go with a deleted account
	Friends  bool        // whether a child may play with them
	Shown    []shown     // on the page that shows something once

	GoogleOn   bool // offer it
	HasGoogle  bool // this account uses it
	NoPassword bool // and has no password, so don't ask for one
	Check      bool // and must sign in with Google again before a change that would have
	AddOpen    bool // came to add one

	Pals        *friendsView // on the friends page
	FriendsPage bool         // whether they have one
}

func (p *Pages) render(w http.ResponseWriter, status int, page string, v view) {
	v.Page, v.Min, v.Max = page, password.MinLength, nickname.Max
	if v.Title == "" {
		v.Title = messages.Text("members."+page+".title", nil)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := p.layout[page].Execute(w, v); err != nil {
		slog.Error("drawing a page", "page", page, "err", err)
	}
}

// note is a page that only says something.
func (p *Pages) note(w http.ResponseWriter, status int, id string) {
	p.render(w, status, "note", view{Title: messages.Text(id+".title", nil), Body: messages.Text(id+".body", nil)})
}

// problem words an error for a visitor and picks its status. Anything unexpected is logged, and
// the visitor hears only that something went wrong.
func problem(err error) (int, string) {
	var c *code.Error
	switch {
	case errors.Is(err, limit.ErrTooMany):
		return http.StatusTooManyRequests, messages.ForError(err)
	case errors.Is(err, mail.ErrNotSent):
		slog.Error("an email wasn't sent", "err", err)
		return http.StatusServiceUnavailable, messages.Text("mail.not_sent", nil)
	case errors.As(err, &c) && expected[c.Code]:
		return http.StatusUnprocessableEntity, messages.ForError(err)
	}
	slog.Error("an account page failed", "err", err)
	return http.StatusInternalServerError, messages.Text("error.unexpected", nil)
}

var expected = map[string]bool{}

func init() {
	for _, e := range []*code.Error{account.ErrWrong, account.ErrUnconfirmed, account.ErrLink, account.ErrEmail,
		password.ErrTooShort, password.ErrKnown, nickname.ErrShape, nickname.ErrBlocked, nickname.ErrDigits, account.ErrNicknameLocked,
		account.ErrUsername, account.ErrUsernameTaken, account.ErrDeclare, account.ErrFull, account.ErrTwoAdults, account.ErrInFamily, account.ErrOwnLink,
		account.ErrThirteen, account.ErrHandoverUsername, account.ErrHandoverTaken,
		friends.ErrDeadLink, friends.ErrFamilyOnly, friends.ErrTooManyLinks, friends.ErrMost, account.ErrLastAdmin, account.ErrCheckGoogle, account.ErrNeedsPassword, account.ErrOtherGoogle, account.ErrGoogleTaken, account.ErrHasGoogle, account.ErrHasPassword, account.ErrOnlyWayIn, account.ErrTaken, account.ErrKeptOut, google.ErrFailed} {
		expected[e.Code] = true
	}
}

func (p *Pages) show(page string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p.render(w, http.StatusOK, page, view{GoogleOn: p.googleOn(r.Context())})
	}
}

// from is who is asking, for limits only. It is never stored except as a keyed hash.
func (p *Pages) from(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if p.BehindProxy {
		host = r.Header.Get("X-Real-Ip")
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	if ip = ip.Unmap(); ip.Is6() { // one home usually has a whole /64
		pre, _ := ip.Prefix(64)
		return pre.String()
	}
	return ip.String()
}

type try struct {
	rule limit.Rule
	who  string
}

func (p *Pages) allow(ctx context.Context, tries ...try) error {
	for _, t := range tries {
		if err := p.Limits.Allow(ctx, t.rule, t.who); err != nil {
			return err
		}
	}
	return nil
}

// settle waits out the rest of the least time.
func (p *Pages) settle(ctx context.Context, start time.Time) {
	select {
	case <-time.After(p.Settle - time.Since(start)):
	case <-ctx.Done():
	}
}

func (p *Pages) join(w http.ResponseWriter, r *http.Request) {
	v := view{Email: r.PostFormValue("email"), Nickname: r.PostFormValue("nickname"), GoogleOn: p.googleOn(r.Context())}
	switch r.PostFormValue("age") {
	case "over":
		v.Over13 = true
	case "under": // nothing they typed is kept
		p.note(w, http.StatusOK, "members.under")
		return
	default:
		v.Problem = messages.Text("members.join.age_missing", nil)
		p.render(w, http.StatusUnprocessableEntity, "join", v)
		return
	}
	start := time.Now()
	email, err := account.CleanEmail(v.Email)
	if err == nil {
		err = p.allow(r.Context(), try{joinFrom, p.from(r)}, try{emailTo, email})
	}
	if err == nil {
		err = p.Accounts.Join(r.Context(), email, r.PostFormValue("password"), v.Nickname)
	}
	if err != nil {
		var status int
		status, v.Problem = problem(err)
		p.render(w, status, "join", v)
		return
	}
	p.settle(r.Context(), start)
	p.note(w, http.StatusOK, "members.check_email")
}

func (p *Pages) openLink(page string, purpose account.Purpose) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		link := r.URL.Query().Get("link")
		err := p.allow(r.Context(), try{linkFrom, p.from(r)})
		if err == nil {
			err = p.Accounts.CheckLink(r.Context(), link, purpose)
		}
		if errors.Is(err, account.ErrLink) {
			p.note(w, http.StatusNotFound, "members.dead_link")
			return
		} else if err != nil {
			p.failed(w, err)
			return
		}
		p.render(w, http.StatusOK, page, view{Link: link})
	}
}

func (p *Pages) failed(w http.ResponseWriter, err error) {
	status, words := problem(err)
	p.render(w, status, "note", view{Title: messages.Text("members.failed.title", nil), Body: words})
}

func (p *Pages) confirm(w http.ResponseWriter, r *http.Request) {
	p.withLink(w, r, "confirm", p.Accounts.Confirm)
}

func (p *Pages) reset(w http.ResponseWriter, r *http.Request) {
	p.withLink(w, r, "reset", p.Accounts.ResetPassword)
}

func (p *Pages) withLink(w http.ResponseWriter, r *http.Request, page string, do func(ctx context.Context, link, pass string) (string, error)) {
	link := r.PostFormValue("link")
	err := p.allow(r.Context(), try{linkFrom, p.from(r)}, try{signInHere, page + " " + link})
	var session string
	if err == nil {
		session, err = do(r.Context(), link, r.PostFormValue("password"))
	}
	switch {
	case errors.Is(err, account.ErrLink):
		p.note(w, http.StatusNotFound, "members.dead_link")
	case errors.Is(err, account.ErrWrong):
		p.render(w, http.StatusUnprocessableEntity, page, view{Link: link, Problem: messages.Text("members.confirm.wrong", nil)})
	case err != nil:
		status, words := problem(err)
		p.render(w, status, page, view{Link: link, Problem: words})
	default:
		p.setCookie(w, session)
		http.Redirect(w, r, "/account?done="+page, http.StatusSeeOther)
	}
}

func (p *Pages) signIn(w http.ResponseWriter, r *http.Request) {
	v := view{Email: r.PostFormValue("who"), GoogleOn: p.googleOn(r.Context())}
	who, err := account.CleanWho(v.Email)
	if err != nil {
		who = "malformed"
	}
	here := try{signInHere, who + " " + p.from(r)}
	err = p.allow(r.Context(), try{signInFrom, p.from(r)}, here, try{signInAddress, who})
	var session string
	if err == nil {
		session, err = p.Accounts.SignIn(r.Context(), v.Email, r.PostFormValue("password"))
	}
	if errors.Is(err, account.ErrUnconfirmed) {
		p.note(w, http.StatusOK, "members.unconfirmed")
		return
	}
	if err != nil {
		var status int
		status, v.Problem = problem(err)
		p.render(w, status, "sign-in", v)
		return
	}
	_ = p.Limits.Forget(r.Context(), here.rule, here.who)
	p.setCookie(w, session)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (p *Pages) forgot(w http.ResponseWriter, r *http.Request) {
	start, v := time.Now(), view{Email: r.PostFormValue("email")}
	email, err := account.CleanEmail(v.Email)
	if err == nil {
		err = p.allow(r.Context(), try{joinFrom, p.from(r)}, try{emailTo, email})
	}
	if err != nil {
		var status int
		status, v.Problem = problem(err)
		p.render(w, status, "forgot", v)
		return
	}
	// The answer is the same whatever happens, or a failure would say there was an account.
	if err := p.Accounts.Forgot(r.Context(), email); err != nil {
		slog.Error("asking for a new password", "err", err)
	}
	p.settle(r.Context(), start)
	p.note(w, http.StatusOK, "members.check_email")
}

// The session cookie. The __Host- prefix makes the browser insist on HTTPS and this site alone,
// so nothing on another gameshed.fun address can see or set it.
func (p *Pages) cookieName() string {
	if p.Secure {
		return "__Host-session"
	}
	return "session"
}

func (p *Pages) setCookie(w http.ResponseWriter, value string) {
	c := &http.Cookie{Name: p.cookieName(), Value: value, Path: "/", HttpOnly: true, Secure: p.Secure, SameSite: http.SameSiteLaxMode, MaxAge: int(account.SessionTTL / time.Second)}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func (p *Pages) session(r *http.Request) string {
	c, err := r.Cookie(p.cookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

// Seen is Who for a page that isn't one of these but is part of using the site, such as a game
// asking who is playing. It moves the cookie on too, or somebody whose pages all come from a cache
// would be signed out (specs/usage.md).
func (p *Pages) Seen(w http.ResponseWriter, r *http.Request) (account.Account, bool, error) {
	a, session, ok, err := p.Who(r)
	if ok {
		p.setCookie(w, session)
	}
	return a, ok, err
}

// From is who is asking, for limits only.
func (p *Pages) From(r *http.Request) string { return p.from(r) }

// Who is somebody signed in, and their session, for pages elsewhere. ok is false for a visitor.
func (p *Pages) Who(r *http.Request) (a account.Account, session string, ok bool, err error) {
	session = p.session(r)
	a, err = p.Accounts.Who(r.Context(), session)
	if errors.Is(err, account.ErrSignedOut) {
		return a, "", false, nil
	}
	return a, session, err == nil, err
}

func (p *Pages) signedIn(h func(http.ResponseWriter, *http.Request, account.Account)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session := p.session(r)
		a, err := p.Accounts.Who(r.Context(), session)
		if errors.Is(err, account.ErrSignedOut) {
			http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
			return
		} else if err != nil {
			p.failed(w, err)
			return
		}
		p.setCookie(w, session) // so the browser keeps it for another 90 days too
		ctx := account.WithSession(r.Context(), session)
		h(w, r.WithContext(actor.With(ctx, a.ID)), a) // the log says who made each change
	}
}

// adult is for pages a child's login doesn't have.
func (p *Pages) adult(h func(http.ResponseWriter, *http.Request, account.Account)) http.HandlerFunc {
	return p.signedIn(func(w http.ResponseWriter, r *http.Request, a account.Account) {
		if a.Child {
			p.note(w, http.StatusNotFound, "members.ask_parent")
			return
		}
		h(w, r, a)
	})
}

// accountView is the account page as it stands.
func (p *Pages) accountView(ctx context.Context, a account.Account) (v view, err error) {
	v.Nickname = a.Nickname
	if err := p.ways(ctx, a.ID, &v); err != nil {
		return v, err
	}
	v.Admin = p.HasAdmin != nil && p.HasAdmin(ctx, a.ID)
	v.FriendsPage = p.friendsFor(ctx, a.ID)
	v.Children, err = p.Accounts.OnlyAdult(ctx, a.ID)
	return v, err
}

func (p *Pages) account(w http.ResponseWriter, r *http.Request, a account.Account) {
	if a.Child {
		p.childAccount(w, r, a)
		return
	}
	v, err := p.accountView(r.Context(), a)
	if err != nil {
		p.failed(w, err)
		return
	}
	switch d := r.URL.Query().Get("done"); d {
	case "confirm", "reset", "nickname", "password", "google", "joined", "checked", "disconnected", "password_added", "handed":
		v.Done = messages.Text("members.done."+d, nil)
	}
	v.AddOpen = r.URL.Query().Get("add") == "password"
	p.render(w, http.StatusOK, "account", v)
}

// changed shows the account page again, with what happened.
func (p *Pages) changed(w http.ResponseWriter, r *http.Request, a account.Account, done string, err error) {
	if err != nil {
		if errors.Is(err, account.ErrNotFound) {
			p.note(w, http.StatusNotFound, "members.not_here")
			return
		}
		status, words := problem(err)
		if errors.Is(err, account.ErrWrong) {
			words = messages.Text("members.account.wrong", nil)
		}
		v, err := p.accountView(r.Context(), a)
		if err != nil {
			p.failed(w, err)
			return
		}
		v.Problem = words
		p.render(w, status, "account", v)
		return
	}
	http.Redirect(w, r, "/account?done="+done, http.StatusSeeOther)
}

func (p *Pages) changeNickname(w http.ResponseWriter, r *http.Request, a account.Account) {
	name := r.PostFormValue("nickname")
	err := p.mayRename(r.Context(), a.ID, name)
	if err == nil {
		err = p.Accounts.ChangeNickname(r.Context(), a.ID, name)
	}
	p.changed(w, r, a, "nickname", err)
}

// mayRename counts a change of name. Names that wouldn't be allowed anyway don't count.
func (p *Pages) mayRename(ctx context.Context, id ids.UUID, name string) error {
	if _, err := nickname.Clean(name); err != nil {
		return err
	}
	return p.Limits.Allow(ctx, rename, id.String())
}

func (p *Pages) changePassword(w http.ResponseWriter, r *http.Request, a account.Account) {
	err := p.allow(r.Context(), try{proveAccount, a.ID.String()})
	var session string
	if err == nil {
		session, err = p.Accounts.ChangePassword(r.Context(), a.ID, r.PostFormValue("current"), r.PostFormValue("password"))
	}
	if err == nil {
		w.Header().Del("Set-Cookie")
		p.setCookie(w, session)
	}
	p.changed(w, r, a, "password", err)
}

func (p *Pages) signOut(w http.ResponseWriter, r *http.Request) {
	if err := p.Accounts.SignOut(r.Context(), p.session(r)); err != nil {
		p.failed(w, err) // saying "signed out" when they aren't would be worse
		return
	}
	p.setCookie(w, "")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (p *Pages) signOutEverywhere(w http.ResponseWriter, r *http.Request, a account.Account) {
	if err := p.Accounts.SignOutEverywhere(r.Context(), a.ID); err != nil {
		p.failed(w, err)
		return
	}
	w.Header().Del("Set-Cookie")
	p.setCookie(w, "")
	http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
}

func (p *Pages) delete(w http.ResponseWriter, r *http.Request, a account.Account) {
	err := p.allow(r.Context(), try{proveAccount, a.ID.String()})
	if err == nil {
		err = p.Accounts.Delete(r.Context(), a.ID, r.PostFormValue("password"))
	}
	if err != nil {
		p.changed(w, r, a, "", err)
		return
	}
	w.Header().Del("Set-Cookie")
	p.setCookie(w, "")
	p.note(w, http.StatusOK, "members.deleted")
}
