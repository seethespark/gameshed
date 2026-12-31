package members_test

import (
	"bytes"
	"encoding/base64"
	"html"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/messages"
)

const flowCookie = "__Host-google"

// leave goes to Google and comes back to the point where Google returns the browser.
func (v *visitor) leave(start, subject, email string) (back string) {
	v.t.Helper()
	code, body, h := v.do("GET", start)
	if code != 303 || !strings.HasPrefix(h.Get("Location"), v.google.URL+"/auth?") {
		v.t.Fatalf("GET %s = %d to %q\n%s", start, code, h.Get("Location"), trim(body))
	}
	authCode, state := v.google.Approve(v.t, h.Get("Location"), subject, email)
	return "/google/callback?" + url.Values{"code": {authCode}, "state": {state}}.Encode()
}

// comeBack follows the return, as Google's redirect would, and then any move to the finishing page.
func (v *visitor) comeBack(back string) (int, string, string) {
	v.t.Helper()
	v.origin = "cross-site"
	code, body, h := v.do("GET", back)
	v.origin = "same-origin"
	to := h.Get("Location")
	if to == "/google/finish" {
		code, body, _ = v.do("GET", to)
	}
	return code, body, to
}

func (v *visitor) withGoogle(start, subject, email string) (int, string, string) {
	v.t.Helper()
	return v.comeBack(v.leave(start, subject, email))
}

func (v *visitor) flowGone(what string) {
	v.t.Helper()
	if v.cookies[flowCookie] != "" {
		v.t.Errorf("%s: the Google cookie is still there", what)
	}
}

// googler joins with Google, and has no password.
func (v *visitor) googler(ip, subject, email string) *visitor {
	v.t.Helper()
	o := v.other(ip)
	o.withGoogle("/google", subject, email)
	code, body, h := o.do("POST", "/google/join", "age", "over", "nickname", "Vole")
	if code != 303 || h.Get("Location") != "/account?done=joined" {
		v.t.Fatalf("joining with Google: %d %q %s", code, h.Get("Location"), trim(body))
	}
	return o
}

// later moves the clock on.
func (v *visitor) later(d time.Duration) {
	then := v.accounts.Now
	v.accounts.Now = func() time.Time { return then().Add(d) }
}

func TestGoogleIsNotThereUntilBothSettingsAre(t *testing.T) {
	v := open(t)
	_, body, _ := v.do("GET", "/sign-in")
	if !strings.Contains(body, `href="/google"`) {
		t.Error("no Google link when it is set up")
	}
	*v.configured = false
	for _, path := range []string{"/sign-in", "/join"} {
		if _, body, _ := v.do("GET", path); strings.Contains(body, "/google") {
			t.Errorf("%s offers Google", path)
		}
	}
	for _, path := range []string{"/google", "/google/callback", "/google/finish"} {
		if code, _, h := v.do("GET", path); code != 404 || h.Get("Set-Cookie") != "" {
			t.Errorf("GET %s = %d", path, code)
		}
	}
	v.joined()
	for _, path := range []string{"/google/link", "/google/join", "/account/google/disconnect", "/account/password/add"} {
		if code, _, _ := v.do("POST", path, "password", good, "age", "over", "nickname", "Sam"); code != 404 {
			t.Errorf("POST %s = %d", path, code)
		}
	}
	if _, body, _ := v.do("GET", "/account"); strings.Contains(body, "Google") {
		t.Error("the account page mentions Google")
	}
}

