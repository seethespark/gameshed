package insights

// What is answered. Every function here is pure: rows in, answer out. Each figure is for one fixed
// day or week, and no total of them is ever answered beside them, so a figure that is held back
// can't be got by subtraction, however the window is chosen.

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"

	"gameshed/internal/usage"
)

// Window is the days asked about, both of them included, as midnight UTC.
type Window struct{ From, To time.Time }

// span is how one endpoint reads from and to.
type span struct {
	usual, most int  // days
	closed      bool // only days that are over: a count of today's would show each thing as it happened
}

var (
	daysSpan  = span{28, 90, true}
	weeksSpan = span{84, 371, true}
	stateSpan = span{28, 90, false}
)

// window reads from and to, each a date or empty. A window reaching too far is cut.
func window(from, to string, today time.Time, s span) (Window, error) {
	latest := today
	if s.closed {
		latest = today.AddDate(0, 0, -1)
	}
	w := Window{To: latest}
	var err error
	if to != "" {
		if w.To, err = time.Parse(time.DateOnly, to); err != nil {
			return w, ErrWindow
		}
	}
	if w.To.After(latest) {
		w.To = latest
	}
	w.From = w.To.AddDate(0, 0, 1-s.usual)
	if from != "" {
		if w.From, err = time.Parse(time.DateOnly, from); err != nil || w.From.After(w.To) {
			return w, ErrWindow
		}
	}
	if first := w.To.AddDate(0, 0, 1-s.most); w.From.Before(first) {
		w.From = first
	}
	return w, nil
}

// shown is a figure, or nil where showing it would speak of fewer than MinimumGroup. None at all
// speaks of nobody.
func shown(count, people int) *int {
	if count == 0 {
		return &count
	}
	if min(count, people) < MinimumGroup {
		return nil
	}
	return &count
}

// Passkeys are left out: only administrators have them, so any figure would be one or two people's
// days, and never five.
//
// The events, and for how many days back every one of each is still held: a day with some deleted
// would look quieter than it was, and two looks at it would differ by what went.
var events = []struct {
	name string
	held int
}{
	{"joined", 90}, {"joined_google", 90}, {"confirmed", 90}, {"signed_in", 90}, {"signed_in_google", 90},
	{"google_connected", 90}, {"google_failed", 90}, {"child_added", 90}, {"family_joined", 90},
	{"handover_asked", 90}, {"handed_over", 90}, {"kept_out_refused", 90},
	{"family_made", 90}, {"concern_raised", 90}, {"concern_resolved", 90},
	// A room is deleted 30 days after it ends.
	{"rooms_made", 30}, {"rooms_finished", 30}, {"rooms_reconnected", 90},
	{"friends_made_link", 90}, {"friends_made_game", 90},
	{"invitations_sent", 90}, {"invitations_joined", 90}, {"rooms_by_invitation", 90},
}

const visitsHeld = usage.KeepDays

// held is the first day from which everything kept for days days is still there.
func held(today time.Time, days int) time.Time { return today.AddDate(0, 0, 1-days) }

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func date(t time.Time) string { return t.Format(time.DateOnly) }

type dayCount struct {
	Day   string `json:"day"`
	Count *int   `json:"count"` // null: from 1 to 4, or too few people
}

type eventAnswer struct {
	Event string     `json:"event"`
	Since string     `json:"since"` // nothing before this day is answered
	Days  []dayCount `json:"days"`  // a day that isn't listed had none
}

type gameDay struct {
	Day     string `json:"day"`
	Visits  *int   `json:"visits"`
	ReadyMS *int   `json:"median_ready_ms"`
}

type gameAnswer struct {
	Game string    `json:"game"`
	Days []gameDay `json:"days"`
}

type eventsAnswer struct {
	From    string        `json:"from"`
	To      string        `json:"to"`
	Minimum int           `json:"minimum_group"`
	Events  []eventAnswer `json:"events"`
	Games   []gameAnswer  `json:"games_played"`
}

var folder = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

func answerEvents(w Window, today time.Time, counts []Count, plays []Plays) eventsAnswer {
	a := eventsAnswer{From: date(w.From), To: date(w.To), Minimum: MinimumGroup, Events: []eventAnswer{}, Games: []gameAnswer{}}
	slices.SortFunc(counts, func(x, y Count) int { return x.Day.Compare(y.Day) })
	for _, e := range events { // only these names are ever answered, whatever was recorded
		since := later(w.From, held(today, e.held))
		ea := eventAnswer{Event: e.name, Since: date(since), Days: []dayCount{}}
		for _, c := range counts {
			if c.Event == e.name && !c.Day.Before(since) && !c.Day.After(w.To) {
				ea.Days = append(ea.Days, dayCount{date(c.Day), shown(c.Count, c.People)})
			}
		}
		a.Events = append(a.Events, ea)
	}
	since := later(w.From, held(today, visitsHeld))
	slices.SortFunc(plays, func(x, y Plays) int { return cmp.Or(cmp.Compare(x.Game, y.Game), x.Day.Compare(y.Day)) })
	for _, p := range plays {
		if !folder.MatchString(p.Game) || p.Day.Before(since) || p.Day.After(w.To) {
			continue
		}
		if n := len(a.Games); n == 0 || a.Games[n-1].Game != p.Game {
			a.Games = append(a.Games, gameAnswer{Game: p.Game, Days: []gameDay{}})
		}
		d := gameDay{Day: date(p.Day), Visits: shown(p.Visits, p.Visits)}
		if d.Visits != nil && len(p.Ready) >= MinimumGroup {
			slices.Sort(p.Ready)
			n := len(p.Ready)
			median := (p.Ready[(n-1)/2] + p.Ready[n/2] + 1) / 2
			d.ReadyMS = &median
		}
		g := &a.Games[len(a.Games)-1]
		g.Days = append(g.Days, d)
	}
	return a
}

