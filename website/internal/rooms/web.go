package rooms

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"gameshed/internal/account"
	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/messages"
)

// Gate is the feature that must be open, as well as the game itself.
const Gate = "feature.multiplayer"

var (
	errSignIn    = code.New("rooms.sign_in")
	errElsewhere = code.New("rooms.elsewhere")
	errRequest   = code.New("rooms.request")
)

// Web is the routes a game's page calls. They answer in JSON, and exist only while collecting is on.
type Web struct {
	Rooms *Rooms
	// Who is who is asking, if they are signed in.
	Who func(*http.Request) (account.Account, string, bool, error)
	// Open says whether somebody may open a gate.
	Open func(ctx context.Context, who ids.UUID) (func(key string) bool, error)
	// Game is what a folder's game.json says about playing together.
	Game func(folder string) (Game, bool)
	// Title is what a folder's game is called.
	Title func(folder string) string

	guard http.Handler
}

type player struct {
	account.Account
	// game finds a game this player may open.
	game func(folder string) (Game, bool)
	// open says whether a gate is open to them.
	open func(key string) bool
}

// may finds a game somebody may open, given their gates.
func (w *Web) may(open func(string) bool) func(string) (Game, bool) {
	return func(folder string) (Game, bool) {
		g, ok := w.Game(folder)
		return g, ok && open("game."+folder)
	}
}

type handler func(ctx context.Context, p player, code string, r *http.Request) (any, error)

// NewWeb prepares the routes.
func NewWeb(w Web) *Web {
	mux := http.NewServeMux()
	for route, h := range map[string]handler{
		"POST /play/rooms":                 w.make,
		"GET /play/rooms":                  w.mine,
		"GET /play/rooms/{code}":           w.look,
		"POST /play/rooms/{code}/ask":      w.ask,
		"POST /play/rooms/{code}/friends":  w.friends,
		"POST /play/rooms/{code}/let-in":   w.decide(true),
		"POST /play/rooms/{code}/refuse":   w.decide(false),
		"POST /play/rooms/{code}/ticket":   w.ticket,
		"POST /play/rooms/{code}/remove":   w.remove,
		"POST /play/rooms/{code}/leave":    w.leave,
		"POST /play/rooms/{code}/finished": w.finished,
		"POST /play/rooms/{code}/back":     w.back,
	} {
		mux.HandleFunc(route, w.player(h))
	}
	// These exist only while friends is open too.
	for route, h := range map[string]handler{
		"GET /play/friends":                   w.listFriends,
		"POST /play/rooms/{code}/invite":      w.invite,
		"GET /play/invitations":               w.invitations,
		"POST /play/invitations/{id}/join":    w.join,
		"POST /play/invitations/{id}/not-now": w.notNow,
	} {
		mux.HandleFunc(route, w.player(w.friendly(h)))
	}
	mux.HandleFunc("/", func(rw http.ResponseWriter, _ *http.Request) { answer(rw, nil, ErrNotFound) })
	cross := http.NewCrossOriginProtection()
	cross.SetDenyHandler(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { answer(rw, nil, errElsewhere) }))
	w.guard = cross.Handler(mux)
	return &w
}

// Has reports whether a request is for one of these.
func (w *Web) Has(r *http.Request) bool {
	for _, path := range []string{"/play/rooms", "/play/invitations"} {
		if r.URL.Path == path || strings.HasPrefix(r.URL.Path, path+"/") {
			return true
		}
	}
	return r.URL.Path == "/play/friends"
}

func (w *Web) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Cache-Control", "no-store")
	most := int64(1 << 10)
	if strings.HasSuffix(r.URL.Path, "/invite") {
		most = 8 << 10 // a hundred friends
	}
	r.Body = http.MaxBytesReader(rw, r.Body, most)
	w.guard.ServeHTTP(rw, r)
}

// player lets in only somebody signed in, with multiplayer open to them.
func (w *Web) player(h handler) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		a, _, ok, err := w.Who(r)
		if err != nil || !ok {
			if err == nil {
				err = errSignIn
			}
			answer(rw, nil, err)
			return
		}
		ctx := r.Context()
		open, err := w.Open(ctx, a.ID)
		if err == nil && !open(Gate) {
			err = ErrNotFound
		}
		if err != nil {
			answer(rw, nil, err)
			return
		}
		got, err := h(ctx, player{a, w.may(open), open}, strings.ToUpper(r.PathValue("code")), r)
		answer(rw, got, err)
	}
}

