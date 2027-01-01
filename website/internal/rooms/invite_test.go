package rooms_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/ids"
	"gameshed/internal/rooms"
)

// raw is a request to any of the routes, and its whole answer.
func (w *world) raw(who, method, path, body string) (int, string) {
	w.t.Helper()
	r := httptest.NewRequest(method, "https://gameshed.fun"+path, strings.NewReader(body))
	r.Header.Set("Test-Player", who)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, r)
	return rec.Code, rec.Body.String()
}

type shown struct {
	ID, Nickname, Game, Title string
	Seconds                   int
}

type strip struct {
	Watch       bool
	Invitations []shown
}

func (w *world) strip(who string) strip {
	w.t.Helper()
	status, body := w.raw(who, "GET", "/play/invitations", "")
	var s strip
	if status != 200 || json.Unmarshal([]byte(body), &s) != nil {
		w.t.Fatalf("%s's strip: %d %s", who, status, body)
	}
	return s
}

// ask has the maker of a room ask some friends.
func (w *world) ask(maker, room string, names ...string) (int, string) {
	w.t.Helper()
	refs := make([]string, len(names))
	for i, n := range names {
		refs[i] = "ref-" + n
	}
	b, _ := json.Marshal(map[string][]string{"to": refs})
	return w.raw(maker, "POST", "/play/rooms/"+room+"/invite", string(b))
}

// invited asks and returns the id of the one invitation that arrives.
func (w *world) invited(maker, room, who string) string {
	w.t.Helper()
	if status, body := w.ask(maker, room, who); status != 200 {
		w.t.Fatalf("asking %s: %d %s", who, status, body)
	}
	got := w.strip(who).Invitations
	if len(got) != 1 {
		w.t.Fatalf("%s's strip = %+v", who, got)
	}
	return got[0].ID
}

func (w *world) accept(who, id string) (int, string) {
	return w.raw(who, "POST", "/play/invitations/"+id+"/join", "")
}

func (w *world) notNow(who, id string) (int, string) {
	return w.raw(who, "POST", "/play/invitations/"+id+"/not-now", "")
}

// social is a world in which Sam is friends with everybody else.
func social(t *testing.T) (*world, *pals) {
	w := open(t)
	p := w.friendly()
	for _, n := range []string{"Zoe", "Kit", "Ash"} {
		p.befriend(w, "Sam", n)
	}
	return w, p
}

func TestAskingAFriend(t *testing.T) {
	w, _ := social(t)
	room := w.room("Sam", "3")
	status, body := w.raw("Sam", "GET", "/play/friends", "")
	if status != 200 || strings.TrimSpace(body) != `{"friends":[{"ref":"ref-Zoe","nickname":"Zoe"},{"ref":"ref-Kit","nickname":"Kit"},{"ref":"ref-Ash","nickname":"Ash"}]}` {
		t.Fatalf("the list: %d %s", status, body)
	}
	if status, body := w.ask("Sam", room, "Zoe"); status != 200 || strings.TrimSpace(body) != `{"asked":true}` {
		t.Fatalf("asking: %d %s", status, body)
	}
	got := w.strip("Zoe")
	if !got.Watch || len(got.Invitations) != 1 || got.Invitations[0].Nickname != "Sam" || got.Invitations[0].Game != "golf" ||
		got.Invitations[0].Title != "Golf" || got.Invitations[0].Seconds != 120 {
		t.Fatalf("Zoe's strip: %+v", got)
	}
	if k := w.strip("Kit"); !k.Watch || len(k.Invitations) != 0 {
		t.Errorf("Kit's strip: %+v", k)
	}
	status, body = w.accept("Zoe", got.Invitations[0].ID)
	if status != 200 || strings.TrimSpace(body) != `{"url":"/golf/#room=`+room+`"}` {
		t.Fatalf("joining: %d %s", status, body)
	}
	// Seated at once, with nothing for the maker to decide.
	_, lobby := w.do("Zoe", "GET", "/"+room, "")
	if lobby.You.State != "in" || lobby.You.Seat != 1 || len(lobby.Players) != 2 {
		t.Errorf("Zoe's lobby: %+v", lobby)
	}
	if status, _ := w.do("Zoe", "POST", "/"+room+"/ticket", ""); status != 200 {
		t.Errorf("a ticket: %d", status)
	}
	if status, _ := w.accept("Zoe", got.Invitations[0].ID); status != 200 {
		t.Errorf("joining twice: %d", status)
	}
	if len(w.strip("Zoe").Invitations) != 0 {
		t.Error("the strip stays after joining")
	}
	want := map[string]int{"invitations_sent": 1, "invitations_joined": 1, "rooms_by_invitation": 1}
	for name, n := range want {
		if w.store.Counts[name] != n {
			t.Errorf("%s = %d, want %d", name, w.store.Counts[name], n)
		}
	}
	// A second friend joining the same room is another invitation joined, and not another room.
	if status, _ := w.accept("Kit", w.invited("Sam", room, "Kit")); status != 200 {
		t.Fatal("Kit can't join")
	}
	if w.store.Counts["invitations_joined"] != 2 || w.store.Counts["rooms_by_invitation"] != 1 {
		t.Errorf("counts: %v", w.store.Counts)
	}
}

