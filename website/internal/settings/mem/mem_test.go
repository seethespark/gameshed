package mem_test

import (
	"testing"

	"gameshed/internal/settings/mem"
	"gameshed/internal/settings/storetest"
)

func TestStore(t *testing.T) { storetest.Run(t, mem.New()) }
