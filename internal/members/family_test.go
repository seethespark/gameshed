package members_test

import (
	"context"
	"encoding/json"
	"gameshed/internal/ids"
	"html"
	"regexp"
	"strings"
	"testing"

	"gameshed/internal/account"
	"gameshed/internal/messages"
)

// adult is a visitor who has joined and signed in.
func (v *visitor) adult(ip, email string) *visitor {
	v.t.Helper()
	o := v.other(ip)
	o.join("email", email)
	link := o.post.links[len(o.post.links)-1]
	_, secret, _ := strings.Cut(link, "?link=")
	if code, body, _ := o.do("POST", "/confirm", "link", secret, "password", good); code != 303 {
		v.t.Fatalf("confirming %s: %d %s", email, code, trim(body))
	}
	return o
}

var (
	secretWords = regexp.MustCompile(`<p class="secret">([a-z]+-[a-z]+-[a-z]+-[a-z]+)</p>`)
	secretLink  = regexp.MustCompile(`<p class="secret">https://gameshed\.fun(/family/join\?link=([^<]+))</p>`)
	childField  = regexp.MustCompile(`name="child" value="([^"]+)"`)
)

func (v *visitor) addChild(username string) (passphrase, id string) {
	v.t.Helper()
	code, body, _ := v.do("POST", "/family/add", "nickname", "Newt", "username", username, "password", good, "declare", "yes")
	m := secretWords.FindStringSubmatch(body)
	if code != 200 || m == nil || !strings.Contains(body, username) {
		v.t.Fatalf("adding a child: %d %s", code, trim(body))
	}
	_, body, _ = v.do("GET", "/family")
	if strings.Contains(body, m[1]) {
		v.t.Error("the secret words were shown again")
	}
	ids := childField.FindAllStringSubmatch(body, -1)
	return m[1], ids[len(ids)-1][1]
}