// Nothing in the answer to asking says anything about the friend.
func TestAskingIsAlwaysAnsweredTheSame(t *testing.T) {
	plain, _ := social(t)
	room := plain.room("Sam", "4")
	wantStatus, wantBody := plain.ask("Sam", room, "Zoe")
	if len(plain.strip("Zoe").Invitations) != 1 {
		t.Fatal("the plain case doesn't deliver")
	}

	cases := map[string]func(w *world, p *pals, room string){
		"paused by themselves":       func(w *world, _ *pals, _ string) { w.paused["Zoe"] = account.Paused{Own: true} },
		"paused by their grown-up":   func(w *world, _ *pals, _ string) { w.paused["Zoe"] = account.Paused{GrownUp: true} },
		"no longer friends":          func(w *world, p *pals, _ string) { p.unfriend(w, "Sam", "Zoe") },
		"hidden by them":             func(w *world, p *pals, _ string) { p.hide(w, "Zoe", "Sam") },
		"the game closed to them":    func(w *world, _ *pals, _ string) { w.closedTo["Zoe"] = []string{"game.golf"} },
		"friends closed to them":     func(w *world, _ *pals, _ string) { w.closedTo["Zoe"] = []string{rooms.FriendsGate} },
		"multiplayer closed to them": func(w *world, _ *pals, _ string) { w.closedTo["Zoe"] = []string{rooms.Gate} },
		"under 13, with a stranger to the family in the room": func(w *world, _ *pals, room string) {
			w.letIn("Sam", "Eve", room)
			w.company[w.people["Zoe"].ID] = account.Company{FamilyOnly: true}
		},
		"put out of that room": func(w *world, _ *pals, room string) {
			w.letIn("Sam", "Zoe", room)
			w.do("Sam", "POST", "/"+room+"/remove", `{"seat":1}`)
		},
		"refused from that room": func(w *world, _ *pals, room string) {
			w.do("Zoe", "POST", "/"+room+"/ask", "")
			_, lobby := w.do("Sam", "GET", "/"+room, "")
			w.do("Sam", "POST", "/"+room+"/refuse", `{"id":"`+lobby.Asking[0].ID+`"}`)
		},
		"already in that room": func(w *world, _ *pals, room string) { w.letIn("Sam", "Zoe", room) },
		"one open already, from another of their rooms": func(w *world, _ *pals, _ string) {
			w.ask("Sam", w.room("Sam", "2"), "Zoe")
		},
		"said not now three times": func(w *world, _ *pals, room string) {
			for range 3 {
				w.notNow("Zoe", w.invited("Sam", room, "Zoe"))
				w.now = w.now.Add(3 * time.Minute)
			}
		},
		"deleted":             func(w *world, _ *pals, _ string) { delete(w.company, w.people["Zoe"].ID) },
		"not a friend at all": func(w *world, p *pals, _ string) { p.unfriend(w, "Sam", "Zoe") },
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			w, p := social(t)
			room := w.room("Sam", "4")
			arrange(w, p, room)
			before := w.store.Counts["invitations_sent"]
			status, body := w.ask("Sam", room, "Zoe")
			if status != wantStatus || body != wantBody {
				t.Errorf("answered %d %q, want %d %q", status, body, wantStatus, wantBody)
			}
			if w.store.Counts["invitations_sent"] != before {
				t.Error("something was delivered")
			}
		})
	}
}

