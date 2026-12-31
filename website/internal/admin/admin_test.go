package admin_test

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/mem"
	"gameshed/internal/admin"
	"gameshed/internal/audit"
	"gameshed/internal/collect"
	"gameshed/internal/evidence"
	held "gameshed/internal/evidence/mem"
	"gameshed/internal/feedback"
	heard "gameshed/internal/feedback/mem"
	"gameshed/internal/gate"
	gates "gameshed/internal/gate/mem"
	"gameshed/internal/ids"
	"gameshed/internal/insights"
	kept "gameshed/internal/insights/mem"
	"gameshed/internal/limit"
	"gameshed/internal/mail"
	"gameshed/internal/members"
	"gameshed/internal/messages"
	"gameshed/internal/migrations"
	"gameshed/internal/passkey"
	passkeys "gameshed/internal/passkey/mem"
	"gameshed/internal/passkey/passkeytest"
	"gameshed/internal/password"
	"gameshed/internal/rbac"
	roles "gameshed/internal/rbac/mem"
	"gameshed/internal/settings"
	stored "gameshed/internal/settings/mem"
	"gameshed/internal/site"
	"gameshed/internal/tidy"
	"gameshed/internal/usage"
	plays "gameshed/internal/usage/mem"
	"gameshed/internal/votes"
	starred "gameshed/internal/votes/mem"
)

type changes struct{ list []audit.Change }

func (c *changes) Recent(context.Context, bool, ids.UUID, int) ([]audit.Change, error) {
	return c.list, nil
}

type world struct {
	t       *testing.T
	h       http.Handler
	pages   *admin.Pages
	people  *account.Service
	roles   *rbac.Service
	rolled  rbac.Store
	keys    *passkey.Service
	conf    *settings.Live
	changes *changes
	gates   *gate.Live
	usage   *usage.Service
	plays   *plays.Store
	heard   *heard.Store
	said    *feedback.Service
	doors   *gates.Store
	stars   *starred.Store
	allowed bool
	now     time.Time
	tokens  *kept.Store
	held    *held.Store
}

func newWorld(t *testing.T) *world {
	ctx := context.Background()
	w := &world{t: t, allowed: true, now: time.Now(), changes: &changes{}}
	w.people = account.New(accounts.New(), nil)
	w.people.Hash, w.people.Now = password.HashForTests, func() time.Time { return w.now }
	w.rolled = roles.New()
	w.roles = rbac.NewService(admin.Roles(), w.rolled)
	if err := w.roles.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	w.keys = &passkey.Service{Store: passkeys.New(), Now: func() time.Time { return w.now },
		Address: func(context.Context) (string, error) { return "https://gameshed.fun", nil }}
	cipher, err := settings.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	w.conf = settings.NewLive(settings.NewRegistry().Declare(collect.Declaration).Declare(mail.Declarations...), stored.New(), cipher, time.Now)
	if _, err := w.conf.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	w.doors = gates.New()
	w.gates = &gate.Live{Store: w.doors, Now: func() time.Time { return w.now }, Declared: []gate.Declaration{{Key: "game.balloons", Title: "Balloons", Open: true}, {Key: "game.new", Title: "New"}}}
	w.gates.For(ctx, gate.Viewer{}) // declares them
	limits := &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: func() time.Time { return w.now }}
	w.plays = plays.New("balloons", "new")
	w.usage = &usage.Service{Store: w.plays, Now: func() time.Time { return w.now }}
	w.heard = &heard.Store{Games: []string{"balloons", "new"}, Names: map[ids.UUID]string{}}
	w.said = &feedback.Service{Store: w.heard, Now: func() time.Time { return w.now }}
	w.tokens = kept.New()
	w.stars = &starred.Store{Games: map[string]*time.Time{"balloons": nil, "new": nil}, Now: time.Now}
	var m *members.Pages
	w.people.OutKey = make([]byte, 32)
	w.held = &held.Store{Names: map[ids.UUID]string{}, People: map[ids.UUID]evidence.Person{}}
	w.pages = admin.New(admin.Pages{Evidence: &evidence.Service{Store: w.held, People: w.held, Concerns: w.heard, Cipher: cipher, Now: func() time.Time { return w.now }},
		Accounts: w.people, Roles: w.roles, Passkeys: w.keys, Settings: w.conf, Changes: w.changes, Limits: limits, Fixed: []string{collect.Key}, Gates: w.gates, Usage: w.usage, Feedback: w.said,
		Insights: &insights.Tokens{Store: w.tokens, Now: func() time.Time { return w.now }},
		Stars:    &votes.Service{Store: w.stars, Now: time.Now},
		Who:      func(r *http.Request) (account.Account, string, bool, error) { return m.Who(r) }})
	m = members.New(members.Pages{Accounts: w.people, Limits: limits, HasAdmin: w.pages.HasAny})
	w.h = site.New(site.Options{Games: fstest.MapFS{}, Members: []site.Pages{m, w.pages}, Collecting: func(context.Context) bool { return w.allowed }})
	return w
}

