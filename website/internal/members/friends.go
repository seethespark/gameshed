package members

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"html/template"
	"log/slog"
	"net/http"

	"gameshed/internal/account"
	"gameshed/internal/actor"
	"gameshed/internal/friends"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
)

// The friends pages (specs/friends.md). To anybody feature.friends isn't open to, they are "not
// found", like an address that doesn't exist.

// addScript takes a link's code from after the #, where it stays out of logs, and posts it. It is
// the only script these pages have, and the only one allowed.
const addScript = `(function () {
  function add() {
    var found = /^#add=([A-Za-z0-9]{8})$/.exec(location.hash), form = document.getElementById('add');
    if (!found || !form) return;
    history.replaceState(null, '', location.pathname);
    form.elements.code.value = found[1];
    form.submit();
  }
  addEventListener('hashchange', add);
  add();
})();`

var addScriptHash = func() string {
	sum := sha256.Sum256([]byte(addScript))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

type friendsView struct {
	friends.List
	// SignedOut is a visitor, who is asked to sign in and open their link again.
	SignedOut bool
	Script    template.JS
	Code      string // of the link they are deciding on
	Link      string // the link just made
	Owner     string // whose link they are deciding on
	// Paused is their own switch against being asked to play, and their grown-up's.
	Paused account.Paused
}

type friendRow struct{ ID, Nickname, Since string }

// friendsFor reports whether friends is open to somebody. Any doubt is a no.
func (p *Pages) friendsFor(ctx context.Context, who ids.UUID) bool {
	if p.Friends == nil {
		return false
	}
	open, err := p.Friends.Open(ctx, who)
	if err != nil {
		slog.Warn("whether friends is open can't be told, so it is closed", "err", err)
		return false
	}
	return open
}

func notFound(w http.ResponseWriter) {
	http.Error(w, messages.Text("site.not_found", nil), http.StatusNotFound)
}

// friendly is a page for anybody signed in, adult or child, whom friends is open to.
func (p *Pages) friendly(h func(http.ResponseWriter, *http.Request, account.Account)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session := p.session(r)
		a, err := p.Accounts.Who(r.Context(), session)
		if errors.Is(err, account.ErrSignedOut) {
			switch {
			case !p.friendsFor(r.Context(), ids.UUID{}):
				notFound(w)
			case r.Method == http.MethodGet:
				p.drawFriends(w, http.StatusUnauthorized, view{}, friendsView{SignedOut: true})
			default:
				http.Redirect(w, r, "/sign-in", http.StatusSeeOther)
			}
			return
		} else if err != nil {
			p.failed(w, err)
			return
		}
		if !p.friendsFor(r.Context(), a.ID) {
			notFound(w)
			return
		}
		p.setCookie(w, session)
		h(w, r.WithContext(actor.With(r.Context(), a.ID)), a)
	}
}

func (p *Pages) drawFriends(w http.ResponseWriter, status int, v view, f friendsView) {
	f.Script = addScript
	v.Pals = &f
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'; script-src "+addScriptHash)
	p.render(w, status, "friends", v)
}

// friendsPage is the list as it stands, with whatever has just happened.
func (p *Pages) friendsPage(w http.ResponseWriter, r *http.Request, a account.Account, status int, v view, f friendsView) {
	var err error
	if f.List, err = p.Friends.List(r.Context(), a.ID); err == nil {
		f.Paused, err = p.Accounts.Paused(r.Context(), a.ID)
	}
	if err != nil {
		p.failed(w, err)
		return
	}
	p.drawFriends(w, status, v, f)
}

func (p *Pages) friendsList(w http.ResponseWriter, r *http.Request, a account.Account) {
	var v view
	switch d := r.URL.Query().Get("done"); d {
	case "asked", "yes", "no", "cancelled", "removed", "hidden", "shown", "paused", "resumed":
		v.Done = words("members.friends.done." + d)
	}
	p.friendsPage(w, r, a, http.StatusOK, v, friendsView{})
}

// friendsDone goes back to the list, or shows it with what went wrong.
func (p *Pages) friendsDone(w http.ResponseWriter, r *http.Request, a account.Account, done string, err error) {
	switch {
	case err == nil:
		http.Redirect(w, r, "/friends?done="+done, http.StatusSeeOther)
	case errors.Is(err, friends.ErrNotFound):
		p.friendsPage(w, r, a, http.StatusNotFound, view{Problem: messages.ForError(err)}, friendsView{})
	default:
		status, trouble := problem(err)
		p.friendsPage(w, r, a, status, view{Problem: trouble}, friendsView{})
	}
}

// formID is an id from a form. Anything malformed is one nobody has.
func formID(r *http.Request, name string) (ids.UUID, error) {
	id, err := ids.ParseUUID(r.PostFormValue(name))
	if err != nil {
		return ids.UUID{}, friends.ErrNotFound
	}
	return id, nil
}

