package members_test

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/friends"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
	"gameshed/internal/rooms"
)

var (
	friendLink = regexp.MustCompile(`https://gameshed\.fun/friends/#add=([A-HJ-NP-Z2-9]{8})<`)
	linkField  = regexp.MustCompile(`name="link" value="([^"]+)"`)
	pal        = regexp.MustCompile(`name="friend" value="([^"]+)"`)
	memberRef  = regexp.MustCompile(`name="member" value="([^"]+)"`)
)

// player is an adult with a nickname of their own.
func (v *visitor) player(ip, name string) (*visitor, ids.UUID) {
	v.t.Helper()
	o := v.adult(ip, strings.ToLower(name)+"@example.com")
	if code, body, _ := o.do("POST", "/account/nickname", "nickname", name); code != 303 {
		v.t.Fatalf("naming %s: %d %s", name, code, trim(body))
	}
	return o, o.id()
}

func (v *visitor) id() ids.UUID {
	v.t.Helper()
	a, err := v.accounts.Who(context.Background(), v.cookies["__Host-session"])
	if err != nil {
		v.t.Fatal(err)
	}
	return a.ID
}

// kid is a signed-in child of parent, who may have friends if the parent agrees.
func (v *visitor) kid(parent *visitor, ip, username string, agreed bool) (*visitor, string, ids.UUID) {
	v.t.Helper()
	pass, id := parent.addChild(username)
	c := v.other(ip)
	if code, _, _ := c.do("POST", "/sign-in", "who", username, "password", pass); code != 303 {
		v.t.Fatalf("%s signing in: %d", username, code)
	}
	uid, err := ids.ParseUUID(id)
	if err != nil {
		v.t.Fatal(err)
	}
	if code, body, _ := parent.do("POST", "/family/nickname", "child", id, "nickname", strings.ToUpper(username[:1])+username[1:]); code != 303 {
		v.t.Fatalf("naming: %d %s", code, trim(body))
	}
	if agreed {
		if code, _, _ := parent.do("POST", "/family/friends", "child", id, "agree", "yes", "password", good); code != 303 {
			v.t.Fatalf("agreeing: %d", code)
		}
	}
	return c, id, uid
}

func (v *visitor) page(path string) string {
	v.t.Helper()
	code, body, _ := v.do("GET", path)
	if code != 200 {
		v.t.Fatalf("GET %s = %d %s", path, code, trim(body))
	}
	return html.UnescapeString(body)
}

func (v *visitor) makeLink() string {
	v.t.Helper()
	code, body, _ := v.do("POST", "/friends/link")
	m := friendLink.FindStringSubmatch(html.UnescapeString(body))
	if code != 200 || m == nil {
		v.t.Fatalf("making a link: %d %s", code, trim(body))
	}
	return m[1]
}

// befriend has b open a's link and both say yes.
func befriend(t *testing.T, a, b *visitor) {
	t.Helper()
	code := a.makeLink()
	if status, body, h := b.do("POST", "/friends/answer", "code", code, "yes", "yes"); status != 303 || h.Get("Location") != "/friends?done=asked" {
		t.Fatalf("saying yes: %d %s", status, trim(body))
	}
	m := linkField.FindStringSubmatch(a.page("/friends"))
	if m == nil {
		t.Fatal("no request to answer")
	}
	if status, body, h := a.do("POST", "/friends/decide", "link", m[1], "yes", "yes"); status != 303 || h.Get("Location") != "/friends?done=yes" {
		t.Fatalf("deciding: %d %s", status, trim(body))
	}
}

// names are who is on a friends page, by the big names.
func names(body string) (out []string) {
	for _, m := range regexp.MustCompile(`<span class="name">([^<]+)</span>`).FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	slices.Sort(out)
	return out
}

func wantNames(t *testing.T, who string, v *visitor, want ...string) {
	t.Helper()
	if got := names(v.page("/friends")); !slices.Equal(got, want) {
		t.Errorf("%s's list = %v, want %v", who, got, want)
	}
}

