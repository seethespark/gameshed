package admin

import (
	"net/http"
	"strconv"
	"strings"

	"gameshed/internal/account"
	"gameshed/internal/gate"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
)

type person struct {
	ID       ids.UUID
	Nickname string
	Allowed  bool
}

type gateView struct {
	gate.Gate
	Title  string
	State  string // in words
	Tiers  []choice
	Named  []person
	Groups []choice // staff groups, and whether each is let in
}

type choice struct {
	Value, Name string
	On          bool
}

// tierChoices are the ladder's steps that can be chosen, and the one that is.
func tierChoices(tiers []gate.Tier, now int, nobody string) []choice {
	out := []choice{{"0", messages.Text(nobody, nil), now == 0}}
	for _, t := range tiers {
		if t.Available || t.Position == now {
			out = append(out, choice{strconv.Itoa(t.Position), messages.Text("tier."+t.Name, nil), t.Position == now})
		}
	}
	return out
}

func (p *Pages) names(v *visit, who []ids.UUID) (map[ids.UUID]string, error) {
	out := map[ids.UUID]string{}
	for _, id := range who {
		a, err := p.Accounts.Store.Account(v.r.Context(), id)
		if err == nil {
			out[id] = a.Nickname
		} else if msg, _ := problem(err); msg == "" {
			return nil, err
		}
	}
	return out, nil
}

func (p *Pages) gates(v *visit) error { return p.drawGates(v, http.StatusOK, "") }

func (p *Pages) drawGates(v *visit, status int, trouble string) error {
	ctx := v.r.Context()
	rules, err := p.Gates.Store.Rules(ctx)
	if err != nil {
		return err
	}
	tiers, err := p.Gates.Store.Tiers(ctx)
	if err != nil {
		return err
	}
	groups, err := p.Gates.Store.Groups(ctx)
	if err != nil {
		return err
	}
	var who []ids.UUID
	for _, n := range rules.Named {
		who = append(who, n.Account)
	}
	names, err := p.names(v, who)
	if err != nil {
		return err
	}
	var out []gateView
	for _, g := range rules.Gates {
		x := gateView{Gate: g, Title: g.Key, Tiers: tierChoices(tiers, g.Tier, "admin.gates.everybody")}
		for _, d := range p.Gates.Declared {
			if d.Key == g.Key && d.Title != "" {
				x.Title = d.Title
			}
		}
		if f, ok := strings.CutPrefix(g.Key, "feature."); ok {
			x.Title = messages.Text("feature."+f, nil)
		}
		state := "closed"
		if g.Stopped {
			state = "stopped"
		} else if g.Open {
			state = "open"
		}
		x.State = messages.Text("admin.gates."+state, nil)
		for _, n := range rules.Named {
			if name, ok := names[n.Account]; ok && n.Key == g.Key {
				x.Named = append(x.Named, person{n.Account, name, n.Allowed})
			}
		}
		for _, h := range groups {
			c := choice{h.ID.String(), h.Name, false}
			for _, gr := range rules.Grants {
				c.On = c.On || gr.Key == g.Key && gr.Group == h.ID
			}
			x.Groups = append(x.Groups, c)
		}
		out = append(out, x)
	}
	return p.draw(v, status, "gates", page{Problem: trouble, Data: out})
}

// gatesDone finishes a change to a gate.
func (p *Pages) gatesDone(v *visit, err error) error {
	if err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawGates(v, http.StatusUnprocessableEntity, trouble)
	}
	p.Gates.Changed()
	return v.back("gates", "gate")
}

func (p *Pages) setGate(v *visit) error {
	tier, err := strconv.Atoi(v.form("tier"))
	if err != nil {
		return p.gatesDone(v, gate.ErrNotFound)
	}
	return p.gatesDone(v, p.Gates.Store.SetGate(v.r.Context(), gate.Gate{Key: v.form("gate"), Open: v.form("open") == "yes", Stopped: v.form("stopped") == "yes", Tier: tier}))
}

