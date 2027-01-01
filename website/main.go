// Command gameshed serves the games in the games folder beside it.
//
// Every folder in games containing an index.html is a game, and nothing else is one. New games
// appear on the landing page as soon as their folder exists, with no restart needed.
//
//	go -C website run .                 # from the top folder: http://localhost:8080
//	go -C website run . -addr :8080     # also reachable from other devices, e.g. a phone
//
// Hosts such as Vercel set PORT. The server then listens on that port and
// serves the copies of the games built into the binary, not the disk.
//
// It needs no database. Without DATABASE_URL every game is open, there are no
// accounts and nothing about anyone is collected.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"time"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/pg"
	"gameshed/internal/admin"
	"gameshed/internal/audit"
	"gameshed/internal/collect"
	"gameshed/internal/evidence"
	held "gameshed/internal/evidence/pg"
	"gameshed/internal/feedback"
	heard "gameshed/internal/feedback/pg"
	"gameshed/internal/friends"
	pals "gameshed/internal/friends/pg"
	"gameshed/internal/gate"
	gates "gameshed/internal/gate/pg"
	"gameshed/internal/google"
	"gameshed/internal/ids"
	"gameshed/internal/insights"
	asked "gameshed/internal/insights/pg"
	"gameshed/internal/limit"
	"gameshed/internal/mail"
	"gameshed/internal/members"
	"gameshed/internal/messages"
	"gameshed/internal/migrations"
	"gameshed/internal/multiplayer"
	"gameshed/internal/passkey"
	passkeys "gameshed/internal/passkey/pg"
	"gameshed/internal/rbac"
	roles "gameshed/internal/rbac/pg"
	"gameshed/internal/rooms"
	roomstore "gameshed/internal/rooms/pg"
	"gameshed/internal/setup"
	"gameshed/internal/shadowlog"
	"gameshed/internal/site"
	"gameshed/internal/tidy"
	"gameshed/internal/usage"
	played "gameshed/internal/usage/pg"
	"gameshed/internal/votes"
	starred "gameshed/internal/votes/pg"
)

// builtIn holds every game's page and shelf drawing, so a deployed binary needs
// no other files. A game that adds separate images or scripts must be added here.
//
//go:embed games/*/index.html games/*/shed.svg games/*/game.json
var embedded embed.FS

// builtIn is the games folder of what is embedded, so that a game's address is its folder's name.
var builtIn, _ = fs.Sub(embedded, "games") // fails only for a name that isn't a path

//go:embed home.html
var home string

// icons are the browser tab pictures. Browsers ask for /favicon.ico by themselves
// on any page that names no icon, so the games get the shed without mentioning it.
//
//go:embed favicon.ico favicon.svg
var icons embed.FS

// privacy describes the site while it collects nothing. Collecting must not be turned on
// for real until docs/privacy is signed off and there is a page saying what is collected.
//
//go:embed privacy.html
var privacy []byte

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	root := flag.String("root", "games", "folder that holds the games")
	flag.Parse()

	port := os.Getenv("PORT")
	hosted := port != ""
	o := site.Options{Games: os.DirFS(*root), Home: home, Icons: icons, Privacy: privacy, Cache: site.CacheNever}
	if hosted {
		*addr = ":" + port
		o.Games, o.Cache = builtIn, site.CacheDay
		o.Gates = &gate.Live{} // with no database, only released games are open
	}
	d, err := connect(context.Background(), hosted, o.Games)
	if err != nil {
		log.Fatal(messages.ForError(err))
	}
	if d != nil {
		o.Collecting, o.Members = d.collect.Allowed, []site.Pages{d.members, d.admin, d.rooms, d.usage, d.feedback, d.votes, multiplayer.Pages{}, d.insights}
		o.Stars = d.votes.Service
		o.Script, o.Together = usage.Script, multiplayer.Script
		o.Multiplayer, o.Development = d.multiplayer, d.development
		o.Gates, o.Viewer = d.gates, d.viewer
		o.Always = []site.Pages{d.tidy} // whether or not collecting is on
		if hosted {
			o.Cache = site.CacheMinute
		}
	}

	handler := site.New(o)
	if d != nil {
		// From here on, the server's own errors are counted too, while collecting is on.
		record := d.usage.Service.ServerFaults(d.collect.Allowed)
		plain, out, flags := slog.Default().Handler(), log.Writer(), log.Flags()
		slog.SetDefault(slog.New(usage.Watch(plain, record)))
		log.SetOutput(out) // or the plain handler would write back into itself
		log.SetFlags(flags)
		handler = usage.Recover(handler, record)
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Gameshed listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}