func TestTheGoogleCookie(t *testing.T) {
	v := open(t)
	_, _, h := v.do("GET", "/google")
	c := h.Get("Set-Cookie")
	for _, part := range []string{flowCookie + "=", "Path=/", "HttpOnly", "Secure", "SameSite=Lax", "Max-Age=600"} {
		if !strings.Contains(c, part) {
			t.Errorf("cookie %q lacks %s", c, part)
		}
	}
	if strings.Contains(c, "Domain") {
		t.Errorf("cookie %q names a domain", c)
	}
	to, err := url.Parse(h.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if got := to.Query().Get("redirect_uri"); got != "https://gameshed.fun/google/callback" {
		t.Errorf("redirect_uri = %q", got)
	}
	// Encrypted: nothing in it can be read, the verifier above all.
	raw, err := base64.RawURLEncoding.DecodeString(v.cookies[flowCookie])
	if err != nil || bytes.Contains(raw, []byte(to.Query().Get("state"))) || bytes.Contains(raw, []byte("erifier")) {
		t.Errorf("the cookie can be read: %q %v", raw, err)
	}
	// The policy that lets forms only post here is unchanged: the way out is a link.
	_, _, h = v.do("GET", "/sign-in")
	if !strings.Contains(h.Get("Content-Security-Policy"), "form-action 'self';") {
		t.Errorf("policy = %q", h.Get("Content-Security-Policy"))
	}
}

func TestJoiningWithGoogleFromThePages(t *testing.T) {
	v := open(t)
	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })

	code, body, to := v.withGoogle("/google", "s1", "new@example.com")
	if to != "/google/finish" {
		t.Fatalf("to %q", to)
	}
	v.want("somebody new", code, body, 200, "members.google-join.title")
	if strings.Contains(body, "Zebedee") {
		t.Error("the page uses the name Google sent")
	}
	if len(v.cookies) != 1 {
		t.Errorf("cookies before saying who they are: %v", v.cookies)
	}
	code, body, _ = v.do("POST", "/google/join", "nickname", "Vole")
	v.want("no age", code, body, 422, "members.join.age_missing")
	code, body, _ = v.do("POST", "/google/join", "age", "over", "nickname", "admin")
	v.want("a blocked nickname", code, body, 422, "nickname.blocked")
	code, body, h := v.do("POST", "/google/join", "age", "over", "nickname", "Vole")
	if code != 303 || h.Get("Location") != "/account?done=joined" {
		t.Fatalf("joining: %d %s", code, trim(body))
	}
	v.flowGone("after joining")
	code, body, _ = v.do("GET", "/account?done=joined")
	v.want("the account page", code, body, 200, "members.done.joined")
	v.want("the account page", code, body, 200, "members.account.password.add")
	if strings.Contains(body, `action="/account/password"`) || strings.Contains(body, `action="/account/google/disconnect"`) {
		t.Error("offered to change a password there isn't, or to remove the only way in")
	}
	_, held, _ := v.do("GET", "/account/download")
	for _, s := range []string{body, held, log.String()} {
		if strings.Contains(s, "Zebedee") || strings.Contains(s, "zebedee") {
			t.Error("Google's name or picture was kept or logged")
		}
	}
	if !strings.Contains(held, `"google_identifier": "s1"`) {
		t.Errorf("the download: %s", held)
	}

	v.do("POST", "/sign-out")
	code, _, to = v.withGoogle("/google", "s1", "new@example.com")
	if code != 303 || to != "/" {
		t.Errorf("signing in again: %d to %q", code, to)
	}
	v.flowGone("after signing in")
}

func TestUnderThirteenWithGoogleKeepsNothing(t *testing.T) {
	v := open(t)
	v.withGoogle("/google", "s1", "kid@example.com")
	code, body, _ := v.do("POST", "/google/join", "age", "under", "nickname", "Vole")
	v.want("under 13", code, body, 200, "members.under.title")
	if len(v.cookies) != 0 {
		t.Errorf("cookies left: %v", v.cookies)
	}
	if n := len(v.store.Events()); n != 0 {
		t.Errorf("%d events recorded about them", n)
	}
	if _, err := v.store.MethodByGoogle(t.Context(), "s1"); err != account.ErrNotFound {
		t.Error("an account was kept")
	}
	code, body, _ = v.do("POST", "/google/join", "age", "over", "nickname", "Vole")
	v.want("going back and changing the answer", code, body, 400, "members.google_failed.title")
}

func TestJoiningGoogleToAPasswordAccount(t *testing.T) {
	v := open(t)
	v.joined()
	g := v.other("198.51.100.7")
	code, body, _ := g.withGoogle("/google", "s1", addr)
	g.want("an address with a password", code, body, 200, "members.google-link.title")
	if _, ok := g.cookies["__Host-session"]; ok {
		t.Fatal("signed in without the password")
	}
	code, body, _ = g.do("POST", "/google/link", "password", "not the password at all")
	g.want("the wrong password", code, body, 422, "members.account.wrong")
	code, _, h := g.do("POST", "/google/link", "password", good)
	if code != 303 || h.Get("Location") != "/account?done=google" {
		t.Fatalf("linking: %d to %q", code, h.Get("Location"))
	}
	g.flowGone("after linking")
	code, body, _ = g.do("GET", "/account?done=google")
	g.want("the account page", code, body, 200, "members.done.google")

	g.do("POST", "/sign-out")
	if code, _, to := g.withGoogle("/google", "s1", addr); code != 303 || to != "/" {
		t.Errorf("Google next time: %d %q", code, to)
	}
}

