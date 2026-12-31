package mem_test

import (
	"testing"

	"gameshed/internal/ids"
	"gameshed/internal/rbac"
	"gameshed/internal/rbac/mem"
	"gameshed/internal/rbac/storetest"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (rbac.Store, func() ids.UUID) { return mem.New(), ids.New })
}
