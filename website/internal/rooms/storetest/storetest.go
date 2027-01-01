// Package storetest is the suite every rooms.Store must pass.
package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/rooms"
)

// Run runs the suite. open returns an empty store that knows a game called "golf", and a way to make
// an account of a given nickname.
func Run(t *testing.T, open func(t *testing.T) (rooms.Store, func(nickname string) ids.UUID)) {
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	is := func(t *testing.T, what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("%s = %v, want %v", what, err, want)
		}
	}
	room := func(code string, maker ids.UUID, name string) rooms.Room {
		return rooms.Room{ID: ids.New(), Code: code, Game: "golf", Maker: maker, Seats: 3, Made: now, Expires: now.Add(time.Hour),
			Players: []rooms.Player{{ID: ids.New(), Account: maker, Nickname: name, Asked: now, Admitted: &now}}}
	}

	t.Run("a room somebody was in", func(t *testing.T) {
		s, person := open(t)
		sam, zoe := person("Sam"), person("Zoe")
		r := room("ABCDEFGH", sam, "Sam")
		is(t, "Add", s.Add(ctx, r), nil)
		is(t, "End", s.End(ctx, r.ID, now), nil)
		got, err := s.Past(ctx, "ABCDEFGH", sam)
		is(t, "Past, after it ended", err, nil)
		if got.ID != r.ID || len(got.Players) != 1 || got.Players[0].Nickname != "Sam" {
			t.Errorf("Past = %+v", got)
		}
		_, err = s.Past(ctx, "ABCDEFGH", zoe)
		is(t, "Past for a stranger", err, rooms.ErrNotFound)
	})

	t.Run("invitations", func(t *testing.T) {
		s, person := open(t)
		sam, zoe, kit := person("Sam"), person("Zoe"), person("Kit")
		r := room("ABCDEFGH", sam, "Sam")
		is(t, "Add", s.Add(ctx, r), nil)
		is(t, "LockAsker", s.InTx(ctx, func(ctx context.Context) error { return s.LockAsker(ctx, sam) }), nil)
		inv := func(to ids.UUID, at time.Time) rooms.Invitation {
			return rooms.Invitation{ID: ids.New(), Room: r.ID, Code: r.Code, To: to, Made: at, Expires: at.Add(rooms.InvitationTTL)}
		}
		first := inv(zoe, now)
		is(t, "AddInvitation", s.AddInvitation(ctx, first), nil)
		got, err := s.Invitation(ctx, first.ID)
		is(t, "Invitation", err, nil)
		if got.Room != r.ID || got.Code != "ABCDEFGH" || got.To != zoe || !got.Made.Equal(now) || !got.Expires.Equal(first.Expires) || got.Answered != nil || got.Answer != "" {
			t.Errorf("Invitation = %+v", got)
		}
		_, err = s.Invitation(ctx, ids.New())
		is(t, "Invitation that isn't", err, rooms.ErrNotFound)
		waiting := func(who ids.UUID, at time.Time) []rooms.Invitation {
			t.Helper()
			all, err := s.Waiting(ctx, who, at)
			is(t, "Waiting", err, nil)
			return all
		}
		if len(waiting(zoe, now)) != 1 || len(waiting(kit, now)) != 0 || len(waiting(zoe, now.Add(rooms.InvitationTTL))) != 0 {
			t.Error("Waiting is wrong")
		}
		// One unanswered to a room and person: a later one takes its place.
		later := inv(zoe, now.Add(5*time.Minute))
		is(t, "AddInvitation again", s.AddInvitation(ctx, later), nil)
		_, err = s.Invitation(ctx, first.ID)
		is(t, "the replaced one", err, rooms.ErrNotFound)
		if all := waiting(zoe, later.Made); len(all) != 1 || all[0].ID != later.ID {
			t.Errorf("Waiting = %+v", all)
		}
		is(t, "AnswerInvitation", s.AnswerInvitation(ctx, later.ID, rooms.NotNow, later.Made), nil)
		is(t, "AnswerInvitation twice", s.AnswerInvitation(ctx, later.ID, rooms.Joined, later.Made), rooms.ErrNotFound)
		if len(waiting(zoe, later.Made)) != 0 {
			t.Error("an answered one is waiting")
		}
		no := func(maker ids.UUID, since time.Time) int {
			t.Helper()
			all, err := s.NotNows(ctx, zoe, maker, since)
			is(t, "NotNows", err, nil)
			return len(all)
		}
		if no(sam, now) != 1 || no(kit, now) != 0 || no(sam, later.Made.Add(time.Second)) != 0 {
			t.Error("NotNows is wrong")
		}
		joined := func() bool {
			t.Helper()
			yes, err := s.JoinedByInvitation(ctx, r.ID)
			is(t, "JoinedByInvitation", err, nil)
			return yes
		}
		third := inv(zoe, now.Add(10*time.Minute))
		is(t, "AddInvitation after an answer", s.AddInvitation(ctx, third), nil)
		if joined() {
			t.Error("nobody has joined")
		}
		is(t, "AnswerInvitation", s.AnswerInvitation(ctx, third.ID, rooms.Joined, third.Made), nil)
		if !joined() {
			t.Error("somebody has joined")
		}
		if all, err := s.Invitations(ctx, zoe); err != nil || len(all) != 2 || all[0].Answer != rooms.NotNow || all[1].Answer != rooms.Joined {
			t.Errorf("Invitations = %+v, %v", all, err)
		}
		is(t, "Tally", s.Tally(ctx, now.Truncate(24*time.Hour), rooms.CountSent), nil)
		is(t, "Tally again", s.Tally(ctx, now.Truncate(24*time.Hour), rooms.CountSent), nil)
		open := inv(kit, now)
		is(t, "AddInvitation", s.AddInvitation(ctx, open), nil)
		is(t, "End", s.End(ctx, r.ID, now), nil)
		if len(waiting(kit, now)) != 0 {
			t.Error("waiting for a room that has ended")
		}
		_, err = s.Invitation(ctx, open.ID)
		is(t, "Invitation to an ended room", err, nil)
	})

	t.Run("a room", func(t *testing.T) {
		s, person := open(t)
		sam, zoe := person("Sam"), person("Zoe")
		r := room("ABCDEFGH", sam, "Sam")
		is(t, "Add", s.Add(ctx, r), nil)
		is(t, "Add with its code", s.Add(ctx, room("ABCDEFGH", zoe, "Zoe")), rooms.ErrCodeTaken)
		p := rooms.Player{ID: ids.New(), Account: zoe, Nickname: "Zoe", Asked: now.Add(time.Second)}
		is(t, "AddPlayer", s.AddPlayer(ctx, r.ID, p), nil)
		got, err := s.Room(ctx, "ABCDEFGH", now)
		is(t, "Room", err, nil)
		if got.ID != r.ID || got.Game != "golf" || got.Maker != sam || got.Seats != 3 || !got.Made.Equal(now) || !got.Expires.Equal(r.Expires) || got.Finished != nil || len(got.Players) != 2 {
			t.Fatalf("Room = %+v", got)
		}
		if a, b := got.Players[0], got.Players[1]; a.Account != sam || a.Nickname != "Sam" || !a.In() || a.Seat != 0 || b.ID != p.ID || b.Nickname != "Zoe" || !b.Waiting() {
			t.Errorf("players = %+v", got.Players)
		}
		if mine, err := s.Rooms(ctx, zoe, now); err != nil || len(mine) != 0 {
			t.Errorf("Rooms while waiting = %v, %v", mine, err)
		}
		p.Seat, p.Admitted = 1, &now
		is(t, "SetPlayer", s.SetPlayer(ctx, p), nil)
		if mine, err := s.Rooms(ctx, zoe, now); err != nil || len(mine) != 1 || len(mine[0].Players) != 2 || mine[0].Players[1].Seat != 1 || mine[0].Players[0].Seat != 0 {
			t.Errorf("Rooms once in = %+v, %v", mine, err)
		}
		p.Left = &now
		is(t, "SetPlayer", s.SetPlayer(ctx, p), nil)
		if mine, _ := s.Rooms(ctx, zoe, now); len(mine) != 0 {
			t.Error("a room they left is still theirs")
		}
		is(t, "SetPlayer for nobody", s.SetPlayer(ctx, rooms.Player{ID: ids.New()}), rooms.ErrNotFound)
	})
	t.Run("times", func(t *testing.T) {
		s, person := open(t)
		sam := person("Sam")
		r := room("ABCDEFGH", sam, "Sam")
		is(t, "Add", s.Add(ctx, r), nil)
		is(t, "Extend", s.Extend(ctx, r.ID, now.Add(3*time.Hour)), nil)
		is(t, "Extend by less", s.Extend(ctx, r.ID, now.Add(2*time.Hour)), nil)
		is(t, "Finish", s.Finish(ctx, r.ID, now.Add(time.Minute)), nil)
		is(t, "Finish again", s.Finish(ctx, r.ID, now.Add(time.Hour)), nil)
		got, err := s.Room(ctx, r.Code, now.Add(3*time.Hour-time.Second))
		is(t, "Room", err, nil)
		if !got.Expires.Equal(now.Add(3*time.Hour)) || got.Finished == nil || !got.Finished.Equal(now.Add(time.Minute)) {
			t.Errorf("Room = %+v", got)
		}
		late := now.Add(3 * time.Hour)
		_, err = s.Room(ctx, r.Code, late)
		is(t, "Room once expired", err, rooms.ErrNotFound)
		if n, err := s.Made(ctx, sam, late); n != 0 || err != nil {
			t.Errorf("Made once expired = %d, %v", n, err)
		}
		again := room("ABCDEFGH", sam, "Sam")
		again.Made, again.Expires = late, late.Add(time.Hour)
		is(t, "Add with an expired room's code", s.Add(ctx, again), nil)
		if n, err := s.Made(ctx, sam, late); n != 1 || err != nil {
			t.Errorf("Made = %d, %v", n, err)
		}
		is(t, "End", s.End(ctx, again.ID, late), nil)
		_, err = s.Room(ctx, r.Code, late)
		is(t, "Room once ended", err, rooms.ErrNotFound)
		if n, _ := s.Made(ctx, sam, late); n != 0 {
			t.Error("an ended room still counts")
		}
	})
	t.Run("a failed transaction changes nothing", func(t *testing.T) {
		s, person := open(t)
		r, oops := room("ABCDEFGH", person("Sam"), "Sam"), errors.New("oops")
		is(t, "Add", s.Add(ctx, r), nil)
		is(t, "InTx", s.InTx(ctx, func(ctx context.Context) error {
			is(t, "AddPlayer", s.AddPlayer(ctx, r.ID, rooms.Player{ID: ids.New(), Account: person("Zoe"), Nickname: "Zoe", Asked: now}), nil)
			is(t, "End", s.End(ctx, r.ID, now), nil)
			return oops
		}), oops)
		if got, err := s.Room(ctx, r.Code, now); err != nil || len(got.Players) != 1 {
			t.Errorf("Room = %+v, %v", got, err)
		}
	})
}
