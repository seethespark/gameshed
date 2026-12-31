package admin

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/audit"
	"gameshed/internal/code"
	"gameshed/internal/ids"
	"gameshed/internal/messages"
	"gameshed/internal/passkey"
	"gameshed/internal/rbac"
	"gameshed/internal/settings"
	"gameshed/internal/tidy"
)

var (
	// errCommandOnly is turning on something that only gameshed-admin may.
	errCommandOnly = code.New("admin.command_only")
	// errBlank is saving a secret without typing one.
	errBlank = code.New("admin.blank")
)

// once is something that can't be seen again.
type once struct {
	Body   string
	Values []string
	Back   string
	BackTo string
}

// --- Passkeys ---

type asking struct {
	Options string
	Label   string
	Code    bool // a recovery code is needed
	First   bool
}

func (p *Pages) askPasskey(v *visit) error { return p.drawPasskey(v, http.StatusOK, "") }

func (p *Pages) drawPasskey(v *visit, status int, trouble string) error {
	o, err := p.Passkeys.AskToConfirm(v.r.Context(), v.session, v.who.ID)
	if errors.Is(err, passkey.ErrNotFound) {
		http.Redirect(v.w, v.r, "/admin/passkey/add", http.StatusSeeOther)
		return nil
	} else if err != nil {
		return err
	}
	return p.draw(v, status, "passkey", page{Problem: trouble, Data: asking{Options: o}})
}

func (p *Pages) usePasskey(v *visit) error {
	err := p.Limits.Allow(v.r.Context(), proof, v.who.ID.String())
	if err == nil {
		err = p.Passkeys.Confirm(v.r.Context(), v.session, v.who.ID, v.form("answer"))
	}
	if err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawPasskey(v, http.StatusUnprocessableEntity, trouble)
	}
	http.Redirect(v.w, v.r, "/admin", http.StatusSeeOther)
	return nil
}

func (p *Pages) askToAdd(v *visit) error { return p.drawAdd(v, http.StatusOK, "") }

func (p *Pages) drawAdd(v *visit, status int, trouble string) error {
	ctx := v.r.Context()
	confirmed, err := p.Passkeys.Confirmed(ctx, v.session)
	if err != nil {
		return err
	}
	have, err := p.Passkeys.List(ctx, v.who.ID)
	if err != nil {
		return err
	}
	o, err := p.Passkeys.AskToAdd(ctx, v.session, v.who.ID, v.who.Nickname)
	if err != nil {
		return err
	}
	return p.draw(v, status, "passkey-add", page{Problem: trouble, Data: asking{Options: o, Label: v.form("label"), Code: !confirmed, First: len(have) == 0}})
}

func (p *Pages) addPasskey(v *visit) error {
	err := p.Limits.Allow(v.r.Context(), proof, v.who.ID.String())
	var codes []string
	if err == nil {
		codes, err = p.Passkeys.Add(v.r.Context(), v.session, v.who.ID, v.form("label"), v.form("code"), v.form("answer"))
	}
	if err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawAdd(v, http.StatusUnprocessableEntity, trouble)
	}
	if codes != nil {
		return p.showCodes(v, codes)
	}
	return v.back("passkeys", "passkey_added")
}

func (p *Pages) showCodes(v *visit, codes []string) error {
	return p.draw(v, http.StatusOK, "once", page{Title: messages.Text("admin.codes.title", nil),
		Data: once{Body: messages.Text("admin.codes.body", nil), Values: codes, Back: "/admin", BackTo: messages.Text("admin.codes.back", nil)}})
}

func (p *Pages) passkeys(v *visit) error { return p.drawPasskeys(v, http.StatusOK, "") }

func (p *Pages) drawPasskeys(v *visit, status int, trouble string) error {
	keys, err := p.Passkeys.List(v.r.Context(), v.who.ID)
	if err != nil {
		return err
	}
	left, err := p.Passkeys.CodesLeft(v.r.Context(), v.who.ID)
	if err != nil {
		return err
	}
	return p.draw(v, status, "passkeys", page{Problem: trouble, Data: struct {
		Keys []passkey.Passkey
		Left int
	}{keys, left}})
}

func (p *Pages) removePasskey(v *visit) error {
	id, err := ids.ParseUUID(v.form("passkey"))
	if err != nil {
		err = passkey.ErrNotFound
	} else {
		err = p.Passkeys.Remove(v.r.Context(), v.who.ID, id)
	}
	if err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawPasskeys(v, http.StatusUnprocessableEntity, trouble)
	}
	return v.back("passkeys", "passkey_removed")
}

func (p *Pages) newCodes(v *visit) error {
	codes, err := p.Passkeys.NewCodes(v.r.Context(), v.who.ID)
	if err != nil {
		return err
	}
	return p.showCodes(v, codes)
}

// --- Accounts ---

const accountsShown = 50

type accountRow struct {
	account.Person
	KeptOut bool
}