// visitor is somebody's browser.
type visitor struct {
	*world
	who     account.Account
	session string
	device  *passkeytest.Device
}

// person is somebody signed in, with a role allowing these.
func (w *world) person(name string, may ...string) *visitor {
	w.t.Helper()
	ctx := context.Background()
	v := &visitor{world: w, who: account.Account{ID: ids.New(), Nickname: name, Active: true, LastUsedOn: w.now}, session: ids.Token(), device: passkeytest.New("gameshed.fun")}
	at := w.now
	hash, _ := password.HashForTests("a long enough password")
	w.ok(w.people.Store.Create(ctx, v.who, account.Method{ID: ids.New(), AccountID: v.who.ID, Email: strings.ToLower(name) + "@example.com", VerifiedAt: &at, SecretHash: hash}))
	w.ok(w.people.Store.AddSession(ctx, account.Session{TokenHash: ids.HashToken(v.session), AccountID: v.who.ID, CreatedAt: at, LastSeenAt: at, ExpiresAt: at.Add(account.SessionTTL)}))
	w.doors.Account(v.who.ID, false)
	if len(may) > 0 {
		r := rbac.Role{ID: ids.New(), Name: name, Permissions: may}
		w.ok(w.rolled.CreateRole(ctx, r))
		w.ok(w.rolled.Grant(ctx, v.who.ID, r.ID))
	}
	return v
}

