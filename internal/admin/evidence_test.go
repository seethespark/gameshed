package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"gameshed/internal/admin"
	"gameshed/internal/evidence"
	"gameshed/internal/feedback"
	"gameshed/internal/ids"
)

// reported is a concern with two people in it, and recognisable things held about them.
func reported(t *testing.T, w *world) (concern ids.UUID, sam, kit *visitor) {
	t.Helper()
	sam, kit = w.person("Qzxsam"), w.person("Qzxkit")
	for _, x := range []struct {
		v    *visitor
		name string
	}{{sam, "sam"}, {kit, "kit"}} {
		w.held.People[x.v.who.ID] = evidence.Person{
			SignInWith: []evidence.Login{{Kind: "password", Email: "qzx" + x.name + "@example.com"}},
			Visits:     []evidence.Visit{{Game: "balloons", Day: "2026-12-01", Seconds: 9}},
		}
		w.held.Names[x.v.who.ID] = "Qzx" + x.name + "now"
	}
	concern = ids.New()
	made := w.now.Add(-time.Hour)
	w.ok(w.heard.Raise(context.Background(), feedback.Concern{ID: concern, By: kit.who.ID, ByName: "Qzxkit", ByChild: true, Kind: feedback.BadName,
		At: w.now, Room: ids.New(), Game: "balloons", RoomMade: &made, Players: []feedback.Present{
			{Account: sam.who.ID, Name: "Qzxsam", Maker: true, Asked: made, Admitted: &made},
			{Account: kit.who.ID, Name: "Qzxkit", Seat: 1, Asked: made, Admitted: &made}}}))
	return concern, sam, kit
}

// post is do, with the headers too.
func (v *visitor) post(path string, form url.Values) *httptest.ResponseRecorder {
	v.t.Helper()
	r := httptest.NewRequest("POST", "https://gameshed.fun"+path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.AddCookie(&http.Cookie{Name: "session", Value: v.session})
	w := httptest.NewRecorder()
	v.h.ServeHTTP(w, r)
	return w
}

func TestKeepingEvidence(t *testing.T) {
	var logged bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(was) })

	w := newWorld(t)
	concern, sam, _ := reported(t, w)
	boss := w.person("Boss", admin.ConcernsManage, admin.EvidenceManage).prove()
	reader := w.person("Reader", admin.ConcernsManage).prove()
	w.held.Names[boss.who.ID] = "Boss"
	keep := "/admin/concerns/keep?concern=" + concern.String()

	code, body := boss.do("GET", "/admin/concerns")
	boss.want("the concerns", code, body, 200, keep)
	if _, body = reader.do("GET", "/admin/concerns"); strings.Contains(body, "/admin/concerns/keep") {
		t.Error("offered to somebody who may not")
	}
	code, body = boss.do("GET", keep)
	for _, words := range []string{say("admin.evidence.when"), say("admin.evidence.images"), say("admin.evidence.danger"), "Qzxsam", "Qzxkit", "checked"} {
		boss.want("asking", code, body, 200, words)
	}
	// A page with no words for its title shows the key.
	untitled := func(what, body string) {
		if strings.Contains(body, "admin.evidence") {
			t.Errorf("%s shows a message key: %s", what, body)
		}
	}
	untitled("asking", body)

	// Only those ticked are copied.
	code, to := boss.do("POST", "/admin/concerns/keep", "concern", concern.String(), "person", sam.who.ID.String())
	if code != 303 || to != "/admin/evidence?done=evidence_kept" {
		t.Fatalf("keeping: %d %s", code, to)
	}
	rows := w.held.Rows()
	if len(rows) != 1 {
		t.Fatalf("%d holds", len(rows))
	}
	id := rows[0].ID.String()
	code, body = boss.do("GET", keep)
	boss.want("asking again", code, body, 200, say("admin.evidence.held"))

	list := func() string {
		code, body := boss.do("GET", "/admin/evidence")
		boss.want("the list", code, body, 200, say("admin.evidence.when"))
		return body
	}
	// The list says when, by whom and about what sort of thing, and nobody in the copy.
	body = list()
	for _, want := range []string{"Boss", say("concern.kind.bad_name"), say("admin.evidence.step.taken")} {
		boss.want("the list", 200, body, 200, want)
	}
	if strings.Contains(strings.ToLower(body), "qzx") {
		t.Errorf("the list names somebody: %s", body)
	}

	got := boss.post("/admin/evidence/download", url.Values{"hold": {id}})
	h := got.Header()
	if got.Code != 200 || h.Get("Cache-Control") != "no-store" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment; filename=") ||
		!strings.HasPrefix(h.Get("Content-Type"), "application/json") {
		t.Fatalf("download: %d %v", got.Code, h)
	}
	var cp evidence.Copy
	w.ok(json.Unmarshal(got.Body.Bytes(), &cp))
	if len(cp.People) != 1 || cp.People[0].Account.UUID != sam.who.ID || cp.People[0].NicknameThen != "Qzxsam" || cp.People[0].NicknameNow != "Qzxsamnow" ||
		cp.People[0].SignInWith[0].Email != "qzxsam@example.com" || cp.Concern.ID.UUID != concern || len(cp.Concern.Present) != 2 || cp.From != cp.To.Add(-evidence.Window) {
		t.Errorf("copy = %s", got.Body)
	}
	if !strings.Contains(got.Body.String(), `"account_id":"`+sam.who.ID.String()+`"`) {
		t.Errorf("ids aren't written as text: %s", got.Body)
	}
	if strings.Contains(got.Body.String(), "qzxkit@") {
		t.Error("somebody not ticked was copied")
	}
	boss.want("after downloading", 200, list(), 200, say("admin.evidence.step.opened"))

	if code, _ = boss.do("POST", "/admin/evidence/reference", "hold", id, "reference", " NCA-1234 "); code != 303 {
		t.Errorf("a reference: %d", code)
	}
	boss.want("the reference", 200, list(), 200, "NCA-1234")
	for _, bad := range []string{"", "Sam Smith", "a@b", strings.Repeat("a", 41)} {
		code, body = boss.do("POST", "/admin/evidence/reference", "hold", id, "reference", bad)
		boss.want("a bad reference "+bad, code, body, 422, say("evidence.reference"))
	}

	ends := w.held.Rows()[0].Expires
	if !ends.Equal(rows[0].Taken.AddDate(1, 0, 0)) {
		t.Errorf("kept until %v", ends)
	}
	code, body = boss.do("POST", "/admin/evidence/extend", "hold", id, "from", ends.Format(time.RFC3339Nano), "reason", "because")
	boss.want("no reason", code, body, 422, say("evidence.reason"))
	if code, _ = boss.do("POST", "/admin/evidence/extend", "hold", id, "from", ends.Format(time.RFC3339Nano), "reason", "police_asked"); code != 303 {
		t.Errorf("extending: %d", code)
	}
	code, body = boss.do("POST", "/admin/evidence/extend", "hold", id, "from", ends.Format(time.RFC3339Nano), "reason", "police_asked")
	boss.want("pressed twice", code, body, 422, say("evidence.changed"))
	if got := w.held.Rows()[0].Expires; !got.Equal(ends.AddDate(1, 0, 0)) {
		t.Errorf("extended to %v", got)
	}
	boss.want("extended", 200, list(), 200, say("admin.evidence.reason.police_asked"))

	// Ending asks twice.
	code, body = boss.do("POST", "/admin/evidence/end", "hold", id)
	boss.want("ending, once", code, body, 200, say("admin.evidence.sure"))
	untitled("ending", body)
	if len(w.held.Rows()) != 1 {
		t.Fatal("deleted the first time")
	}
	if code, _ = boss.do("POST", "/admin/evidence/end", "hold", id, "sure", "yes"); code != 303 || len(w.held.Rows()) != 0 {
		t.Errorf("ending, twice: %d, %d left", code, len(w.held.Rows()))
	}
	body = list()
	boss.want("afterwards", 200, body, 200, say("admin.evidence.nothing"))
	boss.want("afterwards", 200, body, 200, say("admin.evidence.step.ended"))
	code, body = boss.do("POST", "/admin/evidence/download", "hold", id)
	boss.want("downloading what has gone", code, body, 422, say("evidence.not_found"))

	for _, path := range []string{"download", "reference", "extend", "end"} {
		code, body = boss.do("POST", "/admin/evidence/"+path, "hold", "nonsense")
		boss.want(path+" of nothing", code, body, 422, say("evidence.not_found"))
	}
	code, body = boss.do("POST", "/admin/concerns/keep", "concern", ids.New().String())
	boss.want("keeping nothing", code, body, 422, say("feedback.not_found"))
	if strings.Contains(strings.ToLower(logged.String()), "qzx") {
		t.Errorf("the server's log has them: %s", logged.String())
	}
}