func (p *Pages) accounts(v *visit) error { return p.drawAccounts(v, http.StatusOK, "") }

func (p *Pages) drawAccounts(v *visit, status int, trouble string) error {
	var people []account.Person
	var err error
	// One account, as linked from a concern. Its number is no name, so it may be in the address.
	if id, bad := ids.ParseUUID(v.r.URL.Query().Get("account")); bad == nil {
		var one account.Person
		if one, err = p.Accounts.Person(v.r.Context(), id); err == nil {
			people = []account.Person{one}
		} else if errors.Is(err, account.ErrNotFound) {
			err = nil
		}
	} else {
		people, err = p.Accounts.People(v.r.Context(), v.form("name"), accountsShown)
	}
	if err != nil {
		return err
	}
	rows := make([]accountRow, len(people))
	for i, one := range people {
		rows[i].Person = one
		if rows[i].KeptOut, err = p.keptOut(v.r.Context(), one.ID, one.Active); err != nil {
			return err
		}
	}
	return p.draw(v, status, "accounts", page{Problem: trouble, Data: struct {
		Name   string
		People []accountRow
		Full   bool
		Me     ids.UUID
	}{v.form("name"), rows, len(people) == accountsShown, v.who.ID}})
}

// account is a change to one account.
func (p *Pages) account(done string, do func(context.Context, ids.UUID) error) func(*visit) error {
	return func(v *visit) error {
		id, err := ids.ParseUUID(v.form("account"))
		if err != nil {
			err = account.ErrNotFound
		} else {
			err = do(v.r.Context(), id)
		}
		if err != nil {
			trouble, err := problem(err)
			if err != nil {
				return err
			}
			return p.drawAccounts(v, http.StatusUnprocessableEntity, trouble)
		}
		return v.back("accounts", done)
	}
}

// --- Roles ---

type roleView struct {
	rbac.Role
	Holders []account.Account
}

func (p *Pages) roles(v *visit) error { return p.drawRoles(v, http.StatusOK, "") }

func (p *Pages) drawRoles(v *visit, status int, trouble string) error {
	ctx := v.r.Context()
	roles, err := p.Roles.Roles(ctx)
	if err != nil {
		return err
	}
	var out []roleView
	for _, r := range roles {
		x := roleView{Role: r}
		who, err := p.Roles.Holders(ctx, r.ID)
		if err != nil {
			return err
		}
		for _, id := range who {
			a, err := p.Accounts.Store.Account(ctx, id)
			if errors.Is(err, account.ErrNotFound) {
				continue
			} else if err != nil {
				return err
			}
			x.Holders = append(x.Holders, a)
		}
		out = append(out, x)
	}
	return p.draw(v, status, "roles", page{Problem: trouble, Data: struct {
		Roles       []roleView
		Permissions []string
		MayMake     bool
	}{out, v.may, slices.Contains(v.may, rbac.RolesManage)}})
}

func (p *Pages) rolesProblem(v *visit, err error) error {
	trouble, err := problem(err)
	if err != nil {
		return err
	}
	return p.drawRoles(v, http.StatusUnprocessableEntity, trouble)
}

func roleID(v *visit) (ids.UUID, error) {
	id, err := ids.ParseUUID(v.form("role"))
	if err != nil {
		return id, rbac.ErrNotFound
	}
	return id, nil
}

// giveRole finds the person by the address they sign in with. If they have no passkey yet, it shows
// a code for adding their first.
func (p *Pages) giveRole(v *visit) error {
	ctx := v.r.Context()
	role, err := roleID(v)
	if err != nil {
		return p.rolesProblem(v, err)
	}
	a, err := p.Accounts.Named(ctx, v.form("email"))
	if err != nil {
		return p.rolesProblem(v, err)
	}
	if err := p.Roles.Assign(ctx, v.who.ID, a.ID, role); err != nil {
		return p.rolesProblem(v, err)
	}
	c, err := p.Passkeys.FirstCode(ctx, a.ID)
	if err != nil {
		return err
	}
	if c == "" {
		return v.back("roles", "role_given")
	}
	return p.draw(v, http.StatusOK, "once", page{Title: messages.Text("admin.first_code.title", nil),
		Data: once{Body: messages.Text("admin.first_code.body", map[string]string{"name": a.Nickname}), Values: []string{c}, Back: "/admin/roles", BackTo: messages.Text("admin.first_code.back", nil)}})
}

func (p *Pages) takeRole(v *visit) error {
	role, err := roleID(v)
	if err != nil {
		return p.rolesProblem(v, err)
	}
	who, err := ids.ParseUUID(v.form("account"))
	if err != nil {
		return p.rolesProblem(v, account.ErrNotFound)
	}
	if err := p.Roles.Revoke(v.r.Context(), v.who.ID, who, role); err != nil {
		return p.rolesProblem(v, err)
	}
	return v.back("roles", "role_taken")
}

