package usage_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/mem"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/members"
	"gameshed/internal/password"
	"gameshed/internal/site"
	"gameshed/internal/usage"
	"gameshed/internal/usage/mem"
)

const game = "<!DOCTYPE html><html><head><title>Moth</title></head>\n<body><script>play()</script></body></html>"

type shed struct {
	t       *testing.T
	h       http.Handler
	people  *account.Service
	store   *mem.Store
	counted *usage.Service
	allowed bool
	now     time.Time
}

func openShed(t *testing.T) *shed {
	w := &shed{t: t, allowed: true, now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), store: mem.New("moth")}
	clock := func() time.Time { return w.now }
	w.counted = &usage.Service{Store: w.store, Now: clock}
	w.people = account.New(accounts.New(), nil)
	w.people.Hash, w.people.Verify, w.people.Now = password.HashForTests, password.Verify, clock
	limits := &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: clock}
	games := fstest.MapFS{"moth/index.html": {Data: []byte(game), ModTime: w.now}, "moth/game.json": {Data: []byte(`{"released":true}`)}}
	m := members.New(members.Pages{Accounts: w.people, Limits: limits, Secure: true, Played: w.counted.Of})
	pages := &usage.Pages{Service: w.counted, Limits: limits, Who: m.Seen, From: m.From, Build: usage.Builds(games),
		Features: func(*http.Request) []string { return []string{"votes"} }}
	w.h = site.New(site.Options{Games: games, Home: "shed", Privacy: []byte("we collect nothing"), Cache: site.CacheMinute, Script: usage.Script,
		Members: []site.Pages{m, pages}, Collecting: func(context.Context) bool { return w.allowed }})
	return w
}

// signedIn makes an account with a session, and a child if asked.
func (w *shed) signedIn(child bool) (ids.UUID, string) {
	w.t.Helper()
	ctx, at := context.Background(), w.now
	hash, _ := password.HashForTests("a long enough password")
	a := account.Account{ID: ids.New(), Nickname: "Night Moth", Active: true, LastUsedOn: at}
	name := "p" + a.ID.String()[24:] + "@example.com"
	if err := w.people.Store.Create(ctx, a, account.Method{ID: ids.New(), AccountID: a.ID, Email: name, VerifiedAt: &at, SecretHash: hash}); err != nil {
		w.t.Fatal(err)
	}
	if child {
		parent := a.ID
		pass, err := w.people.AddChild(ctx, parent, "a long enough password", "Newt", "newt", true)
		if err != nil {
			w.t.Fatal(err)
		}
		ses, err := w.people.SignIn(ctx, "newt", pass)
		if err != nil {
			w.t.Fatal(err)
		}
		who, _ := w.people.Who(ctx, ses)
		return who.ID, ses
	}
	ses, err := w.people.SignIn(ctx, name, "a long enough password")
	if err != nil {
		w.t.Fatal(err)
	}
	return a.ID, ses
}

func (w *shed) do(method, path, body, session string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://gameshed.fun"+path, strings.NewReader(body))
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	if session != "" {
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: session})
	}
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, r)
	return rec
}

func (w *shed) visits() []usage.Visit {
	vs, err := w.store.Visits(context.Background(), day("2000-01-01"), day("2100-01-01"))
	if err != nil {
		w.t.Fatal(err)
	}
	return vs
}