func (w *world) ok(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// prove uses a passkey in this browser, adding one first.
func (v *visitor) prove() *visitor {
	v.t.Helper()
	c, err := v.keys.FirstCode(context.Background(), v.who.ID)
	v.ok(err)
	_, body := v.do("GET", "/admin/passkey/add")
	code, body := v.do("POST", "/admin/passkey/add", "code", c, "label", "Phone", "answer", v.device.Make(options(v.t, body)))
	if code != 200 || strings.Count(body, `class="secret"`) != 8 {
		v.t.Fatalf("adding a passkey: %d\n%s", code, body)
	}
	return v
}

func options(t *testing.T, body string) string {
	t.Helper()
	m := regexp.MustCompile(`data-options="([^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no passkey options in\n%s", body)
	}
	return html.UnescapeString(m[1])
}

func (v *visitor) do(method, path string, form ...string) (int, string) {
	v.t.Helper()
	q := url.Values{}
	for i := 0; i+1 < len(form); i += 2 {
		q.Add(form[i], form[i+1])
	}
	r := httptest.NewRequest(method, "https://gameshed.fun"+path, strings.NewReader(q.Encode()))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if v.session != "" {
		r.AddCookie(&http.Cookie{Name: "session", Value: v.session})
	}
	w := httptest.NewRecorder()
	v.h.ServeHTTP(w, r)
	if l := w.Header().Get("Location"); l != "" {
		return w.Code, l
	}
	return w.Code, w.Body.String()
}

func (v *visitor) want(what string, code int, body string, wantCode int, words string) {
	v.t.Helper()
	if code != wantCode || !strings.Contains(html.UnescapeString(body), words) {
		v.t.Errorf("%s: %d, want %d with %q\n%s", what, code, wantCode, words, body[max(0, strings.Index(body, "<h1>")):])
	}
}

func say(id string) string { return messages.Text(id, nil) }

// The rule for every route: "not found", in the same words as an address that doesn't exist, for
// anybody without the permission it declares, and a passkey first for anybody with it.
func TestEveryRouteNeedsItsPermission(t *testing.T) {
	w := newWorld(t)
	all := admin.Roles().Declared()
	anybody := &visitor{world: w}
	player := w.person("Player")
	mum := w.person("Mum")
	pass, err := w.people.AddChild(context.Background(), mum.who.ID, "a long enough password", "Newt", "newt", true)
	w.ok(err)
	ses, err := w.people.SignIn(context.Background(), "newt", pass)
	w.ok(err)
	child := &visitor{world: w, session: ses}

	routes := w.pages.Routes()
	if len(routes) < 20 {
		t.Fatalf("only %d routes", len(routes))
	}
	for i, rt := range routes {
		method, path, _ := strings.Cut(rt.Pattern, " ")
		others := slices.DeleteFunc(slices.Clone(all), func(p string) bool { return p == rt.Permission })
		without := w.person("Without-"+strconv.Itoa(i), others...).prove()
		only := []string{rt.Permission}
		if rt.Permission == "" {
			if path != "/admin" && !strings.HasPrefix(path, "/admin/passkey") {
				t.Errorf("%s names no permission", rt.Pattern)
			}
			only = []string{admin.VotesRead}
			without = player
		}
		with := w.person("With-"+strconv.Itoa(i), only...)
		for who, v := range map[string]*visitor{"a visitor": anybody, "a player": player, "a child": child, "somebody with every other permission": without} {
			if code, body := v.do(method, path); code != 404 || strings.TrimSpace(body) != say("site.not_found") {
				t.Errorf("%s as %s: %d %.80s", rt.Pattern, who, code, body)
			}
		}
		code, to := with.do(method, path)
		if rt.Open == (code == 303 && to == "/admin/passkey") {
			t.Errorf("%s before a passkey: %d %.80s", rt.Pattern, code, to)
		}
		with.prove()
		if code, body := with.do(method, path); code == 404 || code >= 500 || body == "/admin/passkey" {
			t.Errorf("%s with the permission: %d %.80s", rt.Pattern, code, body)
		}
	}
	if code, body := player.do("GET", "/admin/nonsense"); code != 404 || strings.TrimSpace(body) != say("site.not_found") {
		t.Errorf("a made-up page: %d %s", code, body)
	}
	w.allowed = false
	boss := w.person("Boss", all...)
	for _, rt := range routes {
		method, path, _ := strings.Cut(rt.Pattern, " ")
		if code, _ := boss.do(method, path); code != 404 && code != 405 {
			t.Errorf("%s with collecting off: %d", rt.Pattern, code)
		}
	}
}

func TestThePasskeyIsAskedForAgain(t *testing.T) {
	w := newWorld(t)
	v := w.person("Boss", admin.Roles().Declared()...).prove()
	if code, _ := v.do("GET", "/admin/accounts"); code != 200 {
		t.Fatalf("after a passkey: %d", code)
	}
	w.now = w.now.Add(passkey.ConfirmFor)
	if code, to := v.do("GET", "/admin/accounts"); code != 303 || to != "/admin/passkey" {
		t.Errorf("12 hours later: %d %s", code, to)
	}
	if code, _ := v.do("GET", "/account"); code != 200 {
		t.Errorf("they were signed out of playing too: %d", code)
	}
	_, body := v.do("GET", "/admin/passkey")
	code, body := v.do("POST", "/admin/passkey", "answer", passkeytest.New("gameshed.fun").Use(options(t, body)))
	v.want("somebody else's passkey", code, body, 422, say("passkey.refused"))
	if code, to := v.do("POST", "/admin/passkey", "answer", v.device.Use(options(t, body))); code != 303 || to != "/admin" {
		t.Errorf("their passkey: %d %s", code, to)
	}
	if code, _ := v.do("GET", "/admin/accounts"); code != 200 {
		t.Errorf("after using it: %d", code)
	}
}

func TestAccounts(t *testing.T) {
	w := newWorld(t)
	v, moth := w.person("Boss", admin.AccountsManage).prove(), w.person("Rude Moth")
	code, body := v.do("POST", "/admin/accounts", "name", "rude")
	v.want("finding somebody", code, body, 200, "Rude Moth")
	if strings.Contains(body, "Boss</strong>") || strings.Contains(body, "@example.com") {
		t.Error("the search shows other people, or an address")
	}
	id := moth.who.ID.String()
	if code, to := v.do("POST", "/admin/accounts/nickname", "account", id); code != 303 || to != "/admin/accounts?done=nickname" {
		t.Errorf("resetting a nickname: %d %s", code, to)
	}
	v.do("POST", "/admin/accounts/stop", "account", id)
	if code, _ := moth.do("GET", "/account"); code != 303 {
		t.Errorf("a stopped player is still signed in: %d", code)
	}
	code, body = v.do("GET", "/admin/accounts")
	v.want("the list", code, body, 200, account.PlainNickname)
	v.want("the list", code, body, 200, say("admin.accounts.stopped"))
	v.do("POST", "/admin/accounts/allow", "account", id)
	if a, _ := w.people.Store.Account(context.Background(), moth.who.ID); !a.Active {
		t.Error("not allowed back")
	}
	for _, bad := range []string{"", "nonsense", ids.New().String()} {
		code, body = v.do("POST", "/admin/accounts/stop", "account", bad)
		v.want("stopping nobody", code, body, 422, say("account.not_found"))
	}
}

func TestRoles(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	boss := w.person("Boss")
	w.ok(w.roles.Bootstrap(ctx, boss.who.ID, admin.Administrator))
	boss.prove()
	moth := w.person("Moth")
	all, _ := w.roles.Roles(ctx)
	role := all[0].ID.String()

	code, body := boss.do("POST", "/admin/roles/take", "role", role, "account", boss.who.ID.String())
	boss.want("taking away the last administrator", code, body, 422, say("rbac.last_holder"))
	code, body = boss.do("POST", "/admin/roles/give", "role", role, "email", "nobody@example.com")
	boss.want("giving it to nobody", code, body, 422, say("account.not_found"))
	code, body = boss.do("POST", "/admin/roles/give", "role", role, "email", "Moth@example.com")
	boss.want("giving it", code, body, 200, say("admin.first_code.title"))
	c := regexp.MustCompile(`class="secret">([^<]+)<`).FindStringSubmatch(body)[1]
	_, body = moth.do("GET", "/admin/passkey/add")
	if code, body := moth.do("POST", "/admin/passkey/add", "code", c, "label", "Key", "answer", moth.device.Make(options(t, body))); code != 200 {
		t.Errorf("the new administrator's first passkey: %d %s", code, body)
	}
	if code, to := moth.do("POST", "/admin/roles/take", "role", role, "account", boss.who.ID.String()); code != 303 {
		t.Errorf("one of two: %d %s", code, to)
	}
	if code, _ := boss.do("GET", "/admin"); code != 404 {
		t.Errorf("somebody whose role was taken away: %d", code)
	}

	if code, to := moth.do("POST", "/admin/roles/make", "name", "Helper", "permission", admin.UsageRead, "permission", admin.VotesRead); code != 303 {
		t.Errorf("making a role: %d %s", code, to)
	}
	code, body = moth.do("POST", "/admin/roles/make", "name", "helper")
	moth.want("the same name", code, body, 422, say("rbac.role_exists"))
	all, _ = w.roles.Roles(ctx)
	if len(all) != 2 || !slices.Equal(all[1].Permissions, []string{admin.UsageRead, admin.VotesRead}) {
		t.Fatalf("roles = %+v", all)
	}
	code, body = moth.do("POST", "/admin/roles/delete", "role", role)
	moth.want("deleting the built-in role", code, body, 422, say("rbac.system_role"))
	if code, _ := moth.do("POST", "/admin/roles/delete", "role", all[1].ID.String()); code != 303 {
		t.Errorf("deleting a role: %d", code)
	}
}

func TestGatesAndGroups(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	v, moth := w.person("Boss", admin.GatesManage, admin.GroupsManage).prove(), w.person("Moth")
	see := func(who ids.UUID, key string) gate.Answer {
		t.Helper()
		x := gate.Viewer{}
		if !who.IsZero() {
			var err error
			x, err = w.doors.Viewer(ctx, who)
			w.ok(err)
		}
		return w.gates.For(ctx, x)(key, false).Answer
	}
	post := func(path string, form ...string) {
		t.Helper()
		if code, body := v.do("POST", path, form...); code != 303 {
			t.Fatalf("%s: %d\n%s", path, code, body)
		}
	}
	code, body := v.do("GET", "/admin/gates")
	v.want("the gates", code, body, 200, "Balloons")
	post("/admin/gates", "gate", "game.balloons", "open", "yes", "tier", "1")
	if a, b := see(ids.UUID{}, "game.balloons"), see(moth.who.ID, "game.balloons"); a != gate.Locked || b != gate.Open {
		t.Errorf("open to accounts: a visitor %s, a player %s", a, b)
	}

	post("/admin/groups/make", "name", " Test  pilots ")
	gs, _ := w.doors.Groups(ctx)
	if len(gs) != 1 || gs[0].Name != "Test pilots" {
		t.Fatalf("groups = %+v", gs)
	}
	id := gs[0].ID.String()
	post("/admin/groups/add", "group", id, "email", "moth@example.com")
	post("/admin/gates/group", "gate", "game.new", "group", id, "on", "yes")
	if a, b := see(moth.who.ID, "game.new"), see(v.who.ID, "game.new"); a != gate.Open || b != gate.Closed {
		t.Errorf("a game for a group: in it %s, not in it %s", a, b)
	}
	code, body = v.do("GET", "/admin/groups")
	v.want("the groups", code, body, 200, "Moth")
	post("/admin/gates/name", "gate", "game.new", "email", "moth@example.com", "allowed", "no")
	if a := see(moth.who.ID, "game.new"); a != gate.Closed {
		t.Errorf("kept out by name: %s", a)
	}
	code, body = v.do("GET", "/admin/gates")
	v.want("the gates", code, body, 200, say("admin.gates.kept_out"))
	post("/admin/gates/unname", "gate", "game.new", "account", moth.who.ID.String())
	post("/admin/gates", "gate", "game.new", "open", "yes", "tier", "0", "stopped", "yes")
	if a := see(moth.who.ID, "game.new"); a != gate.Closed {
		t.Errorf("stopped: %s", a)
	}
	post("/admin/groups/tier", "group", id, "tier", "2")
	post("/admin/groups/remove", "group", id, "account", moth.who.ID.String())
	post("/admin/groups/delete", "group", id)

	for what, c := range map[string][]string{
		"a gate that isn't there": {"/admin/gates", "gate.not_found", "gate", "game.nothing", "tier", "0"},
		"no tier":                 {"/admin/gates", "gate.not_found", "gate", "game.new"},
		"nobody at a gate":        {"/admin/gates/name", "account.not_found", "gate", "game.new", "email", "nobody@example.com"},
		"a group with no name":    {"/admin/groups/make", "gate.group_name", "name", " "},
		"nobody in a group":       {"/admin/groups/add", "gate.not_found", "group", "nonsense", "email", "moth@example.com"},
	} {
		code, body := v.do("POST", c[0], c[2:]...)
		v.want(what, code, body, 422, say(c[1]))
	}
}

func TestSettings(t *testing.T) {
	w := newWorld(t)
	v := w.person("Boss", admin.SettingsManage).prove()
	if code, to := v.do("POST", "/admin/settings", "key", mail.KeyToken, "value", "a-made-up-token-4c1d"); code != 303 {
		t.Errorf("saving: %d %s", code, to)
	}
	code, body := v.do("GET", "/admin/settings?done=setting")
	v.want("the page", code, body, 200, "4c1d")
	v.want("the page", code, body, 200, say("admin.done.setting"))
	if strings.Contains(body, "made-up") {
		t.Error("a secret was shown")
	}
	for what, c := range map[string][3]string{
		"a blank secret":            {mail.KeyToken, "", say("admin.blank")},
		"turning on collecting":     {collect.Key, "true", say("admin.command_only")},
		"an unknown setting":        {"nonsense", "x", messages.Text("settings.unknown_key", map[string]string{"key": "nonsense"})},
		"an address that isn't one": {mail.KeyFrom, "nonsense", messages.Text("settings.not_address", map[string]string{"key": mail.KeyFrom})},
	} {
		code, body := v.do("POST", "/admin/settings", "key", c[0], "value", c[1])
		v.want(what, code, body, 422, c[2])
	}
	if s, _ := w.conf.Snapshot(context.Background()); s.String(mail.KeyToken) != "a-made-up-token-4c1d" {
		t.Error("a refused change was kept")
	}
	if code, _ := v.do("POST", "/admin/settings", "key", collect.Key, "value", "false"); code != 303 {
		t.Errorf("turning off collecting: %d", code)
	}
}

func TestAudit(t *testing.T) {
	w := newWorld(t)
	v := w.person("Boss", admin.AuditRead).prove()
	code, body := v.do("GET", "/admin/audit")
	v.want("no changes", code, body, 200, say("admin.audit.none"))
	by := ids.New()
	for range 100 {
		w.changes.list = append(w.changes.list, audit.Change{ID: ids.New(), At: w.now, Table: "account_role", Op: "I", By: &by, ByName: "Sam <b>", Subject: &by, Name: "-"})
	}
	code, body = v.do("GET", "/admin/audit?before=nonsense")
	v.want("changes", code, body, 200, say("admin.audit.table.account_role")+": "+say("admin.audit.op.I"))
	v.want("a deleted account", code, body, 200, say("admin.audit.deleted"))
	if strings.Contains(body, "Sam <b>") || !strings.Contains(body, "before="+w.changes.list[99].ID.String()) {
		t.Error("a name wasn't escaped, or there is no way to older changes")
	}
}

type runs []tidy.Run

func (r runs) Recent(context.Context, int) ([]tidy.Run, error) { return r, nil }

// Whoever may read the changes can see that the daily deleting runs, and what it did.
func TestAuditShowsTheDeleting(t *testing.T) {
	w := newWorld(t)
	v := w.person("Boss", admin.AuditRead).prove()
	done := w.now
	w.pages.Runs = runs{{Started: w.now, Finished: &done, Counts: map[string]int{"accounts_unused": 3, "brand_new_table": 2}}, {Started: w.now.Add(-24 * time.Hour)}}
	code, body := v.do("GET", "/admin/audit")
	v.want("the runs", code, body, 200, messages.Text("admin.tidy.accounts_unused", map[string]string{"count": "3"}))
	v.want("a table with no words", code, body, 200, messages.Text("admin.tidy.rows", map[string]string{"count": "2", "what": "brand_new_table"}))
	v.want("a run that stopped", code, body, 200, say("admin.audit.tidy.stopped"))
	if strings.Contains(body, say("admin.audit.tidy.overdue")) {
		t.Error("overdue on the day it ran")
	}
	old := w.now.Add(-49 * time.Hour)
	w.pages.Runs = runs{{Started: w.now.Add(-time.Hour)}, {Started: old, Finished: &old}}
	code, body = v.do("GET", "/admin/audit")
	v.want("two days without a finished run", code, body, 200, say("admin.audit.tidy.overdue"))
}

func TestAccountPageLeadsHere(t *testing.T) {
	w := newWorld(t)
	for name, want := range map[string]bool{"Player": false, "Boss": true} {
		v := w.person(name)
		if want {
			w.ok(w.roles.Bootstrap(context.Background(), v.who.ID, admin.Administrator))
		}
		if _, body := v.do("GET", "/account"); strings.Contains(body, `href="/admin"`) != want {
			t.Errorf("%s: a link to the admin area should be %v", name, want)
		}
	}
}

// Every message the pages ask for has words, as does everything they build an id for.
func TestAllTheWords(t *testing.T) {
	files, _ := filepath.Glob("pages/*.html")
	n := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		w := newWorld(t)
		w.ok(err)
		for _, m := range regexp.MustCompile(`\{\{t "([^"]+)"\}\}`).FindAllStringSubmatch(string(b), -1) {
			if n++; !messages.Has(m[1]) {
				t.Errorf("%s: no words for %s", f, m[1])
			}
		}
	}
	if n < 60 {
		t.Errorf("only found %d messages", n)
	}
	for _, p := range admin.Roles().Declared() {
		if !messages.Has("permission." + p) {
			t.Errorf("no words for %s", p)
		}
	}
	for _, tb := range migrations.Tables {
		if tb.Logged() && !messages.Has("admin.audit.table."+tb.Name) {
			t.Errorf("no words for changes to %s", tb.Name)
		}
	}
}

