package feedback_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gameshed/internal/account"
	accounts "gameshed/internal/account/mem"
	"gameshed/internal/feedback"
	"gameshed/internal/feedback/mem"
	"gameshed/internal/gate"
	gates "gameshed/internal/gate/mem"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/members"
	"gameshed/internal/messages"
	"gameshed/internal/password"
	"gameshed/internal/rooms"
	roomstore "gameshed/internal/rooms/mem"
	"gameshed/internal/site"
)

var ctx = context.Background()

type email struct{ template, to, link string }

type post struct {
	sent  []email
	fails bool
}

func (p *post) Send(_ context.Context, template, to string, _ ids.UUID, link string) error {
	if p.fails {
		return errors.New("no post today")
	}
	p.sent = append(p.sent, email{template, to, link})
	return nil
}

type shed struct {
	t             *testing.T
	h             http.Handler
	people        *account.Service
	store         *mem.Store
	said          *feedback.Service
	rooms         *roomstore.Store
	doors         *gates.Store
	gates         *gate.Live
	post          post
	admins        []ids.UUID
	allowed, open bool
	now           time.Time
}

func openShed(t *testing.T) *shed {
	w := &shed{t: t, allowed: true, open: true, now: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), rooms: roomstore.New()}
	clock := func() time.Time { return w.now }
	w.store = &mem.Store{Games: []string{"moth"}, Names: map[ids.UUID]string{}}
	w.people = account.New(accounts.New(), &w.post)
	w.people.Hash, w.people.Verify, w.people.Now = password.HashForTests, password.Verify, clock
	w.said = &feedback.Service{Store: w.store, People: w.people, Now: clock,
		Admins: func(context.Context) ([]ids.UUID, error) { return w.admins, nil },
		Room: func(ctx context.Context, code string, who ids.UUID) (rooms.Room, bool, error) {
			r, err := w.rooms.Past(ctx, code, who)
			if errors.Is(err, rooms.ErrNotFound) {
				return r, false, nil
			}
			return r, err == nil, err
		}}
	limits := &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: clock}
	games := fstest.MapFS{"moth/index.html": {Data: []byte("<title>Moth</title>")}, "moth/game.json": {Data: []byte(`{"released":true}`)}}
	m := members.New(members.Pages{Accounts: w.people, Limits: limits, Secure: true, Feedback: w.said})
	pages := feedback.NewWeb(feedback.Web{Service: w.said, Limits: limits, Who: m.Seen,
		Open:  func(*http.Request) bool { return w.open },
		Build: func(g string) (string, bool) { return "abc", g == "moth" }})
	w.doors = gates.New()
	w.gates = &gate.Live{Store: w.doors, Now: clock, Declared: []gate.Declaration{{Key: feedback.Gate}}}
	w.h = site.New(site.Options{Games: games, Home: "{{if .SignedIn}}signed{{end}} {{if .Feedback}}feedback{{end}}", Privacy: []byte("nothing"),
		Gates: w.gates, Members: []site.Pages{m, pages}, Collecting: func(context.Context) bool { return w.allowed },
		Viewer: func(r *http.Request) (gate.Viewer, error) {
			a, _, ok, err := m.Who(r)
			return gate.Viewer{Account: a.ID}, map[bool]error{true: nil, false: err}[ok]
		}})
	return w
}

const secret = "a long enough password"

type who struct {
	id      ids.UUID
	session string
}

// adult makes a signed-in account called name.
func (w *shed) adult(name string) who {
	w.t.Helper()
	hash, _ := password.HashForTests(secret)
	a := account.Account{ID: ids.New(), Nickname: name, Active: true, LastUsedOn: w.now}
	address := strings.ToLower(name) + "@example.com"
	at := w.now
	if err := w.people.Store.Create(ctx, a, account.Method{ID: ids.New(), AccountID: a.ID, Email: address, VerifiedAt: &at, SecretHash: hash}); err != nil {
		w.t.Fatal(err)
	}
	ses, err := w.people.SignIn(ctx, address, secret)
	if err != nil {
		w.t.Fatal(err)
	}
	w.store.Names[a.ID] = name
	return who{a.ID, ses}
}

func (w *shed) child(parent who, name, username string) who {
	w.t.Helper()
	pass, err := w.people.AddChild(ctx, parent.id, secret, name, username, true)
	if err != nil {
		w.t.Fatal(err)
	}
	ses, err := w.people.SignIn(ctx, username, pass)
	if err != nil {
		w.t.Fatal(err)
	}
	a, err := w.people.Who(ctx, ses)
	if err != nil {
		w.t.Fatal(err)
	}
	w.store.Names[a.ID] = name
	return who{a.ID, ses}
}

