package usage_test

import (
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/usage"
)

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestUKDaysAndPeriods(t *testing.T) {
	for at, want := range map[string]string{
		"2026-06-30T23:30:00Z": "2026-07-01", // summer time: already tomorrow here
		"2026-12-30T23:30:00Z": "2026-12-30",
		"2026-03-29T00:30:00Z": "2026-03-29",
	} {
		now, _ := time.Parse(time.RFC3339, at)
		if got := usage.UKDay(now); got != day(want) {
			t.Errorf("UKDay(%s) = %s, want %s", at, got, want)
		}
	}
	for _, c := range []struct{ period, in, start, next string }{
		{usage.Day, "2026-12-30", "2026-12-30", "2026-12-31"},
		{usage.Week, "2027-01-03", "2026-12-28", "2027-01-04"}, // a Sunday
		{usage.Week, "2026-12-28", "2026-12-28", "2027-01-04"}, // a Monday
		{usage.Month, "2026-12-30", "2026-12-01", "2027-01-01"},
	} {
		s := usage.Start(c.period, day(c.in))
		if s != day(c.start) || usage.Step(c.period, s, 1) != day(c.next) {
			t.Errorf("%s of %s: %s then %s", c.period, c.in, s, usage.Step(c.period, s, 1))
		}
	}
}

func find(ts []usage.Total, period, start, audience string) (usage.Total, bool) {
	for _, t := range ts {
		if t.Period == period && t.Start == day(start) && t.Audience == audience && t.Game == "moth" {
			return t, true
		}
	}
	return usage.Total{}, false
}

func visit(on, audience string, account ids.UUID, seconds, ready int, broke bool) usage.Visit {
	return usage.Visit{ID: ids.New(), Game: "moth", Day: day(on), Audience: audience, Account: account, ActiveSeconds: seconds, ReadyMS: ready, HadError: broke}
}

func TestTotalsCountEachPlayerOnce(t *testing.T) {
	var players []ids.UUID
	for range 6 {
		players = append(players, ids.New())
	}
	var vs []usage.Visit
	for _, p := range players { // last week
		vs = append(vs, visit("2026-12-15", usage.Player, p, 100, 1000, false))
	}
	for i, p := range players[:5] { // this week, on two days each
		vs = append(vs, visit("2026-12-22", usage.Player, p, 10*(i+1), 100*(i+1), i == 0))
		vs = append(vs, visit("2026-12-23", usage.Player, p, 10*(i+1), 100*(i+1), false))
	}
	for range 5 {
		vs = append(vs, visit("2026-12-23", usage.Visitor, ids.UUID{}, 600, 0, false))
	}
	ts := usage.Totals(vs, day("2026-10-01"))
	week, ok := find(ts, usage.Week, "2026-12-21", usage.All)
	want := usage.Total{Game: "moth", Period: usage.Week, Start: day("2026-12-21"), Audience: usage.All,
		Visits: 15, Players: 5, Returning: 5, TotalSeconds: 3300, MedianSeconds: 40, MedianReadyMS: 300, P95ReadyMS: 500, ErrorVisits: 1}
	if !ok || week != want {
		t.Errorf("week = %+v, want %+v", week, want)
	}
	if p, ok := find(ts, usage.Week, "2026-12-21", usage.Player); !ok || p.Visits != 10 || p.MedianSeconds != 30 {
		t.Errorf("the players' share = %+v, %v", p, ok)
	}
	// Days aren't added up to make weeks: five players, not ten.
	if d, _ := find(ts, usage.Day, "2026-12-23", usage.All); d.Players != 5 || d.Returning != 5 || d.Visits != 10 {
		t.Errorf("day = %+v", d)
	}
	if m, _ := find(ts, usage.Month, "2026-12-01", usage.All); m.Players != 6 || m.Visits != 21 {
		t.Errorf("month = %+v", m)
	}
}

// Small numbers must not say what one person did.
func TestSmallNumbersAreNotSaid(t *testing.T) {
	one := ids.New()
	vs := []usage.Visit{visit("2026-12-22", usage.Player, one, 321, 1234, true)}
	for range 3 {
		vs = append(vs, visit("2026-12-22", usage.Visitor, ids.UUID{}, 60, 500, false))
	}
	ts := usage.Totals(vs, day("2026-10-01"))
	got, _ := find(ts, usage.Day, "2026-12-22", usage.All)
	h := usage.Hidden
	if got.Visits != 4 || got.Players != h || got.TotalSeconds != h || got.MedianSeconds != h || got.MedianReadyMS != h || got.P95ReadyMS != h || got.ErrorVisits != h {
		t.Errorf("four visits = %+v", got)
	}
	for range 10 {
		vs = append(vs, visit("2026-12-22", usage.Visitor, ids.UUID{}, 60, 500, false))
	}
	vs = append(vs, visit("2026-12-22", usage.Child, ids.UUID{}, 999, 500, false))
	ts = usage.Totals(vs, day("2026-10-01"))
	for _, a := range []string{usage.Player, usage.Child, usage.Visitor} {
		// One child among many: no part is given, or the child's would be the rest.
		if x, ok := find(ts, usage.Day, "2026-12-22", a); ok {
			t.Errorf("%s was split out: %+v", a, x)
		}
	}
	if got, _ := find(ts, usage.Day, "2026-12-22", usage.All); got.MedianSeconds != 60 || got.Players != h {
		t.Errorf("all = %+v", got)
	}
}

// Once a period's visits may have been deleted, what was kept for it is left alone.
func TestOnlyWhollyHeldPeriodsAreWorkedOut(t *testing.T) {
	vs := []usage.Visit{visit("2026-10-05", usage.Visitor, ids.UUID{}, 1, 1, false), visit("2026-12-22", usage.Visitor, ids.UUID{}, 1, 1, false)}
	ts := usage.Totals(vs, day("2026-10-02"))
	if _, ok := find(ts, usage.Month, "2026-10-01", usage.All); ok {
		t.Error("October, part of which is gone, was worked out again")
	}
	if _, ok := find(ts, usage.Week, "2026-10-05", usage.All); ok {
		t.Error("a week whose week before is partly gone would lose who came back")
	}
	for _, c := range [][2]string{{usage.Day, "2026-10-05"}, {usage.Month, "2026-12-01"}} {
		if _, ok := find(ts, c[0], c[1], usage.All); !ok {
			t.Errorf("no %s from %s", c[0], c[1])
		}
	}
}
