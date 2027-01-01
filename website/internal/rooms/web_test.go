package rooms_test

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/rooms"
	"gameshed/internal/rooms/mem"
	"gameshed/internal/site"
)

// world is a site with some people on it.
type world struct {
	t          *testing.T
	h          http.Handler
	now        time.Time
	collecting bool
	service    bool
	people     map[string]account.Account
	company    map[ids.UUID]account.Company
	closed     []string // gates
	closedTo   map[string][]string
	paused     map[string]account.Paused
	public     ed25519.PublicKey
	store      *mem.Store
	rooms      *rooms.Rooms
}

func (w *world) Company(_ context.Context, id ids.UUID) (account.Company, error) {
	c, ok := w.company[id]
	if !ok {
		return c, account.ErrNotFound
	}
	return c, nil
}

func (w *world) Paused(_ context.Context, id ids.UUID) (account.Paused, error) {
	return w.paused[w.name(id)], nil
}

func (w *world) name(id ids.UUID) string {
	for name, a := range w.people {
		if a.ID == id {
			return name
		}
	}
	return ""
}

func open(t *testing.T) *world {
	pub, key, _ := ed25519.GenerateKey(nil)
	w := &world{t: t, now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), collecting: true, service: true, public: pub,
		people: map[string]account.Account{}, company: map[ids.UUID]account.Company{}, store: mem.New(),
		closedTo: map[string][]string{}, paused: map[string]account.Paused{}}
	now := func() time.Time { return w.now }
	w.rooms = &rooms.Rooms{Store: w.store, People: w, Now: now, Limits: &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: now},
		Service: func(context.Context) (rooms.Service, bool) {
			return rooms.Service{Address: "wss://play.example/v1", Key: key}, w.service
		}}
	web := rooms.NewWeb(rooms.Web{
		Rooms: w.rooms,
		Who: func(r *http.Request) (account.Account, string, bool, error) {
			a, ok := w.people[r.Header.Get("Test-Player")]
			return a, "", ok, nil
		},
		Open: func(_ context.Context, who ids.UUID) (func(string) bool, error) {
			return func(key string) bool {
				return !slices.Contains(w.closed, key) && !slices.Contains(w.closedTo[w.name(who)], key)
			}, nil
		},
		Title: func(folder string) string { return strings.ToUpper(folder[:1]) + folder[1:] },
		Game: func(folder string) (rooms.Game, bool) {
			return rooms.Game{Folder: folder, Most: 4, Keep: time.Hour}, folder == "golf" || folder == "duck"
		},
	})
	w.h = site.New(site.Options{Games: fstest.MapFS{}, Home: "", Members: []site.Pages{web}, Collecting: func(context.Context) bool { return w.collecting }})
	for _, n := range []string{"Sam", "Zoe", "Kit", "Ash", "Eve"} {
		w.add(n, account.Company{})
	}
	return w
}

func (w *world) add(name string, c account.Company) {
	id := ids.New()
	w.people[name], w.company[id] = account.Account{ID: id, Nickname: name, Child: c.FamilyOnly}, c
}

type reply struct {
	Code    string // a room's, or an error's
	Message string
	Game    string
	Seats   int
	You     struct {
		State string
		Seat  int
	}
	Players []struct {
		Seat     int
		Nickname string
		Left     bool
	}
	Asking []struct {
		ID, Nickname string
		Friends      bool
	}
	Friends bool
	Address string
	Ticket  string
	Room    *reply
	Pass    *reply
	Rooms   []reply
}

func (w *world) do(who, method, path, body string) (int, reply) {
	w.t.Helper()
	r := httptest.NewRequest(method, "https://gameshed.fun/play/rooms"+path, strings.NewReader(body))
	r.Header.Set("Test-Player", who)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, r)
	var got reply
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil && w.collecting {
		w.t.Fatalf("%s %s: %v in %q", method, path, err, rec.Body)
	}
	return rec.Code, got
}