var friendRoutes = []struct{ method, path string }{
	{"GET", "/friends"}, {"GET", "/friends/"}, {"POST", "/friends/link"}, {"POST", "/friends/link/cancel"}, {"POST", "/friends/open"},
	{"POST", "/friends/answer"}, {"POST", "/friends/decide"}, {"POST", "/friends/remove"}, {"POST", "/friends/hide"},
	{"POST", "/family/friends/remove"}, {"POST", "/friends/pause"}, {"POST", "/family/friends/pause"},
}

// Every route, as everybody who might ask.
func TestWhoMayUseTheFriendsPages(t *testing.T) {
	v := open(t)
	mum, _ := v.player("192.0.2.1", "Mum")
	ok, _, _ := v.kid(mum, "192.0.2.2", "newt", true)
	no, _, _ := v.kid(mum, "192.0.2.3", "toad", false)
	guest := v.other("192.0.2.4")

	// What each is answered with no form filled in, while it is open.
	type answers struct{ visitor, player, agreed, notAgreed int }
	open := map[string]answers{
		"GET /friends":                {401, 200, 200, 200},
		"GET /friends/":               {401, 200, 200, 200},
		"POST /friends/link":          {303, 200, 200, 422},
		"POST /friends/link/cancel":   {303, 404, 404, 404},
		"POST /friends/open":          {303, 422, 422, 422},
		"POST /friends/answer":        {303, 303, 303, 303}, // no "yes": nothing happens
		"POST /friends/decide":        {303, 404, 404, 404},
		"POST /friends/remove":        {303, 404, 404, 404},
		"POST /friends/hide":          {303, 404, 404, 404},
		"POST /family/friends/remove": {303, 404, 404, 404},
		"POST /friends/pause":         {303, 303, 303, 303},
		"POST /family/friends/pause":  {303, 404, 404, 404},
	}
	if len(open) != len(friendRoutes) {
		t.Fatal("a route has no line")
	}
	for _, r := range friendRoutes {
		key := r.method + " " + r.path
		a, found := open[key]
		if !found {
			t.Fatalf("no line for %s", key)
		}
		for name, c := range map[string]struct {
			v    *visitor
			want int
		}{"a visitor": {guest, a.visitor}, "a player": {mum, a.player}, "a child": {ok, a.agreed}, "a child without agreement": {no, a.notAgreed}} {
			if code, body, _ := c.v.do(r.method, r.path); code != c.want {
				t.Errorf("%s by %s = %d, want %d %s", key, name, code, c.want, trim(body))
			}
		}
	}

	// Another site's form is refused.
	mum.origin = "cross-site"
	for _, r := range friendRoutes {
		if r.method == "POST" {
			code, body, _ := mum.do(r.method, r.path)
			mum.want("a form from elsewhere to "+r.path, code, body, http.StatusForbidden, "members.elsewhere.body")
		}
	}
	mum.origin = "same-origin"

	// The gate closed: not there at all, to anybody.
	for _, who := range []ids.UUID{{}, mum.id(), ok.id(), no.id()} {
		v.shut[who] = true
	}
	for _, r := range friendRoutes {
		for name, c := range map[string]*visitor{"a visitor": guest, "a player": mum, "a child": ok, "a child without agreement": no} {
			code, body, _ := c.do(r.method, r.path)
			// A child has no family page at all, whatever the gate says.
			words := messages.Text("site.not_found", nil)
			family := strings.HasPrefix(r.path, "/family/")
			if family && (c == ok || c == no) {
				words = messages.Text("members.ask_parent.body", nil)
			}
			if family && c == guest {
				continue // the family's own pages send visitors to sign in
			}
			if code != 404 || !strings.Contains(html.UnescapeString(body), words) {
				t.Errorf("%s %s by %s with the gate closed = %d %s", r.method, r.path, name, code, trim(body))
			}
		}
	}
	for name, c := range map[string]*visitor{"a player": mum, "a child": ok} {
		if body := c.page("/account"); strings.Contains(body, `"/friends"`) {
			t.Errorf("%s's account page links to friends while closed", name)
		}
	}
	if body := mum.page("/family"); strings.Contains(body, messages.Text("members.family.list", nil)) || strings.Contains(body, messages.Text("members.family.friends.why.list", nil)) {
		t.Error("the family page speaks of the list while closed")
	}
	clear(v.shut)
	for name, c := range map[string]*visitor{"a player": mum, "a child": ok} {
		if body := c.page("/account"); !strings.Contains(body, `href="/friends"`) {
			t.Errorf("%s's account page doesn't link to friends", name)
		}
	}
	if body := mum.page("/family"); !strings.Contains(body, messages.Text("members.family.friends.why.list", nil)) {
		t.Error("the words by the switch don't speak of the list")
	}
	if body := ok.page("/account"); !strings.Contains(body, messages.Text("members.child.parent.list", nil)) {
		t.Error("the child isn't told their parent can see the list")
	}

	// Collecting off: nothing.
	*v.allowed = false
	for _, r := range friendRoutes {
		code, _, _ := mum.do(r.method, r.path)
		if want := map[string]int{"GET": 404, "POST": 405}[r.method]; code != want {
			t.Errorf("%s %s with collecting off = %d, want %d", r.method, r.path, code, want)
		}
	}
}