func read(r *http.Request, into any) error {
	if t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || t != "application/json" {
		return errRequest
	}
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		return errRequest
	}
	return nil
}

// What a page is told.
type (
	roomView struct {
		Code    string       `json:"code"`
		Game    string       `json:"game"`
		Seats   int          `json:"seats"`
		You     youView      `json:"you"`
		Players []playerView `json:"players"`          // in seats. While you wait outside, only who made it
		Asking  []askingView `json:"asking,omitempty"` // for the maker
	}
	youView struct {
		State string `json:"state"` // in, waiting or refused
		Seat  int    `json:"seat"`
	}
	playerView struct {
		Seat     int    `json:"seat"`
		Nickname string `json:"nickname"`
		Left     bool   `json:"left,omitempty"`
	}
	askingView struct {
		ID       string `json:"id"`
		Nickname string `json:"nickname"`
		Friends  bool   `json:"friends,omitempty"` // letting them in makes the two friends
		account  ids.UUID
	}
	passView struct {
		Address string `json:"address"`
		Ticket  string `json:"ticket"` // base64url
	}
	madeView struct {
		Room roomView `json:"room"`
		Pass passView `json:"pass"`
	}
)

func show(r Room, me Player) roomView {
	v := roomView{Code: r.Code, Game: r.Game, Seats: r.Seats, You: youView{State: "waiting"}, Players: []playerView{}}
	switch {
	case me.Refused != nil:
		v.You.State = "refused"
	case me.In():
		v.You = youView{"in", me.Seat}
	}
	for _, p := range r.Players {
		switch {
		case p.Admitted != nil && (me.In() || p.Account == r.Maker):
			v.Players = append(v.Players, playerView{p.Seat, p.Nickname, p.Left != nil})
		case p.Waiting() && me.In() && me.Account == r.Maker:
			v.Asking = append(v.Asking, askingView{ID: p.ID.String(), Nickname: p.Nickname, account: p.Account})
		}
	}
	return v
}

// forMaker is show, saying whom letting in would make a friend.
func (w *Web) forMaker(ctx context.Context, r Room, me Player) roomView {
	v := show(r, me)
	if f := w.Rooms.Friends; f != nil {
		for i, a := range v.Asking {
			v.Asking[i].Friends = !a.account.IsZero() && f.Would(ctx, me.Account, a.account)
		}
	}
	return v
}

func showPass(p Pass) passView {
	return passView{p.Address, base64.RawURLEncoding.EncodeToString(p.Ticket)}
}

func (w *Web) make(ctx context.Context, p player, _ string, r *http.Request) (any, error) {
	var in struct {
		Game  string `json:"game"`
		Seats int    `json:"seats"`
	}
	if err := read(r, &in); err != nil {
		return nil, err
	}
	g, ok := p.game(in.Game)
	if !ok {
		return nil, ErrNotFound
	}
	room, pass, err := w.Rooms.Make(ctx, p.Account, g, in.Seats)
	if err != nil {
		return nil, err
	}
	return madeView{show(room, room.Players[0]), showPass(pass)}, nil
}

