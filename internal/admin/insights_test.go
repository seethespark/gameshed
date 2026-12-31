package admin_test

import (
	"context"
	"crypto/sha256"
	"regexp"
	"strings"
	"testing"
	"time"

	"gameshed/internal/admin"
)

func TestATokenIsShownOnceAndCanBeRevoked(t *testing.T) {
	w := newWorld(t)
	boss := w.person("Boss", admin.InsightsRead).prove()
	w.tokens.Names[boss.who.ID] = "Boss"

	code, body := boss.do("GET", "/admin/insights")
	boss.want("no tokens yet", code, body, 200, say("admin.insights.none"))

	code, body = boss.do("POST", "/admin/insights/tokens", "agent", "Sam Jones")
	boss.want("a person's name", code, body, 422, say("insights.agent"))

	code, body = boss.do("POST", "/admin/insights/tokens", "agent", "agent.claude.sonnet")
	secret := regexp.MustCompile(`gsi_[A-Za-z0-9_-]{43}`).FindString(body)
	if code != 200 || secret == "" {
		t.Fatalf("making one: %d\n%s", code, body)
	}
	got, err := w.tokens.ByHash(context.Background(), sha256.Sum256([]byte(secret)))
	if err != nil || got.Agent != "agent.claude.sonnet" || got.MadeBy != boss.who.ID || got.Expires.Sub(got.Made) != 90*24*time.Hour {
		t.Fatalf("kept %+v, %v", got, err)
	}
	code, body = boss.do("GET", "/admin/insights")
	boss.want("the list", code, body, 200, "agent.claude.sonnet")
	if strings.Contains(body, secret) || !strings.Contains(body, say("admin.insights.never")) {
		t.Errorf("shown twice, or no last use:\n%s", body)
	}

	if code, to := boss.do("POST", "/admin/insights/revoke", "token", got.ID.String()); code != 303 || to != "/admin/insights?done=revoked" {
		t.Errorf("revoking: %d %s", code, to)
	}
	code, body = boss.do("GET", "/admin/insights")
	boss.want("revoked", code, body, 200, say("admin.insights.revoked"))
	if got, _ := w.tokens.ByHash(context.Background(), got.Hash); got.Live(w.now) {
		t.Error("it still works")
	}
}

// A passkey used half a day ago isn't recent, and making a token is giving out access.
func TestATokenNeedsAPasskeyLately(t *testing.T) {
	w := newWorld(t)
	boss := w.person("Boss", admin.InsightsRead).prove()
	w.now = w.now.Add(13 * time.Hour)
	if code, to := boss.do("POST", "/admin/insights/tokens", "agent", "agent.claude.sonnet"); code != 303 || to != "/admin/passkey" {
		t.Errorf("%d %.80s", code, to)
	}
	if all, _ := w.tokens.Tokens(context.Background()); len(all) != 0 {
		t.Errorf("made %d", len(all))
	}
}