func TestALinkMakesFriendsOnlyWhenBothSayYes(t *testing.T) {
	v := open(t)
	ada, _ := v.player("192.0.2.1", "Ada")
	bo, _ := v.player("192.0.2.2", "Bo")
	code := ada.makeLink()

	// The page a link opens is the list, with the script that takes the code from after the #.
	_, body, h := bo.do("GET", "/friends/")
	if !strings.Contains(body, `id="add"`) || !strings.Contains(body, "<script>") || !strings.Contains(h.Get("Content-Security-Policy"), "script-src 'sha256-") {
		t.Error("the page can't read a link")
	}
	status, body, _ := bo.do("POST", "/friends/open", "code", strings.ToLower(code))
	if !strings.Contains(html.UnescapeString(body), "Be friends with Ada?") || status != 200 {
		t.Fatalf("opening: %d %s", status, trim(body))
	}
	wantNames(t, "Ada, once it is only opened", ada)
	if status, _, _ := bo.do("POST", "/friends/answer", "code", code, "yes", "yes"); status != 303 {
		t.Fatalf("saying yes: %d", status)
	}
	wantNames(t, "Bo, before Ada says", bo)
	page := ada.page("/friends")
	if !strings.Contains(page, messages.Text("members.friends.new", nil)) || !slices.Equal(names(page), []string{"Bo"}) {
		t.Errorf("Ada's request: %s", page)
	}
	request := linkField.FindStringSubmatch(page)[1]
	if status, _, _ := ada.do("POST", "/friends/decide", "link", request, "yes", "yes"); status != 303 {
		t.Fatalf("Ada says yes: %d", status)
	}
	wantNames(t, "Ada", ada, "Bo")
	wantNames(t, "Bo", bo, "Ada")
	if v.pals.Counted[pairDay(friends.ByLink)] != 1 {
		t.Errorf("counted %v", v.pals.Counted)
	}
	// No page holds an account's id.
	for _, p := range []string{ada.page("/friends"), bo.page("/friends")} {
		if strings.Contains(p, ada.id().String()) || strings.Contains(p, bo.id().String()) {
			t.Error("a page holds an account's id")
		}
	}

	// The current nickname is shown.
	bo.do("POST", "/account/nickname", "nickname", "Bee")
	wantNames(t, "Ada", ada, "Bee")

	// Removed: gone for both, and a new link makes them friends again.
	id := pal.FindStringSubmatch(ada.page("/friends"))[1]
	if status, _, h := ada.do("POST", "/friends/remove", "friend", id); status != 303 || h.Get("Location") != "/friends?done=removed" {
		t.Fatalf("removing: %d", status)
	}
	wantNames(t, "Ada", ada)
	wantNames(t, "Bee", bo)
	befriend(t, bo, ada)
	wantNames(t, "Ada", ada, "Bee")

	// Removed for good: no link works between them, either way.
	id = pal.FindStringSubmatch(ada.page("/friends"))[1]
	if status, _, _ := ada.do("POST", "/friends/remove", "friend", id, "again", "no"); status != 303 {
		t.Fatalf("removing: %d", status)
	}
	for _, c := range []struct{ from, to *visitor }{{ada, bo}, {bo, ada}} {
		status, body, _ := c.to.do("POST", "/friends/answer", "code", c.from.makeLink(), "yes", "yes")
		c.to.want("after don't ask again", status, body, 422, "friends.dead_link")
	}
}