func TestFamily(t *testing.T) {
	v := open(t)
	if code, _, h := v.do("GET", "/family"); code != 303 || h.Get("Location") != "/sign-in" {
		t.Errorf("the family page signed out: %d", code)
	}
	mum := v.adult("192.0.2.1", addr)
	code, body, _ := mum.do("GET", "/family")
	mum.want("an empty family", code, body, 200, "members.family.intro")
	code, body, _ = mum.do("POST", "/family/add", "nickname", "Newt", "username", "newt", "password", good)
	mum.want("no declaration", code, body, 422, "account.declare")
	if !strings.Contains(body, `value="newt"`) {
		t.Error("the form lost what was typed")
	}
	code, body, _ = mum.do("POST", "/family/add", "nickname", "Newt", "username", "newt", "password", "not my password", "declare", "yes")
	mum.want("the wrong password", code, body, 422, "members.account.wrong")

	pass, id := mum.addChild("newt")
	code, body, _ = mum.do("GET", "/account")
	mum.want("a warning before deleting", code, body, 200, "members.account.delete.children")

	// The child signs in, and has only a child's page.
	newt := v.other("192.0.2.2")
	if code, _, _ := newt.do("POST", "/sign-in", "who", "Newt", "password", strings.ReplaceAll(pass, "-", " ")); code != 303 {
		t.Fatalf("the child signing in: %d", code)
	}
	code, body, _ = newt.do("GET", "/account")
	newt.want("the child's page", code, body, 200, "members.child.parent")
	newt.want("the child's page", code, body, 200, "members.child.friends_off")
	for _, path := range []string{"/account/nickname", "/account/password", "/account/delete", "/account/sign-out-everywhere", "/family/add",
		"/family/nickname", "/family/passphrase", "/family/sign-out", "/family/friends", "/family/delete", "/family/download", "/family/invite",
		"/family/remove", "/family/leave", "/family/join"} {
		code, body, _ := newt.do("POST", path, "child", id, "password", pass, "current", pass, "nickname", "Rat", "agree", "yes", "declare", "yes")
		newt.want("a child posting to "+path, code, body, 404, "members.ask_parent.body")
	}
	for _, path := range []string{"/family", "/account/download"} {
		code, body, _ := newt.do("GET", path)
		newt.want("a child opening "+path, code, body, 404, "members.ask_parent.body")
	}

	// Nobody else can touch them.
	stranger := v.adult("192.0.2.3", "stranger@example.com")
	stranger.addChild("toad")
	for _, path := range []string{"/family/nickname", "/family/passphrase", "/family/sign-out", "/family/friends", "/family/delete", "/family/download"} {
		for _, who := range []string{id, "", "nonsense"} {
			code, body, _ := stranger.do("POST", path, "child", who, "password", good, "nickname", "Rat", "agree", "yes")
			stranger.want("a stranger posting to "+path, code, body, 404, "members.no_child.body")
		}
	}

	// The parent looks after them.
	for _, c := range []struct {
		path string
		form []string
		done string
	}{
		{"/family/nickname", []string{"nickname", "Tadpole"}, "nickname"},
		{"/family/friends", []string{"agree", "yes", "password", good}, "friends"},
	} {
		code, _, h := mum.do("POST", c.path, append(c.form, "child", id)...)
		if code != 303 || h.Get("Location") != "/family?done="+c.done {
			t.Errorf("%s: %d %s", c.path, code, h.Get("Location"))
		}
		code, body, _ := mum.do("GET", "/family?done="+c.done)
		mum.want(c.path, code, body, 200, "members.family.done."+c.done)
	}
	code, body, _ = newt.do("GET", "/account")
	newt.want("after agreeing", code, body, 200, "members.child.friends_on")
	if !strings.Contains(body, "Tadpole") {
		t.Error("the new nickname isn't on the child's page")
	}
	// Stars are in the download of whoever gave them, and of nobody else.
	child, err := ids.ParseUUID(id)
	if err != nil {
		t.Fatal(err)
	}
	me, err := v.accounts.Who(context.Background(), mum.cookies["__Host-session"])
	if err != nil {
		t.Fatal(err)
	}
	for game, who := range map[string]ids.UUID{"moth": child, "golf": me.ID} {
		if err := v.stars.Set(context.Background(), who, game, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, body, _ := mum.do("GET", "/account/download"); !strings.Contains(body, `"games_starred"`) || !strings.Contains(body, `"golf"`) || strings.Contains(body, `"moth"`) {
		t.Errorf("my own download's stars: %s", body)
	}
	code, body, h := mum.do("POST", "/family/download", "child", id)
	if !strings.Contains(body, `"moth"`) || strings.Contains(body, `"golf"`) {
		t.Errorf("the child's download's stars: %s", body)
	}
	var held account.Held
	if err := json.Unmarshal([]byte(body), &held); code != 200 || err != nil || held.Username != "newt" || held.Nickname != "Tadpole" ||
		!strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || strings.Contains(body, "hash") {
		t.Errorf("the download: %d %s", code, body)
	}
	if code, _, h := mum.do("POST", "/family/sign-out", "child", id); code != 303 || h.Get("Location") != "/family?done=sign-out" {
		t.Errorf("signing them out: %d", code)
	}
	if code, _, _ := newt.do("GET", "/account"); code != 303 {
		t.Errorf("the child is still signed in: %d", code)
	}
	_, body, _ = mum.do("POST", "/family/passphrase", "child", id)
	if m := secretWords.FindStringSubmatch(body); m == nil || m[1] == pass {
		t.Errorf("new secret words: %s", trim(body))
	}
	if code, _, _ := newt.do("POST", "/sign-in", "who", "newt", "password", pass); code != 422 {
		t.Errorf("the old secret words: %d", code)
	}
	if code, _, _ := mum.do("POST", "/family/delete", "child", id, "password", good); code != 303 {
		t.Errorf("deleting: %d", code)
	}
	code, body, _ = mum.do("GET", "/family?done=delete")
	mum.want("after deleting", code, body, 200, "members.family.intro")
}

func TestAnotherAdult(t *testing.T) {
	v := open(t)
	mum, dad := v.adult("192.0.2.1", addr), v.adult("192.0.2.2", "dad@example.com")
	_, id := mum.addChild("newt")
	invite := func() (path, secret string) {
		t.Helper()
		code, body, _ := mum.do("POST", "/family/invite", "password", good)
		m := secretLink.FindStringSubmatch(html.UnescapeString(body))
		if code != 200 || m == nil {
			t.Fatalf("inviting: %d %s", code, trim(body))
		}
		return m[1], m[2]
	}
	path, secret := invite()
	code, body, _ := v.other("192.0.2.9").do("GET", path)
	v.want("opened signed out", code, body, 200, "members.invitation_signed_out.body")
	code, body, _ = dad.do("GET", path+"x")
	dad.want("a wrong link", code, body, 404, "members.dead_invitation.body")
	code, body, _ = dad.do("GET", path)
	dad.want("opened", code, body, 200, "members.family-join.effect")
	if strings.Contains(body, "newt") || strings.Contains(body, addr) {
		t.Error("the invitation says more than who sent it")
	}
	code, body, _ = dad.do("POST", "/family/join", "link", secret)
	dad.want("no declaration", code, body, 422, "account.declare")
	code, body, _ = mum.do("POST", "/family/join", "link", secret, "declare", "yes")
	mum.want("her own link", code, body, 422, "account.own_link")
	if code, _, _ := dad.do("POST", "/family/join", "link", secret, "declare", "yes"); code != 303 {
		t.Fatalf("joining: %d", code)
	}
	mum.do("POST", "/family/friends", "child", id, "agree", "yes", "password", good)
	_, body, _ = mum.do("GET", "/family")
	if want := messages.Text("members.family.friends.waiting", map[string]string{"name": "Sam"}); !strings.Contains(html.UnescapeString(body), want) {
		t.Errorf("it doesn't say who hasn't agreed: %s", body[strings.Index(body, "<main>"):])
	}
	if code, _, _ := dad.do("POST", "/family/leave"); code != 303 {
		t.Errorf("leaving: %d", code)
	}
	code, body, _ = dad.do("POST", "/family/nickname", "child", id, "nickname", "Rat")
	dad.want("after leaving", code, body, 404, "members.no_child.body")
	_, secret = invite()
	dad.do("POST", "/family/join", "link", secret, "declare", "yes")
	if code, _, _ := mum.do("POST", "/family/remove", "password", good); code != 303 {
		t.Errorf("removing: %d", code)
	}
	code, body, _ = dad.do("GET", "/family")
	dad.want("after being removed", code, body, 200, "members.family.intro")
}
