package mem_test

import (
	"testing"

	"gameshed/internal/ids"
	"gameshed/internal/rooms"
	"gameshed/internal/rooms/mem"
	"gameshed/internal/rooms/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (rooms.Store, func(string) ids.UUID) {
		return mem.New(), func(string) ids.UUID { return ids.New() }
	})
}
