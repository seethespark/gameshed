package admin

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"gameshed/internal/messages"
	"gameshed/internal/usage"
)

// --- Usage ---

// shownPeriods is how many of each a game's own page goes back.
var shownPeriods = map[string]int{usage.Day: 30, usage.Week: 12, usage.Month: 12}

// figures are one game's totals for one period, in words.
type figures struct {
	Name, Path                           string // a game's, on the overview; a period's, on a game's page
	Visits                               int
	Players, Returning, Split, Mean, Mid string
	Ready, Slow, Errors                  string
}

type link struct {
	Name, Path string
	Here       bool
}

type usageData struct {
	Game, Label, Heading string // Game is empty on the overview
	Periods              []link
	Earlier, Later       string
	Back                 string
	Rows                 []figures
	Chart                *chart
	None                 bool // nothing at all was played
}

func usagePath(game, by string, at time.Time) string {
	q := url.Values{"by": {by}, "at": {at.Format(time.DateOnly)}}
	if game != "" {
		q.Set("game", game)
	}
	return "/admin/usage?" + q.Encode()
}

func periodName(by string, start time.Time) string {
	switch by {
	case usage.Week:
		return messages.Text("admin.usage.week_of", map[string]string{"day": start.Format("2 Jan 2006")})
	case usage.Month:
		return start.Format("January 2006")
	}
	return start.Format("2 Jan 2006")
}

// shortName is a period under the chart.
func shortName(by string, start time.Time) string {
	if by == usage.Month {
		return start.Format("Jan 2006")
	}
	return start.Format("2 Jan")
}

// games are the games by folder, as their gates were declared.
func (p *Pages) games() (folders []string, titles map[string]string) {
	titles = map[string]string{}
	for _, d := range p.Gates.Declared {
		if folder, ok := strings.CutPrefix(d.Key, "game."); ok {
			folders, titles[folder] = append(folders, folder), d.Title
		}
	}
	slices.SortFunc(folders, func(a, b string) int { return strings.Compare(titles[a], titles[b]) })
	return folders, titles
}

func (p *Pages) usage(v *visit) error {
	q := v.r.URL.Query()
	by := q.Get("by")
	if shownPeriods[by] == 0 {
		by = usage.Week
	}
	now := usage.Start(by, p.Usage.Today())
	at := now
	if d, err := time.Parse(time.DateOnly, q.Get("at")); err == nil && d.Year() >= 2000 && d.Before(now) {
		at = usage.Start(by, d)
	}
	folders, titles := p.games()
	game := q.Get("game")
	if _, ok := titles[game]; !ok {
		game = ""
	}
	n := 1
	if game != "" {
		n = shownPeriods[by]
	}
	totals, err := p.Usage.Report(v.r.Context(), by, usage.Step(by, at, 1-n), usage.Step(by, at, 1))
	if err != nil {
		return err
	}
	find := func(game string, start time.Time) map[string]usage.Total {
		out := map[string]usage.Total{}
		for _, t := range totals {
			if t.Game == game && t.Start.Equal(start) {
				out[t.Audience] = t
			}
		}
		return out
	}

	d := usageData{Game: game, Label: periodName(by, at), Earlier: usagePath(game, by, usage.Step(by, at, -1))}
	if at.Before(now) {
		d.Later = usagePath(game, by, usage.Step(by, at, 1))
	}
	for _, x := range []string{usage.Day, usage.Week, usage.Month} {
		d.Periods = append(d.Periods, link{messages.Text("admin.usage.by_"+x, nil), usagePath(game, x, at), x == by})
	}
	pg := page{}
	if game == "" {
		for _, f := range folders {
			row := words(find(f, at))
			row.Name, row.Path = titles[f], usagePath(f, by, at)
			d.Rows = append(d.Rows, row)
		}
	} else {
		pg.Title = titles[game]
		d.Back = usagePath("", by, at)
		d.Heading = messages.Text("admin.usage.visits_by_"+by, nil)
		var bars []point
		for i := n - 1; i >= 0; i-- {
			start := usage.Step(by, at, -i)
			of := find(game, start)
			bars = append(bars, point{shortName(by, start), periodName(by, start), of[usage.All].Visits})
			if of[usage.All].Visits > 0 {
				row := words(of)
				row.Name = periodName(by, start)
				d.Rows = append([]figures{row}, d.Rows...)
			}
		}
		d.Chart = draw(bars)
		d.None = len(d.Rows) == 0
	}
	pg.Data = d
	return p.draw(v, http.StatusOK, "usage", pg)
}