// Signing in with Google is no way past the passkey.
func TestAnAdministratorWithGoogleStillNeedsAPasskey(t *testing.T) {
	w, ctx := newWorld(t), context.Background()
	g := account.GoogleIdentity{Subject: "google-ada", Email: "ada@example.com"}
	session, err := w.people.JoinWithGoogle(ctx, g, "Ada")
	w.ok(err)
	who, err := w.people.Named(ctx, g.Email) // as make-admin finds them
	w.ok(err)
	r := rbac.Role{ID: ids.New(), Name: "Settings", Permissions: []string{admin.SettingsManage}}
	w.ok(w.rolled.CreateRole(ctx, r))
	w.ok(w.rolled.Grant(ctx, who.ID, r.ID))
	v := &visitor{world: w, who: who, session: session, device: passkeytest.New("gameshed.fun")}
	for _, path := range []string{"/admin", "/admin/settings"} {
		if code, _ := v.do("GET", path); code != 303 {
			t.Errorf("GET %s without a passkey = %d", path, code)
		}
	}
	v.prove()
	if code, _ := v.do("GET", "/admin/settings"); code != 200 {
		t.Errorf("with one: %d", code)
	}
	// Another Google sign-in is another browser session, and asks again.
	again, _, err := w.people.FindGoogle(ctx, g)
	w.ok(err)
	v.session = again
	if code, _ := v.do("GET", "/admin/settings"); code != 303 {
		t.Errorf("a new Google sign-in = %d", code)
	}
}