func (w *shed) faults() []usage.Known {
	f, err := w.store.Faults(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	return f
}

const id = "0b7c7e52-1111-4222-8333-444455556666"

func visitBody(fields string) string { return `{"v":"` + id + `","g":"moth",` + fields + `}` }

// The most important rule in the repo.
func TestNoneOfItExistsWhenCollectingIsOff(t *testing.T) {
	w := openShed(t)
	_, ses := w.signedIn(false)
	w.allowed = false
	for _, p := range []string{"/moth/", "/"} {
		if got := w.do("GET", p, "", ses); got.Code != 200 || strings.Contains(got.Body.String(), "shed.js") {
			t.Errorf("GET %s: %d, script: %v", p, got.Code, strings.Contains(got.Body.String(), "shed.js"))
		}
	}
	for _, p := range []string{"/lib/shed.js", "/api/player", "/api/visit", "/api/error"} {
		if got := w.do("GET", p, "", ses); got.Code != 404 {
			t.Errorf("GET %s = %d", p, got.Code)
		}
		if got := w.do("POST", p, visitBody(`"s":5,"m":"broke"`), ses); got.Code != 405 {
			t.Errorf("POST %s = %d", p, got.Code)
		}
	}
	if got := w.do("GET", "/privacy", "", ses); got.Body.String() != "we collect nothing" {
		t.Errorf("privacy = %q", got.Body)
	}
	w.counted.ServerFaults(func(context.Context) bool { return w.allowed })(context.Background(), usage.Fault{Message: "broke"})
	if len(w.visits()) != 0 || len(w.faults()) != 0 {
		t.Errorf("rows were written: %d visits, %d faults", len(w.visits()), len(w.faults()))
	}
}

func TestTheScriptIsAddedAsTheGameIsServed(t *testing.T) {
	w := openShed(t)
	on := w.do("GET", "/moth/", "", "")
	want := strings.Replace(game, "</head>", usage.Script+"</head>", 1)
	if on.Body.String() != want || on.Header().Get("Content-Length") != strconv.Itoa(len(want)) {
		t.Errorf("the page, %s bytes:\n%s", on.Header().Get("Content-Length"), on.Body)
	}
	tag := on.Header().Get("ETag")
	if tag == "" || on.Header().Get("Last-Modified") != "" || on.Header().Get("Cache-Control") != site.CacheMinute {
		t.Errorf("headers = %v", on.Header())
	}
	if got := w.do("GET", "/moth/", "", "", "If-None-Match", tag); got.Code != 304 {
		t.Errorf("unchanged = %d", got.Code)
	}
	w.allowed = false
	// A browser holding the page with the script is not told it is still right.
	if off := w.do("GET", "/moth/", "", "", "If-None-Match", tag); off.Code != 200 || off.Body.String() != game {
		t.Errorf("after turning off = %d\n%s", off.Code, off.Body)
	}
	w.allowed = true
	if got := w.do("GET", "/lib/shed.js", "", ""); got.Code != 200 || !strings.HasPrefix(got.Header().Get("Content-Type"), "text/javascript") || !strings.Contains(got.Body.String(), "globalPrivacyControl") {
		t.Errorf("the script = %d %v", got.Code, got.Header())
	}
	if got := w.do("GET", "/privacy", "", ""); !strings.Contains(got.Body.String(), "data-shed-statistics") || !strings.Contains(got.Body.String(), "test copy") {
		t.Errorf("privacy:\n%s", got.Body)
	}
}

func TestWhoAVisitIsLinkedTo(t *testing.T) {
	for name, c := range map[string]struct {
		child, anon bool
		audience    string
	}{"a visitor": {anon: true, audience: usage.Visitor}, "a player": {audience: usage.Player}, "a child": {child: true, audience: usage.Child}} {
		w := openShed(t)
		var who ids.UUID
		var ses string
		if !c.anon {
			who, ses = w.signedIn(c.child)
		}
		got := w.do("POST", "/api/visit", visitBody(`"s":0,"r":400`), ses)
		w.do("POST", "/api/visit", visitBody(`"s":30,"e":true`), ses)
		vs := w.visits()
		if got.Code != 204 || got.Body.Len() != 0 || len(vs) != 1 {
			t.Fatalf("%s: %d, %d rows", name, got.Code, len(vs))
		}
		v := vs[0]
		if v.Audience != c.audience || v.ActiveSeconds != 30 || v.ReadyMS != 400 || !v.HadError || v.Day != day("2026-12-30") || len(v.Build) != 12 {
			t.Errorf("%s: %+v", name, v)
		}
		if linked := v.Account == who && !who.IsZero(); linked != (c.audience == usage.Player) || c.audience != usage.Player && !v.Account.IsZero() {
			t.Errorf("%s: linked to %v", name, v.Account)
		}
	}
}

func TestSillyAndUnwelcomeMessagesAreDropped(t *testing.T) {
	w := openShed(t)
	for what, c := range map[string]struct {
		path, body string
		headers    []string
	}{
		"another site":         {"/api/visit", visitBody(`"s":1`), []string{"Sec-Fetch-Site", "cross-site"}},
		"asked not to be":      {"/api/visit", visitBody(`"s":1`), []string{"Sec-GPC", "1"}},
		"too big":              {"/api/visit", visitBody(`"s":1,"x":"` + strings.Repeat("a", 4000) + `"`), nil},
		"not JSON":             {"/api/visit", "hello", nil},
		"no such game":         {"/api/visit", `{"v":"` + id + `","g":"../x","s":1}`, nil},
		"not an id":            {"/api/visit", `{"v":"sam","g":"moth","s":1}`, nil},
		"an error for nothing": {"/api/error", `{"g":"chess","m":"broke"}`, nil},
		"an error of nothing":  {"/api/error", `{"g":"moth","m":""}`, nil},
		"error from elsewhere": {"/api/error", `{"g":"moth","m":"broke"}`, []string{"Sec-Fetch-Site", "same-site"}},
	} {
		if got := w.do("POST", c.path, c.body, "", c.headers...); got.Code != 204 {
			t.Errorf("%s = %d", what, got.Code)
		}
		if len(w.visits()) != 0 || len(w.faults()) != 0 {
			t.Fatalf("%s was kept", what)
		}
	}
	w.do("POST", "/api/visit", visitBody(`"s":999999999,"r":-5`), "")
	if v := w.visits()[0]; v.ActiveSeconds != usage.MaxRise || v.ReadyMS != 0 {
		t.Errorf("silly numbers: %+v", v)
	}
	for range 100 {
		w.do("POST", "/api/visit", visitBody(`"s":999999999,"r":999999999`), "")
	}
	if v := w.visits()[0]; v.ActiveSeconds != usage.MaxSeconds || v.ReadyMS != 0 {
		t.Errorf("silly numbers again and again: %+v", v)
	}
}

func TestEachAddressHasALimit(t *testing.T) {
	w := openShed(t)
	for range 700 {
		w.do("POST", "/api/visit", `{"v":"`+ids.New().String()+`","g":"moth","s":1}`, "")
	}
	if n := len(w.visits()); n != 600 {
		t.Errorf("%d new visits in an hour from one address", n)
	}
	for i := range 100 {
		w.do("POST", "/api/error", `{"g":"moth","m":"broke `+strings.Repeat("x", i)+`"}`, "")
	}
	if n := len(w.faults()); n != 60 {
		t.Errorf("%d faults in an hour from one address", n)
	}
}

func TestAskingWhoIsPlaying(t *testing.T) {
	w := openShed(t)
	ask := func(session string) (map[string]any, *httptest.ResponseRecorder) {
		rec := w.do("GET", "/api/player", "", session)
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err, rec.Body)
		}
		if c := rec.Header().Get("Cache-Control"); c != "private, no-store" {
			t.Errorf("Cache-Control = %q", c)
		}
		return got, rec
	}
	if got, _ := ask(""); got["player"] != nil {
		t.Errorf("a visitor = %v", got)
	}
	who, ses := w.signedIn(false)
	got, rec := ask(ses)
	if p, _ := got["player"].(map[string]any); len(p) != 1 || p["nickname"] != "Night Moth" {
		t.Errorf("a player = %v", got)
	}
	if body := rec.Body.String(); strings.Contains(body, who.String()) || !strings.Contains(body, `"features":["votes"]`) {
		t.Errorf("answer = %s", body)
	}

	// Playing is using the account (GS12): two months on, the session and the day move.
	w.now = w.now.Add(60 * 24 * time.Hour)
	_, rec = ask(ses)
	if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, "Max-Age=7776000") {
		t.Errorf("cookie = %q", c)
	}
	s, err := w.people.Store.Session(context.Background(), ids.HashToken(ses))
	a, err2 := w.people.Store.Account(context.Background(), who)
	if err != nil || err2 != nil || s.ExpiresAt != w.now.Add(account.SessionTTL) || a.LastUsedOn != day("2027-02-28") {
		t.Errorf("expires %v, last used %v, %v %v", s.ExpiresAt, a.LastUsedOn, err, err2)
	}
}

