package admin

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"gameshed/internal/feedback"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
)

// --- Feedback and concerns (specs/feedback.md) ---

const (
	feedbackShown = 200
	concernsShown = 100
	monthsShown   = 6
)

type score struct {
	Name, Average, Path string
	Count               int
}

type said struct {
	Game, Comment, Who string
	Score              int
	At                 time.Time
}

type feedbackData struct {
	Choose []link
	Games  []score // the average for each game, over the months shown
	Months []score // and month by month, for what was chosen
	Said   []said
	// Stars is how many each game has, the most first. Counted is false where there are no stars.
	Stars   []score
	Counted bool
}

func average(sum, count int) string {
	if count == 0 {
		return "–"
	}
	return strconv.FormatFloat(float64(sum)/float64(count), 'f', 1, 64)
}

func (p *Pages) feedback(v *visit) error {
	ctx, game := v.r.Context(), v.r.URL.Query().Get("game")
	folders, titles := p.games()
	name := func(folder string) string {
		if folder == "" {
			return messages.Text("admin.feedback.shed", nil)
		}
		if t := titles[folder]; t != "" {
			return t
		}
		return folder
	}
	if game != "" && game != feedback.Shed && !slices.Contains(folders, game) {
		notFound(v.w)
		return nil
	}
	now := p.Feedback.Now().In(london)
	first := time.Date(now.Year(), now.Month()-monthsShown+1, 1, 0, 0, 0, 0, london)
	months, err := p.Feedback.Store.Months(ctx, first)
	if err != nil {
		return err
	}
	list, err := p.Feedback.Store.List(ctx, game, feedbackShown)
	if err != nil {
		return err
	}
	d := feedbackData{Choose: []link{{messages.Text("admin.feedback.all", nil), "/admin/feedback", game == ""},
		{name(""), "/admin/feedback?game=" + feedback.Shed, game == feedback.Shed}}}
	for _, f := range folders {
		d.Choose = append(d.Choose, link{name(f), "/admin/feedback?game=" + f, game == f})
	}
	chosen := func(folder string) bool {
		return game == "" || folder == game || game == feedback.Shed && folder == ""
	}
	for _, f := range append([]string{""}, folders...) {
		var sum, count int
		for _, m := range months {
			if m.Game == f {
				sum, count = sum+m.Sum, count+m.Count
			}
		}
		if count > 0 && chosen(f) {
			path := f
			if f == "" {
				path = feedback.Shed
			}
			d.Games = append(d.Games, score{name(f), average(sum, count), "/admin/feedback?game=" + path, count})
		}
	}
	for i := range monthsShown {
		month := time.Date(first.Year(), first.Month()+time.Month(i), 1, 0, 0, 0, 0, time.UTC)
		var sum, count int
		for _, m := range months {
			if chosen(m.Game) && m.Month.Equal(month) {
				sum, count = sum+m.Sum, count+m.Count
			}
		}
		d.Months = append(d.Months, score{Name: month.Format("January 2006"), Average: average(sum, count), Count: count})
	}
	for _, f := range list {
		who := f.Nickname
		switch {
		case f.Child:
			who = messages.Text("admin.feedback.child", nil)
		case who == "":
			who = messages.Text("admin.feedback.gone", nil)
		}
		d.Said = append(d.Said, said{name(f.Game), f.Comment, who, f.Score, f.At})
	}
	if p.Stars != nil {
		// Fresh, not the minute-old order of the shelf.
		standings, err := p.Stars.Store.Standings(ctx)
		if err != nil {
			return err
		}
		d.Counted = true
		for _, s := range standings {
			if s.Stars > 0 && chosen(s.Game) {
				d.Stars = append(d.Stars, score{Name: name(s.Game), Count: s.Stars, Path: "/admin/feedback?game=" + s.Game})
			}
		}
		slices.SortStableFunc(d.Stars, func(a, b score) int { return b.Count - a.Count })
	}
	return p.draw(v, http.StatusOK, "feedback", page{Data: d})
}

type inRoom struct {
	Name, Account, Joined, Left string
	Maker, Waiting              bool
	Seat                        int
}

type concern struct {
	feedback.Concern
	What, GameName, Account string // Account is the address of whoever said it, on the accounts page
	Players                 []inRoom
}

func (p *Pages) concerns(v *visit) error { return p.drawConcerns(v, http.StatusOK, "") }

func (p *Pages) drawConcerns(v *visit, status int, trouble string) error {
	all, err := p.Feedback.Store.Concerns(v.r.Context(), concernsShown)
	if err != nil {
		return err
	}
	_, titles := p.games()
	// The accounts page is only linked for somebody who may open it.
	account := func(id ids.UUID) string {
		if id.IsZero() || !slices.Contains(v.may, AccountsManage) {
			return ""
		}
		return "/admin/accounts?account=" + id.String()
	}
	at := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.In(london).Format("2 Jan, 15:04")
	}
	var out []concern
	for _, c := range all {
		x := concern{Concern: c, What: messages.Text("concern.kind."+c.Kind, nil), GameName: titles[c.Game], Account: account(c.By)}
		if x.GameName == "" {
			x.GameName = c.Game
		}
		for _, pl := range c.Players {
			x.Players = append(x.Players, inRoom{Name: strings.TrimSpace(pl.Name), Account: account(pl.Account), Maker: pl.Maker,
				Waiting: pl.Seat < 0, Seat: pl.Seat + 1, Joined: at(pl.Admitted), Left: at(pl.Left)})
		}
		out = append(out, x)
	}
	return p.draw(v, status, "concerns", page{Problem: trouble, Data: out, Keep: slices.Contains(v.may, EvidenceManage)})
}

func (p *Pages) resolveConcern(v *visit) error {
	id, err := ids.ParseUUID(v.form("concern"))
	if err != nil {
		err = feedback.ErrNotFound
	} else {
		err = p.Feedback.Resolve(v.r.Context(), id, v.who.ID, v.form("note"))
	}
	if err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawConcerns(v, http.StatusUnprocessableEntity, trouble)
	}
	return v.back("concerns", "resolved")
}