type feedbackGroup struct {
	Week     string   `json:"week"` // its Monday
	Page     string   `json:"page"` // a game's folder, or "shed"
	Build    string   `json:"build"`
	Ratings  *int     `json:"ratings"` // null: too few gave a face to say
	Average  *float64 `json:"average"`
	Comments []string `json:"comments"` // empty unless enough people wrote one
}

type feedbackAnswer struct {
	From    string          `json:"from"`
	To      string          `json:"to"`
	Minimum int             `json:"minimum_group"`
	Groups  []feedbackGroup `json:"groups"`
}

const mostComments = 20 // for one group

// weeks are the whole weeks inside a window: from is the first Monday, and to the day after the
// last Sunday.
func weeks(w Window) (from, to time.Time) {
	from = usage.Start(usage.Week, w.From)
	if from.Before(w.From) {
		from = from.AddDate(0, 0, 7)
	}
	return from, usage.Start(usage.Week, w.To.AddDate(0, 0, 1))
}

var hexBuild = regexp.MustCompile(`^[0-9a-f]{0,40}$`)

func buildOf(s string) string {
	if !hexBuild.MatchString(s) {
		return ""
	}
	return s
}

// answerFeedback groups by week, page and build, and no other way: a second way of cutting the
// same feedback would give back by subtraction what the first held back.
func answerFeedback(w Window, given []Given) feedbackAnswer {
	from, to := weeks(w)
	a := feedbackAnswer{From: date(from), To: date(to.AddDate(0, 0, -1)), Minimum: MinimumGroup, Groups: []feedbackGroup{}}
	type key struct {
		week        time.Time
		page, build string
	}
	groups := map[key][]Given{}
	for _, f := range given {
		day := usage.UKDay(f.At)
		if day.Before(from) || !day.Before(to) {
			continue
		}
		page := f.Game
		if page == "" {
			page = "shed"
		}
		if !folder.MatchString(page) {
			continue
		}
		k := key{usage.Start(usage.Week, day), page, buildOf(f.Build)}
		groups[k] = append(groups[k], f)
	}
	for k, all := range groups {
		// People, not things said: one person may say several. Somebody since deleted adds nothing.
		everyone, rating, writing := map[any]bool{}, map[any]bool{}, map[any]bool{}
		var comments []string
		sum, count := 0, 0
		for _, f := range all {
			if !f.Account.IsZero() {
				everyone[f.Account] = true
			}
			if f.Score > 0 {
				sum, count = sum+f.Score, count+1
				if !f.Account.IsZero() {
					rating[f.Account] = true
				}
			}
			if f.Comment != "" && !f.Account.IsZero() {
				writing[f.Account] = true
				if c := Redact(f.Comment); c != "" {
					comments = append(comments, c)
				}
			}
		}
		if len(everyone) < MinimumGroup {
			continue
		}
		g := feedbackGroup{Week: date(k.week), Page: k.page, Build: k.build, Comments: []string{}}
		if len(rating) >= MinimumGroup {
			mean := float64(int(float64(sum)/float64(count)*10+0.5)) / 10
			g.Ratings, g.Average = &count, &mean
		}
		if len(writing) >= MinimumGroup {
			slices.Sort(comments) // the order they came in would say who wrote when
			g.Comments = append(g.Comments, comments[:min(len(comments), mostComments)]...)
		}
		if g.Ratings != nil || len(g.Comments) > 0 {
			a.Groups = append(a.Groups, g)
		}
	}
	slices.SortFunc(a.Groups, func(x, y feedbackGroup) int {
		return cmp.Or(cmp.Compare(x.Week, y.Week), cmp.Compare(x.Page, y.Page), cmp.Compare(x.Build, y.Build))
	})
	return a
}

type fault struct {
	Fingerprint string `json:"fingerprint"`
	Route       string `json:"route"` // a game's page, or "server"
	Kind        string `json:"kind"`  // the JavaScript error's name or "panic", or empty
	Position    string `json:"position"`
	Build       string `json:"build"`
	Browser     string `json:"browser"`
	Count       int    `json:"count"`
	First       string `json:"first_seen"`
	Last        string `json:"last_seen"`
}

type errorsAnswer struct {
	From    string  `json:"from"`
	To      string  `json:"to"`
	Minimum int     `json:"minimum_group"`
	Errors  []fault `json:"errors"`
	Rarer   int     `json:"rarer"` // kinds of fault seen too few times to show
}

