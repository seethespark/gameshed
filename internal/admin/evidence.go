package admin

import (
	"context"
	"net/http"
	"slices"
	"time"

	"gameshed/internal/evidence"
	"gameshed/internal/feedback"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
)

// --- Keeping evidence, and keeping people out (specs/evidence.md) ---

type aboutConcern struct {
	ID   ids.UUID
	What string
	At   time.Time
}

type keepData struct {
	aboutConcern
	People []evidence.Candidate
	Held   bool // there is already a copy for this concern
}

type heldStep struct {
	At          time.Time
	Who, Action string
	Reason      string
}

type heldRow struct {
	evidence.Hold
	About   *aboutConcern // nil once the concern has gone
	Steps   []heldStep
	Reasons []string
	From    string // where it ends now, sent back so that two presses extend once
}

type evidenceData struct {
	Live  []heldRow
	Ended []heldRow
}

func (p *Pages) about(ctx context.Context, c feedback.Concern) aboutConcern {
	return aboutConcern{ID: c.ID, What: messages.Text("concern.kind."+c.Kind, nil), At: c.At}
}

func (p *Pages) askToKeep(v *visit) error {
	id, err := ids.ParseUUID(v.r.URL.Query().Get("concern"))
	if err != nil {
		return p.evidenceTrouble(v, feedback.ErrNotFound)
	}
	ctx := v.r.Context()
	c, err := p.Feedback.Store.Concern(ctx, id)
	if err != nil {
		return p.evidenceTrouble(v, err)
	}
	holds, err := p.Evidence.Store.List(ctx, p.Evidence.Now())
	if err != nil {
		return err
	}
	return p.draw(v, http.StatusOK, "evidence-keep", page{Data: keepData{aboutConcern: p.about(ctx, c), People: evidence.In(c),
		Held: slices.ContainsFunc(holds, func(h evidence.Hold) bool { return h.Concern == c.ID })}})
}

func (p *Pages) keepEvidence(v *visit) error {
	id, err := ids.ParseUUID(v.form("concern"))
	if err != nil {
		return p.evidenceTrouble(v, feedback.ErrNotFound)
	}
	var chosen []ids.UUID
	for _, s := range v.r.PostForm["person"] {
		if x, err := ids.ParseUUID(s); err == nil {
			chosen = append(chosen, x)
		}
	}
	if _, err := p.Evidence.Take(v.r.Context(), id, v.who.ID, chosen); err != nil {
		return p.evidenceTrouble(v, err)
	}
	return v.back("evidence", "evidence_kept")
}

// evidenceTrouble draws the list with what went wrong.
func (p *Pages) evidenceTrouble(v *visit, err error) error {
	trouble, err := problem(err)
	if err != nil {
		return err
	}
	return p.drawEvidence(v, http.StatusUnprocessableEntity, trouble)
}

func (p *Pages) evidence(v *visit) error { return p.drawEvidence(v, http.StatusOK, "") }

func (p *Pages) drawEvidence(v *visit, status int, trouble string) error {
	ctx := v.r.Context()
	holds, err := p.Evidence.Store.List(ctx, p.Evidence.Now())
	if err != nil {
		return err
	}
	history, err := p.Evidence.Store.History(ctx)
	if err != nil {
		return err
	}
	steps := func(id ids.UUID) (out []heldStep) {
		for _, s := range history[id] {
			x := heldStep{At: s.At, Who: s.ByName, Action: messages.Text("admin.evidence.step."+s.Action, nil)}
			if x.Who == "" {
				x.Who = messages.Text("admin.evidence.job", nil)
			}
			if s.Reason != "" {
				x.Reason = messages.Text("admin.evidence.reason."+s.Reason, nil)
			}
			out = append(out, x)
		}
		return out
	}
	var d evidenceData
	live := map[ids.UUID]bool{}
	for _, h := range holds {
		live[h.ID] = true
		row := heldRow{Hold: h, Steps: steps(h.ID), Reasons: evidence.Reasons, From: h.Expires.UTC().Format(time.RFC3339Nano)}
		if c, err := p.Feedback.Store.Concern(ctx, h.Concern); err == nil {
			a := p.about(ctx, c)
			row.About = &a
		}
		d.Live = append(d.Live, row)
	}
	for id := range history {
		if !live[id] {
			d.Ended = append(d.Ended, heldRow{Hold: evidence.Hold{ID: id}, Steps: steps(id)})
		}
	}
	slices.SortFunc(d.Ended, func(a, b heldRow) int { return slices.Compare(b.ID[:], a.ID[:]) }) // newest first
	return p.draw(v, status, "evidence", page{Problem: trouble, Data: d})
}

func heldID(v *visit) (ids.UUID, error) {
	id, err := ids.ParseUUID(v.form("hold"))
	if err != nil {
		return id, evidence.ErrNotFound
	}
	return id, nil
}

// downloadEvidence sends the copy as a file. ServeHTTP has already said no-store.
func (p *Pages) downloadEvidence(v *visit) error {
	id, err := heldID(v)
	var out []byte
	if err == nil {
		out, err = p.Evidence.Download(v.r.Context(), id)
	}
	if err != nil {
		return p.evidenceTrouble(v, err)
	}
	h := v.w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="evidence-`+id.String()+`.json"`)
	h.Set("X-Content-Type-Options", "nosniff")
	_, err = v.w.Write(out)
	return err
}

func (p *Pages) referEvidence(v *visit) error {
	id, err := heldID(v)
	if err == nil {
		err = p.Evidence.SetReference(v.r.Context(), id, v.form("reference"))
	}
	if err != nil {
		return p.evidenceTrouble(v, err)
	}
	return v.back("evidence", "evidence_referenced")
}

func (p *Pages) extendEvidence(v *visit) error {
	id, err := heldID(v)
	if err == nil {
		from, bad := time.Parse(time.RFC3339Nano, v.form("from"))
		if bad != nil {
			err = evidence.ErrChanged
		} else {
			err = p.Evidence.Extend(v.r.Context(), id, v.form("reason"), from)
		}
	}
	if err != nil {
		return p.evidenceTrouble(v, err)
	}
	return v.back("evidence", "evidence_extended")
}

// endEvidence asks a second time before it deletes.
func (p *Pages) endEvidence(v *visit) error {
	id, err := heldID(v)
	if err != nil {
		return p.evidenceTrouble(v, err)
	}
	if v.form("sure") != "yes" {
		h, err := p.Evidence.Store.Hold(v.r.Context(), id, p.Evidence.Now())
		if err != nil {
			return p.evidenceTrouble(v, err)
		}
		h.Copy = nil
		return p.draw(v, http.StatusOK, "evidence-end", page{Data: h})
	}
	if err := p.Evidence.End(v.r.Context(), id); err != nil {
		return p.evidenceTrouble(v, err)
	}
	return v.back("evidence", "evidence_ended")
}

// keptOut says which of these accounts would be turned away if they came back. Only a stopped one
// can be.
func (p *Pages) keptOut(ctx context.Context, id ids.UUID, active bool) (bool, error) {
	if active {
		return false, nil
	}
	return p.Accounts.IsKeptOut(ctx, id)
}

// liftAddress stops keeping an address out. It says the same whether or not it was.
func (p *Pages) liftAddress(v *visit) error {
	if err := p.Accounts.AllowAddress(v.r.Context(), v.form("email")); err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawAccounts(v, http.StatusUnprocessableEntity, trouble)
	}
	return v.back("accounts", "lifted")
}