func (w *world) want(what string, status int, got reply, wantStatus int, code string) {
	w.t.Helper()
	if status != wantStatus || code != "" && got.Code != code || code != "" && (got.Message == "" || got.Message == code) {
		w.t.Errorf("%s: %d %s %q, want %d %s", what, status, got.Code, got.Message, wantStatus, code)
	}
}

// room makes one and returns its code.
func (w *world) room(who string, seats string) string {
	w.t.Helper()
	status, got := w.do(who, "POST", "", `{"game":"golf","seats":`+seats+`}`)
	if status != 200 || got.Room == nil {
		w.t.Fatalf("making a room: %d %+v", status, got)
	}
	return got.Room.Code
}

// letIn has somebody ask, and the maker let them in.
func (w *world) letIn(maker, who, room string) (int, reply) {
	w.t.Helper()
	if status, got := w.do(who, "POST", "/"+room+"/ask", ""); status != 200 {
		return status, got
	}
	_, lobby := w.do(maker, "GET", "/"+room, "")
	for _, a := range lobby.Asking {
		if a.Nickname == who {
			return w.do(maker, "POST", "/"+room+"/let-in", `{"id":"`+a.ID+`"}`)
		}
	}
	w.t.Fatalf("%s isn't asking: %+v", who, lobby)
	return 0, reply{}
}

func TestAFriendIsLetIn(t *testing.T) {
	w := open(t)
	status, made := w.do("Sam", "POST", "", `{"game":"golf","seats":2}`)
	if status != 200 || made.Room.You.State != "in" || made.Room.You.Seat != 0 || made.Pass.Address != "wss://play.example/v1" {
		t.Fatalf("making a room: %d %+v", status, made)
	}
	room := made.Room.Code
	status, got := w.do("Zoe", "GET", "/"+room, "")
	w.want("looking before asking", status, got, 404, "rooms.not_found")
	status, got = w.do("Zoe", "POST", "/"+strings.ToLower(room)+"/ask", "") // typed by hand
	if status != 200 || got.You.State != "waiting" || len(got.Players) != 1 || got.Players[0].Nickname != "Sam" || got.Asking != nil {
		t.Errorf("asking: %d %+v", status, got)
	}
	status, got = w.do("Zoe", "POST", "/"+room+"/ticket", "")
	w.want("a ticket before being let in", status, got, 409, "rooms.waiting")
	status, got = w.do("Eve", "GET", "/"+room, "")
	w.want("somebody else looking", status, got, 404, "rooms.not_found")

	_, lobby := w.do("Sam", "GET", "/"+room, "")
	if len(lobby.Asking) != 1 || lobby.Asking[0].Nickname != "Zoe" || lobby.Asking[0].ID == w.people["Zoe"].ID.String() {
		t.Fatalf("the maker's lobby: %+v", lobby)
	}
	id := `{"id":"` + lobby.Asking[0].ID + `"}`
	status, got = w.do("Zoe", "POST", "/"+room+"/let-in", id)
	w.want("letting yourself in", status, got, 404, "rooms.not_found")
	status, got = w.do("Sam", "POST", "/"+room+"/let-in", id)
	if status != 200 || len(got.Players) != 2 || got.Players[1].Seat != 1 || len(got.Asking) != 0 {
		t.Errorf("letting in: %d %+v", status, got)
	}
	status, got = w.do("Zoe", "POST", "/"+room+"/ticket", "")
	raw, err := base64.RawURLEncoding.DecodeString(got.Ticket)
	if status != 200 || err != nil || len(raw) < 65 || raw[17] != 1 || raw[18] != 2 ||
		!ed25519.Verify(w.public, append([]byte("gameshed ticket\x00"), raw[:len(raw)-64]...), raw[len(raw)-64:]) || !strings.HasSuffix(string(raw[:len(raw)-64]), "\x04golf\x03Zoe") {
		t.Errorf("a ticket: %d %+v", status, got)
	}
	status, got = w.do("Eve", "POST", "/"+room+"/ask", "")
	w.want("asking when full", status, got, 409, "rooms.full")
	if _, got := w.do("Zoe", "GET", "?game=golf", ""); len(got.Rooms) != 1 || got.Rooms[0].Code != room {
		t.Errorf("Zoe's games: %+v", got)
	}
	if _, got := w.do("Zoe", "GET", "?game=duck", ""); len(got.Rooms) != 0 {
		t.Errorf("Zoe's games of another kind: %+v", got)
	}
}

