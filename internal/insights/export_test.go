package insights

import "time"

// SetFloor shortens the wait before a refusal.
func SetFloor(a *API, d time.Duration) { a.floor = d }