func TestAnErrorKeepsNothingPersonal(t *testing.T) {
	w := openShed(t)
	_, ses := w.signedIn(true)
	send := func() {
		w.do("POST", "/api/error", `{"g":"moth","m":"bad name 'Sam Smith' sam@example.com","f":"/moth/","l":3,"c":9}`, ses, "User-Agent", "Mozilla/5.0 Firefox/140.0")
	}
	send()
	send()
	got := w.faults()
	if len(got) != 1 || got[0].Count != 2 || got[0].Message != "bad name ‘…’ …" || got[0].Position != "index.html:3:9" || got[0].Browser != "Firefox" || got[0].Game != "moth" {
		t.Errorf("faults = %+v", got)
	}
}

func TestOldVisitsGoOnceTheirTotalsAreKept(t *testing.T) {
	w := openShed(t)
	for range 6 {
		w.do("POST", "/api/visit", `{"v":"`+ids.New().String()+`","g":"moth","s":20}`, "")
	}
	then := day("2026-12-30")
	for _, c := range [][2]int{{89, 6}, {90, 0}} {
		days, held := c[0], c[1]
		w.now = then.Add(time.Duration(days)*24*time.Hour + 12*time.Hour)
		if err := w.counted.Tidy(context.Background()); err != nil {
			t.Fatal(err)
		}
		if n := len(w.visits()); n != held {
			t.Errorf("after %d days, %d visits", days, n)
		}
	}
	totals, err := w.store.Totals(context.Background(), usage.Day, then, then.AddDate(0, 0, 1))
	if err != nil || len(totals) == 0 || totals[0].Visits != 6 || totals[0].MedianSeconds != 20 {
		t.Errorf("totals = %+v, %v", totals, err)
	}
}

