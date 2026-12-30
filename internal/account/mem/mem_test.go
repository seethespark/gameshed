package mem_test

import (
	"testing"

	"gameshed/internal/account"
	"gameshed/internal/account/mem"
	"gameshed/internal/account/storetest"
)

func TestStore(t *testing.T) {
	storetest.Run(t, func(*testing.T) account.Store { return mem.New() })
}