func TestOnlyTheAskersOwnFaultsAreSaid(t *testing.T) {
	w, p := social(t)
	room := w.room("Sam", "2")
	status, body := w.ask("Zoe", room, "Kit")
	if status != 404 || !strings.Contains(body, "rooms.not_found") {
		t.Errorf("somebody not in the room: %d %s", status, body)
	}
	p.befriend(w, "Zoe", "Kit")
	w.letIn("Sam", "Zoe", room)
	if status, body := w.ask("Zoe", room, "Kit"); status != 404 {
		t.Errorf("a guest: %d %s", status, body)
	}
	if status, body := w.ask("Sam", room, "Kit"); status != 409 || !strings.Contains(body, "rooms.full") {
		t.Errorf("a full room: %d %s", status, body)
	}
	room = w.room("Sam", "3")
	if status, body := w.raw("Sam", "POST", "/play/rooms/"+room+"/invite", `{"to":[]}`); status != 400 {
		t.Errorf("nobody: %d %s", status, body)
	}
	// Twenty an hour, whether or not anything is delivered.
	for i := range 20 {
		if status, body := w.ask("Sam", room, fmt.Sprint("Nobody", i)); status != 200 {
			t.Fatalf("%d: %d %s", i, status, body)
		}
	}
	if status, body := w.ask("Sam", room, "Kit"); status != 429 {
		t.Errorf("the 21st: %d %s", status, body)
	}
	if len(w.strip("Kit").Invitations) != 0 {
		t.Error("delivered over the limit")
	}
	w.now = w.now.Add(time.Hour)
	room = w.room("Sam", "3")
	if status, _ := w.ask("Sam", room, "Kit"); status != 200 {
		t.Errorf("an hour later: %d", status)
	}
}

// Nobody can read, join or answer somebody else's invitation.
func TestAnInvitationIsOnlyItsOwners(t *testing.T) {
	w, _ := social(t)
	room := w.room("Sam", "3")
	id := w.invited("Sam", room, "Zoe")
	for _, who := range []string{"Kit", "Sam", "Eve"} {
		if s := w.strip(who); len(s.Invitations) != 0 {
			t.Errorf("%s sees %+v", who, s)
		}
		for what, status := range map[string]int{"join": first(w.accept(who, id)), "not now": first(w.notNow(who, id))} {
			if status != 404 {
				t.Errorf("%s: %s somebody else's = %d", who, what, status)
			}
		}
	}
	if status, _ := w.accept("Zoe", "nonsense"); status != 404 {
		t.Errorf("nonsense: %d", status)
	}
	if status, body := w.accept("", id); status != 401 {
		t.Errorf("signed out: %d %s", status, body)
	}
	if got := w.strip("Zoe").Invitations; len(got) != 1 {
		t.Error("Zoe's has gone")
	}
	_, lobby := w.do("Sam", "GET", "/"+room, "")
	if len(lobby.Players) != 1 {
		t.Errorf("somebody got in: %+v", lobby)
	}
}

func first(status int, _ string) int { return status }

func TestNotNowTellsTheAskerNothing(t *testing.T) {
	w, _ := social(t)
	room := w.room("Sam", "3")
	id := w.invited("Sam", room, "Zoe")
	_, before := w.raw("Sam", "GET", "/play/rooms/"+room, "")
	if status, body := w.notNow("Zoe", id); status != 200 {
		t.Fatalf("not now: %d %s", status, body)
	}
	if _, after := w.raw("Sam", "GET", "/play/rooms/"+room, ""); after != before {
		t.Errorf("the maker's lobby changed: %s", after)
	}
	if len(w.strip("Zoe").Invitations) != 0 {
		t.Error("the strip stays")
	}
	if status, _ := w.accept("Zoe", id); status == 200 {
		t.Error("joined after saying not now")
	}
	// Two more within the hour, and no more that day.
	for range 2 {
		w.now = w.now.Add(time.Minute)
		w.notNow("Zoe", w.invited("Sam", room, "Zoe"))
	}
	w.now = w.now.Add(11 * time.Hour) // 23:02, the same day
	room = w.room("Sam", "3")
	w.ask("Sam", room, "Zoe")
	if len(w.strip("Zoe").Invitations) != 0 {
		t.Error("asked again the same day")
	}
	w.now = w.now.Add(2 * time.Hour)
	w.invited("Sam", w.room("Sam", "3"), "Zoe")
}