func TestKeepingSomebodyOut(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	boss, moth := w.person("Boss", admin.AccountsManage).prove(), w.person("Moth")
	id := moth.who.ID.String()

	code, body := boss.do("GET", "/admin/accounts")
	for _, words := range []string{say("admin.accounts.keep_out.groomed"), say("admin.accounts.keep_out.why"), say("admin.accounts.lift")} {
		boss.want("the list", code, body, 200, words)
	}
	if strings.Count(body, "/admin/accounts/keep-out") != 1 {
		t.Error("an administrator is offered to themself")
	}
	if code, to := boss.do("POST", "/admin/accounts/keep-out", "account", id); code != 303 || to != "/admin/accounts?done=kept_out" {
		t.Fatalf("keeping out: %d %s", code, to)
	}
	out := func() bool {
		got, err := w.people.IsKeptOut(ctx, moth.who.ID)
		w.ok(err)
		return got
	}
	if a, _ := w.people.Store.Account(ctx, moth.who.ID); a.Active || !out() {
		t.Error("not stopped and kept out")
	}
	code, body = boss.do("GET", "/admin/accounts")
	boss.want("the list", code, body, 200, say("admin.accounts.kept_out"))
	boss.do("POST", "/admin/accounts/allow", "account", id)
	if out() {
		t.Error("allowing again left the ban")
	}

	boss.do("POST", "/admin/accounts/keep-out", "account", id)
	// The same words whether or not there was one.
	for _, email := range []string{"MOTH@example.com", "nobody@example.com"} {
		if code, to := boss.do("POST", "/admin/accounts/lift", "email", email); code != 303 || to != "/admin/accounts?done=lifted" {
			t.Errorf("lifting %s: %d %s", email, code, to)
		}
	}
	if out() {
		t.Error("lifting by address left the ban")
	}
	code, body = boss.do("POST", "/admin/accounts/lift", "email", "nonsense")
	boss.want("nonsense", code, body, 422, say("account.email"))

	mum := w.person("Mum")
	pass, err := w.people.AddChild(ctx, mum.who.ID, "a long enough password", "Newt", "newt", true)
	w.ok(err)
	ses, err := w.people.SignIn(ctx, "newt", pass)
	w.ok(err)
	newt, err := w.people.Who(ctx, ses)
	w.ok(err)
	code, body = boss.do("POST", "/admin/accounts/keep-out", "account", newt.ID.String())
	boss.want("a child", code, body, 422, say("account.no_address"))
	_, body = boss.do("GET", "/admin/accounts")
	boss.want("beside a child", 200, body, 200, say("admin.accounts.keep_out.child"))
}