func TestRefusedMeansRefused(t *testing.T) {
	w := open(t)
	room := w.room("Sam", "3")
	w.do("Eve", "POST", "/"+room+"/ask", "")
	_, lobby := w.do("Sam", "GET", "/"+room, "")
	w.do("Sam", "POST", "/"+room+"/refuse", `{"id":"`+lobby.Asking[0].ID+`"}`)
	status, got := w.do("Eve", "POST", "/"+room+"/ask", "")
	w.want("asking again", status, got, 403, "rooms.refused")
	status, got = w.do("Eve", "POST", "/"+room+"/ticket", "")
	w.want("a ticket", status, got, 403, "rooms.refused")
	if _, got = w.do("Eve", "GET", "/"+room, ""); got.You.State != "refused" {
		t.Errorf("what Eve sees: %+v", got)
	}
	w.do("Sam", "POST", "/"+room+"/let-in", `{"id":"`+lobby.Asking[0].ID+`"}`)
	status, _ = w.do("Eve", "POST", "/"+room+"/ticket", "")
	if status == 200 {
		t.Error("a refusal was undone")
	}
}

// The rule for under-13s, both ways round.
func TestAChildPlaysOnlyWithFamilyUntilTheirParentsAgree(t *testing.T) {
	w := open(t)
	family, other := ids.New(), ids.New()
	w.add("Mum", account.Company{Family: family})
	w.add("Newt", account.Company{Family: family, FamilyOnly: true})
	w.add("Pip", account.Company{Family: other, FamilyOnly: true})

	room := w.room("Newt", "4")
	if status, got := w.letIn("Newt", "Mum", room); status != 200 {
		t.Errorf("a parent joining their child: %d %+v", status, got)
	}
	status, got := w.do("Zoe", "POST", "/"+room+"/ask", "")
	w.want("a friend asking a child", status, got, 403, "rooms.not_together")
	if _, lobby := w.do("Newt", "GET", "/"+room, ""); len(lobby.Asking) != 0 {
		t.Error("the child was shown a stranger's nickname")
	}

	room = w.room("Sam", "4")
	status, got = w.do("Newt", "POST", "/"+room+"/ask", "")
	w.want("a child asking a friend", status, got, 403, "rooms.family_only")

	// The maker is family, but somebody else there isn't.
	room = w.room("Mum", "4")
	if status, _ := w.letIn("Mum", "Zoe", room); status != 200 {
		t.Fatal("Zoe wasn't let in")
	}
	status, got = w.do("Newt", "POST", "/"+room+"/ask", "")
	w.want("a child joining their parent and a friend", status, got, 403, "rooms.family_only")

	// Both ask while the room is empty, so only letting them in can catch it.
	room = w.room("Mum", "4")
	w.do("Zoe", "POST", "/"+room+"/ask", "")
	w.do("Newt", "POST", "/"+room+"/ask", "")
	_, lobby := w.do("Mum", "GET", "/"+room, "")
	w.do("Mum", "POST", "/"+room+"/let-in", `{"id":"`+lobby.Asking[0].ID+`"}`)
	status, got = w.do("Mum", "POST", "/"+room+"/let-in", `{"id":"`+lobby.Asking[1].ID+`"}`)
	w.want("letting both in", status, got, 403, "rooms.not_together")

	// Two families' children.
	room = w.room("Pip", "4")
	status, got = w.do("Newt", "POST", "/"+room+"/ask", "")
	w.want("a child of another family", status, got, 403, "rooms.family_only")
}

