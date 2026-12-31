package members_test

import (
	"bytes"
	"context"
	"html"
	"strconv"
	"strings"
	"testing"
	"time"

	"gameshed/internal/account"
)

const banned = "banned@example.com"

// keptOut is a site where one address is banned. with says whether it still has its account.
func keptOut(t *testing.T, with bool) *visitor {
	t.Helper()
	v := open(t)
	v.accounts.OutKey = bytes.Repeat([]byte{3}, 32)
	if with {
		v.adult("192.0.2.99", banned)
		m, err := v.store.MethodByEmail(context.Background(), banned)
		if err != nil {
			t.Fatal(err)
		}
		if err := v.accounts.StopAndKeepOut(context.Background(), m.AccountID); err != nil {
			t.Fatal(err)
		}
	} else if err := v.store.KeepOut(context.Background(), []account.Identity{v.accounts.Identity(banned)}); err != nil {
		t.Fatal(err)
	}
	return v
}

// Nothing on the page tells a stranger that an address is banned: the words, the status and the
// time are those of an address nobody has used (specs/sign-in.md).
func TestJoiningWithABannedAddressLooksTheSame(t *testing.T) {
	const settle = 200 * time.Millisecond
	for _, with := range []bool{true, false} {
		v := keptOut(t, with)
		v.settling(settle)
		join := func(ip, email string) (string, time.Duration) {
			start := time.Now()
			code, body, h := v.other(ip).do("POST", "/join", "age", "over", "email", email, "password", good, "nickname", "Vole")
			took := time.Since(start)
			return strings.Join([]string{num(code), h.Get("Set-Cookie"), h.Get("Location"), strings.ReplaceAll(body, email, "ADDRESS")}, "\n"), took
		}
		unknown, fresh := join("192.0.2.1", "unknown@example.com")
		kept, refused := join("192.0.2.2", banned)
		if unknown != kept {
			t.Errorf("with account %v: the pages differ:\n%s\n%s", with, unknown, kept)
		}
		for what, took := range map[string]time.Duration{"unknown": fresh, "banned": refused} {
			if took < settle || took > settle+150*time.Millisecond {
				t.Errorf("with account %v: %s took %v, want about %v", with, what, took, settle)
			}
		}
		if last := v.post.links[len(v.post.links)-1]; last != "" {
			t.Errorf("the banned address was sent a link: %q", last)
		}
	}
}

func TestHandingOverToABannedAddressLooksTheSame(t *testing.T) {
	v := keptOut(t, true)
	mum := v.adult("192.0.2.1", addr)
	_, id := mum.addChild("newt")
	page := func(email string) string {
		code, _, h := mum.do("POST", "/family/handover", "child", id, "email", email, "password", good, "thirteen", "yes")
		if code != 303 {
			t.Fatalf("%s: %d", email, code)
		}
		_, body, _ := mum.do("GET", h.Get("Location"))
		return num(code) + h.Get("Location") + strings.ReplaceAll(body, email, "ADDRESS")
	}
	if page("free@example.com") != page(banned) {
		t.Error("the two pages differ")
	}
}

// Google proves the address, so the page may say it.
func TestGoogleSaysSoToABannedAccount(t *testing.T) {
	v := keptOut(t, false)
	o := v.other("192.0.2.5")
	code, body, _ := o.withGoogle("/google", "s9", banned)
	o.want("signing in with a banned Google address", code, body, 422, "account.kept_out")
	if !strings.Contains(html.UnescapeString(body), "April Cottage") {
		t.Error("it doesn't say how to disagree")
	}
	if got := o.cookies; len(got) != 0 {
		t.Errorf("cookies left: %v", got)
	}
}

func num(code int) string { return strconv.Itoa(code) }

func (v *visitor) settling(d time.Duration) { v.pages.Settle = d }