func TestUsageAndErrors(t *testing.T) {
	w := newWorld(t)
	w.now = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()
	today := usage.UKDay(w.now)
	var players []ids.UUID
	for range 6 {
		players = append(players, ids.New())
	}
	add := func(game string, on time.Time, audience string, a ids.UUID, seconds int) {
		w.ok(w.plays.Add(ctx, usage.Visit{ID: ids.New(), Game: game, Audience: audience, Account: a, Day: on, ActiveSeconds: seconds, ReadyMS: 1500, HadError: seconds > 100}))
	}
	for i, p := range players {
		add("balloons", today.AddDate(0, 0, -7), usage.Player, p, 60)
		add("balloons", today, usage.Player, p, 30*(i+1))
	}
	add("new", today, usage.Visitor, ids.UUID{}, 3599)
	admin := w.person("Admin", admin.UsageRead, admin.ErrorsRead).prove()

	code, body := admin.do("GET", "/admin/usage")
	admin.want("the overview", code, body, 200, "Week of 28 Dec 2026")
	row := func(body, name string) string {
		t.Helper()
		m := regexp.MustCompile(`(?s)<tr><td><strong>(?:<a[^>]*>)?` + name + `.*?</tr>`).FindString(body)
		if m == "" {
			t.Fatalf("no row for %s in\n%s", name, body)
		}
		return regexp.MustCompile(`(?s)<[^>]*>`).ReplaceAllString(m, "|")
	}
	// Six players, all of whom came back; 30 to 180 seconds; three visits over 100 s had an error.
	for _, part := range []string{"|6|", "players 6", "1 min 45 s", "1.50 s", "50.0%"} {
		if !strings.Contains(row(body, "Balloons"), part) {
			t.Errorf("Balloons' row lacks %q: %s", part, row(body, "Balloons"))
		}
	}
	// One visit: counted, and nothing else said of it.
	if got := row(body, "New"); !strings.Contains(got, say("admin.usage.too_few")) || strings.Contains(got, "59 min") || strings.Contains(got, "%") {
		t.Errorf("one visit = %s", got)
	}
	code, body = admin.do("GET", "/admin/usage?game=balloons&by=week")
	admin.want("one game", code, body, 200, "Visits each week")
	if !strings.Contains(body, "<svg") || strings.Count(body, "<path ") != 2 || !strings.Contains(body, "<title>Week of 28 Dec 2026: 6</title>") || strings.Contains(body, "<script") {
		t.Errorf("the chart:\n%s", body)
	}
	if got := row(body, "Week of 28 Dec 2026"); !strings.Contains(got, "|6|") {
		t.Errorf("came back = %s", got)
	}
	for _, q := range []string{"by=day", "by=month&at=2026-11-05", "game=balloons&by=month", "game=nothing&by=century&at=soon", "at=2999-01-01", "game=balloons&at=2000-01-01"} {
		if code, body := admin.do("GET", "/admin/usage?"+q); code != 200 {
			t.Errorf("%s = %d\n%s", q, code, body)
		}
	}

	code, body = admin.do("GET", "/admin/errors")
	admin.want("no errors", code, body, 200, say("admin.errors.nothing"))
	w.ok(w.usage.Break(ctx, usage.Fault{Game: "balloons", Message: "<script>alert(1)</script>", Position: "index.html:3:9", Browser: "Firefox", Build: "abc123"}))
	w.ok(w.usage.Break(ctx, usage.Fault{Message: "an admin page failed", Browser: "server"}))
	code, body = admin.do("GET", "/admin/errors")
	admin.want("errors", code, body, 200, "index.html:3:9")
	if strings.Contains(body, "<script>alert") || !strings.Contains(body, "Balloons") || !strings.Contains(body, say("admin.errors.server")) {
		t.Errorf("errors:\n%s", body)
	}
}