func TestGuessingAPasswordThroughGoogleIsLimited(t *testing.T) {
	v := open(t)
	v.joined()
	g := v.other("198.51.100.7")
	g.withGoogle("/google", "s1", addr)
	for range 10 {
		g.do("POST", "/google/link", "password", "guess guess guess")
	}
	if code, _, _ := g.do("POST", "/google/link", "password", good); code != 429 {
		t.Errorf("the eleventh guess: %d", code)
	}
	// The same counts as signing in.
	if code, _, _ := g.do("POST", "/sign-in", "who", addr, "password", good); code != 429 {
		t.Errorf("signing in after guessing through Google: %d", code)
	}
}

func TestConnectingAndDisconnecting(t *testing.T) {
	v := open(t)
	v.joined()
	code, body, _ := v.do("GET", "/account")
	v.want("the account page", code, body, 200, "members.account.google.connect")
	// Connecting asks for the password, or a child at this computer could add their own.
	code, body, _ = v.withGoogle("/google?for=connect", "s1", "other@example.com")
	v.want("connecting", code, body, 200, "members.google-link.title")
	if _, err := v.store.MethodByGoogle(t.Context(), "s1"); err != account.ErrNotFound {
		t.Fatal("connected before the password")
	}
	code, _, _ = v.do("POST", "/google/link", "password", good)
	if code != 303 {
		t.Fatalf("connecting: %d", code)
	}
	code, body, _ = v.do("POST", "/account/google/disconnect", "password", "wrong wrong wrong")
	v.want("disconnecting with the wrong password", code, body, 422, "members.account.wrong")
	code, _, h := v.do("POST", "/account/google/disconnect", "password", good)
	if code != 303 || h.Get("Location") != "/account?done=disconnected" {
		t.Fatalf("disconnecting: %d %q", code, h.Get("Location"))
	}
	if code, _, _ := v.do("GET", "/account"); code != 200 {
		t.Errorf("disconnecting signed this browser out: %d", code)
	}
}

// Someone else signs in on this browser between leaving for Google and typing the password.
func TestConnectingStaysWithWhoeverStarted(t *testing.T) {
	v := open(t)
	sam := v.adult("192.0.2.1", addr)
	pat := v.adult("192.0.2.2", "pat@example.com")
	sam.withGoogle("/google?for=connect", "s1", "g@example.com")
	sam.cookies["__Host-session"] = pat.cookies["__Host-session"]
	code, body, _ := sam.do("POST", "/google/link", "password", good)
	sam.want("another account now", code, body, 400, "members.google_failed.title")
	if _, err := v.store.MethodByGoogle(t.Context(), "s1"); err != account.ErrNotFound {
		t.Error("connected to somebody")
	}
}

func TestAPlantedAccountFromThePages(t *testing.T) {
	v := open(t)
	stranger := v.other("203.0.113.9")
	stranger.join("password", "a stranger's long password")
	link := stranger.post.links[len(stranger.post.links)-1]

	sam := v.other("192.0.2.1")
	code, body, _ := sam.withGoogle("/google", "s1", addr)
	sam.want("arriving with Google", code, body, 200, "members.google-join.title")
	if code, _, _ = sam.do("POST", "/google/join", "age", "over", "nickname", "Sam"); code != 303 {
		t.Fatalf("joining: %d", code)
	}
	code, body, _ = stranger.do("POST", "/sign-in", "who", addr, "password", "a stranger's long password")
	stranger.want("the stranger afterwards", code, body, 422, "account.wrong")
	code, body, _ = stranger.do("GET", link)
	stranger.want("the stranger's link", code, body, 404, "members.dead_link.title")
}

func TestAnAccountWithNoPasswordChecksWithGoogle(t *testing.T) {
	v := open(t)
	sam := v.googler("192.0.2.1", "s1", addr)
	sam.later(account.GoogleFresh)
	_, body, _ := sam.do("GET", "/account")
	if !strings.Contains(body, `href="/google?for=confirm"`) || strings.Contains(body, `action="/account/delete"`) {
		t.Errorf("no way to check again, or a form that would be refused: %s", trim(body))
	}
	code, body, _ := sam.do("POST", "/account/delete")
	sam.want("deleting later", code, body, 422, "account.check_google")
	code, body, _ = sam.do("POST", "/account/password/add", "password", good)
	sam.want("adding a password later", code, body, 422, "account.check_google")

	code, body, _ = sam.withGoogle("/google?for=confirm", "somebody-else", addr)
	sam.want("checking with another Google account", code, body, 422, "account.other_google")
	sam.flowGone("another Google account")

	old := sam.cookies["__Host-session"]
	if code, _, to := sam.withGoogle("/google?for=confirm", "s1", addr); code != 303 || to != "/account?done=checked" {
		t.Fatalf("checking: %d %q", code, to)
	}
	if sam.cookies["__Host-session"] == old {
		t.Error("the same session")
	}
	code, body, _ = sam.do("POST", "/account/delete")
	sam.want("deleting, checked", code, body, 200, "members.deleted.title")
}

