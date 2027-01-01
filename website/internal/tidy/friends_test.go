package tidy

import (
	"testing"
	"time"

	"gameshed/internal/ids"
)

// Ended friendships and refusals taken back are kept 30 days; a link goes 7 days after it is over.
func TestFriendsAreRemovedInTheirTime(t *testing.T) {
	w := newWorld(t)
	sam, zoe := w.person("sam@example.com", 0), w.person("zoe@example.com", 0)
	low, high := sam, zoe
	if high.String() < low.String() {
		low, high = high, low
	}
	day := 24 * time.Hour
	ago := func(days int) time.Time { return w.now.Add(-time.Duration(days) * day) }
	for _, days := range []int{29, 31} {
		w.exec(`INSERT INTO friendship (friendship_id, lower_account_id, higher_account_id, became_by, deleted_at) VALUES ($1, $2, $3, 'game', $4)`, ids.New(), low, high, ago(days))
		w.exec(`INSERT INTO friend_refusal (friend_refusal_id, account_id, refused_account_id, deleted_at) VALUES ($1, $2, $3, $4)`, ids.New(), sam, zoe, ago(days))
	}
	w.exec(`INSERT INTO friendship (friendship_id, lower_account_id, higher_account_id, became_by, created_at) VALUES ($1, $2, $3, 'link', $4)`, ids.New(), low, high, ago(400))
	w.exec(`INSERT INTO friend_refusal (friend_refusal_id, account_id, refused_account_id, created_at) VALUES ($1, $2, $3, $4)`, ids.New(), zoe, sam, ago(400))
	n := byte(0)
	link := func(expired, decided, cancelled int) { // days ago; 0 means it hasn't
		n++
		hash := make([]byte, 32)
		hash[0] = n
		expires := w.now.Add(7 * day)
		if expired > 0 {
			expires = ago(expired)
		}
		var at, ended *time.Time
		var yes *bool
		var by *ids.UUID
		if decided > 0 {
			d, t := ago(decided), true
			at, yes, by = &d, &t, &zoe
		}
		if cancelled > 0 {
			d := ago(cancelled)
			ended = &d
		}
		w.exec(`INSERT INTO friend_link (friend_link_id, account_id, code_hash, expires_at, answered_by_account_id, answered_at, decided_at, accepted, deleted_at)
			VALUES ($1, $2, $3, $4, $5, $6, $6, $7, $8)`, ids.New(), sam, hash, expires, by, at, yes, ended)
	}
	link(0, 0, 0) // open
	link(6, 0, 0)
	link(0, 6, 0)
	link(0, 0, 6)
	link(8, 0, 0) // these three have had their time
	link(0, 8, 0)
	link(0, 0, 8)
	w.run()
	for table, want := range map[string]int{"friendship": 2, "friend_refusal": 2, "friend_link": 4} {
		if got := w.count(table); got != want {
			t.Errorf("%s: %d rows left, want %d", table, got, want)
		}
	}
}