func pairDay(by string) (d struct {
	Day time.Time
	By  string
}) {
	now := time.Now().In(london)
	y, m, day := now.Date()
	d.Day, d.By = time.Date(y, m, day, 0, 0, 0, 0, time.UTC), by
	return d
}

var london, _ = time.LoadLocation("Europe/London")

// Every link that doesn't work reads the same, with the same status.
func TestEveryDeadLinkReadsTheSame(t *testing.T) {
	v := open(t)
	ada, _ := v.player("192.0.2.1", "Ada")
	bo, boID := v.player("192.0.2.2", "Bo")
	cy, cyID := v.player("192.0.2.3", "Cy")
	mum, _ := v.player("192.0.2.4", "Mum")
	child, _, _ := v.kid(mum, "192.0.2.5", "newt", false)

	var seen []string
	dead := func(what string, who *visitor, code string) {
		t.Helper()
		for _, path := range []string{"/friends/open", "/friends/answer"} {
			status, body, _ := who.do("POST", path, "code", code, "yes", "yes")
			who.want(what, status, body, 422, "friends.dead_link")
			// The page is the reader's own list with the words on it: only the words and status matter.
			problem := regexp.MustCompile(`<p class="problem" role="alert">([^<]*)</p>`).FindStringSubmatch(body)
			if problem == nil {
				t.Fatalf("%s: no words", what)
			}
			seen = append(seen, problem[1])
		}
	}
	dead("a code nobody made", bo, "ABCDEFGH")
	dead("your own link", ada, ada.makeLink())

	used := ada.makeLink()
	bo.do("POST", "/friends/answer", "code", used, "yes", "yes")
	dead("a link somebody else said yes to", cy, used)
	// Saying yes twice is not a fault.
	if status, _, _ := bo.do("POST", "/friends/answer", "code", used, "yes", "yes"); status != 303 {
		t.Errorf("yes twice: %d", status)
	}
	request := linkField.FindStringSubmatch(ada.page("/friends"))[1]
	ada.do("POST", "/friends/decide", "link", request)
	dead("a link that was turned down", bo, used)
	wantNames(t, "Bo, turned down", bo)

	cancelled := ada.makeLink()
	links := linkField.FindAllStringSubmatch(ada.page("/friends"), -1)
	if status, _, _ := ada.do("POST", "/friends/link/cancel", "link", links[len(links)-1][1]); status != 303 {
		t.Fatalf("cancelling: %d", status)
	}
	dead("a cancelled link", bo, cancelled)

	old := ada.makeLink()
	now := v.friends.Now
	v.friends.Now = func() time.Time { return time.Now().Add(friends.LinkTTL + time.Minute) }
	dead("an ended link", bo, old)
	v.friends.Now = now

	refused := ada.makeLink()
	must(t, v.pals.Refuse(context.Background(), friends.Refusal{ID: ids.New(), Account: ada.id(), Refused: boID}))
	dead("somebody the owner refuses", bo, refused)
	must(t, v.pals.Refuse(context.Background(), friends.Refusal{ID: ids.New(), Account: cyID, Refused: ada.id()}))
	dead("somebody who refused the owner", cy, refused)

	shut := ada.makeLink()
	v.shut[ada.id()] = true
	dead("friends closed to the owner", bo, shut)
	delete(v.shut, ada.id())

	befriendable, _ := v.player("192.0.2.6", "Dee")
	status, body, _ := child.do("POST", "/friends/link")
	child.want("a child making a link", status, body, 422, "friends.family_only")
	// A child is told about themselves, whatever the code, even a good one.
	for _, code := range []string{befriendable.makeLink(), "ABCDEFGH"} {
		status, body, _ = child.do("POST", "/friends/open", "code", code)
		child.want("a child opening a link", status, body, 422, "friends.family_only")
	}
	// A link such a child somehow has reads as dead to whoever opens it.
	kit, kitID, _ := v.kid(mum, "192.0.2.7", "kit", true)
	stopped := kit.makeLink()
	mum.do("POST", "/family/friends", "child", kitID)
	dead("a link of a child whose parent has stopped friends", bo, stopped)

	for _, s := range seen {
		if s != seen[0] {
			t.Errorf("two dead links read differently: %q and %q", s, seen[0])
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Nobody can read, answer, remove or cancel anything of somebody else's.
func TestNobodyTouchesAnothersFriends(t *testing.T) {
	v := open(t)
	ada, _ := v.player("192.0.2.1", "Ada")
	bo, _ := v.player("192.0.2.2", "Bo")
	eve, _ := v.player("192.0.2.3", "Eve")
	befriend(t, ada, bo)
	friend := pal.FindStringSubmatch(ada.page("/friends"))[1]
	ada.makeLink()
	waiting := linkField.FindStringSubmatch(ada.page("/friends"))[1]
	code := ada.makeLink()
	eve.do("POST", "/friends/answer", "code", code, "yes", "yes")
	all := linkField.FindAllStringSubmatch(ada.page("/friends"), -1)
	asked := all[0][1] // requests come first on the page

	for _, id := range []string{friend, waiting, asked, ids.New().String(), "nonsense", ""} {
		for path, form := range map[string][]string{
			"/friends/remove":      {"friend", id, "again", "no"},
			"/friends/link/cancel": {"link", id},
			"/friends/decide":      {"link", id, "yes", "yes"},
			"/friends/hide":        {"member", id},
		} {
			status, body, _ := eve.do("POST", path, form...)
			eve.want("Eve posting "+id+" to "+path, status, body, 404, "friends.not_found")
		}
	}
	// Whoever said yes can't say it for the other side either.
	if p := eve.page("/friends"); strings.Contains(p, "Ada") {
		t.Errorf("Eve sees Ada before Ada says yes: %s", p)
	}
	wantNames(t, "Ada", ada, "Bo", "Eve") // Eve is a request, Bo a friend
	wantNames(t, "Bo", bo, "Ada")
	// A link nobody has answered can't be decided, even by its owner.
	status, body, _ := ada.do("POST", "/friends/decide", "link", waiting, "yes", "yes")
	ada.want("deciding nothing", status, body, 404, "friends.not_found")
}

func TestLimitsOnLinks(t *testing.T) {
	v := open(t)
	ada, _ := v.player("192.0.2.1", "Ada")
	for range 5 {
		ada.makeLink()
	}
	status, body, _ := ada.do("POST", "/friends/link")
	ada.want("a sixth link", status, body, 422, "friends.too_many_links")
	for range 30 {
		ada.do("POST", "/friends/open", "code", "ABCDEFGH")
	}
	// Even a good code is refused then: tries are counted before anything is looked up.
	bo, _ := v.player("192.0.2.2", "Bo")
	good := bo.makeLink()
	if status, _, _ := ada.do("POST", "/friends/open", "code", good); status != 429 {
		t.Errorf("the 31st try: %d", status)
	}
	if status, _, _ := ada.do("POST", "/friends/answer", "code", good, "yes", "yes"); status != 429 {
		t.Errorf("the 32nd try: %d", status)
	}
}

func TestTheMostFriends(t *testing.T) {
	v := open(t)
	ada, id := v.player("192.0.2.1", "Ada")
	bo, _ := v.player("192.0.2.2", "Bo")
	code := bo.makeLink()
	for range friends.Most {
		must(t, v.pals.Add(context.Background(), friends.Pair(id, ids.New(), friends.ByLink, time.Now())))
	}
	status, body, _ := ada.do("POST", "/friends/link")
	if status != 422 || !strings.Contains(html.UnescapeString(body), messages.ForError(friends.ErrMost)) {
		t.Errorf("making a link with 100 friends: %d %s", status, trim(body))
	}
	status, body, _ = ada.do("POST", "/friends/answer", "code", code, "yes", "yes")
	if status != 422 || !strings.Contains(html.UnescapeString(body), messages.ForError(friends.ErrMost)) {
		t.Errorf("saying yes with 100 friends: %d %s", status, trim(body))
	}
}

func TestFamilyAreOnTheList(t *testing.T) {
	v := open(t)
	mum, _ := v.player("192.0.2.1", "Mum")
	newt, _, _ := v.kid(mum, "192.0.2.2", "newt", false)
	toad, _, _ := v.kid(mum, "192.0.2.3", "toad", false)
	wantNames(t, "Mum", mum, "Newt", "Toad")
	wantNames(t, "Newt", newt, "Mum", "Toad")
	page := newt.page("/friends")
	if !strings.Contains(page, messages.Text("friends.family_only", nil)) || strings.Contains(page, `action="/friends/link"`) {
		t.Errorf("a child without agreement: %s", page)
	}
	if !strings.Contains(page, `href="/concern"`) {
		t.Error("no way to say something's wrong")
	}
	// A parent can't be hidden, and a parent hides nobody. A brother can.
	refs := memberRef.FindAllStringSubmatch(page, -1)
	if len(refs) != 1 {
		t.Fatalf("%d people can be hidden by a child, want the one brother", len(refs))
	}
	if strings.Contains(mum.page("/friends"), `name="member"`) {
		t.Error("a parent can hide their child")
	}
	status, body, _ := mum.do("POST", "/friends/hide", "member", refs[0][1])
	mum.want("somebody else's name for a brother", status, body, 404, "friends.not_found")
	if status, _, _ := newt.do("POST", "/friends/hide", "member", refs[0][1]); status != 303 {
		t.Fatalf("hiding: %d", status)
	}
	if page = newt.page("/friends"); !strings.Contains(page, messages.Text("members.friends.show", nil)) || !slices.Equal(names(page), []string{"Mum", "Toad"}) {
		t.Errorf("hidden: %s", page)
	}
	wantNames(t, "Toad, who isn't told", toad, "Mum", "Newt")
	if status, _, _ := newt.do("POST", "/friends/hide", "member", refs[0][1], "show", "yes"); status != 303 {
		t.Fatalf("showing: %d", status)
	}
	if page = newt.page("/friends"); strings.Contains(page, messages.Text("members.friends.show", nil)) {
		t.Errorf("still hidden: %s", page)
	}

	// A friend who becomes family is shown once, as family.
	dad, dadID := v.player("192.0.2.4", "Dad")
	befriend(t, mum, dad)
	wantNames(t, "Mum", mum, "Dad", "Newt", "Toad")
	_, body, _ = mum.do("POST", "/family/invite", "password", good)
	link := regexp.MustCompile(`/family/join\?link=([^<]+)<`).FindStringSubmatch(body)
	if link == nil {
		t.Fatal("no invitation")
	}
	if status, body, _ := dad.do("POST", "/family/join", "link", link[1], "declare", "yes"); status != 303 {
		t.Fatalf("joining the family: %d %s", status, trim(body))
	}
	wantNames(t, "Mum", mum, "Dad", "Newt", "Toad")
	if p := mum.page("/friends"); strings.Contains(p, `name="friend"`) {
		t.Errorf("family can be removed: %s", p)
	}
	// And leaving the family leaves the list (the old friendship shows again).
	if status, _, _ := dad.do("POST", "/family/leave"); status != 303 {
		t.Fatal("leaving")
	}
	if f, err := v.pals.Of(context.Background(), dadID); err != nil || len(f) != 1 {
		t.Errorf("%v %v", f, err)
	}
}

func TestAParentSeesAndRemoves(t *testing.T) {
	v := open(t)
	mum, _ := v.player("192.0.2.1", "Mum")
	newt, newtID, newtUUID := v.kid(mum, "192.0.2.2", "newt", true)
	ada, _ := v.player("192.0.2.3", "Ada")
	stranger, _ := v.player("192.0.2.4", "Stranger")
	stranger.addChild("frog")
	befriend(t, newt, ada)
	wantNames(t, "Newt", newt, "Ada", "Mum")
	wantNames(t, "Ada", ada, "Newt")

	page := mum.page("/family")
	friend := pal.FindStringSubmatch(page)
	if friend == nil || !slices.Equal(names(page), []string{"Ada"}) || !strings.Contains(page, time.Now().Format("2006")) {
		t.Fatalf("the parent's list: %s", page)
	}

	// The parent says no more friends: hidden from both, but not from the parent. And back.
	mum.do("POST", "/family/friends", "child", newtID)
	wantNames(t, "Newt, stopped", newt, "Mum")
	wantNames(t, "Ada, stopped", ada)
	if !slices.Equal(names(mum.page("/family")), []string{"Ada"}) {
		t.Error("the parent no longer sees the list")
	}
	mum.do("POST", "/family/friends", "child", newtID, "agree", "yes", "password", good)
	wantNames(t, "Newt, allowed again", newt, "Ada", "Mum")
	wantNames(t, "Ada, allowed again", ada, "Newt")

	// Nobody else removes it for the child: not another parent, by either child, nor with a wrong one.
	frog := childField.FindStringSubmatch(stranger.page("/family"))[1]
	for _, c := range [][]string{{newtID, friend[1]}, {frog, friend[1]}, {frog, ids.New().String()}} {
		status, _, _ := stranger.do("POST", "/family/friends/remove", "child", c[0], "friend", c[1])
		if status != 404 {
			t.Errorf("a stranger removing %v: %d", c, status)
		}
	}
	wantNames(t, "Newt", newt, "Ada", "Mum")

	status, _, h := mum.do("POST", "/family/friends/remove", "child", newtID, "friend", friend[1])
	if status != 303 || h.Get("Location") != "/family?done=friend_removed" {
		t.Fatalf("the parent removing: %d", status)
	}
	wantNames(t, "Newt", newt, "Mum")
	wantNames(t, "Ada", ada)
	if no, err := v.pals.Refuses(context.Background(), newtUUID, ada.id()); err != nil || !no {
		t.Errorf("removing by a parent didn't mean don't ask again: %v %v", no, err)
	}
	status, body, _ := ada.do("POST", "/friends/answer", "code", newt.makeLink(), "yes", "yes")
	ada.want("asking again", status, body, 422, "friends.dead_link")
}

func TestTheDownloadSaysWhenAndHowNotWho(t *testing.T) {
	v := open(t)
	mum, _ := v.player("192.0.2.1", "Mum")
	newt, newtID, newtUUID := v.kid(mum, "192.0.2.2", "newt", true)
	ada, _ := v.player("192.0.2.3", "Zebedee")
	befriend(t, newt, ada)
	must(t, v.pals.Add(context.Background(), friends.Pair(newtUUID, ids.New(), friends.ByGame, time.Now())))
	newt.makeLink()

	read := func(body, other string, otherID ids.UUID) (h struct {
		Friends *friends.Held `json:"friends"`
	}) {
		t.Helper()
		must(t, json.Unmarshal([]byte(body), &h))
		for _, secret := range []string{other, otherID.String()} {
			if strings.Contains(body, secret) {
				t.Errorf("the download says who: %s", body)
			}
		}
		return h
	}
	_, body, _ := mum.do("POST", "/family/download", "child", newtID)
	got := read(body, "Zebedee", ada.id()).Friends
	if got == nil || len(got.Friendships) != 2 || got.Friendships[0].How != "link" || got.Friendships[1].How != "game" || got.Friendships[0].Since == "" || len(got.Links) != 2 {
		t.Errorf("the child's: %+v", got)
	}
	_, body, _ = ada.do("GET", "/account/download")
	if mine := read(body, "Newt", newtUUID).Friends; mine == nil || len(mine.Friendships) != 1 || len(mine.Used) != 1 {
		t.Errorf("my own: %+v", mine)
	}
	_, body, _ = mum.do("GET", "/account/download")
	if read(body, "Zebedee", ada.id()).Friends != nil {
		t.Errorf("somebody with none: %s", body)
	}
}

// The switches against being asked to play. A child can't undo a grown-up's.
func TestTheSwitchesAgainstBeingAsked(t *testing.T) {
	v := open(t)
	mum, _ := v.player("192.0.2.1", "Mum")
	child, childID, uid := v.kid(mum, "192.0.2.2", "newt", true)
	paused := func(who ids.UUID) account.Paused {
		t.Helper()
		p, err := v.accounts.Paused(context.Background(), who)
		must(t, err)
		return p
	}
	words := func(id string) string { return messages.Text(id, nil) }
	has := func(who string, page string, ids ...string) {
		t.Helper()
		for _, id := range ids {
			if !strings.Contains(page, words(id)) {
				t.Errorf("%s isn't told %q", who, words(id))
			}
		}
	}

	post := func(c *visitor, path, to string, form ...string) {
		t.Helper()
		if status, body, h := c.do("POST", path, form...); status != 303 || h.Get("Location") != to {
			t.Fatalf("%s: %d %s", path, status, trim(body))
		}
	}
	has("Mum", mum.page("/friends"), "members.friends.asking.stop")
	post(mum, "/friends/pause", "/friends?done=paused", "paused", "yes")
	has("Mum", mum.page("/friends"), "members.friends.asking.off", "members.friends.asking.start")
	post(mum, "/friends/pause", "/friends?done=resumed")
	if p := paused(mum.id()); p.Any() {
		t.Errorf("Mum: %+v", p)
	}

	has("Mum", mum.page("/family"), "members.family.asking.on", "members.family.asking.stop")
	post(mum, "/family/friends/pause", "/family?done=friends", "child", childID, "paused", "yes")
	has("Mum", mum.page("/family"), "members.family.asking.off", "members.family.asking.start")
	page := child.page("/friends")
	has("the child", page, "members.friends.asking.grown_up")
	if strings.Contains(page, `action="/friends/pause"`) {
		t.Error("the child is offered a switch")
	}
	// Posting it anyway changes only their own.
	post(child, "/friends/pause", "/friends?done=resumed")
	status, body, _ := child.do("POST", "/family/friends/pause", "child", childID)
	child.want("a child at the family's switch", status, body, 404, "members.ask_parent.body")
	if p := paused(uid); !p.GrownUp {
		t.Errorf("the child undid it: %+v", p)
	}
	// Somebody else's child is not there.
	eve, _ := v.player("192.0.2.3", "Eve")
	status, body, _ = eve.do("POST", "/family/friends/pause", "child", childID)
	eve.want("a stranger", status, body, 404, "members.no_child.body")
	if p := paused(uid); !p.GrownUp {
		t.Errorf("a stranger undid it: %+v", p)
	}

	// Their download says so, and when they were asked and the answer, but never by whom.
	v.invited[uid] = []rooms.HeldInvitation{{AskedOn: "2027-01-02", Answer: "not_now"}}
	status, body, _ = mum.do("POST", "/family/download", "child", childID)
	for _, want := range []string{`"a_grown_up_asked_not_to_be_asked_to_play": true`, `"asked_to_play"`, `"asked_on": "2027-01-02"`, `"answer": "not_now"`} {
		if status != 200 || !strings.Contains(body, want) {
			t.Errorf("the download lacks %s: %s", want, body)
		}
	}
	post(mum, "/family/friends/pause", "/family?done=friends", "child", childID)
	if p := paused(uid); p.Any() {
		t.Errorf("turned back: %+v", p)
	}
}