func (p *Pages) makeFriendLink(w http.ResponseWriter, r *http.Request, a account.Account) {
	site, err := p.Address(r.Context())
	var code string
	if err == nil {
		code, err = p.Friends.MakeLink(r.Context(), a.ID)
	}
	if err != nil {
		p.friendsDone(w, r, a, "", err)
		return
	}
	p.drawFriends(w, http.StatusOK, view{Title: words("members.friends.link.title")}, friendsView{Link: site + "/friends/#add=" + code})
}

func (p *Pages) cancelFriendLink(w http.ResponseWriter, r *http.Request, a account.Account) {
	id, err := formID(r, "link")
	if err == nil {
		err = p.Friends.Cancel(r.Context(), a.ID, id)
	}
	p.friendsDone(w, r, a, "cancelled", err)
}

func (p *Pages) openFriendLink(w http.ResponseWriter, r *http.Request, a account.Account) {
	code := r.PostFormValue("code")
	owner, err := p.Friends.Look(r.Context(), a.ID, code)
	if err != nil {
		p.friendsDone(w, r, a, "", err)
		return
	}
	p.drawFriends(w, http.StatusOK, view{Title: words("members.friends.open.title", "name", owner)}, friendsView{Code: code, Owner: owner})
}

func (p *Pages) answerFriendLink(w http.ResponseWriter, r *http.Request, a account.Account) {
	var err error
	done := "no"
	if r.PostFormValue("yes") == "yes" {
		done, err = "asked", p.Friends.SayYes(r.Context(), a.ID, r.PostFormValue("code"))
	}
	p.friendsDone(w, r, a, done, err)
}

func (p *Pages) decideFriend(w http.ResponseWriter, r *http.Request, a account.Account) {
	yes, done := r.PostFormValue("yes") == "yes", "no"
	if yes {
		done = "yes"
	}
	id, err := formID(r, "link")
	if err == nil {
		err = p.Friends.Decide(r.Context(), a.ID, id, yes)
	}
	p.friendsDone(w, r, a, done, err)
}

func (p *Pages) removeFriend(w http.ResponseWriter, r *http.Request, a account.Account) {
	id, err := formID(r, "friend")
	if err == nil {
		err = p.Friends.Remove(r.Context(), a.ID, id, r.PostFormValue("again") == "no")
	}
	p.friendsDone(w, r, a, "removed", err)
}

func (p *Pages) hideFamily(w http.ResponseWriter, r *http.Request, a account.Account) {
	hide, done := r.PostFormValue("show") != "yes", "shown"
	if hide {
		done = "hidden"
	}
	p.friendsDone(w, r, a, done, p.Friends.Hide(r.Context(), a.ID, r.PostFormValue("member"), hide))
}

// pauseInvitations is somebody's own switch against being asked to play.
func (p *Pages) pauseInvitations(w http.ResponseWriter, r *http.Request, a account.Account) {
	paused, done := r.PostFormValue("paused") == "yes", "resumed"
	if paused {
		done = "paused"
	}
	p.friendsDone(w, r, a, done, p.Accounts.Pause(r.Context(), a.ID, paused))
}

// pauseChild is a parent's switch for a child. The child can't turn it off.
func (p *Pages) pauseChild(w http.ResponseWriter, r *http.Request, a account.Account) {
	if !p.friendsFor(r.Context(), a.ID) {
		notFound(w)
		return
	}
	child, err := childID(r)
	if err == nil {
		err = p.mayChange(r, a, false)
	}
	if err == nil {
		err = p.Accounts.PauseChild(r.Context(), a.ID, child, r.PostFormValue("paused") == "yes")
	}
	if err != nil {
		p.refused(w, r, a, view{}, err)
		return
	}
	http.Redirect(w, r, "/family?done=friends", http.StatusSeeOther)
}

// removeChildFriend is a parent taking somebody off a child's list, for good.
func (p *Pages) removeChildFriend(w http.ResponseWriter, r *http.Request, a account.Account) {
	if !p.friendsFor(r.Context(), a.ID) {
		notFound(w)
		return
	}
	child, err := childID(r)
	if err == nil {
		err = p.mayChange(r, a, false)
	}
	if err == nil {
		err = p.Accounts.LooksAfter(r.Context(), a.ID, child)
	}
	var friend ids.UUID
	if err == nil {
		friend, err = formID(r, "friend")
	}
	if err == nil {
		err = p.Friends.RemoveFromChild(r.Context(), child, friend)
	}
	switch {
	case errors.Is(err, friends.ErrNotFound):
		notFound(w)
	case err != nil:
		p.refused(w, r, a, view{}, err)
	default:
		http.Redirect(w, r, "/family?done=friend_removed", http.StatusSeeOther)
	}
}
