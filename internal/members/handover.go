package members

import (
	"context"
	"errors"
	"net/http"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
)

// Handing a child's login over at 13 (specs/families.md).

func (p *Pages) handOver(w http.ResponseWriter, r *http.Request, a account.Account) {
	start := time.Now()
	id, err := childID(r)
	email, emailErr := account.CleanEmail(r.PostFormValue("email"))
	if err == nil {
		err = emailErr
	}
	if err == nil {
		err = p.mayChange(r, a, true)
	}
	if err == nil {
		err = p.allow(r.Context(), try{emailTo, email})
	}
	if err == nil {
		err = p.Accounts.HandOver(r.Context(), a.ID, id, r.PostFormValue("password"), email, r.PostFormValue("thirteen") == "yes")
	}
	if err != nil {
		p.refused(w, r, a, view{}, err)
		return
	}
	p.settle(r.Context(), start)
	http.Redirect(w, r, "/family?done=handover", http.StatusSeeOther)
}

func (p *Pages) cancelHandover(r *http.Request, a account.Account, id ids.UUID) error {
	return p.Accounts.CancelHandover(r.Context(), a.ID, id)
}

func (p *Pages) removeGrown(w http.ResponseWriter, r *http.Request, a account.Account) {
	who, err := ids.ParseUUID(r.PostFormValue("member"))
	if err != nil {
		err = account.ErrNotFound
	} else {
		err = p.mayChange(r, a, true)
	}
	if err == nil {
		err = p.Accounts.RemoveGrown(r.Context(), a.ID, who, r.PostFormValue("password"))
	}
	p.familyChanged(w, r, a, "remove", err)
}

// openHandover is opened by the young person, signed in as anybody or nobody.
func (p *Pages) openHandover(w http.ResponseWriter, r *http.Request) {
	link := r.URL.Query().Get("link")
	if err := p.allow(r.Context(), try{linkFrom, p.from(r)}); err != nil {
		p.failed(w, err)
		return
	}
	p.drawHandover(w, r.Context(), http.StatusOK, view{Link: link})
}

func (p *Pages) drawHandover(w http.ResponseWriter, ctx context.Context, status int, v view) {
	from, err := p.Accounts.HandoverFrom(ctx, v.Link)
	if errors.Is(err, account.ErrLink) {
		p.note(w, http.StatusNotFound, "members.dead_handover")
		return
	} else if err != nil {
		p.failed(w, err)
		return
	}
	v.Body = words("members.handover.body", "name", from)
	p.render(w, status, "handover", v)
}

func (p *Pages) takeOver(w http.ResponseWriter, r *http.Request) {
	v := view{Link: r.PostFormValue("link"), Username: r.PostFormValue("username")}
	err := p.allow(r.Context(), try{linkFrom, p.from(r)}, try{signInHere, "handover " + v.Link})
	var session string
	if err == nil {
		session, err = p.Accounts.TakeOver(r.Context(), v.Link, v.Username, r.PostFormValue("password"))
	}
	switch {
	case errors.Is(err, account.ErrLink):
		p.note(w, http.StatusNotFound, "members.dead_handover")
	case err != nil:
		var status int
		status, v.Problem = problem(err)
		p.drawHandover(w, r.Context(), status, v)
	default:
		p.setCookie(w, session)
		http.Redirect(w, r, "/account?done=handed", http.StatusSeeOther)
	}
}
