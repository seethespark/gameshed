package members

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/feedback"
	"gameshed/internal/friends"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
	"gameshed/internal/rooms"
	"gameshed/internal/usage"
	"gameshed/internal/votes"
)

// familyChange limits everything a parent can do here, as some of it takes real work.
var familyChange = limit.Rule{Name: "family_change", Max: 60, Window: time.Hour}

// familyView is the family page.
type familyView struct {
	Children []childView
	Other    string // the other adult's nickname
	Owner    bool   // whether this adult made the family
	Full     bool
	Grown    []grownView // those who took their own login over
	Member   string      // set for one of them: whose family they are in. They see nothing of it
}

type grownView struct{ ID, Nickname string }

type childView struct {
	Concerns []concernView // what they have said is wrong
	List     []friendRow   // their friends outside the family, where friends is open
	Lists    bool          // whether it is

	ID, Nickname, Username, LastUsed string
	Agreed                           bool   // this adult has, to playing with friends
	Friends                          string // where that stands, in words
	Pending                          string // the address a handover is waiting on
	// Paused is this adult's switch against friends asking the child to play, and PausedByOther the
	// other adult's.
	Paused, PausedByOther bool
}

type concernView struct {
	On, What, Stands string
}

// shown is something that can't be seen again.
type shown struct{ Label, Value string }

func words(id string, params ...string) string {
	m := map[string]string{}
	for i := 0; i+1 < len(params); i += 2 {
		m[params[i]] = params[i+1]
	}
	return messages.Text(id, m)
}

func (p *Pages) familyView(ctx context.Context, a account.Account) (*familyView, error) {
	f, err := p.Accounts.Family(ctx, a.ID)
	if errors.Is(err, account.ErrNotFound) {
		return &familyView{Owner: true}, nil
	} else if err != nil {
		return nil, err
	}
	if f.IsGrown(a.ID) {
		v := &familyView{}
		for _, o := range f.Adults() {
			if f.Owns(o.ID) {
				v.Member = o.Nickname
			}
		}
		return v, nil
	}
	v := &familyView{Owner: f.Owns(a.ID)}
	for _, g := range f.Grown() {
		v.Grown = append(v.Grown, grownView{g.ID.String(), g.Nickname})
	}
	for _, o := range f.Adults() {
		if o.ID != a.ID {
			v.Other = o.Nickname
		}
	}
	today := p.Accounts.Now().UTC().Truncate(24 * time.Hour)
	for _, c := range f.Children() {
		x := childView{ID: c.ID.String(), Nickname: c.Nickname, Username: c.Username, LastUsed: c.LastUsedOn.Format("2 January 2006")}
		if !c.LastUsedOn.Before(today) {
			x.LastUsed = words("members.family.today")
		}
		for _, g := range f.Guardians(c.ID) {
			if g.Guardian == a.ID {
				x.Agreed, x.Paused = g.MayPlay, g.Paused
			} else {
				x.PausedByOther = g.Paused
			}
		}
		switch {
		case f.MayPlay(c.ID):
			x.Friends = words("members.family.friends.on")
		case x.Agreed:
			x.Friends = words("members.family.friends.waiting", "name", v.Other)
		default:
			x.Friends = words("members.family.friends.off")
		}
		if x.Lists = p.friendsFor(ctx, a.ID); x.Lists {
			list, err := p.Friends.OfChild(ctx, c.ID)
			if err != nil {
				return nil, err
			}
			for _, f := range list {
				x.List = append(x.List, friendRow{f.ID.String(), f.Nickname, f.Since.Format("2 January 2006")})
			}
		}
		if x.Pending, err = p.Accounts.PendingHandover(ctx, c.ID); err != nil {
			return nil, err
		}
		v.Children = append(v.Children, x)
	}
	v.Full = len(v.Children) >= account.MaxChildren
	return v, p.concerns(ctx, f, v)
}

func (p *Pages) drawFamily(w http.ResponseWriter, r *http.Request, a account.Account, status int, v view) {
	var err error
	if err = p.ways(r.Context(), a.ID, &v); err == nil {
		v.Family, err = p.familyView(r.Context(), a)
	}
	if err != nil {
		p.failed(w, err)
		return
	}
	p.render(w, status, "family", v)
}