func TestFeedbackAndConcerns(t *testing.T) {
	w := newWorld(t)
	w.now = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()
	kid, grown := w.person("Kidname"), w.person("Grownname")
	w.heard.Names[kid.who.ID], w.heard.Names[grown.who.ID] = "Kidname", "Grownname"
	give := func(who ids.UUID, child bool, game string, score int, comment string, at time.Time) {
		w.ok(w.heard.Add(ctx, feedback.Feedback{ID: ids.New(), Account: who, Child: child, Game: game, Score: score, Comment: comment, At: at}))
	}
	give(grown.who.ID, false, "balloons", 2, "<b>Too hard</b>", w.now.AddDate(0, -1, 0))
	give(grown.who.ID, false, "balloons", 5, "Better now", w.now)
	give(kid.who.ID, true, "balloons", 5, "", w.now)
	admin := w.person("Admin", admin.FeedbackRead, admin.ConcernsManage, admin.AccountsManage).prove()

	code, body := admin.do("GET", "/admin/feedback")
	admin.want("feedback", code, body, 200, "Better now")
	if strings.Contains(body, "Kidname") || !strings.Contains(body, "· A child ·") || !strings.Contains(body, "Grownname") || strings.Contains(body, "<b>Too hard") {
		t.Errorf("names and words:\n%s", body)
	}
	if strings.Index(body, "Better now") > strings.Index(body, "Too hard") {
		t.Error("not newest first")
	}
	// Two this month average 5.0, one last month 2.0, and 4.0 over all three.
	for _, want := range []string{">4.0<", ">5.0<", ">2.0<", "December 2026", "November 2026"} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	// Stars are counted here and nowhere else.
	admin.want("no stars yet", code, body, 200, say("admin.feedback.stars.none"))
	for _, x := range []struct {
		who  ids.UUID
		game string
	}{{kid.who.ID, "new"}, {grown.who.ID, "new"}, {grown.who.ID, "balloons"}} {
		w.ok(w.stars.Set(ctx, x.who, x.game, true))
	}
	code, body = admin.do("GET", "/admin/feedback")
	_, stars, _ := strings.Cut(body, "<h2>"+say("admin.feedback.stars")+"</h2>")
	stars, _, _ = strings.Cut(stars, "<h2>")
	if code != 200 || !strings.Contains(stars, `>New</a></td><td data-is="Stars">2<`) || !strings.Contains(stars, `>Balloons</a></td><td data-is="Stars">1<`) ||
		strings.Index(stars, ">New<") > strings.Index(stars, ">Balloons<") {
		t.Errorf("the stars:\n%s", stars)
	}
	code, body = admin.do("GET", "/admin/feedback?game=-")
	admin.want("the shed alone", code, body, 200, "Nothing yet")
	if code, _ := admin.do("GET", "/admin/feedback?game=nothing"); code != 404 {
		t.Errorf("no such game = %d", code)
	}

	c := feedback.Concern{ID: ids.New(), By: kid.who.ID, ByName: "Kidname", ByChild: true, Kind: feedback.BadName, At: w.now,
		Game: "balloons", Players: []feedback.Present{{Account: grown.who.ID, Name: "Oldname", Maker: true, Asked: w.now}}}
	w.ok(w.heard.Raise(ctx, c))
	code, body = admin.do("GET", "/admin/concerns")
	admin.want("a concern", code, body, 200, "Oldname")
	admin.want("that nobody was emailed", code, body, 200, say("admin.concerns.parents_not_emailed"))
	link := "/admin/accounts?account=" + grown.who.ID.String()
	if !strings.Contains(body, link) {
		t.Fatalf("no link to the account:\n%s", body)
	}
	code, body = admin.do("GET", link)
	admin.want("the account", code, body, 200, "Grownname")
	if strings.Contains(body, "Kidname") {
		t.Error("the link should show that account alone")
	}

	code, body = admin.do("POST", "/admin/concerns/resolve", "concern", c.ID.String(), "note", "  ")
	admin.want("with no note", code, body, 422, say("feedback.empty"))
	code, to := admin.do("POST", "/admin/concerns/resolve", "concern", c.ID.String(), "note", "Reset the name")
	if code != 303 || to != "/admin/concerns?done=resolved" {
		t.Fatalf("resolve = %d %s", code, to)
	}
	code, body = admin.do("GET", "/admin/concerns")
	admin.want("resolved", code, body, 200, "Reset the name")
	if strings.Contains(body, "/admin/concerns/resolve") {
		t.Error("it can be resolved twice")
	}
}