func (p *Pages) makeRole(v *visit) error {
	name := v.form("name") // reading it parses the form
	if _, err := p.Roles.CreateRole(v.r.Context(), v.who.ID, name, v.r.PostForm["permission"]); err != nil {
		return p.rolesProblem(v, err)
	}
	return v.back("roles", "role_made")
}

func (p *Pages) deleteRole(v *visit) error {
	role, err := roleID(v)
	if err == nil {
		err = p.Roles.DeleteRole(v.r.Context(), v.who.ID, role)
	}
	if err != nil {
		return p.rolesProblem(v, err)
	}
	return v.back("roles", "role_deleted")
}

// --- Settings ---

type settingView struct {
	Key, Name, Description, Consequence string
	Value, Ending                       string // a sensitive one has only its ending
	IsSet, Sensitive, Bool, On, OffOnly bool
}

func (p *Pages) settings(v *visit) error { return p.drawSettings(v, http.StatusOK, "") }

func (p *Pages) drawSettings(v *visit, status int, trouble string) error {
	now, err := p.Settings.Snapshot(v.r.Context())
	if err != nil {
		return err
	}
	var out []settingView
	for _, d := range p.Settings.Registry().Declared() {
		x := settingView{Key: d.Key, Name: messages.Text(d.MessageID("name"), nil), Description: messages.Text(d.MessageID("description"), nil),
			Sensitive: d.Sensitive, Bool: d.Kind == settings.KindBool, OffOnly: slices.Contains(p.Fixed, d.Key)}
		if d.HasConsequence {
			x.Consequence = messages.Text(d.MessageID("consequence"), nil)
		}
		value := now.String(d.Key)
		if x.Bool {
			x.On = now.Bool(d.Key)
		}
		x.Value, x.IsSet = settings.Redacted(d, value)
		if d.Sensitive {
			x.Ending = settings.Ending(value)
		}
		out = append(out, x)
	}
	return p.draw(v, status, "settings", page{Problem: trouble, Data: out})
}

func (p *Pages) changeSetting(v *visit) error {
	key, value := v.form("key"), v.form("value")
	var err error
	switch d, ok := p.Settings.Registry().Lookup(key); {
	case !ok:
		err = settings.ErrUnknownKey.With("key", key)
	case slices.Contains(p.Fixed, key) && value != "false":
		err = errCommandOnly
	case d.Sensitive && value == "": // a blank box means "I didn't type one", not "remove it"
		err = errBlank
	default:
		_, err = p.Settings.Set(v.r.Context(), key, value)
	}
	if err != nil {
		trouble, err := problem(err)
		if err != nil {
			return err
		}
		return p.drawSettings(v, http.StatusUnprocessableEntity, trouble)
	}
	return v.back("settings", "setting")
}

// --- Audit ---

const (
	changesShown = 100
	runsShown    = 7
)

type changeView struct {
	audit.Change
	What, Did string
}

func (p *Pages) audit(v *visit) error {
	q := v.r.URL.Query()
	before, _ := ids.ParseUUID(q.Get("before")) // a malformed one starts from the newest
	all := q.Get("all") == "yes"
	changes, err := p.Changes.Recent(v.r.Context(), all, before, changesShown)
	if err != nil {
		return err
	}
	var out []changeView
	for _, c := range changes {
		for _, name := range []*string{&c.ByName, &c.Name} {
			if *name == "-" { // what a deleted account's nickname becomes
				*name = messages.Text("admin.audit.deleted", nil)
			}
		}
		out = append(out, changeView{c, messages.Text("admin.audit.table."+c.Table, nil), messages.Text("admin.audit.op."+c.Op, nil)})
	}
	next := ""
	if len(changes) == changesShown {
		next = changes[len(changes)-1].ID.String()
	}
	var runs []runView
	overdue := false
	show := p.Runs != nil && before.IsZero() // on the newest page only
	if show {
		found, err := p.Runs.Recent(v.r.Context(), runsShown)
		if err != nil {
			return err
		}
		overdue = tidy.Overdue(found, p.Feedback.Now())
		for _, r := range found {
			x := runView{At: r.Started, Stopped: r.Finished == nil}
			for _, name := range slices.Sorted(maps.Keys(r.Counts)) {
				id := "admin.tidy." + name
				if !messages.Has(id) {
					id = "admin.tidy.rows" // a table without words of its own
				}
				x.Did = append(x.Did, messages.Text(id, map[string]string{"count": strconv.Itoa(r.Counts[name]), "what": name}))
			}
			runs = append(runs, x)
		}
	}
	return p.draw(v, http.StatusOK, "audit", page{Data: struct {
		Changes []changeView
		All     bool
		Next    string
		Runs    []runView
		Show    bool
		Overdue bool
	}{out, all, next, runs, show, overdue}})
}

type runView struct {
	At      time.Time
	Stopped bool
	Did     []string
}