func (p *Pages) family(w http.ResponseWriter, r *http.Request, a account.Account) {
	var v view
	switch d := r.URL.Query().Get("done"); d {
	case "nickname", "sign-out", "friends", "friend_removed", "delete", "join", "remove", "leave", "handover", "handover_cancelled":
		v.Done = words("members.family.done." + d)
	}
	p.drawFamily(w, r, a, http.StatusOK, v)
}

// refused shows the family page again with what went wrong. A child who isn't theirs, and one who
// doesn't exist, are both "not found".
func (p *Pages) refused(w http.ResponseWriter, r *http.Request, a account.Account, v view, err error) {
	if errors.Is(err, account.ErrNotFound) {
		p.note(w, http.StatusNotFound, "members.no_child")
		return
	}
	var status int
	status, v.Problem = problem(err)
	if errors.Is(err, account.ErrWrong) {
		v.Problem = words("members.account.wrong")
	}
	p.drawFamily(w, r, a, status, v)
}

func (p *Pages) mayChange(r *http.Request, a account.Account, proves bool) error {
	tries := []try{{familyChange, a.ID.String()}}
	if proves {
		tries = append(tries, try{proveAccount, a.ID.String()})
	}
	return p.allow(r.Context(), tries...)
}

// childID is which child a form is about. Anything malformed is a child nobody has.
func childID(r *http.Request) (ids.UUID, error) {
	id, err := ids.ParseUUID(r.PostFormValue("child"))
	if err != nil {
		return ids.UUID{}, account.ErrNotFound
	}
	return id, nil
}

// child is a change to one child, which ends back at the family page.
func (p *Pages) child(done string, do func(r *http.Request, a account.Account, child ids.UUID) error) http.HandlerFunc {
	return p.adult(func(w http.ResponseWriter, r *http.Request, a account.Account) {
		id, err := childID(r)
		if err == nil {
			err = p.mayChange(r, a, r.PostForm.Has("password"))
		}
		if err == nil {
			err = do(r, a, id)
		}
		if err != nil {
			p.refused(w, r, a, view{}, err)
			return
		}
		http.Redirect(w, r, "/family?done="+done, http.StatusSeeOther)
	})
}

func (p *Pages) renameChild(r *http.Request, a account.Account, id ids.UUID) error {
	name := r.PostFormValue("nickname")
	if err := p.Accounts.LooksAfter(r.Context(), a.ID, id); err != nil {
		return err // before counting, or a stranger could use up a child's changes
	}
	if err := p.mayRename(r.Context(), id, name); err != nil {
		return err
	}
	return p.Accounts.RenameChild(r.Context(), a.ID, id, name)
}
func (p *Pages) signOutChild(r *http.Request, a account.Account, id ids.UUID) error {
	return p.Accounts.SignOutChild(r.Context(), a.ID, id)
}
func (p *Pages) letPlay(r *http.Request, a account.Account, id ids.UUID) error {
	return p.Accounts.LetPlay(r.Context(), a.ID, id, r.PostFormValue("agree") == "yes", r.PostFormValue("password"))
}
func (p *Pages) deleteChild(r *http.Request, a account.Account, id ids.UUID) error {
	return p.Accounts.DeleteChild(r.Context(), a.ID, id, r.PostFormValue("password"))
}

func (p *Pages) addChild(w http.ResponseWriter, r *http.Request, a account.Account) {
	v := view{Nickname: r.PostFormValue("nickname"), Username: r.PostFormValue("username")}
	err := p.mayChange(r, a, true)
	var pass string
	if err == nil {
		pass, err = p.Accounts.AddChild(r.Context(), a.ID, r.PostFormValue("password"), v.Nickname, v.Username, r.PostFormValue("declare") == "yes")
	}
	if err != nil {
		p.refused(w, r, a, v, err)
		return
	}
	p.showPassphrase(w, strings.ToLower(strings.TrimSpace(v.Username)), pass)
}

func (p *Pages) newPassphrase(w http.ResponseWriter, r *http.Request, a account.Account) {
	id, err := childID(r)
	if err == nil {
		err = p.mayChange(r, a, false)
	}
	var pass string
	if err == nil {
		pass, err = p.Accounts.NewPassphrase(r.Context(), a.ID, id)
	}
	var about account.Held
	if err == nil {
		about, err = p.Accounts.HeldAboutChild(r.Context(), a.ID, id)
	}
	if err != nil {
		p.refused(w, r, a, view{}, err)
		return
	}
	p.showPassphrase(w, about.Username, pass)
}

