package pg_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/friends"
	"gameshed/internal/friends/pg"
	"gameshed/internal/friends/storetest"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/migrations"
	"gameshed/internal/pgtest"
	"gameshed/internal/rooms"
	roomstore "gameshed/internal/rooms/pg"
)

func open(t *testing.T) (*pgtest.DB, *pg.Store, func(string) ids.UUID) {
	d := pgtest.New(t)
	return d, pg.New(d.Pool), func(name string) ids.UUID {
		id := ids.New()
		if _, err := d.Pool.Exec(context.Background(), `INSERT INTO account (account_id, nickname, tier_id) SELECT $1, $2, tier_id FROM tier WHERE name = 'free'`, id, name); err != nil {
			t.Error(err)
		}
		return id
	}
}

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (friends.Store, func(string) ids.UUID) { _, s, p := open(t); return s, p })
}

func count(t *testing.T, d *pgtest.DB, q string, args ...any) (n int) {
	t.Helper()
	if err := d.Pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Deleting an account ends everything of it in all three tables, on either side, and nobody else's.
func TestErasingAnAccountEndsItsFriends(t *testing.T) {
	d, s, person := open(t)
	ctx, now := context.Background(), time.Now()
	sam, zoe, kit := person("Sam"), person("Zoe"), person("Kit")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	link := func(owner ids.UUID, n byte) friends.Link {
		l := friends.Link{ID: ids.New(), Account: owner, Hash: [32]byte{n}, Made: now, Expires: now.Add(friends.LinkTTL)}
		must(s.AddLink(ctx, l))
		return l
	}
	must(s.Add(ctx, friends.Pair(sam, zoe, friends.ByLink, now)))
	must(s.Add(ctx, friends.Pair(sam, kit, friends.ByGame, now)))
	must(s.Add(ctx, friends.Pair(zoe, kit, friends.ByGame, now)))
	link(sam, 1)                                   // Sam's own
	must(s.Answer(ctx, link(zoe, 2).ID, sam, now)) // one Sam said yes to
	link(kit, 3)
	must(s.Refuse(ctx, friends.Refusal{ID: ids.New(), Account: sam, Refused: kit, Made: now}))
	must(s.Refuse(ctx, friends.Refusal{ID: ids.New(), Account: zoe, Refused: sam, Made: now}))
	must(s.Refuse(ctx, friends.Refusal{ID: ids.New(), Account: zoe, Refused: kit, Made: now}))

	must(accounts.New(d.Pool).Erase(ctx, sam, now))
	for q, want := range map[string]int{
		`SELECT count(*) FROM friendship WHERE deleted_at IS NULL`:     1,
		`SELECT count(*) FROM friend_link WHERE deleted_at IS NULL`:    1,
		`SELECT count(*) FROM friend_refusal WHERE deleted_at IS NULL`: 1,
		`SELECT count(*) FROM friendship`:                              3, // the job takes them later
	} {
		if got := count(t, d, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
}

// The site's own role can do all that friends needs, and a link's code hash is in no log.
func TestAsTheSite(t *testing.T) {
	d, _, person := open(t)
	sam, zoe := person("Sam"), person("Zoe")
	pgtest.EnsureRoles(t, d, migrations.Tables)
	pool, err := openAs(t, d)
	if err != nil {
		t.Fatal(err)
	}
	s, ctx, now := pg.New(pool), context.Background(), time.Now()
	f := friends.Pair(sam, zoe, friends.ByLink, now)
	l := friends.Link{ID: ids.New(), Account: sam, Hash: [32]byte{1}, Made: now, Expires: now.Add(friends.LinkTTL)}
	for what, err := range map[string]error{
		"lock":   s.InTx(ctx, func(ctx context.Context) error { return s.Lock(ctx, sam, zoe) }),
		"add":    s.Add(ctx, f),
		"link":   s.AddLink(ctx, l),
		"answer": s.Answer(ctx, l.ID, zoe, now),
		"refuse": s.Refuse(ctx, friends.Refusal{ID: ids.New(), Account: sam, Refused: zoe, Made: now}),
		"count":  s.Made(ctx, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), friends.ByGame),
	} {
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := s.End(ctx, f.ID, now); err != nil {
		t.Error(err)
	}
	if n := count(t, d, `SELECT count(*) FROM information_schema.columns WHERE table_schema = $1 AND column_name = 'code_hash'`, d.Schema+"_log"); n != 0 {
		t.Error("the code's hash is in the log")
	}
	for _, table := range []string{"friendship", "friend_link", "friend_refusal"} {
		if n := count(t, d, `SELECT count(*) FROM `+d.Schema+`_log.`+table+`_log`); n == 0 {
			t.Errorf("%s isn't logged", table)
		}
	}
}

// Being let into a game makes the friendship in the same transaction, through the real stores. A
// fault in it leaves the player let in.
func TestLetIntoAGame(t *testing.T) {
	for _, broken := range []bool{false, true} {
		d, s, person := open(t)
		ctx := context.Background()
		if _, err := d.Pool.Exec(ctx, `INSERT INTO game (folder, title) VALUES ('golf', 'Golf')`); err != nil {
			t.Fatal(err)
		}
		sam, zoe := person("Sam"), person("Zoe")
		if broken { // the count is refused, after the friendship has been added
			if _, err := d.Pool.Exec(ctx, `ALTER TABLE event_count ADD CONSTRAINT broken CHECK (event_name <> 'friends_made_game')`); err != nil {
				t.Fatal(err)
			}
		}
		limits := &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: time.Now}
		people := account.New(accounts.New(d.Pool), nil)
		pals := &friends.Friends{Store: s, People: people, Limits: limits, Key: []byte("k"), Now: time.Now,
			Open: func(context.Context, ids.UUID) (bool, error) { return true, nil }}
		_, key, _ := ed25519.GenerateKey(nil)
		seats := roomstore.New(d.Pool)
		rs := &rooms.Rooms{Store: seats, People: people, Friends: pals, Now: time.Now, Limits: limits,
			Service: func(context.Context) (rooms.Service, bool) { return rooms.Service{Address: "ws://x", Key: key}, true }}
		r, _, err := rs.Make(ctx, account.Account{ID: sam, Nickname: "Sam"}, rooms.Game{Folder: "golf", Most: 2, Keep: time.Hour}, 2)
		if err != nil {
			t.Fatal(err)
		}
		_, p, err := rs.Ask(ctx, account.Account{ID: zoe, Nickname: "Zoe"}, r.Code, func(string) bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		if _, err := rs.Decide(ctx, sam, r.Code, p.ID, true); err != nil {
			t.Fatalf("broken %v: %v", broken, err)
		}
		got, err := seats.Room(ctx, r.Code, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if in, _ := got.Of(zoe); !in.In() {
			t.Errorf("broken %v: not let in", broken)
		}
		_, err = s.Between(ctx, sam, zoe)
		if broken && !errors.Is(err, friends.ErrNotFound) {
			t.Errorf("half a friendship was kept: %v", err)
		} else if !broken && err != nil {
			t.Errorf("no friendship: %v", err)
		}
	}
}

func openAs(t *testing.T, d *pgtest.DB) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(context.Background(), pgtest.URLAs(t, d, pgtest.Roles.App))
	if err == nil {
		t.Cleanup(pool.Close)
	}
	return pool, err
}
