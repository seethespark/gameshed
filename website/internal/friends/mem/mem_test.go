package mem_test

import (
	"testing"

	"gameshed/internal/friends"
	"gameshed/internal/friends/mem"
	"gameshed/internal/friends/storetest"
	"gameshed/internal/ids"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (friends.Store, func(string) ids.UUID) {
		return mem.New(), func(string) ids.UUID { return ids.New() }
	})
}
