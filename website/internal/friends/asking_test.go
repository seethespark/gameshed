package friends_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"gameshed/internal/account"
	"gameshed/internal/friends"
	"gameshed/internal/friends/mem"
	"gameshed/internal/ids"
)

// people is accounts with families, as package friends asks after them.
type people struct {
	who    map[ids.UUID]account.Account
	family map[ids.UUID]account.Family
	only   map[ids.UUID]bool // a child whose parents haven't agreed
}

func (p people) Account(_ context.Context, id ids.UUID) (account.Account, error) {
	a, ok := p.who[id]
	if !ok {
		return a, account.ErrNotFound
	}
	return a, nil
}
func (p people) Family(_ context.Context, id ids.UUID) (account.Family, error) {
	f, ok := p.family[id]
	if !ok {
		return f, account.ErrNotFound
	}
	return f, nil
}
func (p people) Company(_ context.Context, id ids.UUID) (account.Company, error) {
	return account.Company{Family: p.family[id].ID, FamilyOnly: p.only[id]}, nil
}

// Lists answers for one person what Askable answers for the whole list.
func TestWhoIsOnAList(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	store := mem.New()
	p := people{who: map[ids.UUID]account.Account{}, family: map[ids.UUID]account.Family{}, only: map[ids.UUID]bool{}}
	add := func(name string, child bool) ids.UUID {
		id := ids.New()
		p.who[id] = account.Account{ID: id, Nickname: name, Child: child}
		return id
	}
	mum, newt, toad, sam, zoe := add("Mum", false), add("Newt", true), add("Toad", true), add("Sam", false), add("Zoe", true)
	f := account.Family{ID: ids.New()}
	for _, id := range []ids.UUID{mum, newt, toad} {
		f.Members = append(f.Members, account.Member{Account: p.who[id]})
	}
	f.Guardianships = []account.Guardianship{{Guardian: mum, Child: newt}, {Guardian: mum, Child: toad}}
	for _, id := range []ids.UUID{mum, newt, toad} {
		p.family[id] = f
	}
	s := &friends.Friends{Store: store, People: p, Key: []byte("k"), Now: time.Now}
	befriend := func(a, b ids.UUID) {
		if err := store.Add(ctx, friends.Pair(a, b, friends.ByLink, now)); err != nil {
			t.Fatal(err)
		}
	}
	befriend(sam, mum)
	befriend(sam, zoe)
	befriend(newt, zoe)

	all := []ids.UUID{mum, newt, toad, sam, zoe}
	check := func(why string, want map[ids.UUID][]ids.UUID) {
		t.Helper()
		for who, others := range want {
			list, err := s.Askable(ctx, who)
			if err != nil {
				t.Fatal(err)
			}
			var got []ids.UUID
			for _, a := range list {
				got = append(got, a.Account)
				if a.Ref == a.Account.String() || a.Ref == "" || a.Nickname != p.who[a.Account].Nickname {
					t.Errorf("%s: %+v", why, a)
				}
			}
			for _, other := range all {
				yes, err := s.Lists(ctx, who, other)
				if err != nil {
					t.Fatal(err)
				}
				if has := slices.Contains(others, other); yes != has || slices.Contains(got, other) != has {
					t.Errorf("%s: whether %s lists %s: Lists %v, Askable %v, want %v", why, p.who[who].Nickname, p.who[other].Nickname, yes, slices.Contains(got, other), has)
				}
			}
		}
	}
	check("to start", map[ids.UUID][]ids.UUID{mum: {newt, toad, sam}, newt: {mum, toad, zoe}, sam: {mum, zoe}, zoe: {sam, newt}})

	// A brother hidden is off your list, and you're still on his.
	if err := store.Refuse(ctx, friends.Refusal{ID: ids.New(), Account: newt, Refused: toad, Made: now}); err != nil {
		t.Fatal(err)
	}
	check("hidden", map[ids.UUID][]ids.UUID{newt: {mum, zoe}, toad: {mum, newt}})

	// A parent's no leaves only family on the child's list, and takes the child off others'.
	p.only[zoe] = true
	check("a parent's no", map[ids.UUID][]ids.UUID{zoe: nil, sam: {mum}, newt: {mum}})

	for who, want := range map[ids.UUID]bool{mum: true, sam: true, add("Eve", false): false} {
		if got, err := s.HasAny(ctx, who); err != nil || got != want {
			t.Errorf("HasAny(%s) = %v %v", p.who[who].Nickname, got, err)
		}
	}
}
