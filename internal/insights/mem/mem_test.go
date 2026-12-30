package mem_test

import (
	"testing"

	"gameshed/internal/ids"
	"gameshed/internal/insights"
	"gameshed/internal/insights/mem"
	"gameshed/internal/insights/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) (insights.Store, func(string) ids.UUID) {
		s := mem.New()
		return s, func(name string) ids.UUID {
			id := ids.New()
			s.Names[id] = name
			return id
		}
	})
}