func (w *shed) do(method, path string, form url.Values, as who, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://gameshed.fun"+path, strings.NewReader(form.Encode()))
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	if as.session != "" {
		r.AddCookie(&http.Cookie{Name: "__Host-session", Value: as.session})
	}
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, r)
	return rec
}

func (w *shed) given() []feedback.Feedback {
	all, err := w.store.List(ctx, "", 100)
	if err != nil {
		w.t.Fatal(err)
	}
	return all
}

func (w *shed) concerns() []feedback.Concern {
	all, err := w.store.Concerns(ctx, 100)
	if err != nil {
		w.t.Fatal(err)
	}
	return all
}

func face(score, comment string) url.Values {
	return url.Values{"game": {"moth"}, "score": {score}, "comment": {comment}}
}

// The most important rule in the repo.
func TestNoneOfItExistsWhenCollectingIsOff(t *testing.T) {
	w := openShed(t)
	sam := w.adult("Sam")
	w.allowed = false
	for _, p := range []string{"/feedback", "/concern"} {
		if got := w.do("GET", p, nil, sam); got.Code != 404 {
			t.Errorf("GET %s = %d", p, got.Code)
		}
		if got := w.do("POST", p, url.Values{"score": {"5"}, "kind": {feedback.BadName}}, sam); got.Code != 405 {
			t.Errorf("POST %s = %d", p, got.Code)
		}
	}
	if len(w.given()) != 0 || len(w.concerns()) != 0 || len(w.post.sent) != 0 {
		t.Error("something was kept or sent")
	}
	if got := w.do("GET", "/", nil, sam).Body.String(); strings.TrimSpace(got) != "" {
		t.Errorf("the shed offers %q", got)
	}
}

func TestTheShedOffersThemToWhoMayUseThem(t *testing.T) {
	w := openShed(t)
	sam := w.adult("Sam")
	shelf := func(as who) string { return strings.TrimSpace(w.do("GET", "/", nil, as).Body.String()) }
	if got := shelf(who{}); got != "" {
		t.Errorf("a visitor gets %q", got)
	}
	if got := shelf(sam); got != "signed" {
		t.Errorf("with the gate closed: %q", got)
	}
	if err := w.doors.SetGate(ctx, gate.Gate{Key: feedback.Gate, Open: true}); err != nil {
		t.Fatal(err)
	}
	w.gates.Changed()
	if got := shelf(sam); got != "signed feedback" {
		t.Errorf("with it open: %q", got)
	}
}

func TestAnAdultSaysWhatTheyThink(t *testing.T) {
	w := openShed(t)
	sam := w.adult("Sam")
	form := w.do("GET", "/feedback?game=moth", nil, sam)
	if form.Code != 200 || !strings.Contains(form.Body.String(), "<textarea") || !strings.Contains(form.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
		t.Fatalf("GET: %d %s", form.Code, form.Body)
	}
	if got := w.do("POST", "/feedback", face("4", " Good fun\r\nreally "), sam); got.Code != 303 {
		t.Fatalf("POST = %d %s", got.Code, got.Body)
	}
	all := w.given()
	if len(all) != 1 || all[0].Score != 4 || all[0].Comment != "Good fun\nreally" || all[0].Game != "moth" || all[0].Path != "/moth/" || all[0].Build != "abc" || all[0].Child {
		t.Fatalf("kept %+v", all)
	}
	if got := w.do("POST", "/feedback", face("", strings.Repeat("é", feedback.MaxComment)), sam); got.Code != 303 {
		t.Errorf("4,000 characters = %d", got.Code)
	}
	if got := w.do("POST", "/feedback", face("", strings.Repeat("é", feedback.MaxComment+1)), sam); got.Code != 422 {
		t.Errorf("4,001 characters = %d", got.Code)
	}
	if got := w.do("POST", "/feedback", face("9", "  "), sam); got.Code != 422 || !strings.Contains(got.Body.String(), "Pick a face") {
		t.Errorf("neither: %d", got.Code)
	}
	if got := w.do("POST", "/feedback", url.Values{"game": {"nothing"}, "score": {"1"}}, sam); got.Code != 404 {
		t.Errorf("no such game = %d", got.Code)
	}
	if got := w.do("POST", "/feedback", url.Values{"score": {"1"}}, sam); got.Code != 303 || w.given()[0].Game != "" {
		t.Errorf("about the shed = %d", got.Code)
	}
}