func (p *Pages) showPassphrase(w http.ResponseWriter, username, pass string) {
	p.render(w, http.StatusOK, "once", view{Title: words("members.passphrase.title"), Body: words("members.passphrase.body"),
		Shown: []shown{{words("members.username"), username}, {words("members.passphrase"), pass}}})
}

func (p *Pages) invite(w http.ResponseWriter, r *http.Request, a account.Account) {
	err := p.mayChange(r, a, true)
	var link string
	if err == nil {
		link, err = p.Accounts.Invite(r.Context(), a.ID, r.PostFormValue("password"))
	}
	var site string
	if err == nil {
		site, err = p.Address(r.Context())
	}
	if err != nil {
		p.refused(w, r, a, view{}, err)
		return
	}
	p.render(w, http.StatusOK, "once", view{Title: words("members.invited.title"), Body: words("members.invited.body"),
		Shown: []shown{{words("members.invited.link"), site + link}}})
}

func (p *Pages) removeAdult(w http.ResponseWriter, r *http.Request, a account.Account) {
	err := p.mayChange(r, a, true)
	if err == nil {
		err = p.Accounts.RemoveAdult(r.Context(), a.ID, r.PostFormValue("password"))
	}
	p.familyChanged(w, r, a, "remove", err)
}

func (p *Pages) leave(w http.ResponseWriter, r *http.Request, a account.Account) {
	err := p.mayChange(r, a, false)
	if err == nil {
		err = p.Accounts.Leave(r.Context(), a.ID)
	}
	p.familyChanged(w, r, a, "leave", err)
}

func (p *Pages) familyChanged(w http.ResponseWriter, r *http.Request, a account.Account, done string, err error) {
	if err != nil {
		p.refused(w, r, a, view{}, err)
		return
	}
	http.Redirect(w, r, "/family?done="+done, http.StatusSeeOther)
}

// openInvitation can be read by whoever has the link, signed in or not. It shows only the
// nickname of the adult who made it.
func (p *Pages) openInvitation(w http.ResponseWriter, r *http.Request) {
	p.invitation(w, r, r.URL.Query().Get("link"), "")
}

func (p *Pages) invitation(w http.ResponseWriter, r *http.Request, link, trouble string) {
	err := p.allow(r.Context(), try{linkFrom, p.from(r)})
	var by account.Account
	if err == nil {
		by, err = p.Accounts.Invitation(r.Context(), link)
	}
	if errors.Is(err, account.ErrLink) {
		p.note(w, http.StatusNotFound, "members.dead_invitation")
		return
	} else if err != nil {
		p.failed(w, err)
		return
	}
	me, err := p.Accounts.Who(r.Context(), p.session(r))
	switch {
	case errors.Is(err, account.ErrSignedOut):
		p.note(w, http.StatusOK, "members.invitation_signed_out")
	case err != nil:
		p.failed(w, err)
	case me.Child:
		p.note(w, http.StatusNotFound, "members.ask_parent")
	default:
		status := http.StatusOK
		if trouble != "" {
			status = http.StatusUnprocessableEntity
		}
		p.render(w, status, "family-join", view{Link: link, Problem: trouble, Nickname: me.Nickname, Body: words("members.family-join.body", "name", by.Nickname)})
	}
}

func (p *Pages) acceptInvitation(w http.ResponseWriter, r *http.Request, a account.Account) {
	link := r.PostFormValue("link")
	err := p.mayChange(r, a, false)
	if err == nil {
		err = p.Accounts.Accept(r.Context(), a.ID, link, r.PostFormValue("declare") == "yes")
	}
	switch {
	case err == nil:
		http.Redirect(w, r, "/family?done=join", http.StatusSeeOther)
	case errors.Is(err, account.ErrLink):
		p.note(w, http.StatusNotFound, "members.dead_invitation")
	case errors.Is(err, account.ErrDeclare), errors.Is(err, account.ErrInFamily), errors.Is(err, account.ErrTwoAdults), errors.Is(err, account.ErrOwnLink):
		_, trouble := problem(err)
		p.invitation(w, r, link, trouble)
	default:
		p.failed(w, err)
	}
}

// childAccount is what a child sees: what their parent can do, and signing out.
func (p *Pages) childAccount(w http.ResponseWriter, r *http.Request, a account.Account) {
	company, err := p.Accounts.Company(r.Context(), a.ID)
	if err != nil {
		p.failed(w, err)
		return
	}
	p.render(w, http.StatusOK, "child", view{Nickname: a.Nickname, Friends: !company.FamilyOnly, FriendsPage: p.friendsFor(r.Context(), a.ID)})
}