func TestAnInvitationEnds(t *testing.T) {
	for name, c := range map[string]struct {
		then func(w *world, room string)
		says string
	}{
		"after two minutes":          {func(w *world, _ string) { w.now = w.now.Add(2 * time.Minute) }, "rooms.invitation_over"},
		"when the room is full":      {func(w *world, room string) { w.letIn("Sam", "Eve", room) }, "rooms.that_full"},
		"when the game has finished": {func(w *world, room string) { w.do("Sam", "POST", "/"+room+"/leave", "") }, "rooms.finished"},
		"when the maker leaves": {func(w *world, room string) {
			w.letIn("Sam", "Eve", room)
			w.do("Sam", "POST", "/"+room+"/leave", "")
		}, "rooms.finished"},
		"when a grown-up stops it":             {func(w *world, _ string) { w.paused["Zoe"] = account.Paused{GrownUp: true} }, "rooms.invitation_over"},
		"when they stop being friends":         {func(w *world, _ string) { w.rooms.Friends.(*pals).unfriend(w, "Sam", "Zoe") }, "rooms.invitation_over"},
		"when the game is closed to them":      {func(w *world, _ string) { w.closedTo["Zoe"] = []string{"game.golf"} }, "rooms.invitation_over"},
		"when the game is closed to the maker": {func(w *world, _ string) { w.closedTo["Sam"] = []string{"game.golf"} }, "rooms.invitation_over"},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := social(t)
			room := w.room("Sam", "2")
			id := w.invited("Sam", room, "Zoe")
			c.then(w, room)
			if got := w.strip("Zoe").Invitations; len(got) != 0 {
				t.Errorf("still shown: %+v", got)
			}
			status, body := w.accept("Zoe", id)
			if status != http.StatusConflict || !strings.Contains(body, c.says) {
				t.Errorf("joining: %d %s, want %s", status, body, c.says)
			}
		})
	}
}

// The under-13 rule is checked again when joining.
func TestUnderThirteenAtJoining(t *testing.T) {
	w, _ := social(t)
	w.company[w.people["Zoe"].ID] = account.Company{FamilyOnly: true}
	room := w.room("Sam", "3")
	// Sam is a parent here, so they may ask; a stranger then comes in.
	family := ids.New()
	w.company[w.people["Sam"].ID] = account.Company{Family: family}
	w.company[w.people["Zoe"].ID] = account.Company{Family: family, FamilyOnly: true}
	id := w.invited("Sam", room, "Zoe")
	w.letIn("Sam", "Eve", room)
	status, body := w.accept("Zoe", id)
	if status != 403 || !strings.Contains(body, "rooms.family_only") {
		t.Errorf("joining: %d %s", status, body)
	}
}

func TestAWaitingFriendIsSeatedByTheirInvitation(t *testing.T) {
	w, _ := social(t)
	room := w.room("Sam", "3")
	w.do("Zoe", "POST", "/"+room+"/ask", "")
	id := w.invited("Sam", room, "Zoe")
	if status, body := w.accept("Zoe", id); status != 200 {
		t.Fatalf("joining: %d %s", status, body)
	}
	_, lobby := w.do("Sam", "GET", "/"+room, "")
	if len(lobby.Players) != 2 || len(lobby.Asking) != 0 {
		t.Errorf("lobby: %+v", lobby)
	}
}

func TestWhetherToKeepAsking(t *testing.T) {
	w, p := social(t)
	watch := func(who string) bool { t.Helper(); return w.strip(who).Watch }
	if !watch("Zoe") || watch("Eve") {
		t.Error("only somebody with a friend asks")
	}
	w.paused["Zoe"] = account.Paused{Own: true}
	if watch("Zoe") {
		t.Error("asks while paused")
	}
	delete(w.paused, "Zoe")
	p.unfriend(w, "Sam", "Zoe")
	if watch("Zoe") {
		t.Error("asks with nobody on the list")
	}
}

// With the feature closed, or with no friends at all, there are no such addresses.
func TestNothingWhileClosed(t *testing.T) {
	w, _ := social(t)
	room := w.room("Sam", "3")
	id := w.invited("Sam", room, "Zoe")
	routes := [][2]string{{"GET", "/play/friends"}, {"POST", "/play/rooms/" + room + "/invite"}, {"GET", "/play/invitations"},
		{"POST", "/play/invitations/" + id + "/join"}, {"POST", "/play/invitations/" + id + "/not-now"}}
	check := func(why string) {
		t.Helper()
		for _, r := range routes {
			who := "Zoe"
			if strings.Contains(r[1], "friends") || strings.Contains(r[1], "invite") && !strings.Contains(r[1], "invitations") {
				who = "Sam"
			}
			// With collecting off the site answers a post to anywhere it doesn't have with 405.
			if status, body := w.raw(who, r[0], r[1], `{"to":["ref-Zoe"]}`); status != 404 && !(status == 405 && !w.collecting && r[0] == "POST") {
				t.Errorf("%s: %s %s = %d %s", why, r[0], r[1], status, body)
			}
		}
	}
	for _, gate := range []string{rooms.FriendsGate, rooms.Gate} {
		w.closed = []string{gate}
		check(gate + " closed")
		w.closed = nil
	}
	w.collecting = false
	check("collecting off")
	w.collecting = true
	w.rooms.Friends = nil
	check("no friends")
}

