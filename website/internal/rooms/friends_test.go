package rooms_test

import (
	"context"
	"slices"
	"testing"

	"gameshed/internal/ids"
	"gameshed/internal/messages"
	"gameshed/internal/rooms"
)

// pals is what the rooms are told of friends.
type pals struct {
	blocked, would map[[2]ids.UUID]bool // maker, then the other
	joined         [][2]ids.UUID
	list           map[ids.UUID][]rooms.Askable
}

func (p *pals) Blocked(_ context.Context, maker, who ids.UUID) (bool, error) {
	return p.blocked[[2]ids.UUID{maker, who}], nil
}
func (p *pals) Would(_ context.Context, maker, who ids.UUID) bool {
	return p.would[[2]ids.UUID{maker, who}]
}
func (p *pals) Joined(_ context.Context, maker, who ids.UUID) {
	p.joined = append(p.joined, [2]ids.UUID{maker, who})
}

func (w *world) friendly() *pals {
	p := &pals{blocked: map[[2]ids.UUID]bool{}, would: map[[2]ids.UUID]bool{}, list: map[ids.UUID][]rooms.Askable{}}
	w.rooms.Friends = p
	return p
}

func (w *world) pair(a, b string) [2]ids.UUID { return [2]ids.UUID{w.people[a].ID, w.people[b].ID} }

// Only the moment a waiting player is let in makes friends: not a second click, a refusal or asking.
func TestFriendsAreToldWhenSomebodyIsLetIn(t *testing.T) {
	w := open(t)
	p := w.friendly()
	room := w.room("Sam", "3")
	w.do("Zoe", "POST", "/"+room+"/ask", "")
	w.do("Kit", "POST", "/"+room+"/ask", "")
	if len(p.joined) != 0 {
		t.Fatalf("asking told friends: %v", p.joined)
	}
	_, lobby := w.do("Sam", "GET", "/"+room, "")
	zoe, kit := lobby.Asking[0].ID, lobby.Asking[1].ID
	w.do("Sam", "POST", "/"+room+"/refuse", `{"id":"`+kit+`"}`)
	w.do("Sam", "POST", "/"+room+"/let-in", `{"id":"`+kit+`"}`)
	for range 2 {
		w.do("Sam", "POST", "/"+room+"/let-in", `{"id":"`+zoe+`"}`)
	}
	if !slices.Equal(p.joined, [][2]ids.UUID{w.pair("Sam", "Zoe")}) {
		t.Errorf("joined = %v, want Sam and Zoe once", p.joined)
	}
}

func TestBothAreToldFirst(t *testing.T) {
	w := open(t)
	p := w.friendly()
	room := w.room("Sam", "3")
	p.would[w.pair("Sam", "Zoe")] = true
	peek := func(who, code string) bool {
		t.Helper()
		status, got := w.do(who, "POST", "/"+code+"/friends", "")
		if status != 200 {
			t.Errorf("%s peeking at %s: %d", who, code, status)
		}
		return got.Friends
	}
	if !peek("Zoe", room) || peek("Kit", room) || peek("Zoe", "ABCDEFGH") || peek("Sam", room) {
		t.Error("the button's answer is wrong")
	}
	// A game that isn't open to somebody isn't there for them.
	w.closed = []string{"game.golf"}
	if peek("Zoe", room) {
		t.Error("peeked at a closed game")
	}
	w.closed = nil

	// The maker is told beside each one who would become a friend, and nobody else is told.
	w.do("Zoe", "POST", "/"+room+"/ask", "")
	w.do("Kit", "POST", "/"+room+"/ask", "")
	_, lobby := w.do("Sam", "GET", "/"+room, "")
	if len(lobby.Asking) != 2 || !lobby.Asking[0].Friends || lobby.Asking[1].Friends {
		t.Errorf("asking = %+v", lobby.Asking)
	}

	// Tries are counted, and beyond the limit the answer is just no.
	for range 30 {
		peek("Ash", "ABCDEFGH")
	}
	p.would[w.pair("Sam", "Ash")] = true
	if peek("Ash", room) {
		t.Error("a 31st try was answered")
	}
}

func TestSomebodyRefusedCannotAsk(t *testing.T) {
	w := open(t)
	p := w.friendly()
	room := w.room("Sam", "3")
	p.blocked[w.pair("Sam", "Zoe")] = true
	status, got := w.do("Zoe", "POST", "/"+room+"/ask", "")
	w.want("asking", status, got, 403, "rooms.refused")
	if got.Message != messages.ForError(rooms.ErrRefused) {
		t.Errorf("message %q", got.Message)
	}
	if _, lobby := w.do("Sam", "GET", "/"+room, ""); len(lobby.Asking) != 0 {
		t.Errorf("the maker was asked: %+v", lobby.Asking)
	}
}
