package site

import (
	"context"

	"gameshed/internal/rooms"
)

// collecting is the browser's rule for the shed and its games while collecting is on: this site
// and nowhere else. Games are single files, so their inline script and style stay. The
// multiplayer service is the one addition, for connections (specs/usage.md).
const collecting = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'; connect-src 'self'"

// policy is the rule as the settings now have it.
func (o Options) policy(ctx context.Context) string {
	if o.Multiplayer != nil {
		if origin := rooms.Origin(o.Multiplayer(ctx), o.Development); origin != "" {
			return collecting + " " + origin
		}
	}
	return collecting
}
