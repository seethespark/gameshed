package mem_test

import (
	"testing"

	"gameshed/internal/ids"
	"gameshed/internal/usage"
	"gameshed/internal/usage/mem"
	"gameshed/internal/usage/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (usage.Store, func() ids.UUID) { return mem.New("moth", "golf"), ids.New })
}
