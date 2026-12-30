package pg_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/rooms"
	"gameshed/internal/rooms/pg"
	"gameshed/internal/rooms/storetest"
)

func open(t *testing.T) (*pgtest.DB, *pg.Store, func(string) ids.UUID) {
	d, ctx := pgtest.New(t), context.Background()
	if _, err := d.Pool.Exec(ctx, `INSERT INTO game (folder, title) VALUES ('golf', 'Golf')`); err != nil {
		t.Fatal(err)
	}
	return d, pg.New(d.Pool), func(name string) ids.UUID {
		id := ids.New()
		if _, err := d.Pool.Exec(ctx, `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, $2, tier_id FROM tier WHERE name = 'free'`, id, name); err != nil {
			t.Error(err)
		}
		return id
	}
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (rooms.Store, func(string) ids.UUID) { _, s, p := open(t); return s, p })
}

type anyone struct{}

func (anyone) Company(context.Context, ids.UUID) (account.Company, error) {
	return account.Company{}, nil
}

// Letting several people in at the same moment must never give two of them one seat, or more than
// there are.
func TestSeatsAreNeverShared(t *testing.T) {
	_, s, person := open(t)
	ctx, sam := context.Background(), person("Sam")
	_, key, _ := ed25519.GenerateKey(nil)
	rs := &rooms.Rooms{Store: s, People: anyone{}, Now: time.Now, Limits: &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: time.Now},
		Service: func(context.Context) (rooms.Service, bool) { return rooms.Service{Address: "ws://x", Key: key}, true }}
	r, _, err := rs.Make(ctx, account.Account{ID: sam, Nickname: "Sam"}, rooms.Game{Folder: "golf", Most: 4, Keep: time.Hour}, 4)
	if err != nil {
		t.Fatal(err)
	}
	var asking []ids.UUID
	for i := range 8 {
		who := account.Account{ID: person(fmt.Sprint("Friend ", i)), Nickname: "Friend"}
		_, p, err := rs.Ask(ctx, who, r.Code, func(string) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		asking = append(asking, p.ID)
	}
	var wg sync.WaitGroup
	for _, id := range asking {
		wg.Go(func() {
			if _, err := rs.Decide(ctx, sam, r.Code, id, true); err != nil && !errors.Is(err, rooms.ErrFull) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got, err := s.Room(ctx, r.Code, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	seats := map[int]int{}
	for _, p := range got.Players {
		if p.In() {
			seats[p.Seat]++
		}
	}
	if len(seats) != 4 || seats[0] != 1 || seats[1] != 1 || seats[2] != 1 || seats[3] != 1 {
		t.Errorf("seats = %v", seats)
	}
}

func TestAnErasedPlayerLeavesNoTrace(t *testing.T) {
	d, s, person := open(t)
	ctx, now, sam, zoe := context.Background(), time.Now(), person("Sam"), person("Zoe")
	r := rooms.Room{ID: ids.New(), Code: "ABCDEFGH", Game: "golf", Maker: sam, Seats: 2, Made: now, Expires: now.Add(time.Hour), Players: []rooms.Player{
		{ID: ids.New(), Account: sam, Asked: now, Admitted: &now}, {ID: ids.New(), Account: zoe, Asked: now.Add(time.Second), Admitted: &now, Seat: 1}}}
	if err := s.Add(ctx, r); err != nil {
		t.Fatal(err)
	}
	if err := accounts.New(d.Pool).Erase(ctx, sam, now); err != nil {
		t.Fatal(err)
	}
	got, err := s.Room(ctx, r.Code, now)
	if err != nil || !got.Maker.IsZero() || got.Players[0].Left == nil || !got.Players[0].Account.IsZero() || got.Players[0].Nickname != "-" || !got.Players[1].In() {
		t.Errorf("Room = %+v, %v", got, err)
	}
	if _, ok := got.Of(ids.UUID{}); ok {
		t.Error("nobody's account matches the deleted player")
	}
}

// In Postgres too, a name stays as it was, but one an administrator takes away goes everywhere.
func TestNamesInRooms(t *testing.T) {
	d, s, person := open(t)
	ctx, now, sam, people := context.Background(), time.Now(), person("Sam"), accounts.New(d.Pool)
	if err := s.Add(ctx, rooms.Room{ID: ids.New(), Code: "ABCDEFGH", Game: "golf", Maker: sam, Seats: 2, Made: now, Expires: now.Add(time.Hour),
		Players: []rooms.Player{{ID: ids.New(), Account: sam, Nickname: "Sam", Asked: now, Admitted: &now}}}); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		set  func(context.Context, ids.UUID, string) error
		to   string
		want string
	}{{people.SetNickname, "Other", "Sam"}, {people.LockNickname, "New player", "New player"}} {
		if err := x.set(ctx, sam, x.to); err != nil {
			t.Fatal(err)
		}
		if r, err := s.Room(ctx, "ABCDEFGH", now); err != nil || r.Players[0].Nickname != x.want {
			t.Errorf("after %q: %+v, %v", x.to, r.Players, err)
		}
	}
}

// The daily job's condition takes a room 30 days after it ended, or expired, and its seats with it.
func TestRoomsAreDeletedOnTime(t *testing.T) {
	d, s, person := open(t)
	ctx, now, sam := context.Background(), time.Now(), person("Sam")
	gone := ""
	for _, table := range migrations.Tables {
		if table.Name == "multiplayer_room" {
			gone = table.Gone
		}
	}
	for i, days := range []int{31, 29} {
		at := now.AddDate(0, 0, -days)
		if err := s.Add(ctx, rooms.Room{ID: ids.New(), Code: fmt.Sprintf("ABCDEFG%d", i+2), Game: "golf", Maker: sam, Seats: 2, Made: at, Expires: at,
			Players: []rooms.Player{{ID: ids.New(), Account: sam, Asked: at, Admitted: &at}}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Pool.Exec(ctx, `DELETE FROM multiplayer_room WHERE `+gone, now); err != nil {
		t.Fatal(err)
	}
	var n, seats int
	if err := d.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM multiplayer_room), (SELECT count(*) FROM multiplayer_room_seat)`).Scan(&n, &seats); err != nil || n != 1 || seats != 1 {
		t.Errorf("%d rooms and %d seats left, %v", n, seats, err)
	}
}
