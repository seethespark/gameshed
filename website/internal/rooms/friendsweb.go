package rooms

// The routes for asking a friend (specs/friends.md). To anybody friends isn't open to, they are
// "not found", like an address that doesn't exist.

import (
	"context"
	"net/http"

	"gameshed/internal/ids"
)

func (w *Web) friendly(h handler) handler {
	return func(ctx context.Context, p player, code string, r *http.Request) (any, error) {
		if w.Rooms.Friends == nil || !p.open(FriendsGate) {
			return nil, ErrNotFound
		}
		return h(ctx, p, code, r)
	}
}

// allowed is whether a player may open a game.
func (p player) allowed(folder string) bool {
	_, ok := p.game(folder)
	return ok
}

// opens is the same of anybody else, who must also have friends and playing together open.
func (w *Web) opens(ctx context.Context, who ids.UUID) (func(string) bool, error) {
	open, err := w.Open(ctx, who)
	if err != nil {
		return nil, err
	}
	game := w.may(open)
	return func(folder string) bool {
		_, ok := game(folder)
		return ok && open(Gate) && open(FriendsGate)
	}, nil
}

type friendView struct {
	Ref      string `json:"ref"`
	Nickname string `json:"nickname"`
	Family   bool   `json:"family,omitempty"`
}

func (w *Web) listFriends(ctx context.Context, p player, _ string, _ *http.Request) (any, error) {
	list, err := w.Rooms.Friends.Askable(ctx, p.ID)
	v := struct {
		Friends []friendView `json:"friends"`
	}{[]friendView{}}
	for _, a := range list {
		v.Friends = append(v.Friends, friendView{a.Ref, a.Nickname, a.Family})
	}
	return v, err
}

// mostAsked is more than anybody has friends and family.
const mostAsked = 120

func (w *Web) invite(ctx context.Context, p player, code string, r *http.Request) (any, error) {
	var in struct {
		To []string `json:"to"`
	}
	if err := read(r, &in); err != nil {
		return nil, err
	} else if len(in.To) == 0 || len(in.To) > mostAsked {
		return nil, errRequest
	}
	if err := w.Rooms.Invite(ctx, p.Account, code, in.To, p.allowed, w.opens); err != nil {
		return nil, err
	}
	// Always this, whatever became of it.
	return struct {
		Asked bool `json:"asked"`
	}{true}, nil
}

func (w *Web) invitations(ctx context.Context, p player, _ string, _ *http.Request) (any, error) {
	type view struct {
		ID       string `json:"id"`
		Nickname string `json:"nickname"`
		Game     string `json:"game"`
		Title    string `json:"title"`
		Seconds  int    `json:"seconds"` // until it ends
	}
	watch, all, err := w.Rooms.Invitations(ctx, p.ID, p.allowed, w.opens)
	v := struct {
		Watch       bool   `json:"watch"`
		Invitations []view `json:"invitations"`
	}{watch, []view{}}
	for _, i := range all {
		v.Invitations = append(v.Invitations, view{i.ID.String(), i.Nickname, i.Game, w.Title(i.Game), int(i.Left.Seconds())})
	}
	return v, err
}

func invitationID(r *http.Request) (ids.UUID, error) {
	id, err := ids.ParseUUID(r.PathValue("id"))
	if err != nil {
		return ids.UUID{}, ErrNotFound
	}
	return id, nil
}

func (w *Web) join(ctx context.Context, p player, _ string, r *http.Request) (any, error) {
	id, err := invitationID(r)
	if err != nil {
		return nil, err
	}
	room, err := w.Rooms.Accept(ctx, p.Account, id, p.allowed, w.opens)
	if err != nil {
		return nil, err
	}
	return struct {
		URL string `json:"url"`
	}{"/" + room.Game + "/#room=" + room.Code}, nil
}

func (w *Web) notNow(ctx context.Context, p player, _ string, r *http.Request) (any, error) {
	id, err := invitationID(r)
	if err != nil {
		return nil, err
	}
	return struct{}{}, w.Rooms.Decline(ctx, p.ID, id)
}
