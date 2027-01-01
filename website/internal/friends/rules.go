package friends

import "gameshed/internal/account"

// Verdict is whether two people may become friends, and if not, why. Why is never told to anybody
// but the one it is about.
type Verdict int

const (
	May        Verdict = iota
	Same               // one person
	Closed             // friends isn't open to one of them
	Family             // they are on each other's lists anyway
	Already            // they are friends
	FamilyOnly         // a child whose parents haven't all agreed to friends
	Refused            // one has said not to be asked by the other
	Full               // one has as many friends as anybody can
)

// Side is what the rule needs to know about one of the two.
type Side struct {
	Open    bool // feature.friends and feature.multiplayer are open to them
	Company account.Company
	Refuses bool // they have said not to be asked by the other
	Friends int  // how many they have
}

// Judge is the rule for two people becoming friends, whether by a link or by being let into a
// game. self is that they are one person, and already that they are friends now.
func Judge(a, b Side, self, already bool) Verdict {
	switch {
	case self:
		return Same
	case !a.Open || !b.Open:
		return Closed
	case a.Company.SameFamily(b.Company):
		return Family
	case a.Company.FamilyOnly || b.Company.FamilyOnly:
		return FamilyOnly
	case a.Refuses || b.Refuses:
		return Refused
	case already:
		return Already
	case a.Friends >= Most || b.Friends >= Most:
		return Full
	}
	return May
}
