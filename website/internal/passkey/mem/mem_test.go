package mem_test

import (
	"testing"

	"gameshed/internal/ids"
	"gameshed/internal/passkey"
	"gameshed/internal/passkey/mem"
	"gameshed/internal/passkey/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (passkey.Store, func() (ids.UUID, [32]byte)) {
		s, known := mem.New(), map[[32]byte]bool{}
		s.Known = func(h [32]byte) bool { return known[h] }
		return s, func() (ids.UUID, [32]byte) {
			h := ids.HashToken(ids.Token())
			known[h] = true
			return ids.New(), h
		}
	})
}