// database is everything that needs one.
type database struct {
	collect *collect.Gate
	gates   *gate.Live
	viewer  func(*http.Request) (gate.Viewer, error)
	members *members.Pages
	admin   *admin.Pages
	usage   *usage.Pages
	rooms   *rooms.Web
	tidy    *tidy.Route

	feedback *feedback.Web
	insights *insights.API
	votes    *votes.Web

	multiplayer func(context.Context) string // the service's address, as set now
	development bool
}

// connect sets up what needs a database, or returns nil without one.
//
// Most faults are logged and leave the games running with nothing collected. The one that stops
// the server is a production database role that could rewrite the log (docs/data-design.md).
func connect(ctx context.Context, hosted bool, games fs.FS) (*database, error) {
	env, err := setup.FromEnviron()
	if err != nil {
		slog.Error("no database, so nothing is collected", "problem", messages.ForError(err))
		return nil, nil
	}
	if env.DatabaseURL == "" {
		slog.Info("no database: every game is open and nothing is collected")
		return nil, nil
	}
	pool, live, err := env.Open(ctx)
	if err != nil {
		slog.Error("no database, so nothing is collected", "problem", messages.ForError(err))
		return nil, nil
	}
	ready := func(ctx context.Context) error { return env.Ready(ctx, pool) }

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	read := asked.New(pool)
	build, committed := insights.Running(os.Getenv("VERCEL_GIT_COMMIT_SHA")) // the host's own, not one we set
	if err := ready(ctx); errors.Is(err, shadowlog.ErrUnsafeRole) && env.Production() {
		pool.Close()
		return nil, err
	} else if err != nil {
		slog.Warn("the database isn't ready; the games are unaffected", "problem", err)
	} else if build != "" {
		// Nothing about anybody, so it is noted whether or not collecting is on.
		if err := read.Deployed(ctx, insights.Deploy{Build: build, Committed: committed, FirstSeen: time.Now().Truncate(time.Minute)}); err != nil {
			slog.Warn("this build couldn't be noted", "problem", err)
		}
	}
	limitKey, err := env.LimitKey()
	if err != nil {
		return nil, err // can't happen: Open has just read the same key
	}
	flowKey, err := env.FlowKey()
	if err != nil {
		return nil, err
	}
	sender := &mail.Sender{Settings: live, Record: mail.Recorder(pool), Development: env.Development()}
	people := account.New(accounts.New(pool), sender)
	if people.OutKey, err = env.OutKey(); err != nil {
		return nil, err
	}
	sealed, err := env.Cipher()
	if err != nil {
		return nil, err
	}
	limits := &limit.Limiter{Counter: limit.PG{Pool: pool}, Key: limitKey, Now: time.Now}
	found, err := site.FindGames(games)
	if err != nil {
		return nil, err // can't happen: they are built in, or in the folder the server was started in
	}
	opens := gates.New(pool)
	doors := &gate.Live{Store: opens, Now: time.Now}
	counted := &usage.Service{Store: played.New(pool), Now: time.Now}
	for _, g := range found {
		doors.Declared = append(doors.Declared, gate.Declaration{Key: gate.GameKey(g.Folder), Title: g.Title, Open: g.Released})
	}
	doors.Declared = append(doors.Declared, gate.Declaration{Key: rooms.Gate}, gate.Declaration{Key: feedback.Gate}, gate.Declaration{Key: votes.Gate}, gate.Declaration{Key: friends.Gate})
	collecting := collect.NewGate(live, ready)
	granted := rbac.NewService(admin.Roles(), roles.New(pool))
	seats := roomstore.New(pool)
	told := &feedback.Service{Store: heard.New(pool), People: people, Now: time.Now,
		Room: func(ctx context.Context, code string, who ids.UUID) (rooms.Room, bool, error) {
			r, err := seats.Past(ctx, code, who)
			if errors.Is(err, rooms.ErrNotFound) {
				return r, false, nil
			}
			return r, err == nil, err
		},
		Admins: func(ctx context.Context) ([]ids.UUID, error) { return granted.HoldersOf(ctx, admin.ConcernsManage) },
	}
	stars := &votes.Service{Store: starred.New(pool), Now: time.Now}
	daily := &tidy.Job{Pool: pool, Accounts: people, Tables: migrations.Tables, Collecting: collecting.Allowed, Usage: counted.Tidy, Feedback: told.Scrub,
		Quiet: &mail.Sender{Settings: live, Development: env.Development()}}
	holds := held.New(pool)
	var joining *members.Pages
	friendKey, err := env.FriendKey()
	if err != nil {
		return nil, err
	}
	friendly := &friends.Friends{Store: pals.New(pool), People: people, Limits: limits, Key: friendKey, Now: time.Now,
		Open: func(ctx context.Context, who ids.UUID) (bool, error) {
			var v gate.Viewer // a visitor
			if !who.IsZero() {
				var err error
				if v, err = opens.Viewer(ctx, who); err != nil {
					return false, err
				}
			}
			answer := doors.For(ctx, v)
			return answer(friends.Gate, false).Answer == gate.Open && (who.IsZero() || answer(rooms.Gate, false).Answer == gate.Open), nil
		}}
	tokens := &insights.Tokens{Store: read, Now: time.Now}
	looking := admin.New(admin.Pages{
		Who:      func(r *http.Request) (account.Account, string, bool, error) { return joining.Who(r) },
		Accounts: people,
		Roles:    rbac.NewService(admin.Roles(), roles.New(pool)),
		Passkeys: &passkey.Service{Store: passkeys.New(pool), Address: sender.Address, Now: time.Now, Tell: people.Notify},
		Runs:     tidy.Runs{Pool: pool},
		Settings: live,
		Changes:  audit.Log{Pool: pool, Tables: migrations.Tables},
		Limits:   limits,
		Gates:    doors,
		Usage:    counted,
		Feedback: told,
		Evidence: &evidence.Service{Store: holds, People: holds, Concerns: told.Store, Cipher: sealed, Now: time.Now},
		Insights: tokens,
		Stars:    stars,
		Fixed:    []string{collect.Key},
	})
	playable := &rooms.Rooms{Store: seats, People: people, Limits: limits, Friends: friendly, Now: time.Now,
		Service: func(ctx context.Context) (rooms.Service, bool) {
			s, err := live.Snapshot(ctx)
			if err != nil {
				return rooms.Service{}, false
			}
			return rooms.FromSettings(s)
		}}
	joining = members.New(members.Pages{
		Google: &google.Provider{},
		GoogleConfig: func(ctx context.Context) (google.Config, bool) {
			s, err := live.Snapshot(ctx)
			if err != nil {
				return google.Config{}, false
			}
			return google.FromSettings(s)
		},
		Key:         flowKey,
		Accounts:    people,
		Limits:      limits,
		HasAdmin:    looking.HasAny,
		Played:      counted.Of,
		Feedback:    told,
		Stars:       stars,
		Friends:     friendly,
		Invited:     playable.Held,
		Secure:      hosted,
		BehindProxy: hosted,
		Address:     sender.Address,
		Settle:      1500 * time.Millisecond,
	})
	viewer := func(r *http.Request) (gate.Viewer, error) {
		a, _, ok, err := joining.Who(r)
		if err != nil || !ok {
			return gate.Viewer{}, err
		}
		return opens.Viewer(r.Context(), a.ID)
	}
	measured := &usage.Pages{Service: counted, Limits: limits, Who: joining.Seen, From: joining.From, Build: usage.Builds(games),
		Says: func(signedIn bool, features []string) map[string]string {
			says := map[string]string{"close": messages.Text("feedback.close", nil)}
			if signedIn && slices.Contains(features, "feedback") {
				says["feedback"] = messages.Text("feedback.button", nil)
			}
			return says
		},
		Corner: func(folder string) string {
			for _, g := range found {
				if g.Folder == folder {
					return g.Button
				}
			}
			return ""
		},
		Features: func(r *http.Request) []string {
			v, err := viewer(r)
			if err != nil {
				v = gate.Viewer{}
			}
			return doors.Features(r.Context(), v)
		}}
	playing := rooms.NewWeb(rooms.Web{
		Rooms: playable,
		Who:   joining.Who,
		Title: func(folder string) string {
			for _, g := range found {
				if g.Folder == folder {
					return g.Title
				}
			}
			return folder
		},
		Open: func(ctx context.Context, who ids.UUID) (func(string) bool, error) {
			v, err := opens.Viewer(ctx, who)
			if err != nil {
				return nil, err
			}
			answer := doors.For(ctx, v)
			return func(key string) bool { return answer(key, false).Answer == gate.Open }, nil
		},
		Game: func(folder string) (rooms.Game, bool) {
			for _, g := range found {
				if g.Folder == folder && g.Players.Max > 1 {
					return rooms.Game{Folder: folder, Most: g.Players.Max, Keep: time.Duration(max(g.Players.KeepHours, 1)) * time.Hour}, true
				}
			}
			return rooms.Game{}, false
		},
	})
	listening := feedback.NewWeb(feedback.Web{Service: told, Limits: limits, Who: joining.Seen, Build: usage.Builds(games),
		Open: func(r *http.Request) bool {
			v, err := viewer(r)
			return err == nil && doors.For(r.Context(), v)(feedback.Gate, false).Answer == gate.Open
		},
	})
	answering := &insights.API{Store: read, Source: read, Runs: tidy.Runs{Pool: pool}, Limits: limits, Now: time.Now, Build: build, Committed: committed,
		From: func(r *http.Request) string { return joining.From(r) }}
	voting := votes.NewWeb(votes.Web{Service: stars, Limits: limits, Who: joining.Seen,
		May: func(r *http.Request, game string, on bool) bool {
			v, err := viewer(r)
			if err != nil {
				return false
			}
			answer := doors.For(r.Context(), v)
			if answer(votes.Gate, false).Answer != gate.Open {
				return false
			}
			// Only a game there is, and to give a star, one they can play.
			return slices.ContainsFunc(found, func(g site.Game) bool {
				return g.Folder == game && (!on || answer(gate.GameKey(g.Folder), g.Released).Answer == gate.Open)
			})
		},
	})
	address := func(ctx context.Context) string {
		s, err := live.Snapshot(ctx)
		if err != nil {
			return ""
		}
		return s.String(rooms.KeyAddress)
	}
	return &database{multiplayer: address, development: env.Development(), insights: answering, votes: voting, feedback: listening, collect: collecting, gates: doors,
		viewer:  viewer,
		members: joining, admin: looking, rooms: playing, usage: measured,
		tidy: &tidy.Route{Job: daily, Secret: func(ctx context.Context) string {
			s, err := live.Snapshot(ctx)
			if err != nil {
				return ""
			}
			return s.String(tidy.KeySecret)
		}}}, nil
}