func TestPestered(t *testing.T) {
	at := func(s string) time.Time {
		x, err := time.Parse("2006-01-02 15:04", s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	for _, c := range []struct {
		name string
		no   []string
		now  string
		want bool
	}{
		{"none", nil, "2027-01-05 12:00", false},
		{"two", []string{"2027-01-05 11:00", "2027-01-05 11:10"}, "2027-01-05 12:00", false},
		{"three in an hour", []string{"2027-01-05 11:00", "2027-01-05 11:10", "2027-01-05 11:59"}, "2027-01-05 12:00", true},
		{"three over an hour", []string{"2027-01-05 10:00", "2027-01-05 10:30", "2027-01-05 11:00"}, "2027-01-05 12:00", false},
		{"any three of four", []string{"2027-01-05 08:00", "2027-01-05 11:00", "2027-01-05 11:10", "2027-01-05 11:20"}, "2027-01-05 12:00", true},
		{"until midnight", []string{"2027-01-05 11:00", "2027-01-05 11:10", "2027-01-05 11:20"}, "2027-01-05 23:59", true},
		{"over by the next day", []string{"2027-01-05 11:00", "2027-01-05 11:10", "2027-01-05 11:20"}, "2027-01-06 00:00", false},
		{"across midnight counts for the new day", []string{"2027-01-05 23:50", "2027-01-05 23:55", "2027-01-06 00:05"}, "2027-01-06 09:00", true},
		{"the UK's day in summer", []string{"2027-07-05 22:50", "2027-07-05 22:55", "2027-07-05 22:58"}, "2027-07-05 23:30", false},
	} {
		var no []time.Time
		for _, s := range c.no {
			no = append(no, at(s))
		}
		if got := rooms.Pestered(no, at(c.now)); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestDelivers(t *testing.T) {
	good := rooms.Invitee{Open: true, Listed: true, Together: true}
	if !rooms.Delivers(good) {
		t.Fatal("nobody is ever asked")
	}
	for name, spoil := range map[string]func(*rooms.Invitee){
		"closed": func(i *rooms.Invitee) { i.Open = false }, "paused": func(i *rooms.Invitee) { i.Paused = true },
		"not listed": func(i *rooms.Invitee) { i.Listed = false }, "in or turned away": func(i *rooms.Invitee) { i.Known = true },
		"not together": func(i *rooms.Invitee) { i.Together = false }, "asked already": func(i *rooms.Invitee) { i.Asked = true },
		"pestered": func(i *rooms.Invitee) { i.Pestered = true },
	} {
		x := good
		spoil(&x)
		if rooms.Delivers(x) {
			t.Errorf("%s: delivered", name)
		}
	}
}

// befriend puts two on each other's lists.
func (p *pals) befriend(w *world, a, b string) {
	for _, x := range [][2]string{{a, b}, {b, a}} {
		who, other := w.people[x[0]].ID, w.people[x[1]]
		p.list[who] = append(p.list[who], rooms.Askable{Ref: "ref-" + x[1], Account: other.ID, Nickname: x[1]})
	}
}

func (p *pals) hide(w *world, who, other string) {
	id := w.people[other].ID
	p.list[w.people[who].ID] = slices.DeleteFunc(p.list[w.people[who].ID], func(a rooms.Askable) bool { return a.Account == id })
}

func (p *pals) unfriend(w *world, a, b string) {
	p.hide(w, a, b)
	p.hide(w, b, a)
}

func (p *pals) Askable(_ context.Context, who ids.UUID) ([]rooms.Askable, error) {
	return p.list[who], nil
}
func (p *pals) Lists(_ context.Context, who, other ids.UUID) (bool, error) {
	return slices.ContainsFunc(p.list[who], func(a rooms.Askable) bool { return a.Account == other }), nil
}
func (p *pals) HasAny(_ context.Context, who ids.UUID) (bool, error) {
	return len(p.list[who]) > 0, nil
}
