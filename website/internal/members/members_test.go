package members_test

import (
	"context"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/account/mem"
	"gameshed/internal/friends"
	pals "gameshed/internal/friends/mem"
	"gameshed/internal/google"
	"gameshed/internal/google/googletest"
	"gameshed/internal/ids"
	"gameshed/internal/limit"
	"gameshed/internal/mail"
	"gameshed/internal/members"
	"gameshed/internal/messages"
	"gameshed/internal/password"
	"gameshed/internal/rooms"
	"gameshed/internal/site"
	"gameshed/internal/votes"
	starred "gameshed/internal/votes/mem"
)

const (
	addr = "sam@example.com"
	good = "purple kettle on the third"
)

type post struct {
	links []string
	err   error
}

func (p *post) Send(_ context.Context, template, to string, _ ids.UUID, link string) error {
	if p.err != nil {
		return p.err
	}
	p.links = append(p.links, link)
	return nil
}

// visitor is a browser: it keeps cookies, and says where it is as browsers do.
type visitor struct {
	t       *testing.T
	h       http.Handler
	post    *post
	allowed *bool
	cookies map[string]string
	ip      string
	origin  string // Sec-Fetch-Site

	accounts   *account.Service
	store      *mem.Store
	google     *googletest.Fake
	configured *bool // whether the Google settings are set
	stars      *starred.Store
	pages      *members.Pages

	friends *friends.Friends
	pals    *pals.Store
	shut    map[ids.UUID]bool // whom feature.friends isn't open to; the zero id is visitors
	invited map[ids.UUID][]rooms.HeldInvitation
}

func open(t *testing.T) *visitor {
	p, allowed := &post{}, true
	store, fake, configured := mem.New(), googletest.New(t), true
	svc := account.New(store, p)
	svc.Hash = password.HashForTests
	svc.Check = func(_ context.Context, pass string, _ ...string) error {
		if len(pass) < password.MinLength {
			return password.ErrTooShort.With("min", strconv.Itoa(password.MinLength))
		}
		return nil
	}
	stars := &starred.Store{Games: map[string]*time.Time{"golf": nil, "moth": nil}, Now: time.Now}
	limits := &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: time.Now}
	shut, friendStore := map[ids.UUID]bool{}, pals.New()
	invited := map[ids.UUID][]rooms.HeldInvitation{}
	befriending := &friends.Friends{Store: friendStore, People: svc, Limits: limits, Key: []byte("k"), Now: time.Now,
		Open: func(_ context.Context, who ids.UUID) (bool, error) { return !shut[who], nil }}
	m := members.New(members.Pages{Invited: func(_ context.Context, id ids.UUID) ([]rooms.HeldInvitation, error) { return invited[id], nil }, Friends: befriending, Stars: &votes.Service{Store: stars, Now: time.Now}, Accounts: svc, Limits: &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: time.Now}, Secure: true, BehindProxy: true,
		Address: func(context.Context) (string, error) { return "https://gameshed.fun", nil },
		Google:  fake.Provider(), Key: []byte("a key of exactly thirty-two byte"),
		GoogleConfig: func(context.Context) (google.Config, bool) {
			return google.Config{ClientID: googletest.ClientID, ClientSecret: googletest.ClientSecret}, configured
		}})
	h := site.New(site.Options{Games: fstest.MapFS{}, Home: "{{if .Members}}members{{end}}", Privacy: []byte("nothing"), Members: []site.Pages{m},
		Collecting: func(context.Context) bool { return allowed }})
	return &visitor{t: t, h: h, post: p, allowed: &allowed, cookies: map[string]string{}, ip: "192.0.2.1", origin: "same-origin",
		accounts: svc, store: store, google: fake, configured: &configured, stars: stars, pages: m,
		friends: befriending, pals: friendStore, shut: shut, invited: invited}
}

// other is somebody else on the same site.
func (v *visitor) other(ip string) *visitor {
	o := *v
	o.cookies, o.ip = map[string]string{}, ip
	return &o
}