func TestADownloadHoldsTheVisitsLinkedToAnAccount(t *testing.T) {
	w := openShed(t)
	_, ses := w.signedIn(false)
	w.do("POST", "/api/visit", visitBody(`"s":42`), ses)
	got := w.do("GET", "/account/download", "", ses)
	if body := got.Body.String(); got.Code != 200 || !strings.Contains(body, `"seconds_played": 42`) || !strings.Contains(body, `"nickname": "Night Moth"`) {
		t.Errorf("%d %s", got.Code, body)
	}
}

func TestTheServersOwnFaultsAreCounted(t *testing.T) {
	w := openShed(t)
	record := w.counted.ServerFaults(func(context.Context) bool { return w.allowed })
	var out strings.Builder
	log := slog.New(usage.Watch(slog.NewTextHandler(&out, nil), record)).With("part", "admin")
	log.Warn("only a warning")
	log.Error("an admin page failed", "err", "password of sam@example.com")
	h := usage.Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("no such player 'Sam'") }), record)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic was swallowed")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	}()
	got := w.faults()
	if len(got) != 2 || !strings.Contains(out.String(), "sam@example.com") {
		t.Fatalf("faults = %+v, log = %s", got, out.String())
	}
	for _, f := range got {
		if f.Game != "" || f.Browser != "server" || !strings.HasPrefix(f.Position, "internal/usage/web_test.go:") {
			t.Errorf("%+v", f)
		}
		if f.Message != "an admin page failed" && f.Message != "panic: no such player ‘…’" {
			t.Errorf("message = %q", f.Message)
		}
	}
}

// Who came back can't be told once the period before is deleted, so what was kept stands.
func TestWhoCameBackIsNotForgotten(t *testing.T) {
	w := openShed(t)
	ctx, first := context.Background(), day("2026-12-20")
	var players []ids.UUID
	for range 5 {
		players = append(players, ids.New())
	}
	for _, on := range []time.Time{first, first.AddDate(0, 0, 1)} {
		for _, p := range players {
			if err := w.store.Add(ctx, usage.Visit{ID: ids.New(), Game: "moth", Audience: usage.Player, Account: p, Day: on}); err != nil {
				t.Fatal(err)
			}
		}
	}
	returning := func(now time.Time) int {
		t.Helper()
		w.now = now.Add(12 * time.Hour)
		if err := w.counted.Tidy(ctx); err != nil {
			t.Fatal(err)
		}
		got, err := w.store.Totals(ctx, usage.Day, first.AddDate(0, 0, 1), first.AddDate(0, 0, 2))
		if err != nil || len(got) == 0 {
			t.Fatal(got, err)
		}
		return got[0].Returning
	}
	if n := returning(first.AddDate(0, 0, 2)); n != 5 {
		t.Fatalf("returning = %d", n)
	}
	// Now the first day's visits have gone, and the second's are still held.
	if n := returning(first.AddDate(0, 0, 90)); n != 5 || len(w.visits()) != 5 {
		t.Errorf("returning = %d, %d visits held", n, len(w.visits()))
	}
}