const mostFaults = 100

// The words of an error can't be passed on: anybody can send one, saying anything. Only a name from
// this list is.
var errorKind = regexp.MustCompile(`^(?:Uncaught )?(TypeError|ReferenceError|RangeError|SyntaxError|URIError|EvalError|AggregateError|InternalError|SecurityError|NotFoundError|NotAllowedError|InvalidStateError|QuotaExceededError|AbortError|NetworkError|NotSupportedError|panic)\b`)

var position = regexp.MustCompile(`^((index\.html|lib/shed\.js|lib/multiplayer\.js)(:[0-9]{1,8}){2}|((internal|cmd)/([a-z0-9_]+/)*)?[a-z0-9_]+\.go:[0-9]{1,8})$`)

var fingerprint = regexp.MustCompile(`^[0-9a-f]{1,64}$`)

var browsers = []string{"Chrome", "Edge", "Firefox", "Safari", "Samsung", "Opera", "server", "other"}

func answerErrors(w Window, broken []Broken) errorsAnswer {
	a := errorsAnswer{From: date(w.From), To: date(w.To), Minimum: MinimumGroup, Errors: []fault{}}
	slices.SortFunc(broken, func(x, y Broken) int {
		return cmp.Or(cmp.Compare(y.Count, x.Count), cmp.Compare(x.Fingerprint, y.Fingerprint))
	})
	for _, b := range broken {
		if b.Last.Before(w.From) || b.Last.After(w.To) || !fingerprint.MatchString(b.Fingerprint) {
			continue
		}
		if b.Count < MinimumGroup {
			a.Rarer++
			continue
		}
		if len(a.Errors) == mostFaults {
			continue
		}
		f := fault{Fingerprint: b.Fingerprint, Route: "server", Build: buildOf(b.Build), Browser: "other", Count: b.Count, First: date(b.First), Last: date(b.Last)}
		if b.Game != "" {
			f.Route = ""
			if folder.MatchString(b.Game) {
				f.Route = "/" + b.Game + "/"
			}
		}
		if m := errorKind.FindStringSubmatch(b.Message); m != nil {
			f.Kind = m[1]
		}
		if position.MatchString(b.Position) && !strings.Contains(b.Position, "..") {
			f.Position = b.Position
		}
		if slices.Contains(browsers, b.Browser) {
			f.Browser = b.Browser
		}
		a.Errors = append(a.Errors, f)
	}
	return a
}

// Run is one go of the daily deleting.
type Run struct {
	Started  time.Time
	Finished *time.Time
	// WarningFailures is how many households' warning emails didn't go.
	WarningFailures int
}

type runAnswer struct {
	Started  string  `json:"started_at"`
	Finished *string `json:"finished_at"`
	Failures *int    `json:"warning_failures"` // null: from 1 to 4
}

type job struct {
	Job string `json:"job"`
	// Overdue is that no run has finished in the last 26 hours.
	Overdue bool        `json:"overdue"`
	Last    *string     `json:"last_finished_at"`
	Runs    []runAnswer `json:"runs"`
}

type jobsAnswer struct {
	From string `json:"from"`
	To   string `json:"to"`
	Jobs []job  `json:"jobs"`
}

const overdueAfter = 26 * time.Hour

func stamp(t time.Time) string { return t.UTC().Truncate(time.Second).Format(time.RFC3339) }

func stampOf(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := stamp(*t)
	return &s
}

// answerJobs takes the runs newest first. Overdue doesn't depend on the window.
func answerJobs(w Window, now time.Time, runs []Run) jobsAnswer {
	j := job{Job: "deletion", Overdue: true, Runs: []runAnswer{}}
	for _, r := range runs {
		if r.Finished != nil && j.Last == nil {
			j.Last, j.Overdue = stampOf(r.Finished), now.Sub(*r.Finished) > overdueAfter
		}
		if day := usage.UKDay(r.Started); day.Before(w.From) || day.After(w.To) {
			continue
		}
		j.Runs = append(j.Runs, runAnswer{stamp(r.Started), stampOf(r.Finished), shown(r.WarningFailures, r.WarningFailures)})
	}
	return jobsAnswer{date(w.From), date(w.To), []job{j}}
}

type build struct {
	Build     string  `json:"build"`
	Committed *string `json:"committed_at"`
}

type deploy struct {
	build
	FirstSeen string `json:"first_seen_at"`
}

type deploysAnswer struct {
	From    string   `json:"from"`
	To      string   `json:"to"`
	Running *build   `json:"running"` // null if the host doesn't say
	Deploys []deploy `json:"deploys"`
}

func answerDeploys(w Window, running string, committed *time.Time, seen []Deploy) deploysAnswer {
	a := deploysAnswer{From: date(w.From), To: date(w.To), Deploys: []deploy{}}
	if running != "" {
		a.Running = &build{running, stampOf(committed)}
	}
	for _, d := range seen {
		a.Deploys = append(a.Deploys, deploy{build{d.Build, stampOf(d.Committed)}, stamp(d.FirstSeen)})
	}
	return a
}
