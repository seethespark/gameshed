package gate_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"gameshed/internal/gate"
	"gameshed/internal/gate/mem"
	"gameshed/internal/ids"
)

// Every line of the rules, and which wins where two apply (spec.md §6).
func TestDecide(t *testing.T) {
	yes, no := true, false
	open, off := gate.Gate{Open: true}, gate.Gate{}
	family := gate.Gate{Open: true, Tier: 2}
	free := gate.Gate{Open: true, Tier: 1}
	for name, c := range map[string]struct {
		g       gate.Gate
		tier    int
		named   *bool
		granted bool
		want    gate.Answer
	}{
		"open to everybody, a visitor":            {open, 0, nil, false, gate.Open},
		"off":                                     {off, 2, nil, false, gate.Closed},
		"off, but their group is let in":          {off, 1, nil, true, gate.Open},
		"off, but they are let in by name":        {off, 1, &yes, false, gate.Open},
		"open, but they are kept out by name":     {open, 2, &no, false, gate.Closed},
		"kept out by name, though in a group":     {open, 2, &no, true, gate.Closed},
		"needs signing in, a visitor":             {free, 0, nil, false, gate.Locked},
		"needs signing in, a player":              {free, 1, nil, false, gate.Open},
		"needs Family, a player":                  {family, 1, nil, false, gate.Locked},
		"needs Family, and has it":                {family, 2, nil, false, gate.Open},
		"needs Family, but their group is let in": {family, 1, nil, true, gate.Open},
		"off and needs Family":                    {gate.Gate{Tier: 2}, 1, nil, false, gate.Closed},
		"stopped":                                 {gate.Gate{Open: true, Stopped: true}, 2, nil, false, gate.Closed},
		"stopped, though in a group":              {gate.Gate{Open: true, Stopped: true}, 2, nil, true, gate.Closed},
		"stopped, though let in by name":          {gate.Gate{Open: true, Stopped: true}, 2, &yes, false, gate.Closed},
	} {
		if got := gate.Decide(c.g, gate.Viewer{Tier: c.tier}, c.named, c.granted); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestLive(t *testing.T) {
	ctx, now, store := context.Background(), time.Now(), mem.New()
	l := &gate.Live{Store: store, Now: func() time.Time { return now }, Declared: []gate.Declaration{{Key: "game.old", Open: true}, {Key: "game.new"}}}
	visitor := gate.Viewer{}
	is := func(what string, v gate.Viewer, key string, want gate.Answer) {
		t.Helper()
		if got := l.For(ctx, v)(key, key == "game.old").Answer; got != want {
			t.Errorf("%s: %s is %s, want %s", what, key, got, want)
		}
	}
	store.Fail(errors.New("down"))
	is("with no rules yet", visitor, "game.old", gate.Open)
	is("with no rules yet", visitor, "game.new", gate.Closed)
	is("with no rules yet", visitor, "game.unheard-of", gate.Closed)

	store.Fail(nil)
	now = now.Add(time.Minute)
	is("once it is back", visitor, "game.old", gate.Open)
	if err := store.SetGate(ctx, gate.Gate{Key: "game.old", Open: true, Stopped: true}); err != nil {
		t.Fatal(err)
	}
	is("before the rules are read again", visitor, "game.old", gate.Open)
	l.Changed()
	is("after a change", visitor, "game.old", gate.Closed)
	store.Fail(errors.New("down"))
	now = now.Add(time.Hour)
	is("while it is down, a stop still holds", visitor, "game.old", gate.Closed)

	store.Fail(nil)
	now = now.Add(time.Minute)
	staff, who := ids.New(), ids.New()
	store.Account(who, false)
	for _, err := range []error{store.AddGroup(ctx, staff, "Staff"), store.AddMember(ctx, staff, who), store.SetGrant(ctx, gate.Grant{Key: "game.new", Group: staff}, true)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	l.Changed()
	v, err := store.Viewer(ctx, who)
	if err != nil {
		t.Fatal(err)
	}
	is("a visitor", visitor, "game.new", gate.Closed)
	is("another player", gate.Viewer{Account: ids.New(), Tier: 2}, "game.new", gate.Closed)
	is("staff", v, "game.new", gate.Open)
	if err := store.SetNamed(ctx, gate.Named{Key: "game.new", Account: who}); err != nil {
		t.Fatal(err)
	}
	l.Changed()
	is("staff kept out by name", v, "game.new", gate.Closed)
}