// words puts one period's totals into words.
func words(of map[string]usage.Total) figures {
	t := of[usage.All]
	none := messages.Text("admin.usage.none", nil)
	f := figures{Visits: t.Visits, Players: none, Returning: none, Split: none, Mean: none, Mid: none, Ready: none, Slow: none, Errors: none}
	if t.Visits == 0 {
		return f
	}
	people := func(n int) string {
		if n == usage.Hidden {
			return messages.Text("admin.usage.few", nil)
		}
		return strconv.Itoa(n)
	}
	f.Players, f.Returning = people(t.Players), people(t.Returning)
	var parts []string
	for _, a := range []string{usage.Player, usage.Child, usage.Visitor} {
		if part, ok := of[a]; ok {
			parts = append(parts, messages.Text("admin.usage.split."+a, map[string]string{"count": strconv.Itoa(part.Visits)}))
		}
	}
	f.Split = strings.Join(parts, ", ")
	if f.Split == "" {
		f.Split = messages.Text("admin.usage.not_split", nil)
	}
	few := messages.Text("admin.usage.too_few", nil)
	say := func(n int, as func(int) string) string {
		if n == usage.Hidden {
			return few
		}
		return as(n)
	}
	f.Mid, f.Ready, f.Slow = say(t.MedianSeconds, length), say(t.MedianReadyMS, wait), say(t.P95ReadyMS, wait)
	f.Mean = say(t.TotalSeconds, func(total int) string { return length((total + t.Visits/2) / t.Visits) })
	f.Errors = say(t.ErrorVisits, func(n int) string { return fmt.Sprintf("%.1f%%", 100*float64(n)/float64(t.Visits)) })
	return f
}

// length is a time played.
func length(seconds int) string {
	if seconds < 60 {
		return fmt.Sprintf("%d s", seconds)
	}
	return fmt.Sprintf("%d min %02d s", seconds/60, seconds%60)
}

// wait is a time to load.
func wait(ms int) string { return fmt.Sprintf("%.2f s", float64(ms)/1000) }

// --- The chart ---

// A bar chart drawn here, so that the page needs no script. The sizes are in the drawing's own
// units, which on a phone are about one to a pixel.
const (
	chartWidth, chartHeight  = 360, 190
	left, right, top, bottom = 40, 4, 10, 24
	widestBar, betweenBars   = 24, 2
	roundedTop               = 4.0
)

type point struct {
	Short, Long string
	Value       int
}

type chart struct {
	Width, Height, Left, Right, Base int
	Grid                             []mark // lines across, with their values
	Bars                             []mark
	Labels                           []mark // a few periods along the bottom
}

type mark struct {
	X, Y   float64
	Path   string
	Text   string
	Anchor string
}

// ceiling is a round number at least as big as n, and even, so that half of it is whole.
func ceiling(n int) int {
	for scale := 1; ; scale *= 10 {
		for _, step := range []int{2, 4, 6, 10} {
			if step*scale >= n {
				return step * scale
			}
		}
	}
}

func draw(points []point) *chart {
	most := 0
	for _, p := range points {
		most = max(most, p.Value)
	}
	most = ceiling(most)
	const base = chartHeight - bottom
	height := func(v int) float64 { return float64(v) / float64(most) * float64(base-top) }
	c := &chart{Width: chartWidth, Height: chartHeight, Left: left, Right: chartWidth - right, Base: base}
	for _, v := range []int{0, most / 2, most} {
		c.Grid = append(c.Grid, mark{Y: base - height(v), Text: strconv.Itoa(v)})
	}
	band := float64(chartWidth-left-right) / float64(len(points))
	width := min(band-betweenBars, widestBar)
	for i, p := range points {
		x := left + band*float64(i) + (band-width)/2
		if p.Value > 0 {
			h := max(height(p.Value), 1)
			r := min(roundedTop, h, width/2)
			// Rounded at the top, square where it stands.
			c.Bars = append(c.Bars, mark{Text: p.Long + ": " + strconv.Itoa(p.Value), Path: fmt.Sprintf("M%.1f %dV%.1fq0 %.1f %.1f %.1fh%.1fq%.1f 0 %.1f %.1fV%dz",
				x, base, base-h+r, -r, r, -r, width-2*r, r, r, r, base)})
		}
	}
	for _, i := range []int{0, len(points) / 2, len(points) - 1} {
		m := mark{X: left + band*(float64(i)+.5), Y: chartHeight - 6, Text: points[i].Short, Anchor: "middle"}
		switch i {
		case 0:
			m.X, m.Anchor = left, "start"
		case len(points) - 1:
			m.X, m.Anchor = chartWidth-right, "end"
		}
		c.Labels = append(c.Labels, m)
	}
	return c
}

// --- Errors ---

type faultView struct {
	usage.Known
	Where string
}

func (p *Pages) errors(v *visit) error {
	faults, err := p.Usage.Faults(v.r.Context())
	if err != nil {
		return err
	}
	_, titles := p.games()
	var out []faultView
	for _, f := range faults {
		where := titles[f.Game]
		if f.Game == "" {
			where = messages.Text("admin.errors.server", nil)
		}
		out = append(out, faultView{f, where})
	}
	return p.draw(v, http.StatusOK, "errors", page{Data: out})
}