func TestAChildHasFacesAlone(t *testing.T) {
	w := openShed(t)
	kit := w.child(w.adult("Sam"), "Newt", "newt")
	if got := w.do("GET", "/feedback?game=moth", nil, kit); got.Code != 200 || strings.Contains(got.Body.String(), "<textarea") {
		t.Fatalf("a child's form: %d", got.Code)
	}
	if got := w.do("POST", "/feedback", face("2", "I live at 1 High Street"), kit); got.Code != 303 {
		t.Fatalf("POST = %d", got.Code)
	}
	if all := w.given(); len(all) != 1 || all[0].Comment != "" || !all[0].Child || all[0].Nickname != "" {
		t.Errorf("kept %+v", all)
	}
	if got := w.do("POST", "/feedback", face("", "Only words"), kit); got.Code != 422 {
		t.Errorf("a child's words alone = %d", got.Code)
	}
}

func TestWhoMayNotSend(t *testing.T) {
	w := openShed(t)
	sam := w.adult("Sam")
	if got := w.do("POST", "/feedback", face("5", ""), who{}); got.Code != 401 {
		t.Errorf("a visitor = %d", got.Code)
	}
	if got := w.do("POST", "/concern", url.Values{"kind": {feedback.BadName}}, who{}); got.Code != 401 {
		t.Errorf("a visitor's concern = %d", got.Code)
	}
	if got := w.do("POST", "/feedback", face("5", ""), sam, "Sec-Fetch-Site", "cross-site"); got.Code != 403 {
		t.Errorf("from another site = %d", got.Code)
	}
	if got := w.do("POST", "/concern", url.Values{"kind": {feedback.BadName}}, sam, "Sec-Fetch-Site", "cross-site"); got.Code != 403 {
		t.Errorf("a concern from another site = %d", got.Code)
	}
	w.open = false
	if got := w.do("POST", "/feedback", face("5", ""), sam); got.Code != 404 {
		t.Errorf("with the gate closed = %d", got.Code)
	}
	if len(w.given()) != 0 || len(w.concerns()) != 0 {
		t.Error("something was kept")
	}
}

func TestTenAnHour(t *testing.T) {
	w := openShed(t)
	sam := w.adult("Sam")
	for i := range 10 {
		if got := w.do("POST", "/feedback", face("5", ""), sam); got.Code != 303 {
			t.Fatalf("%d = %d", i, got.Code)
		}
	}
	if got := w.do("POST", "/feedback", face("5", ""), sam); got.Code != 429 || len(w.given()) != 10 {
		t.Errorf("the eleventh = %d", got.Code)
	}
	w.now = w.now.Add(2 * time.Hour)
	if got := w.do("POST", "/feedback", face("5", ""), sam); got.Code != 303 {
		t.Errorf("later = %d", got.Code)
	}
}

// roomWith puts people in a room, the first as its maker, and ends it.
func (w *shed) roomWith(code string, people ...who) rooms.Room {
	w.t.Helper()
	made := w.now.Add(-time.Hour)
	r := rooms.Room{ID: ids.New(), Code: code, Game: "moth", Maker: people[0].id, Seats: 4, Made: made, Expires: made.Add(2 * time.Hour)}
	for i, p := range people {
		r.Players = append(r.Players, rooms.Player{ID: ids.New(), Account: p.id, Nickname: w.store.Names[p.id], Seat: i, Asked: made, Admitted: &made})
	}
	if err := w.rooms.Add(ctx, r); err != nil {
		w.t.Fatal(err)
	}
	if err := w.rooms.End(ctx, r.ID, w.now); err != nil {
		w.t.Fatal(err)
	}
	return r
}

