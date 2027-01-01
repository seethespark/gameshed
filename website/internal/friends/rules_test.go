package friends_test

import (
	"testing"

	"gameshed/internal/account"
	"gameshed/internal/friends"
	"gameshed/internal/ids"
)

func TestWhoMayBecomeFriends(t *testing.T) {
	home, other := ids.New(), ids.New()
	ok := friends.Side{Open: true}
	with := func(change func(*friends.Side)) friends.Side {
		s := ok
		change(&s)
		return s
	}
	child := with(func(s *friends.Side) { s.Company = account.Company{Family: home, FamilyOnly: true} })
	closed := with(func(s *friends.Side) { s.Open = false })
	refuses := with(func(s *friends.Side) { s.Refuses = true })
	full := with(func(s *friends.Side) { s.Friends = friends.Most })
	nearly := with(func(s *friends.Side) { s.Friends = friends.Most - 1 })
	in := func(f ids.UUID) friends.Side { return with(func(s *friends.Side) { s.Company.Family = f }) }
	for _, c := range []struct {
		name          string
		a, b          friends.Side
		self, already bool
		want          friends.Verdict
	}{
		{name: "two people", a: ok, b: ok, want: friends.May},
		{name: "one short of the most", a: nearly, b: nearly, want: friends.May},
		{name: "different families", a: in(home), b: in(other), want: friends.May},
		{name: "one person", a: ok, b: ok, self: true, want: friends.Same},
		{name: "closed to the first", a: closed, b: ok, want: friends.Closed},
		{name: "closed to the second", a: ok, b: closed, want: friends.Closed},
		{name: "one family", a: in(home), b: in(home), want: friends.Family},
		{name: "one family, a child", a: child, b: in(home), want: friends.Family},
		{name: "the first a child without leave", a: child, b: ok, want: friends.FamilyOnly},
		{name: "the second a child without leave", a: ok, b: child, want: friends.FamilyOnly},
		{name: "the first refuses", a: refuses, b: ok, want: friends.Refused},
		{name: "the second refuses", a: ok, b: refuses, want: friends.Refused},
		{name: "friends already", a: ok, b: ok, already: true, want: friends.Already},
		{name: "the first has the most", a: full, b: ok, want: friends.Full},
		{name: "the second has the most", a: ok, b: full, want: friends.Full},
	} {
		if got := friends.Judge(c.a, c.b, c.self, c.already); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}
