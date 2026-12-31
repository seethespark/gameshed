package insights_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/insights"
	"gameshed/internal/insights/mem"
	"gameshed/internal/limit"
	"gameshed/internal/site"
	"gameshed/internal/tidy"
)

var now = time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) // a Wednesday

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

// source answers with fixed rows, whatever the window: the answers must cut them themselves.
type source struct {
	counts []insights.Count
	plays  []insights.Plays
	given  []insights.Given
	faults []insights.Broken
}

func (s source) Events(context.Context, time.Time, time.Time) ([]insights.Count, error) {
	return s.counts, nil
}
func (s source) Plays(context.Context, time.Time, time.Time) ([]insights.Plays, error) {
	return s.plays, nil
}
func (s source) Feedback(context.Context, time.Time, time.Time) ([]insights.Given, error) {
	return s.given, nil
}
func (s source) Faults(context.Context, time.Time, time.Time) ([]insights.Broken, error) {
	return s.faults, nil
}

type runs []tidy.Run

func (r runs) Recent(context.Context, int) ([]tidy.Run, error) { return r, nil }

type world struct {
	t      *testing.T
	api    *insights.API
	store  *mem.Store
	tokens *insights.Tokens
	now    time.Time
	token  string
}

func newWorld(t *testing.T, s source, done runs) *world {
	w := &world{t: t, store: mem.New(), now: now}
	clock := func() time.Time { return w.now }
	w.tokens = &insights.Tokens{Store: w.store, Now: clock}
	w.api = &insights.API{Store: w.store, Source: s, Runs: done, Now: clock, Build: "0123456789ab",
		Limits: &limit.Limiter{Counter: &limit.Mem{}, Key: []byte("k"), Now: clock},
		From:   func(r *http.Request) string { return r.RemoteAddr }}
	insights.SetFloor(w.api, 20*time.Millisecond)
	var err error
	if w.token, err = w.tokens.Make(context.Background(), "agent.claude.sonnet", ids.New()); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) call(method, path, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://gameshed.fun"+path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	w.api.ServeHTTP(rec, r)
	return rec
}

// get reads an answer into out, and returns it as it was written.
func (w *world) get(path string, out any) string {
	w.t.Helper()
	rec := w.call("GET", path, w.token)
	if rec.Code != 200 {
		w.t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			w.t.Fatal(err)
		}
	}
	return rec.Body.String()
}

var paths = []string{"/insights/v1/events", "/insights/v1/feedback", "/insights/v1/errors", "/insights/v1/jobs", "/insights/v1/deploys"}

