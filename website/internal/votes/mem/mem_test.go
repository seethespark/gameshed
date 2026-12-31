package mem_test

import (
	"testing"
	"time"

	"gameshed/internal/ids"
	"gameshed/internal/votes"
	"gameshed/internal/votes/mem"
	"gameshed/internal/votes/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (votes.Store, func(string) ids.UUID) {
		released := time.Now()
		return &mem.Store{Games: map[string]*time.Time{"golf": nil, "moth": &released}, Now: time.Now},
			func(string) ids.UUID { return ids.New() }
	})
}
