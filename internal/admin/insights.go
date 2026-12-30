package admin

import (
	"errors"
	"net/http"

	"gameshed/internal/ids"
	"gameshed/internal/insights"
	"gameshed/internal/messages"
)

// --- Tokens for the Insights API (specs/insights.md) ---

type insightsData struct {
	Tokens []insightsToken
	Secret string // a new token, shown this once
}

type insightsToken struct {
	insights.Token
	State string
}

func (p *Pages) insights(v *visit) error { return p.drawInsights(v, http.StatusOK, "", "") }

func (p *Pages) drawInsights(v *visit, status int, secret, trouble string) error {
	all, err := p.Insights.List(v.r.Context())
	if err != nil {
		return err
	}
	now := p.Insights.Now()
	d := insightsData{Secret: secret}
	for _, t := range all {
		state := "live"
		switch {
		case t.Revoked != nil:
			state = "revoked"
		case !t.Live(now):
			state = "ended"
		}
		d.Tokens = append(d.Tokens, insightsToken{t, messages.Text("admin.insights."+state, nil)})
	}
	return p.draw(v, status, "insights", page{Problem: trouble, Data: d})
}

func (p *Pages) makeToken(v *visit) error {
	secret, err := p.Insights.Make(v.r.Context(), v.form("agent"), v.who.ID)
	if err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawInsights(v, http.StatusUnprocessableEntity, "", trouble)
	}
	return p.drawInsights(v, http.StatusOK, secret, "")
}

func (p *Pages) revokeToken(v *visit) error {
	id, err := ids.ParseUUID(v.form("token"))
	if err == nil {
		err = p.Insights.Revoke(v.r.Context(), id)
	}
	// Revoked already, perhaps by a second click: the page shows it either way.
	if err != nil && !errors.Is(err, insights.ErrNotFound) && !id.IsZero() {
		return err
	}
	return v.back("insights", "revoked")
}