func (v *visitor) do(method, path string, form ...string) (int, string, http.Header) {
	v.t.Helper()
	q := url.Values{}
	for i := 0; i+1 < len(form); i += 2 {
		q.Set(form[i], form[i+1])
	}
	r := httptest.NewRequest(method, "https://gameshed.fun"+path, strings.NewReader(q.Encode()))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Header.Set("Sec-Fetch-Site", v.origin)
	r.Header.Set("X-Real-Ip", v.ip)
	for k, c := range v.cookies {
		r.AddCookie(&http.Cookie{Name: k, Value: c})
	}
	w := httptest.NewRecorder()
	v.h.ServeHTTP(w, r)
	for _, c := range w.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(v.cookies, c.Name)
		} else {
			v.cookies[c.Name] = c.Value
		}
	}
	body, _ := io.ReadAll(w.Result().Body)
	return w.Code, string(body), w.Result().Header
}

func (v *visitor) want(what string, code int, body string, wantCode int, words string) {
	v.t.Helper()
	if code != wantCode || !strings.Contains(html.UnescapeString(body), messages.Text(words, nil)) {
		v.t.Errorf("%s: %d, want %d with the words of %s\n%s", what, code, wantCode, words, trim(body))
	}
}

func trim(s string) string {
	if i := strings.Index(s, "<main>"); i >= 0 {
		s = s[i:]
	}
	return s[:min(len(s), 400)]
}

func (v *visitor) join(form ...string) (int, string) {
	v.t.Helper()
	all := map[string]string{"age": "over", "email": addr, "nickname": "Sam", "password": good}
	for i := 0; i+1 < len(form); i += 2 {
		all[form[i]] = form[i+1]
	}
	var f []string
	for k, x := range all {
		f = append(f, k, x)
	}
	code, body, _ := v.do("POST", "/join", f...)
	return code, body
}

func (v *visitor) joined() {
	v.t.Helper()
	code, body := v.join()
	v.want("joining", code, body, 200, "members.check_email.title")
	link := v.post.links[len(v.post.links)-1]
	code, body, _ = v.do("GET", link)
	v.want("opening the link", code, body, 200, "members.confirm.go")
	_, secret, _ := strings.Cut(link, "link=")
	code, _, h := v.do("POST", "/confirm", "link", secret, "password", good)
	if code != 303 || h.Get("Location") != "/account?done=confirm" {
		v.t.Fatalf("confirming: %d to %q", code, h.Get("Location"))
	}
}

var routes = []string{"/join", "/confirm", "/sign-in", "/forgot", "/reset", "/sign-out", "/account", "/account/download", "/family", "/family/add",
	"/family/nickname", "/family/passphrase", "/family/sign-out", "/family/friends", "/family/delete", "/family/download", "/family/invite",
	"/family/remove", "/family/leave", "/family/join", "/family/handover", "/family/handover/cancel", "/family/remove-grown", "/handover",
	"/account/nickname", "/account/password", "/account/sign-out-everywhere", "/account/delete",
	"/google", "/google/callback", "/google/finish", "/google/link", "/google/join", "/account/google/disconnect", "/account/password/add"}

// The most important test here: with collecting off there is nowhere to type anything.
func TestNoneOfItExistsWhenCollectingIsOff(t *testing.T) {
	v := open(t)
	v.joined()
	*v.allowed = false
	for _, path := range routes {
		if code, _, _ := v.do("GET", path); code != 404 {
			t.Errorf("GET %s = %d", path, code)
		}
		code, _, h := v.do("POST", path, "email", addr, "password", good, "age", "over", "nickname", "Sam")
		if code != 405 || h.Get("Set-Cookie") != "" {
			t.Errorf("POST %s = %d, cookie %q", path, code, h.Get("Set-Cookie"))
		}
	}
	if _, body, _ := v.do("GET", "/"); strings.Contains(body, "members") {
		t.Error("the shed still offers accounts")
	}
	if _, body, _ := v.do("GET", "/privacy"); body != "nothing" {
		t.Errorf("privacy = %q", body)
	}
}