func (w *Web) mine(ctx context.Context, p player, _ string, r *http.Request) (any, error) {
	rooms, err := w.Rooms.Mine(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	v := struct {
		Rooms []roomView `json:"rooms"`
	}{[]roomView{}}
	only := r.URL.Query().Get("game")
	for _, room := range rooms {
		if _, ok := p.game(room.Game); ok && (only == "" || only == room.Game) {
			me, _ := room.Of(p.ID)
			v.Rooms = append(v.Rooms, show(room, me)) // only for going back to one
		}
	}
	return v, nil
}

func (w *Web) look(ctx context.Context, p player, code string, _ *http.Request) (any, error) {
	room, me, err := w.Rooms.Look(ctx, p.ID, code)
	if err != nil {
		return nil, err
	}
	if _, ok := p.game(room.Game); !ok {
		return nil, ErrNotFound
	}
	return w.forMaker(ctx, room, me), nil
}

func (w *Web) ask(ctx context.Context, p player, code string, _ *http.Request) (any, error) {
	room, me, err := w.Rooms.Ask(ctx, p.Account, code, func(game string) bool { _, ok := p.game(game); return ok })
	if err != nil {
		return nil, err
	}
	return show(room, me), nil
}

func (w *Web) friends(ctx context.Context, p player, code string, _ *http.Request) (any, error) {
	yes, err := w.Rooms.WouldBeFriends(ctx, p.Account, code, func(game string) bool { _, ok := p.game(game); return ok })
	return struct {
		Friends bool `json:"friends"`
	}{yes}, err
}

func (w *Web) decide(letIn bool) handler {
	return func(ctx context.Context, p player, code string, r *http.Request) (any, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := read(r, &in); err != nil {
			return nil, err
		}
		id, err := ids.ParseUUID(in.ID)
		if err != nil {
			return nil, ErrNotFound
		}
		room, err := w.Rooms.Decide(ctx, p.ID, code, id, letIn)
		if err != nil {
			return nil, err
		}
		me, _ := room.Of(p.ID)
		return w.forMaker(ctx, room, me), nil
	}
}

func (w *Web) ticket(ctx context.Context, p player, code string, _ *http.Request) (any, error) {
	pass, err := w.Rooms.Ticket(ctx, p.Account, code, p.game)
	if err != nil {
		return nil, err
	}
	return showPass(pass), nil
}

func (w *Web) remove(ctx context.Context, p player, code string, r *http.Request) (any, error) {
	var in struct {
		Seat *int `json:"seat"`
	}
	if err := read(r, &in); err != nil {
		return nil, err
	} else if in.Seat == nil {
		return nil, errRequest
	}
	room, err := w.Rooms.Remove(ctx, p.ID, code, *in.Seat)
	if err != nil {
		return nil, err
	}
	me, _ := room.Of(p.ID)
	return w.forMaker(ctx, room, me), nil
}

func (w *Web) leave(ctx context.Context, p player, code string, _ *http.Request) (any, error) {
	return struct{}{}, w.Rooms.Leave(ctx, p.ID, code)
}

func (w *Web) back(ctx context.Context, p player, code string, _ *http.Request) (any, error) {
	return struct{}{}, w.Rooms.Back(ctx, p.ID, code)
}

func (w *Web) finished(ctx context.Context, p player, code string, _ *http.Request) (any, error) {
	return struct{}{}, w.Rooms.Finish(ctx, p.ID, code)
}

var statuses = []struct {
	err    error
	status int
}{
	{errSignIn, http.StatusUnauthorized},
	{errElsewhere, http.StatusForbidden},
	{errRequest, http.StatusBadRequest},
	{ErrNotFound, http.StatusNotFound},
	{limit.ErrTooMany, http.StatusTooManyRequests},
	{ErrNoService, http.StatusServiceUnavailable},
	{ErrFamilyOnly, http.StatusForbidden},
	{ErrNotTogether, http.StatusForbidden},
	{ErrRefused, http.StatusForbidden},
	{ErrSeats, http.StatusUnprocessableEntity},
	{ErrWaiting, http.StatusConflict},
	{ErrFull, http.StatusConflict},
	{ErrTooManyRooms, http.StatusConflict},
	{ErrInvitationOver, http.StatusConflict},
	{ErrThatFull, http.StatusConflict},
	{ErrFinished, http.StatusConflict},
}

// answer writes what was asked for, or why not: a code for the page and words for the player.
func answer(rw http.ResponseWriter, v any, err error) {
	status := http.StatusOK
	if err != nil {
		status = 0
		for _, s := range statuses {
			if errors.Is(err, s.err) {
				status = s.status
			}
		}
		if status == 0 {
			slog.Error("a multiplayer room", "err", err)
			status, err = http.StatusInternalServerError, code.New("rooms.failed")
		}
		var c *code.Error
		errors.As(err, &c)
		v = struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}{c.Code, messages.ForError(err)}
	}
	rw.Header().Set("Content-Type", "application/json; charset=utf-8")
	rw.WriteHeader(status)
	_ = json.NewEncoder(rw).Encode(v)
}