func TestAFamilyAsksForAPasswordFirst(t *testing.T) {
	v := open(t)
	mum := v.googler("192.0.2.1", "s1", addr)
	code, body, _ := mum.do("GET", "/family") // just signed in, which is not enough
	mum.want("the family page", code, body, 200, "members.family.needs_password")
	for _, form := range []string{"/family/add", "/family/invite", "/google?for=confirm"} {
		if strings.Contains(body, form) {
			t.Errorf("the family page offers %s", form)
		}
	}
	if !strings.Contains(body, `href="/account?add=password"`) {
		t.Error("no way to add one")
	}
	_, body, _ = mum.do("GET", "/account?add=password")
	if !regexp.MustCompile(`<details open>\s*<summary>Add a password`).MatchString(body) {
		t.Error("the add-password form isn't open")
	}
	for _, path := range []string{"/family/add", "/family/invite"} {
		code, body, _ = mum.do("POST", path, "nickname", "Newt", "username", "newt", "declare", "yes")
		mum.want(path, code, body, 422, "account.needs_password")
	}
	if code, _, _ := mum.do("POST", "/account/password/add", "password", good); code != 303 {
		t.Fatalf("adding a password: %d", code)
	}
	mum.addChild("newt")
}

// An adult with only Google who looks after children, having joined somebody's family.
func TestAGoogleAdultInAFamily(t *testing.T) {
	v := open(t)
	mum := v.adult("192.0.2.1", addr)
	_, child := mum.addChild("newt")
	_, body, _ := mum.do("POST", "/family/invite", "password", good)
	link := secretLink.FindStringSubmatch(body)[2]
	dad := v.googler("192.0.2.2", "s2", "dad@example.com")
	if code, _, _ := dad.do("POST", "/family/join", "link", link, "declare", "yes"); code != 303 {
		t.Fatalf("joining the family: %d", code)
	}
	_, body, _ = dad.do("GET", "/family")
	for _, form := range []string{"/family/add", "/family/friends", "/family/delete"} {
		if strings.Contains(body, `action="`+form+`"`) {
			t.Errorf("offered %s", form)
		}
	}
	for path, form := range map[string][]string{"/family/friends": {"child", child, "agree", "yes"}, "/family/delete": {"child", child}} {
		code, body, _ := dad.do("POST", path, form...)
		dad.want(path, code, body, 422, "account.needs_password")
	}
	mum.do("POST", "/account/delete", "password", good)
	_, body, _ = dad.do("GET", "/account")
	if strings.Contains(body, `action="/account/delete"`) || !strings.Contains(html.UnescapeString(body), messages.Text("members.account.delete.needs_password", nil)) {
		t.Error("offered to delete the children's only adult without a password")
	}
	code, body, _ := dad.do("POST", "/account/delete")
	dad.want("deleting", code, body, 422, "account.needs_password")
}

func TestAddingAPasswordFromThePages(t *testing.T) {
	v := open(t)
	g := v.googler("192.0.2.1", "s1", addr)
	code, _, h := g.do("POST", "/account/password/add", "password", good)
	if code != 303 || h.Get("Location") != "/account?done=password_added" {
		t.Fatalf("adding: %d %q", code, h.Get("Location"))
	}
	_, body, _ := g.do("GET", "/account")
	if !strings.Contains(body, `action="/account/password"`) || !strings.Contains(body, `action="/account/google/disconnect"`) {
		t.Error("no way to change the password, or to disconnect Google")
	}
	if code, _, _ := v.other("198.51.100.3").do("POST", "/sign-in", "who", addr, "password", good); code != 303 {
		t.Errorf("signing in with it: %d", code)
	}
}