func TestJoiningAndAccount(t *testing.T) {
	v := open(t)
	if _, body, _ := v.do("GET", "/"); !strings.Contains(body, "members") {
		t.Error("the shed doesn't offer accounts")
	}
	v.joined()
	code, body, h := v.do("GET", "/account?done=confirm")
	v.want("the account page", code, body, 200, "members.done.confirm")
	if !strings.Contains(body, `value="Sam"`) {
		t.Error("no nickname on the account page")
	}
	c := h.Get("Set-Cookie")
	for _, part := range []string{"__Host-session=", "Path=/", "HttpOnly", "Secure", "SameSite=Lax", "Max-Age=7776000"} {
		if !strings.Contains(c, part) {
			t.Errorf("cookie %q lacks %s", c, part)
		}
	}
	if strings.Contains(c, "Domain") {
		t.Errorf("the cookie would go to other addresses under gameshed.fun: %q", c)
	}
	for k, want := range map[string]string{"Cache-Control": "no-store", "Referrer-Policy": "no-referrer"} {
		if h.Get(k) != want {
			t.Errorf("%s = %q", k, h.Get(k))
		}
	}
	if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("policy = %q", csp)
	}

	if code, _, h = v.do("POST", "/account/nickname", "nickname", "Night Bat"); code != 303 {
		t.Errorf("a new nickname: %d", code)
	}
	code, body, _ = v.do("POST", "/account/nickname", "nickname", "admin")
	v.want("a blocked nickname", code, body, 422, "nickname.blocked")
	if _, body, _ = v.do("GET", "/account"); !strings.Contains(body, `value="Night Bat"`) {
		t.Error("the nickname wasn't saved")
	}

	code, body, _ = v.do("POST", "/account/password", "current", "wrong wrong wrong", "password", good+"!")
	v.want("the wrong current password", code, body, 422, "members.account.wrong")
	if code, _, _ = v.do("POST", "/account/password", "current", good, "password", good+"!"); code != 303 {
		t.Errorf("a new password: %d", code)
	}
	if code, _, _ = v.do("GET", "/account"); code != 200 {
		t.Errorf("changing the password signed this browser out: %d", code)
	}

	if code, _, h = v.do("POST", "/sign-out"); code != 303 || len(v.cookies) != 0 {
		t.Errorf("signing out: %d, cookies %v", code, v.cookies)
	}
	if code, _, h = v.do("GET", "/account"); code != 303 || h.Get("Location") != "/sign-in" {
		t.Errorf("the account page when signed out: %d to %q", code, h.Get("Location"))
	}
	if code, _, _ = v.do("POST", "/sign-in", "who", addr, "password", good+"!"); code != 303 || len(v.cookies) != 1 {
		t.Errorf("signing in: %d, cookies %v", code, v.cookies)
	}

	code, body, _ = v.do("POST", "/account/delete", "password", "wrong wrong wrong")
	v.want("deleting with the wrong password", code, body, 422, "members.account.wrong")
	code, body, _ = v.do("POST", "/account/delete", "password", good+"!")
	v.want("deleting", code, body, 200, "members.deleted.title")
	code, body, _ = v.do("POST", "/sign-in", "who", addr, "password", good+"!")
	v.want("signing in afterwards", code, body, 422, "account.wrong")
}

func TestUnderThirteenKeepsNothing(t *testing.T) {
	v := open(t)
	code, body := v.join("age", "under")
	v.want("under 13", code, body, 200, "members.under.title")
	code, body = v.join("age", "")
	v.want("no answer", code, body, 422, "members.join.age_missing")
	if len(v.post.links) != 0 || strings.Contains(body, good) {
		t.Errorf("sent %v, or showed the password again", v.post.links)
	}
	code, body, _ = v.do("POST", "/sign-in", "who", addr, "password", good)
	v.want("no account was made", code, body, 422, "account.wrong")
}

