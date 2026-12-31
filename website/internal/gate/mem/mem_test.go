package mem_test

import (
	"testing"

	"gameshed/internal/gate"
	"gameshed/internal/gate/mem"
	"gameshed/internal/gate/storetest"
	"gameshed/internal/ids"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (gate.Store, func(bool) ids.UUID) {
		s := mem.New()
		return s, func(child bool) ids.UUID { id := ids.New(); s.Account(id, child); return id }
	})
}