// However a flow ends, the cookie goes and nobody is signed in by a bad one.
func TestAFlowThatGoesWrong(t *testing.T) {
	v := open(t)
	v.googler("192.0.2.200", "s1", addr) // an account that a bad flow mustn't reach
	for name, c := range map[string]struct {
		do     func(v *visitor) (int, string)
		status int
		words  string
	}{
		"the person says no": {func(v *visitor) (int, string) {
			_, _, h := v.do("GET", "/google")
			to, _ := url.Parse(h.Get("Location"))
			code, body, _ := v.comeBack("/google/callback?error=access_denied&state=" + to.Query().Get("state"))
			return code, body
		}, 200, "members.google_cancelled.title"},
		"another state": {func(v *visitor) (int, string) {
			back := v.leave("/google", "s1", addr)
			code, body, _ := v.comeBack(back + "x")
			return code, body
		}, 400, "members.google_failed.title"},
		"no cookie": {func(v *visitor) (int, string) {
			back := v.leave("/google", "s1", addr)
			delete(v.cookies, flowCookie)
			code, body, _ := v.comeBack(back)
			return code, body
		}, 400, "members.google_failed.title"},
		"a changed cookie": {func(v *visitor) (int, string) {
			back := v.leave("/google", "s1", addr)
			raw, _ := base64.RawURLEncoding.DecodeString(v.cookies[flowCookie])
			raw[len(raw)/2] ^= 1
			v.cookies[flowCookie] = base64.RawURLEncoding.EncodeToString(raw)
			code, body, _ := v.comeBack(back)
			return code, body
		}, 400, "members.google_failed.title"},
		"too late": {func(v *visitor) (int, string) {
			back := v.leave("/google", "s1", addr)
			was := v.accounts.Now
			v.later(10 * time.Minute)
			defer func() { v.accounts.Now = was }()
			code, body, _ := v.comeBack(back)
			return code, body
		}, 400, "members.google_failed.title"},
		"somebody else's return": {func(v *visitor) (int, string) {
			theirs := v.other("203.0.113.5").leave("/google", "s1", addr)
			v.leave("/google", "s2", "me@example.com")
			code, body, _ := v.comeBack(theirs)
			return code, body
		}, 400, "members.google_failed.title"},
		"Google refuses the code": {func(v *visitor) (int, string) {
			back := v.leave("/google", "s1", addr)
			q, _ := url.ParseQuery(strings.SplitN(back, "?", 2)[1])
			q.Set("code", "made-up")
			code, body, _ := v.comeBack("/google/callback?" + q.Encode())
			return code, body
		}, 400, "members.google_failed.title"},
		"a finishing page with nothing to finish": {func(v *visitor) (int, string) {
			v.leave("/google", "s1", addr)
			code, body, _ := v.do("GET", "/google/finish")
			return code, body
		}, 400, "members.google_failed.title"},
		"a form with no flow": {func(v *visitor) (int, string) {
			code, body, _ := v.do("POST", "/google/join", "age", "over", "nickname", "Vole")
			return code, body
		}, 400, "members.google_failed.title"},
	} {
		t.Run(name, func(t *testing.T) {
			x := v.other("198.51.100." + string(rune('1'+len(name)%9)))
			x.t = t
			code, body := c.do(x)
			x.want(name, code, body, c.status, c.words)
			x.flowGone(name)
			if x.cookies["__Host-session"] != "" {
				t.Error("signed in")
			}
		})
	}
}

func TestAChildHasNoGoogle(t *testing.T) {
	v := open(t)
	mum := v.adult("192.0.2.1", addr)
	pass, _ := mum.addChild("newt")
	newt := v.other("192.0.2.2")
	if code, _, _ := newt.do("POST", "/sign-in", "who", "newt", "password", pass); code != 303 {
		t.Fatal("the child couldn't sign in")
	}
	for _, path := range []string{"/google", "/google?for=connect", "/google?for=confirm"} {
		code, body, h := newt.do("GET", path)
		newt.want(path, code, body, 404, "members.ask_parent.title")
		if h.Get("Location") != "" || newt.cookies[flowCookie] != "" {
			t.Errorf("%s started a flow", path)
		}
	}
	for _, path := range []string{"/account/google/disconnect", "/account/password/add"} {
		code, body, _ := newt.do("POST", path, "password", good)
		newt.want(path, code, body, 404, "members.ask_parent.title")
	}
	if _, body, _ := newt.do("GET", "/account"); strings.Contains(body, "Google") {
		t.Error("a child's page offers Google")
	}

	// Signing in as a child part way through doesn't get Google attached to the child.
	x := v.other("192.0.2.3")
	back := x.leave("/google", "s1", "g@example.com")
	x.cookies["__Host-session"] = newt.cookies["__Host-session"]
	code, body, _ := x.comeBack(back)
	x.want("a child part way through", code, body, 404, "members.ask_parent.title")
	x.flowGone("a child part way through")
}
