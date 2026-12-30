package members_test

import (
	"regexp"
	"strings"
	"testing"

	"gameshed/internal/messages"
)

var handoverLink = regexp.MustCompile(`^/handover\?link=(.+)$`)

func TestHandingALoginOver(t *testing.T) {
	v := open(t)
	mum := v.adult("192.0.2.1", addr)
	words, id := mum.addChild("newt")

	code, body, h := mum.do("POST", "/family/handover", "child", id, "email", "newt@example.com", "password", "wrong password here!", "thirteen", "yes")
	mum.want("the wrong password", code, body, 422, "members.account.wrong")
	code, body, _ = mum.do("POST", "/family/handover", "child", id, "email", "newt@example.com", "password", good)
	mum.want("no tick", code, body, 422, "account.thirteen")
	code, _, h = mum.do("POST", "/family/handover", "child", id, "email", "newt@example.com", "password", good, "thirteen", "yes")
	if code != 303 || h.Get("Location") != "/family?done=handover" {
		t.Fatalf("handing over: %d %q", code, h.Get("Location"))
	}
	link := v.post.links[len(v.post.links)-1]
	m := handoverLink.FindStringSubmatch(link)
	if m == nil {
		t.Fatalf("the link = %q", link)
	}
	_, body, _ = mum.do("GET", "/family")
	if !strings.Contains(body, "newt@example.com") || !strings.Contains(body, "/family/handover/cancel") {
		t.Errorf("the family page doesn't show it waiting\n%s", trim(body))
	}

	teen := v.other("192.0.2.9")
	code, body, _ = teen.do("GET", link)
	teen.want("opening the link", code, body, 200, "members.handover.go")
	if strings.Contains(body, "newt") {
		t.Error("the page gives away the username or address")
	}
	code, body, _ = teen.do("POST", "/handover", "link", m[1], "username", "frog", "password", good)
	teen.want("the wrong username", code, body, 422, "account.handover_username")
	code, _, h = teen.do("POST", "/handover", "link", m[1], "username", "newt", "password", "seven quiet geese in a row")
	if code != 303 || h.Get("Location") != "/account?done=handed" {
		t.Fatalf("taking over: %d %q", code, h.Get("Location"))
	}
	code, body, _ = teen.do("GET", "/account?done=handed")
	teen.want("their account page", code, body, 200, "members.done.handed")

	code, body, _ = teen.do("GET", "/family")
	teen.want("the family page, grown", code, body, 200, "members.family.grown")
	for _, form := range []string{"/family/add", "/family/invite", "/family/handover", "newt@example.com"} {
		if strings.Contains(body, form) {
			t.Errorf("somebody grown sees %s", form)
		}
	}
	code, body, _ = teen.do("POST", "/family/add", "nickname", "Frog", "username", "frog", "password", "seven quiet geese in a row", "declare", "yes")
	teen.want("adding a child anyway", code, body, 422, "account.in_family")

	_, body, _ = mum.do("GET", "/family")
	if !strings.Contains(body, messages.Text("members.family.grown.why", nil)[:20]) || strings.Contains(body, "/family/delete") {
		t.Errorf("the parent's page\n%s", trim(body))
	}
	// The young person isn't the parent's other adult: there is still room to invite one.
	if strings.Contains(body, messages.Text("members.family.other.with", nil)) || !strings.Contains(body, "/family/invite") {
		t.Errorf("somebody grown is shown as the other adult\n%s", trim(body))
	}
	code, body, _ = teen.do("GET", link)
	teen.want("the link again", code, body, 404, "members.dead_handover.title")
	code, body, _ = teen.do("POST", "/handover", "link", m[1], "username", "newt", "password", good)
	teen.want("using it again", code, body, 404, "members.dead_handover.title")
	child := v.other("192.0.2.8")
	code, body, _ = child.do("POST", "/sign-in", "who", "newt", "password", words)
	child.want("the old words", code, body, 422, "account.wrong")

	member := regexp.MustCompile(`name="member" value="([^"]+)"`).FindStringSubmatch(func() string { _, b, _ := mum.do("GET", "/family"); return b }())
	if member == nil {
		t.Fatal("no way to remove them")
	}
	if code, _, _ := mum.do("POST", "/family/remove-grown", "member", member[1], "password", good); code != 303 {
		t.Errorf("removing them: %d", code)
	}
}

// The family page says the same about an address with an account as about one without.
func TestHandingOverToATakenAddressLooksTheSame(t *testing.T) {
	v := open(t)
	mum := v.adult("192.0.2.1", addr)
	_, id := mum.addChild("newt")
	v.adult("192.0.2.2", "taken@example.com")
	page := func(email string) string {
		code, _, h := mum.do("POST", "/family/handover", "child", id, "email", email, "password", good, "thirteen", "yes")
		if code != 303 {
			t.Fatalf("%s: %d", email, code)
		}
		_, body, _ := mum.do("GET", h.Get("Location"))
		return strings.ReplaceAll(body, email, "ADDRESS")
	}
	if page("free@example.com") != page("taken@example.com") {
		t.Error("the two pages differ")
	}
	code, _, h := mum.do("POST", "/family/handover/cancel", "child", id)
	if code != 303 || h.Get("Location") != "/family?done=handover_cancelled" {
		t.Errorf("cancelling: %d %q", code, h.Get("Location"))
	}
}
