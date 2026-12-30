package members

// Signing in with Google (specs/google-sign-in.md). The way out is a link, and Google sends the
// browser back with a GET. What the flow must remember is in one encrypted cookie, which goes
// however the flow ends.

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/google"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
	"gameshed/internal/nickname"
)

var googleFrom = limit.Rule{Name: "google_from", Max: 30, Window: 15 * time.Minute}

const flowFor = 10 * time.Minute

// The steps a flow can be at.
const (
	atGoogle = "google" // gone to Google
	toLink   = "link"   // back, and a password is wanted
	toJoin   = "join"   // back, and age and a nickname are wanted
)

// What a flow is for, from ?for=.
const (
	forSigningIn = ""
	forConnect   = "connect"
	forConfirm   = "confirm"
)

// pending is what the cookie holds.
type pending struct {
	Step, For, Back string
	google.Flow
	Account ids.UUID // who started it, or whose password is wanted
	google.Identity
	Ends time.Time
}

// googleConfig is the registration with Google, if both settings are set. The address Google
// returns to comes from the settings, never from the request.
func (p *Pages) googleConfig(ctx context.Context) (google.Config, bool) {
	if p.Google == nil || p.GoogleConfig == nil || p.Address == nil {
		return google.Config{}, false
	}
	c, ok := p.GoogleConfig(ctx)
	if !ok {
		return c, false
	}
	address, err := p.Address(ctx)
	if err != nil {
		slog.Error("no site address, so no Google", "err", err)
		return c, false
	}
	c.RedirectURL = address + "/google/callback"
	return c, true
}

func (p *Pages) googleOn(ctx context.Context) bool {
	_, ok := p.googleConfig(ctx)
	return ok
}

// withGoogle makes a page "not found" until Google is set up.
func (p *Pages) withGoogle(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !p.googleOn(r.Context()) {
			p.note(w, http.StatusNotFound, "members.not_here")
			return
		}
		h(w, r)
	}
}

func (p *Pages) flowName() string {
	if p.Secure {
		return "__Host-google"
	}
	return "google"
}

func (p *Pages) sealer() (cipher.AEAD, error) {
	block, err := aes.NewCipher(p.Key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

var flowUse = []byte("gameshed google flow")

// keep puts the flow in its cookie. SameSite is Lax, so that it comes back with Google's redirect.
func (p *Pages) keep(w http.ResponseWriter, f pending) error {
	aead, err := p.sealer()
	if err != nil {
		return err
	}
	plain, err := json.Marshal(f)
	if err != nil {
		return err
	}
	age := max(int(f.Ends.Sub(p.Accounts.Now()).Round(time.Second)/time.Second), 1)
	http.SetCookie(w, &http.Cookie{Name: p.flowName(), Value: base64.RawURLEncoding.EncodeToString(aead.Seal(nil, nil, plain, flowUse)),
		Path: "/", HttpOnly: true, Secure: p.Secure, SameSite: http.SameSiteLaxMode, MaxAge: age})
	return nil
}

func (p *Pages) drop(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: p.flowName(), Path: "/", HttpOnly: true, Secure: p.Secure, SameSite: http.SameSiteLaxMode, MaxAge: -1})
}

// flow reads the cookie. One that is missing, changed or old is no flow.
func (p *Pages) flow(r *http.Request) (f pending, ok bool) {
	c, err := r.Cookie(p.flowName())
	if err != nil {
		return f, false
	}
	sealed, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return f, false
	}
	aead, err := p.sealer()
	if err != nil {
		slog.Error("no key for the Google cookie", "err", err)
		return f, false
	}
	plain, err := aead.Open(nil, nil, sealed, flowUse)
	if err != nil || json.Unmarshal(plain, &f) != nil || !p.Accounts.Now().Before(f.Ends) {
		return pending{}, false
	}
	return f, true
}

// lost ends a flow that can't be finished.
func (p *Pages) lost(w http.ResponseWriter) {
	p.drop(w)
	p.note(w, http.StatusBadRequest, "members.google_failed")
}

// endedBy ends a flow with what went wrong.
func (p *Pages) endedBy(w http.ResponseWriter, r *http.Request, err error) {
	p.drop(w)
	if errors.Is(err, google.ErrFailed) {
		slog.Warn("signing in with Google", "err", err)
		p.Accounts.GoogleFailed(r.Context())
		p.note(w, http.StatusBadRequest, "members.google_failed")
		return
	}
	p.failed(w, err)
}