func (p *Pages) nameAtGate(v *visit) error {
	a, err := p.Accounts.Named(v.r.Context(), v.form("email"))
	if err == nil {
		err = p.Gates.Store.SetNamed(v.r.Context(), gate.Named{Key: v.form("gate"), Account: a.ID, Allowed: v.form("allowed") == "yes"})
	}
	return p.gatesDone(v, err)
}

func accountID(v *visit) (ids.UUID, error) {
	id, err := ids.ParseUUID(v.form("account"))
	if err != nil {
		return id, account.ErrNotFound
	}
	return id, nil
}

func (p *Pages) unnameAtGate(v *visit) error {
	id, err := accountID(v)
	if err == nil {
		err = p.Gates.Store.EndNamed(v.r.Context(), v.form("gate"), id)
	}
	return p.gatesDone(v, err)
}

func groupID(v *visit) (ids.UUID, error) {
	id, err := ids.ParseUUID(v.form("group"))
	if err != nil {
		return id, gate.ErrNotFound
	}
	return id, nil
}

func (p *Pages) groupAtGate(v *visit) error {
	id, err := groupID(v)
	if err == nil {
		err = p.Gates.Store.SetGrant(v.r.Context(), gate.Grant{Key: v.form("gate"), Group: id}, v.form("on") == "yes")
	}
	return p.gatesDone(v, err)
}

// --- Groups ---

type groupView struct {
	ID    ids.UUID
	Name  string
	Tiers []choice
	In    []person
}

func (p *Pages) groups(v *visit) error { return p.drawGroups(v, http.StatusOK, "") }

func (p *Pages) drawGroups(v *visit, status int, trouble string) error {
	groups, err := p.Gates.Store.Groups(v.r.Context())
	if err != nil {
		return err
	}
	tiers, err := p.Gates.Store.Tiers(v.r.Context())
	if err != nil {
		return err
	}
	var out []groupView
	for _, g := range groups {
		names, err := p.names(v, g.Members)
		if err != nil {
			return err
		}
		x := groupView{ID: g.ID, Name: g.Name, Tiers: tierChoices(tiers, g.Tier, "admin.groups.own_tier")}
		for _, m := range g.Members {
			if name, ok := names[m]; ok {
				x.In = append(x.In, person{ID: m, Nickname: name})
			}
		}
		out = append(out, x)
	}
	return p.draw(v, status, "groups", page{Problem: trouble, Data: out})
}

func (p *Pages) groupsDone(v *visit, err error) error {
	if err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawGroups(v, http.StatusUnprocessableEntity, trouble)
	}
	p.Gates.Changed()
	return v.back("groups", "group")
}

func (p *Pages) makeGroup(v *visit) error {
	name, err := gate.CleanGroupName(v.form("name"))
	if err == nil {
		err = p.Gates.Store.AddGroup(v.r.Context(), ids.New(), name)
	}
	return p.groupsDone(v, err)
}

func (p *Pages) tierGroup(v *visit) error {
	id, err := groupID(v)
	var tier int
	if err == nil {
		if tier, err = strconv.Atoi(v.form("tier")); err != nil {
			err = gate.ErrNotFound
		}
	}
	if err == nil {
		err = p.Gates.Store.SetGroupTier(v.r.Context(), id, tier)
	}
	return p.groupsDone(v, err)
}

func (p *Pages) endGroup(v *visit) error {
	id, err := groupID(v)
	if err == nil {
		err = p.Gates.Store.EndGroup(v.r.Context(), id)
	}
	return p.groupsDone(v, err)
}

func (p *Pages) addMember(v *visit) error {
	id, err := groupID(v)
	var a account.Account
	if err == nil {
		a, err = p.Accounts.Named(v.r.Context(), v.form("email"))
	}
	if err == nil {
		err = p.Gates.Store.AddMember(v.r.Context(), id, a.ID)
	}
	return p.groupsDone(v, err)
}

func (p *Pages) endMember(v *visit) error {
	id, err := groupID(v)
	var who ids.UUID
	if err == nil {
		who, err = accountID(v)
	}
	if err == nil {
		err = p.Gates.Store.EndMember(v.r.Context(), id, who)
	}
	return p.groupsDone(v, err)
}