// Whoever asks, the page is the same whether or not an address has an account.
func TestPagesNeverSayWhoHasAnAccount(t *testing.T) {
	v := open(t)
	v.joined()
	s := v.other("198.51.100.7")
	same := func(what string, a, b string) {
		t.Helper()
		if strings.ReplaceAll(a, addr, "X") != strings.ReplaceAll(b, "nobody@example.com", "X") {
			t.Errorf("%s differs:\n%s\n---\n%s", what, trim(a), trim(b))
		}
	}
	_, a := s.join("password", "a different long password")
	_, b := s.join("email", "nobody@example.com", "password", "a different long password")
	same("joining", a, b)
	n := open(t) // nobody has joined here
	n.joined()
	_, a, _ = n.do("POST", "/forgot", "email", addr)
	sent := len(n.post.links)
	_, b, _ = n.do("POST", "/forgot", "email", "nobody@example.com")
	same("a forgotten password", a, b)
	if len(n.post.links) != sent {
		t.Error("emailed somebody without an account")
	}
	n.post.err = errors.New("postmark is down")
	_, b, _ = n.do("POST", "/forgot", "email", addr)
	same("a forgotten password when email is down", b, a)
	_, a, _ = n.do("POST", "/sign-in", "who", addr, "password", "a different long password")
	_, b, _ = n.do("POST", "/sign-in", "who", "nobody@example.com", "password", "a different long password")
	same("signing in", a, b)
}

func TestFormsFromOtherSitesAreIgnored(t *testing.T) {
	v := open(t)
	v.joined()
	for _, origin := range []string{"cross-site", "same-site"} {
		v.origin = origin
		for _, path := range routes {
			code, body, _ := v.do("POST", path, "password", good, "email", addr)
			v.want(origin+" POST "+path, code, body, 403, "members.elsewhere.title")
		}
	}
	v.origin = "same-origin"
	if code, _, _ := v.do("GET", "/account"); code != 200 {
		t.Errorf("the account didn't survive: %d", code)
	}
	v.origin = "cross-site" // following a link in an email is not a form
	if code, _, _ := v.do("GET", "/sign-in"); code != 200 {
		t.Errorf("a link from elsewhere: %d", code)
	}
}

func TestLimits(t *testing.T) {
	v := open(t)
	v.joined()
	guess := v.other("198.51.100.7")
	tooMany := regexp.MustCompile(`Too many tries`)
	for i := range 10 {
		if code, _, _ := guess.do("POST", "/sign-in", "who", addr, "password", "guess guess guess"); code != 422 {
			t.Fatalf("guess %d: %d", i+1, code)
		}
	}
	code, body, _ := guess.do("POST", "/sign-in", "who", addr, "password", good)
	if code != 429 || !tooMany.MatchString(body) {
		t.Errorf("the eleventh guess: %d %s", code, trim(body))
	}
	// The owner, elsewhere, isn't locked out by somebody else's guessing.
	if code, _, _ := v.do("POST", "/sign-in", "who", addr, "password", good); code != 303 {
		t.Errorf("the owner signing in: %d", code)
	}
	// Nobody's inbox can be filled.
	crowd := 0
	for i := range 10 {
		o := v.other("203.0.113." + string(rune('0'+i)))
		if code, _, _ := o.do("POST", "/forgot", "email", addr); code == 200 {
			crowd++
		}
	}
	if crowd != 3 { // joining was the first of the four
		t.Errorf("%d emails to one address in an hour", crowd)
	}
}

func TestLinksThatDoNotWork(t *testing.T) {
	v := open(t)
	for _, path := range []string{"/confirm", "/confirm?link=nonsense", "/reset?link="} {
		code, body, _ := v.do("GET", path)
		v.want(path, code, body, 404, "members.dead_link.title")
	}
	code, body, _ := v.do("POST", "/reset", "link", "nonsense", "password", good)
	v.want("posting a dead link", code, body, 404, "members.dead_link.title")
}