// visitor is who is signed in, if anybody.
func (p *Pages) visitor(r *http.Request) (a account.Account, session string, err error) {
	session = p.session(r)
	a, err = p.Accounts.Who(r.Context(), session)
	if errors.Is(err, account.ErrSignedOut) {
		return account.Account{}, "", nil
	}
	return a, session, err
}

// startGoogle sends the browser to Google.
func (p *Pages) startGoogle(w http.ResponseWriter, r *http.Request) {
	c, _ := p.googleConfig(r.Context())
	a, _, err := p.visitor(r)
	if err != nil {
		p.failed(w, err)
		return
	}
	if a.Child {
		p.note(w, http.StatusNotFound, "members.ask_parent")
		return
	}
	f := pending{Step: atGoogle, For: r.URL.Query().Get("for"), Ends: p.Accounts.Now().Add(flowFor)}
	if f.For != forConnect && f.For != forConfirm {
		f.For = forSigningIn
	}
	if f.For != forSigningIn {
		if a.ID.IsZero() {
			http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
			return
		}
		f.Account = a.ID
		if r.URL.Query().Get("back") == "family" {
			f.Back = "family"
		}
	}
	if f.For == forConnect {
		if err := p.Accounts.CanLink(r.Context(), a.ID); errors.Is(err, account.ErrNotFound) || errors.Is(err, account.ErrHasGoogle) {
			http.Redirect(w, r, "/account", http.StatusSeeOther)
			return
		} else if err != nil {
			p.failed(w, err)
			return
		}
	}
	to, flow := p.Google.Begin(c)
	f.Flow = flow
	if err := p.keep(w, f); err != nil {
		p.failed(w, err)
		return
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// fromGoogle is where Google sends the browser back.
func (p *Pages) fromGoogle(w http.ResponseWriter, r *http.Request) {
	ctx, q := r.Context(), r.URL.Query()
	f, ok := p.flow(r)
	if err := p.allow(ctx, try{googleFrom, p.from(r)}); err != nil {
		p.drop(w)
		p.failed(w, err)
		return
	}
	// The state must be the one this browser left with, or the code is somebody else's.
	if !ok || f.Step != atGoogle || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(f.State)) != 1 {
		p.endedBy(w, r, google.ErrFailed)
		return
	}
	if q.Get("error") != "" {
		p.drop(w)
		p.note(w, http.StatusOK, "members.google_cancelled")
		return
	}
	a, session, err := p.visitor(r)
	if err != nil {
		p.endedBy(w, r, err)
		return
	}
	if a.Child {
		p.drop(w)
		p.note(w, http.StatusNotFound, "members.ask_parent")
		return
	}
	if f.For != forSigningIn && a.ID != f.Account {
		p.endedBy(w, r, google.ErrFailed)
		return
	}
	c, _ := p.googleConfig(ctx)
	who, err := p.Google.Exchange(ctx, c, q.Get("code"), f.Flow)
	if err != nil {
		p.endedBy(w, r, err)
		return
	}

	// Only what the next step needs goes on in the cookie.
	next := pending{For: f.For, Account: f.Account, Identity: who, Ends: f.Ends}
	switch f.For {
	case forConfirm:
		fresh, err := p.Accounts.ConfirmWithGoogle(ctx, a.ID, session, account.GoogleIdentity(who))
		if err != nil {
			p.endedBy(w, r, err)
			return
		}
		to := "/account?done=checked"
		if f.Back == "family" {
			to = "/family?done=checked"
		}
		p.signedInWith(w, r, fresh, to)
		return
	case forConnect:
		next.Step = toLink
	default:
		fresh, link, err := p.Accounts.FindGoogle(ctx, account.GoogleIdentity(who))
		switch {
		case err != nil:
			p.endedBy(w, r, err)
			return
		case fresh != "":
			p.signedInWith(w, r, fresh, "/")
			return
		case !link.IsZero():
			next.Step, next.Account = toLink, link
		default:
			next.Step = toJoin
		}
	}
	if err := p.keep(w, next); err != nil {
		p.endedBy(w, r, err)
		return
	}
	// Moving on takes Google's code out of the address bar, and makes reloading safe.
	http.Redirect(w, r, "/google/finish", http.StatusSeeOther)
}

func (p *Pages) signedInWith(w http.ResponseWriter, r *http.Request, session, to string) {
	p.drop(w)
	p.setCookie(w, session)
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func (p *Pages) finishGoogle(w http.ResponseWriter, r *http.Request) {
	switch f, ok := p.flow(r); {
	case ok && f.Step == toLink:
		p.drawLink(w, f, http.StatusOK, "")
	case ok && f.Step == toJoin:
		p.render(w, http.StatusOK, "google-join", view{})
	default:
		p.lost(w)
	}
}

func (p *Pages) drawLink(w http.ResponseWriter, f pending, status int, problem string) {
	id := "members.google-link.found"
	if f.For == forConnect {
		id = "members.google-link.connect"
	}
	p.render(w, status, "google-link", view{Problem: problem, Body: messages.Text(id, map[string]string{"email": f.Email})})
}

func (p *Pages) linkGoogle(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	f, ok := p.flow(r)
	if !ok || f.Step != toLink {
		p.lost(w)
		return
	}
	// The same counts as signing in, so this is no second place to guess a password.
	var err error
	if f.For == forConnect {
		a, _, werr := p.visitor(r)
		if werr != nil {
			p.failed(w, werr)
			return
		}
		if a.ID != f.Account {
			p.lost(w)
			return
		}
		err = p.allow(ctx, try{proveAccount, f.Account.String()})
	} else {
		who, cerr := account.CleanEmail(f.Email)
		if cerr != nil {
			p.lost(w)
			return
		}
		err = p.allow(ctx, try{signInFrom, p.from(r)}, try{signInHere, who + " " + p.from(r)}, try{signInAddress, who})
	}
	var session string
	if err == nil {
		session, err = p.Accounts.LinkGoogle(ctx, f.Account, r.PostFormValue("password"), account.GoogleIdentity(f.Identity))
	}
	switch {
	case err == nil:
		p.signedInWith(w, r, session, "/account?done=google")
	case errors.Is(err, account.ErrWrong):
		p.drawLink(w, f, http.StatusUnprocessableEntity, messages.Text("members.account.wrong", nil))
	case errors.Is(err, limit.ErrTooMany):
		status, words := problem(err)
		p.drawLink(w, f, status, words)
	default:
		p.endedBy(w, r, err)
	}
}

func (p *Pages) joinWithGoogle(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	f, ok := p.flow(r)
	if !ok || f.Step != toJoin {
		p.lost(w)
		return
	}
	v := view{Nickname: r.PostFormValue("nickname")}
	switch r.PostFormValue("age") {
	case "over":
		v.Over13 = true
	case "under": // nothing is kept, the cookie included
		p.drop(w)
		p.note(w, http.StatusOK, "members.under")
		return
	default:
		v.Problem = messages.Text("members.join.age_missing", nil)
		p.render(w, http.StatusUnprocessableEntity, "google-join", v)
		return
	}
	err := p.allow(ctx, try{joinFrom, p.from(r)})
	var session string
	if err == nil {
		session, err = p.Accounts.JoinWithGoogle(ctx, account.GoogleIdentity(f.Identity), v.Nickname)
	}
	switch {
	case err == nil:
		p.signedInWith(w, r, session, "/account?done=joined")
	case errors.Is(err, nickname.ErrShape), errors.Is(err, nickname.ErrBlocked), errors.Is(err, limit.ErrTooMany):
		var status int
		status, v.Problem = problem(err)
		p.render(w, status, "google-join", v)
	default:
		p.endedBy(w, r, err)
	}
}

func (p *Pages) disconnectGoogle(w http.ResponseWriter, r *http.Request, a account.Account) {
	err := p.allow(r.Context(), try{proveAccount, a.ID.String()})
	var session string
	if err == nil {
		session, err = p.Accounts.DisconnectGoogle(r.Context(), a.ID, r.PostFormValue("password"))
	}
	if err == nil {
		w.Header().Del("Set-Cookie")
		p.setCookie(w, session)
	}
	p.changed(w, r, a, "disconnected", err)
}

func (p *Pages) addPassword(w http.ResponseWriter, r *http.Request, a account.Account) {
	err := p.allow(r.Context(), try{proveAccount, a.ID.String()})
	var session string
	if err == nil {
		session, err = p.Accounts.AddPassword(r.Context(), a.ID, r.PostFormValue("password"))
	}
	if err == nil {
		w.Header().Del("Set-Cookie")
		p.setCookie(w, session)
	}
	p.changed(w, r, a, "password_added", err)
}

// ways fills in how this account signs in, which decides what its pages ask for.
func (p *Pages) ways(ctx context.Context, id ids.UUID, v *view) error {
	ways, err := p.Accounts.Ways(ctx, id)
	v.GoogleOn, v.HasGoogle = p.googleOn(ctx), ways.Google
	v.NoPassword, v.Check = !ways.Password, !ways.Password && !ways.Fresh
	return err
}