func TestAChildSaysSomethingIsWrongInARoom(t *testing.T) {
	w := openShed(t)
	w.open = false // no gate stands in the way
	mum, other, boss := w.adult("Mum"), w.adult("Stranger"), w.adult("Boss")
	kit := w.child(mum, "Newt", "newt")
	w.admins = []ids.UUID{boss.id}
	w.post.sent = nil
	r := w.roomWith("ABCDEFGH", other, kit)

	form := w.do("GET", "/concern?room=abcdefgh", nil, kit)
	if form.Code != 200 || !strings.Contains(form.Body.String(), "so will your parent") || !strings.Contains(form.Body.String(), `value="ABCDEFGH"`) ||
		strings.Contains(form.Body.String(), "<textarea") || strings.Contains(form.Body.String(), `type="text"`) {
		t.Fatalf("the form: %d %s", form.Code, form.Body)
	}
	if got := w.do("POST", "/concern", url.Values{"kind": {feedback.UnknownPerson}, "room": {"ABCDEFGH"}}, kit); got.Code != 303 {
		t.Fatalf("POST = %d %s", got.Code, got.Body)
	}
	all := w.concerns()
	if len(all) != 1 {
		t.Fatalf("kept %+v", all)
	}
	c := all[0]
	if c.Kind != feedback.UnknownPerson || !c.ByChild || c.ByName != "Newt" || c.Room != r.ID || c.Game != "moth" || c.RoomMade == nil || len(c.Players) != 2 ||
		c.Players[0].Name != "Stranger" || !c.Players[0].Maker || c.Players[1].Account != kit.id || c.ParentsTold == nil || c.AdminsTold == nil {
		t.Errorf("kept %+v", c)
	}
	want := []email{{"concern_parent", "mum@example.com", "/family"}, {"concern_admin", "boss@example.com", "/admin/concerns"}}
	if len(w.post.sent) != 2 || w.post.sent[0] != want[0] || w.post.sent[1] != want[1] {
		t.Errorf("sent %+v", w.post.sent)
	}
	after := w.do("GET", "/concern?done=1", nil, kit).Body.String()
	if !strings.Contains(after, "Your parent or carer can see it") || !strings.Contains(after, "tell a grown-up you trust") {
		t.Errorf("the child is told: %s", after)
	}
	family := w.do("GET", "/family", nil, mum).Body.String()
	if !strings.Contains(family, "Someone I don&#39;t know") || !strings.Contains(family, "Not looked at yet") || strings.Contains(family, "Stranger") {
		t.Error("the family page should say what was chosen, and not who was there")
	}
}

func TestAnAdultsConcernTellsNoParent(t *testing.T) {
	w := openShed(t)
	sam, boss := w.adult("Sam"), w.adult("Boss")
	w.admins = []ids.UUID{boss.id}
	w.post.sent = nil
	if got := w.do("POST", "/concern", url.Values{"kind": {feedback.SomethingElse}, "room": {"ZZZZZZZZ"}}, sam); got.Code != 303 {
		t.Fatalf("POST = %d", got.Code)
	}
	c := w.concerns()[0]
	if c.Room != (ids.UUID{}) || len(c.Players) != 0 || c.ParentsTold != nil || len(w.post.sent) != 1 {
		t.Errorf("kept %+v, sent %+v", c, w.post.sent)
	}
	if got := w.do("POST", "/concern", url.Values{}, sam); got.Code != 422 {
		t.Errorf("no choice = %d", got.Code)
	}
}

func TestSomebodyElsesRoomIsNotCopied(t *testing.T) {
	w := openShed(t)
	sam, zoe := w.adult("Sam"), w.adult("Zoe")
	w.roomWith("ABCDEFGH", zoe)
	w.do("POST", "/concern", url.Values{"kind": {feedback.BadName}, "room": {"ABCDEFGH"}}, sam)
	if c := w.concerns()[0]; len(c.Players) != 0 || c.Game != "" {
		t.Errorf("kept %+v", c)
	}
}

func TestAConcernIsKeptThoughNoEmailGoes(t *testing.T) {
	w := openShed(t)
	mum, boss := w.adult("Mum"), w.adult("Boss")
	kit := w.child(mum, "Newt", "newt")
	w.admins = []ids.UUID{boss.id}
	w.post.fails = true
	if got := w.do("POST", "/concern", url.Values{"kind": {feedback.BadName}}, kit); got.Code != 303 {
		t.Fatalf("POST = %d %s", got.Code, got.Body)
	}
	if all := w.concerns(); len(all) != 1 || all[0].AdminsTold != nil || all[0].ParentsTold != nil {
		t.Errorf("kept %+v", all)
	}
}

// An email can be read by anybody at the address, so it holds a link and no name.
func TestTheEmailsHoldNoNames(t *testing.T) {
	placeholder := regexp.MustCompile(`\{[a-z_]+\}`)
	for _, template := range []string{feedback.MailConcernAdmin, feedback.MailConcernParent} {
		for _, part := range []string{"subject", "body"} {
			id := "email." + template + "." + part
			if !messages.Has(id) {
				t.Fatalf("%s is missing", id)
			}
			for _, p := range placeholder.FindAllString(messages.Text(id, map[string]string{"link": "x"}), -1) {
				t.Errorf("%s takes %s", id, p)
			}
		}
	}
}