func TestAParentsChangeOfMindReachesAGame(t *testing.T) {
	w := open(t)
	family := ids.New()
	w.add("Newt", account.Company{Family: family})
	newt := w.people["Newt"].ID
	room := w.room("Sam", "2")
	if status, _ := w.letIn("Sam", "Newt", room); status != 200 {
		t.Fatal("Newt wasn't let in")
	}
	w.company[newt] = account.Company{Family: family, FamilyOnly: true}
	status, got := w.do("Newt", "POST", "/"+room+"/ticket", "")
	w.want("the child's next ticket", status, got, 403, "rooms.family_only")
	if status, _ := w.do("Sam", "POST", "/"+room+"/ticket", ""); status != 200 {
		t.Error("their friend was put out too")
	}
}

func TestNothingThereForWhoMayNotPlay(t *testing.T) {
	w := open(t)
	room := w.room("Sam", "2")
	status, got := w.do("nobody", "GET", "/"+room, "")
	w.want("signed out", status, got, 401, "rooms.sign_in")
	for _, gate := range []string{"feature.multiplayer", "game.golf"} {
		w.closed = []string{gate}
		for _, x := range [][2]string{{"GET", "/" + room}, {"POST", "/" + room + "/ticket"}, {"POST", ""}, {"POST", "/" + room + "/ask"}} {
			status, got := w.do("Sam", x[0], x[1], `{"game":"golf","seats":2}`)
			w.want(gate+" closed, "+x[0]+x[1], status, got, 404, "rooms.not_found")
		}
	}
	w.closed, w.collecting = nil, false
	if status, _ := w.do("Sam", "GET", "/"+room, ""); status != 404 {
		t.Errorf("while collecting is off: %d", status)
	}
}

func TestWhatIsRefused(t *testing.T) {
	w := open(t)
	for body, code := range map[string]string{`{"game":"golf","seats":1}`: "rooms.seats", `{"game":"golf","seats":5}`: "rooms.seats",
		`{"game":"moth","seats":2}`: "rooms.not_found", `nonsense`: "rooms.request"} {
		if _, got := w.do("Sam", "POST", "", body); got.Code != code {
			t.Errorf("%s: %s, want %s", body, got.Code, code)
		}
	}
	w.service = false
	status, got := w.do("Sam", "POST", "", `{"game":"golf","seats":2}`)
	w.want("no service", status, got, 503, "rooms.no_service")
	w.service = true

	r := httptest.NewRequest("POST", "https://gameshed.fun/play/rooms", strings.NewReader(`{"game":"golf","seats":2}`))
	r.Header.Set("Test-Player", "Sam")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, r)
	if rec.Code != 403 {
		t.Errorf("from another site: %d", rec.Code)
	}
}

func TestLimits(t *testing.T) {
	w := open(t)
	var last string
	for range 5 {
		last = w.room("Sam", "2")
	}
	status, got := w.do("Sam", "POST", "", `{"game":"golf","seats":2}`)
	w.want("a sixth room", status, got, 409, "rooms.too_many")
	if status, _ := w.do("Sam", "POST", "/"+last+"/leave", ""); status != 200 {
		t.Error("can't leave")
	}
	w.room("Sam", "2")

	// Guessing codes.
	for range 30 {
		w.do("Eve", "POST", "/AAAAAAAA/ask", "")
	}
	status, got = w.do("Eve", "POST", "/AAAAAAAA/ask", "")
	w.want("the 31st guess", status, got, 429, "limit.too_many")

	room := w.room("Zoe", "2")
	for i := range 10 {
		name := "Friend " + string(rune('A'+i))
		w.add(name, account.Company{})
		if status, _ := w.do(name, "POST", "/"+room+"/ask", ""); status != 200 {
			t.Fatalf("%s: %d", name, status)
		}
	}
	status, got = w.do("Kit", "POST", "/"+room+"/ask", "")
	w.want("an 11th person waiting", status, got, 409, "rooms.full")
}