func (p *Pages) download(w http.ResponseWriter, r *http.Request, a account.Account) {
	h, err := p.Accounts.Held(r.Context(), a.ID)
	if err == nil {
		err = p.mayChange(r, a, false)
	}
	var played []usage.Played
	if err == nil && p.Played != nil {
		played, err = p.Played(r.Context(), a.ID)
	}
	out := holding{Held: h, Played: played}
	if err == nil && p.Stars != nil {
		out.Starred, err = p.Stars.Held(r.Context(), a.ID)
	}
	if err == nil && p.Friends != nil {
		out.Friends, err = p.Friends.Held(r.Context(), a.ID)
	}
	if err == nil {
		err = p.asked(r.Context(), a.ID, &out)
	}
	if err == nil && p.Feedback != nil {
		out.Given, out.Said, err = p.Feedback.Held(r.Context(), a.ID)
	}
	if err != nil {
		p.failed(w, err)
		return
	}
	p.send(w, out)
}

// holding is a download.
type holding struct {
	account.Held
	Played []usage.Played   `json:"games_played_in_the_last_90_days,omitempty"`
	Given  []feedback.Given `json:"feedback,omitempty"`
	Said   []feedback.Said  `json:"said_something_was_wrong,omitempty"`
	// Starred is the games they have given a star and not taken back.
	Starred []votes.Given `json:"games_starred,omitempty"`
	// Friends says when and how each friendship was made, never who with.
	Friends *friends.Held `json:"friends,omitempty"`
	// Invited is when they were asked to play and what they answered, never by whom.
	Invited []rooms.HeldInvitation `json:"asked_to_play,omitempty"`
	// NotAsked is their own switch against being asked, and NotAskedByGrownUp a parent's.
	NotAsked          bool `json:"asked_not_to_be_asked_to_play,omitempty"`
	NotAskedByGrownUp bool `json:"a_grown_up_asked_not_to_be_asked_to_play,omitempty"`
}

// asked adds what is held about being asked to play.
func (p *Pages) asked(ctx context.Context, id ids.UUID, out *holding) error {
	paused, err := p.Accounts.Paused(ctx, id)
	if err != nil {
		return err
	}
	out.NotAsked, out.NotAskedByGrownUp = paused.Own, paused.GrownUp
	if p.Invited != nil {
		out.Invited, err = p.Invited(ctx, id)
	}
	return err
}

func (p *Pages) downloadChild(w http.ResponseWriter, r *http.Request, a account.Account) {
	id, err := childID(r)
	if err == nil {
		err = p.mayChange(r, a, false)
	}
	var h account.Held
	if err == nil {
		h, err = p.Accounts.HeldAboutChild(r.Context(), a.ID, id)
	}
	out := holding{Held: h}
	if err == nil && p.Stars != nil {
		out.Starred, err = p.Stars.Held(r.Context(), id)
	}
	if err == nil && p.Friends != nil {
		out.Friends, err = p.Friends.Held(r.Context(), id)
	}
	if err == nil {
		err = p.asked(r.Context(), id, &out)
	}
	if err == nil && p.Feedback != nil {
		out.Given, out.Said, err = p.Feedback.Held(r.Context(), id)
	}
	if err != nil {
		p.refused(w, r, a, view{}, err)
		return
	}
	p.send(w, out)
}

func (p *Pages) send(w http.ResponseWriter, h any) {
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		p.failed(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="game-shed.json"`)
	_, _ = w.Write(append(b, '\n'))
}

// concerns adds what each child has said is wrong: what they chose and when, not who else was there.
func (p *Pages) concerns(ctx context.Context, f account.Family, v *familyView) error {
	if p.Feedback == nil {
		return nil
	}
	var children []ids.UUID
	for _, c := range f.Children() {
		children = append(children, c.ID)
	}
	if len(children) == 0 {
		return nil
	}
	said, err := p.Feedback.Store.RaisedBy(ctx, children)
	if err != nil {
		return err
	}
	for i, c := range f.Children() {
		for _, x := range said {
			if x.By == c.ID {
				stands := "members.concerns.waiting"
				if x.Resolved != nil {
					stands = "members.concerns.done"
				}
				v.Children[i].Concerns = append(v.Children[i].Concerns, concernView{x.At.Format("2 January 2006"), words("concern.kind." + x.Kind), words(stands)})
			}
		}
	}
	return nil
}
