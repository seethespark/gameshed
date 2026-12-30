package usage

import (
	"cmp"
	"slices"
	"time"

	"gameshed/internal/ids"
)

// Totals works out every period that can be worked out from these visits. held is the first day
// that is wholly held: a period is left alone unless the one before it starts on or after that day, so
// that a total already kept is never shrunk by what has since been deleted.
//
// It is pure: the same visits always give the same totals.
func Totals(visits []Visit, held time.Time) []Total {
	type key struct {
		game, period string
		start        time.Time
	}
	in := map[key][]Visit{}
	for _, v := range visits {
		for _, p := range []string{Day, Week, Month} {
			k := key{v.Game, p, Start(p, v.Day)}
			in[k] = append(in[k], v)
		}
	}
	var out []Total
	for k, vs := range in {
		before := Step(k.period, k.start, -1)
		if before.Before(held) {
			continue
		}
		earlier := accounts(in[key{k.game, k.period, before}])
		row := func(audience string, vs []Visit) Total {
			t := total(vs, earlier)
			t.Game, t.Period, t.Start, t.Audience = k.game, k.period, k.start, audience
			return t
		}
		out = append(out, row(All, vs))
		split := map[string][]Visit{}
		for _, v := range vs {
			split[v.Audience] = append(split[v.Audience], v)
		}
		// All or nothing: with one part left out, taking the others from the whole would give it back.
		small := false
		for _, part := range split {
			small = small || len(part) < MinimumGroup
		}
		if !small {
			for audience, part := range split {
				out = append(out, row(audience, part))
			}
		}
	}
	slices.SortFunc(out, Order)
	return out
}

// Order is by period, start, game and audience.
func Order(a, b Total) int {
	return cmp.Or(cmp.Compare(a.Period, b.Period), a.Start.Compare(b.Start), cmp.Compare(a.Game, b.Game), cmp.Compare(a.Audience, b.Audience))
}

func accounts(vs []Visit) map[ids.UUID]bool {
	out := map[ids.UUID]bool{}
	for _, v := range vs {
		if v.Audience == Player && !v.Account.IsZero() {
			out[v.Account] = true
		}
	}
	return out
}

func total(vs []Visit, earlier map[ids.UUID]bool) Total {
	t := Total{Visits: len(vs)}
	players := accounts(vs)
	returning := 0
	for a := range players {
		if earlier[a] {
			returning++
		}
	}
	t.Players, t.Returning = few(len(players)), few(returning)
	if len(vs) < MinimumGroup {
		t.TotalSeconds, t.MedianSeconds, t.MedianReadyMS, t.P95ReadyMS, t.ErrorVisits = Hidden, Hidden, Hidden, Hidden, Hidden
		return t
	}
	var seconds, ready []int
	for _, v := range vs {
		seconds = append(seconds, v.ActiveSeconds)
		t.TotalSeconds += v.ActiveSeconds
		if v.ReadyMS > 0 {
			ready = append(ready, v.ReadyMS)
		}
		if v.HadError {
			t.ErrorVisits++
		}
	}
	slices.Sort(seconds)
	slices.Sort(ready)
	t.MedianSeconds, t.MedianReadyMS, t.P95ReadyMS = median(seconds), Hidden, Hidden
	if len(ready) >= MinimumGroup {
		t.MedianReadyMS, t.P95ReadyMS = median(ready), ready[(len(ready)*95+99)/100-1] // nearest rank
	}
	return t
}

// few hides a count of one to four people.
func few(n int) int {
	if n > 0 && n < MinimumGroup {
		return Hidden
	}
	return n
}

func median(sorted []int) int {
	n := len(sorted)
	return (sorted[(n-1)/2] + sorted[n/2] + 1) / 2
}