func TestResettingFromThePages(t *testing.T) {
	v := open(t)
	v.joined()
	v.do("POST", "/forgot", "email", addr)
	link := v.post.links[len(v.post.links)-1]
	o := v.other("198.51.100.9")
	code, body, _ := o.do("GET", link)
	o.want("opening it", code, body, 200, "members.reset.go")
	_, secret, _ := strings.Cut(link, "link=")
	code, body, _ = o.do("POST", "/reset", "link", secret, "password", "short")
	if code != 422 || !strings.Contains(body, "at least 8") || !strings.Contains(body, secret) {
		t.Errorf("a short password: %d %s", code, trim(body))
	}
	if code, _, _ = o.do("POST", "/reset", "link", secret, "password", "seven quiet geese in a row"); code != 303 {
		t.Errorf("resetting: %d", code)
	}
	if code, _, _ = v.do("GET", "/account"); code != 303 {
		t.Errorf("the old browser is still signed in: %d", code)
	}
}

func TestEmailBeingDownIsSaid(t *testing.T) {
	v := open(t)
	v.post.err = mail.ErrNotSent
	code, body := v.join()
	if code != 503 || strings.Contains(body, good) {
		t.Errorf("joining: %d %s", code, trim(body))
	}
}

func TestTypedTextIsEscaped(t *testing.T) {
	v := open(t)
	_, body := v.join("nickname", `"><script>alert(1)</script>`)
	if strings.Contains(body, "<script>") {
		t.Error("a nickname got into the page as markup")
	}
}

// Every message a page asks for has words.
func TestPagesHaveAllTheirWords(t *testing.T) {
	files, _ := filepath.Glob("pages/*.html")
	src, _ := filepath.Glob("*.go")
	id := regexp.MustCompile(`\{\{t "([^"]+)"\}\}`)
	n := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range id.FindAllStringSubmatch(string(b), -1) {
			if n++; !messages.Has(m[1]) {
				t.Errorf("%s: no words for %s", f, m[1])
			}
		}
		if page := strings.TrimSuffix(filepath.Base(f), ".html"); page != "layout" && page != "note" && page != "once" && !messages.Has("members."+page+".title") {
			t.Errorf("no title for %s", page)
		}
	}
	if n < 40 || len(src) == 0 {
		t.Errorf("only found %d messages", n)
	}
	for _, note := range []string{"elsewhere", "under", "check_email", "dead_link", "unconfirmed", "deleted", "ask_parent", "no_child", "dead_invitation",
		"invitation_signed_out", "passphrase", "invited", "google_failed", "google_cancelled", "not_here"} {
		if !messages.Has("members."+note+".title") || !messages.Has("members."+note+".body") {
			t.Errorf("no words for %s", note)
		}
	}
}

func TestChangingNamesIsLimited(t *testing.T) {
	v := open(t)
	v.joined()
	for _, bad := range []string{"admin", "07700 sam"} {
		v.do("POST", "/account/nickname", "nickname", bad) // these don't count
	}
	for _, n := range []string{"One", "Two", "Three"} {
		if code, _, _ := v.do("POST", "/account/nickname", "nickname", n); code != 303 {
			t.Errorf("%s: %d", n, code)
		}
	}
	if code, _, _ := v.do("POST", "/account/nickname", "nickname", "Four"); code != 429 {
		t.Errorf("a fourth name in a day: %d", code)
	}
}

func TestANameAnAdministratorResetStaysReset(t *testing.T) {
	v := open(t)
	v.joined()
	a, err := v.accounts.Named(t.Context(), addr)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.accounts.ResetNickname(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	code, body, _ := v.do("POST", "/account/nickname", "nickname", "Sam")
	v.want("changing it back", code, body, 422, "account.nickname_locked")
	if err := v.accounts.AllowNickname(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := v.do("POST", "/account/nickname", "nickname", "Sam"); code != 303 {
		t.Errorf("once allowed: %d", code)
	}
}