func TestRefusalsAllLookTheSame(t *testing.T) {
	w := newWorld(t, source{}, nil)
	ended, _ := w.tokens.Make(context.Background(), "agent.claude.opus", ids.New())
	w.now = now.Add(-91 * 24 * time.Hour)
	old, _ := w.tokens.Make(context.Background(), "agent.claude.haiku", ids.New())
	w.now = now
	all, _ := w.tokens.List(context.Background())
	for _, tok := range all {
		if tok.Agent == "agent.claude.opus" {
			if err := w.tokens.Revoke(context.Background(), tok.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	var first string
	for name, token := range map[string]string{"none": "", "wrong": "gsi_nope", "revoked": ended, "ended": old, "a space": " " + w.token} {
		for _, path := range append(paths, "/insights/v1/nothing") {
			for _, method := range []string{"GET", "POST"} {
				started := time.Now()
				rec := w.call(method, path, token)
				took := time.Since(started)
				got := rec.Body.String() + rec.Header().Get("WWW-Authenticate") + rec.Header().Get("Content-Type")
				if first == "" {
					first = got
				}
				if rec.Code != 401 || got != first {
					t.Errorf("%s %s with %s: %d %s", method, path, name, rec.Code, got)
				}
				if took < 20*time.Millisecond {
					t.Errorf("%s with %s answered in %v", path, name, took)
				}
			}
		}
	}
}

func TestEveryCallIsRecorded(t *testing.T) {
	w := newWorld(t, source{}, nil)
	w.get("/insights/v1/events", nil)
	w.call("GET", "/insights/v1/events?from=secret-words", w.token)
	w.call("POST", "/insights/v1/jobs", w.token)
	w.call("GET", "/insights/v1/secret-words", w.token)
	w.call("GET", "/insights/v1/errors", "gsi_wrong")
	var got []string
	for _, c := range w.store.Calls() {
		got = append(got, c.Endpoint+" "+http.StatusText(c.Status))
		if c.Status != 401 && c.Token.IsZero() {
			t.Errorf("%+v names no token", c)
		}
	}
	want := "events OK, events Bad Request, jobs Method Not Allowed, other Not Found, errors Unauthorized"
	if strings.Join(got, ", ") != want {
		t.Errorf("recorded %s, want %s", strings.Join(got, ", "), want)
	}
}

func TestRateLimits(t *testing.T) {
	w := newWorld(t, source{}, nil)
	for range 300 {
		w.get("/insights/v1/deploys", nil)
	}
	if rec := w.call("GET", "/insights/v1/deploys", w.token); rec.Code != 429 {
		t.Errorf("the 301st call with one token: %d", rec.Code)
	}
	for range 299 {
		w.call("GET", "/insights/v1/deploys", w.token)
	}
	// And from one address whatever it sends, so tokens can't be guessed quickly.
	if rec := w.call("GET", "/insights/v1/deploys", "gsi_wrong"); rec.Code != 429 {
		t.Errorf("the 601st call from one address: %d", rec.Code)
	}
}

func TestSmallFiguresAreHeldBack(t *testing.T) {
	w := newWorld(t, source{
		counts: []insights.Count{
			{Day: day("2026-12-29"), Event: "joined", Count: 5, People: 5},
			{Day: day("2026-12-28"), Event: "joined", Count: 4, People: 4},
			{Day: day("2026-12-27"), Event: "signed_in", Count: 40, People: 1}, // one person, over and over
			{Day: day("2026-12-30"), Event: "joined", Count: 9, People: 9},     // today isn't over
			{Day: day("2026-12-29"), Event: "<b>typed</b>", Count: 9, People: 9},
			{Day: day("2026-11-30"), Event: "rooms_made", Count: 9, People: 9}, // some of that day's rooms may be gone
		},
		plays: []insights.Plays{
			{Day: day("2026-12-29"), Game: "moth", Visits: 6, Ready: []int{100, 200, 300, 400, 500}},
			{Day: day("2026-12-28"), Game: "moth", Visits: 3, Ready: []int{100, 200, 300}},
		},
	}, nil)
	var got struct {
		Events []struct {
			Event, Since string
			Days         []struct {
				Day   string
				Count *int
			}
		}
		Games []struct {
			Game string
			Days []struct {
				Day    string
				Visits *int
				Ready  *int `json:"median_ready_ms"`
			}
		} `json:"games_played"`
	}
	raw := w.get("/insights/v1/events?from=2026-11-01", &got)
	said := map[string]string{}
	for _, e := range got.Events {
		for _, d := range e.Days {
			n := "held"
			if d.Count != nil {
				b, _ := json.Marshal(*d.Count)
				n = string(b)
			}
			said[e.Event+" "+d.Day] = n
		}
		if e.Event == "rooms_made" && e.Since != "2026-12-01" {
			t.Errorf("rooms_made since %s", e.Since)
		}
	}
	want := map[string]string{"joined 2026-12-29": "5", "joined 2026-12-28": "held", "signed_in 2026-12-27": "held"}
	if len(said) != len(want) {
		t.Errorf("said %v", said)
	}
	for k, v := range want {
		if said[k] != v {
			t.Errorf("%s = %s, want %s", k, said[k], v)
		}
	}
	if strings.Contains(raw, "typed") || strings.Contains(raw, "total") {
		t.Errorf("an unlisted event, or a total that would give away what is held back: %s", raw)
	}
	d := got.Games[0].Days
	if len(d) != 2 || d[0].Visits != nil || d[0].Ready != nil || *d[1].Visits != 6 || *d[1].Ready != 300 {
		t.Errorf("games = %s", raw)
	}
}

func TestCommentsNeedEnoughPeople(t *testing.T) {
	// Monday 21 December, a whole week, and one in the week that isn't over.
	at := func(d string) time.Time { return day(d).Add(15 * time.Hour) }
	people := []ids.UUID{ids.New(), ids.New(), ids.New(), ids.New(), ids.New()}
	var given []insights.Given
	for i, p := range people {
		given = append(given,
			insights.Given{At: at("2026-12-22"), Game: "moth", Score: 4, Comment: "Zebedee is great fun", Account: p},
			// Five things said on golf, but by one person.
			insights.Given{At: at("2026-12-22"), Game: "golf", Score: 1, Comment: "bad", Account: people[0]},
			insights.Given{At: at("2026-12-29"), Game: "golf", Score: 1, Account: p})
		if i < 4 { // only four wrote anything on the shed
			given = append(given, insights.Given{At: at("2026-12-23"), Score: 5, Comment: "good", Account: p})
		} else {
			given = append(given, insights.Given{At: at("2026-12-23"), Score: 2, Account: p})
		}
	}
	w := newWorld(t, source{given: given}, nil)
	var got struct {
		Groups []struct {
			Week, Page string
			Ratings    *int
			Average    *float64
			Comments   []string
		}
	}
	raw := w.get("/insights/v1/feedback", &got)
	if len(got.Groups) != 2 || got.Groups[0].Page != "moth" || got.Groups[1].Page != "shed" {
		t.Fatalf("groups = %s", raw)
	}
	m, s := got.Groups[0], got.Groups[1]
	if m.Week != "2026-12-21" || *m.Ratings != 5 || *m.Average != 4 || len(m.Comments) != 5 || m.Comments[0] != "[x] is great fun" {
		t.Errorf("moth = %s", raw)
	}
	if *s.Ratings != 5 || *s.Average != 4.4 || len(s.Comments) != 0 {
		t.Errorf("shed = %s", raw)
	}
}

func TestErrorsPassOnNoWords(t *testing.T) {
	d := day("2026-12-29")
	w := newWorld(t, source{faults: []insights.Broken{
		{Fingerprint: "ab12", Game: "moth", Message: "TypeError: Zebedee is not a function", Position: "index.html:10:4", Browser: "Chrome", Build: "beef", Count: 7, First: d, Last: d},
		{Fingerprint: "cd34", Message: "Zebedee broke it", Position: "internal/usage/web.go:12", Browser: "server", Count: 6, First: d, Last: d},
		{Fingerprint: "ef56", Game: "moth", Message: "Zebedee", Position: "Zebedee:1:1", Browser: "Zebedee", Build: "Zebedee", Count: 5, First: d, Last: d},
		{Fingerprint: "0a0a", Game: "moth", Message: "Zebedee", Count: 4, First: d, Last: d},
	}}, nil)
	var got struct {
		Errors []struct {
			Route, Kind, Position, Build, Browser string
			Count                                 int
		}
		Rarer int
	}
	raw := w.get("/insights/v1/errors", &got)
	if strings.Contains(raw, "Zebedee") || len(got.Errors) != 3 || got.Rarer != 1 {
		t.Fatalf("errors = %s", raw)
	}
	if e := got.Errors[0]; e.Route != "/moth/" || e.Kind != "TypeError" || e.Position != "index.html:10:4" || e.Count != 7 {
		t.Errorf("first = %+v", e)
	}
	if e := got.Errors[1]; e.Route != "server" || e.Position != "internal/usage/web.go:12" {
		t.Errorf("second = %+v", e)
	}
}

func TestJobsSayWhenOneIsOverdue(t *testing.T) {
	ran := func(ago time.Duration, failed int) tidy.Run {
		at := now.Add(-ago)
		return tidy.Run{Started: at, Finished: &at, Counts: map[string]int{tidy.WarningsFailed: failed, tidy.Unused: 1}}
	}
	for _, c := range []struct {
		runs    runs
		overdue bool
	}{
		{nil, true},
		{runs{ran(time.Hour, 0)}, false},
		{runs{ran(27*time.Hour, 0)}, true},
		{runs{{Started: now}, ran(2*time.Hour, 3)}, false},
	} {
		w := newWorld(t, source{}, c.runs)
		var got struct {
			Jobs []struct {
				Overdue bool
				Runs    []struct {
					Failures *int `json:"warning_failures"`
				}
			}
		}
		raw := w.get("/insights/v1/jobs", &got)
		if got.Jobs[0].Overdue != c.overdue || strings.Contains(raw, "accounts") {
			t.Errorf("%+v: %s", c.runs, raw)
		}
		if len(c.runs) == 2 && got.Jobs[0].Runs[1].Failures != nil {
			t.Errorf("three failures were said: %s", raw)
		}
	}
}

func TestWindows(t *testing.T) {
	w := newWorld(t, source{}, nil)
	for path, want := range map[string]string{
		"events": "2026-12-02 2026-12-29", "events?to=2027-01-05": "2026-12-02 2026-12-29",
		"events?from=2020-01-01": "2026-10-01 2026-12-29", "events?from=2026-12-01&to=2026-12-03": "2026-12-01 2026-12-03",
		"errors": "2026-12-03 2026-12-30", "feedback": "2026-10-12 2026-12-27",
	} {
		var got struct{ From, To string }
		w.get("/insights/v1/"+path, &got)
		if got.From+" "+got.To != want {
			t.Errorf("%s: %s to %s, want %s", path, got.From, got.To, want)
		}
	}
	for _, q := range []string{"from=tomorrow", "to=30/12/2026", "from=2026-12-20&to=2026-12-10"} {
		if rec := w.call("GET", "/insights/v1/events?"+q, w.token); rec.Code != 400 {
			t.Errorf("%s: %d", q, rec.Code)
		}
	}
}

func TestAgentNames(t *testing.T) {
	w := newWorld(t, source{}, nil)
	for _, name := range []string{"", "Sam Jones", "sam@example.com", "agent", "agent." + strings.Repeat("a", 60)} {
		if _, err := w.tokens.Make(context.Background(), name, ids.New()); err != insights.ErrAgent {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// Like everything that receives anything, it isn't there while collecting is off: no token is read
// and no address counted. A token couldn't be revoked then either, as the admin pages are gone too.
func TestNotThereWhileCollectingIsOff(t *testing.T) {
	w := newWorld(t, source{}, nil)
	on := false
	h := site.New(site.Options{Games: fstest.MapFS{}, Members: []site.Pages{w.api}, Collecting: func(context.Context) bool { return on }})
	call := func(path string) int {
		r := httptest.NewRequest("GET", "https://gameshed.fun"+path, nil)
		r.Header.Set("Authorization", "Bearer "+w.token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	for _, path := range paths {
		if code := call(path); code != 404 {
			t.Errorf("%s: %d", path, code)
		}
	}
	if len(w.store.Calls()) != 0 {
		t.Errorf("recorded %d", len(w.store.Calls()))
	}
	on = true
	if code := call(paths[0]); code != 200 {
		t.Errorf("with collecting on: %d", code)
	}
}