func TestLeavingAndExpiring(t *testing.T) {
	w := open(t)
	room := w.room("Sam", "3")
	w.letIn("Sam", "Zoe", room)
	w.do("Sam", "POST", "/"+room+"/finished", "")
	w.do("Zoe", "POST", "/"+room+"/leave", "")
	status, got := w.do("Zoe", "POST", "/"+room+"/ticket", "")
	w.want("a ticket after leaving", status, got, 404, "rooms.not_found")
	if _, got := w.letIn("Sam", "Kit", room); len(got.Players) != 3 || got.Players[2].Seat != 2 || !got.Players[1].Left {
		t.Errorf("a seat was given twice: %+v", got)
	}
	w.do("Sam", "POST", "/"+room+"/leave", "")
	if status, _ := w.do("Kit", "GET", "/"+room, ""); status != 200 {
		t.Error("the game ended while somebody was in it")
	}

	w.now = w.now.Add(50 * time.Minute)
	if status, _ := w.do("Kit", "POST", "/"+room+"/ticket", ""); status != 200 {
		t.Error("no ticket")
	}
	w.now = w.now.Add(50 * time.Minute)
	if status, _ := w.do("Kit", "GET", "/"+room, ""); status != 200 {
		t.Error("a ticket didn't put off the room's end")
	}
	w.now = w.now.Add(10 * time.Minute)
	if status, _ := w.do("Kit", "GET", "/"+room, ""); status != 404 {
		t.Error("the room outlived its time")
	}
}

func TestTheMakerCanPutSomebodyOut(t *testing.T) {
	w := open(t)
	room := w.room("Sam", "3")
	w.letIn("Sam", "Eve", room)
	w.letIn("Sam", "Zoe", room)
	status, got := w.do("Zoe", "POST", "/"+room+"/remove", `{"seat":1}`)
	w.want("by somebody else", status, got, 404, "rooms.not_found")
	status, got = w.do("Sam", "POST", "/"+room+"/remove", `{"seat":0}`)
	w.want("the maker", status, got, 404, "rooms.not_found")
	status, got = w.do("Sam", "POST", "/"+room+"/remove", `{}`)
	w.want("nobody in particular", status, got, 400, "rooms.request")
	if status, got = w.do("Sam", "POST", "/"+room+"/remove", `{"seat":1}`); status != 200 || !got.Players[1].Left {
		t.Fatalf("removing: %d %+v", status, got)
	}
	for _, path := range []string{"/ticket", "/ask"} {
		status, got = w.do("Eve", "POST", "/"+room+path, "")
		w.want("coming back by "+path, status, got, 404, "rooms.not_found")
	}
	if status, _ = w.do("Zoe", "POST", "/"+room+"/ticket", ""); status != 200 {
		t.Error("Zoe was put out too")
	}
}

// Otherwise a name could be used to talk.
func TestANameStaysTheSameInARoom(t *testing.T) {
	w := open(t)
	room := w.room("Sam", "2")
	w.letIn("Sam", "Zoe", room)
	zoe := w.people["Zoe"]
	zoe.Nickname = "Something Else"
	w.people["Zoe"] = zoe
	_, got := w.do("Zoe", "POST", "/"+room+"/ticket", "")
	raw, _ := base64.RawURLEncoding.DecodeString(got.Ticket)
	if !strings.Contains(string(raw), "\x03Zoe") {
		t.Errorf("the ticket has another name: %q", raw)
	}
	if _, got = w.do("Sam", "GET", "/"+room, ""); got.Players[1].Nickname != "Zoe" {
		t.Errorf("the room shows %q", got.Players[1].Nickname)
	}
}

// Only somebody with a seat is counted as back, and only the day is kept.
func TestComingBackIsCounted(t *testing.T) {
	w := open(t)
	room := w.room("Sam", "2")
	for who, status := range map[string]int{"Sam": 200, "Zoe": 404, "": 401} {
		if code, got := w.do(who, "POST", "/"+room+"/back", ""); code != status {
			t.Errorf("%q: %d %+v", who, code, got)
		}
	}
	w.do("Zoe", "POST", "/"+room+"/ask", "")
	if code, _ := w.do("Zoe", "POST", "/"+room+"/back", ""); code != 404 {
		t.Errorf("still waiting outside: %d", code)
	}
	day := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	if len(w.store.Back) != 1 || w.store.Back[day] != 1 {
		t.Errorf("counted %v", w.store.Back)
	}
}
