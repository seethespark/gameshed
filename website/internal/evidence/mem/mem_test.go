package mem_test

import (
	"testing"

	"gameshed/internal/evidence"
	"gameshed/internal/evidence/mem"
	"gameshed/internal/evidence/storetest"
	"gameshed/internal/ids"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (evidence.Store, func(string) ids.UUID) {
		s := &mem.Store{Names: map[ids.UUID]string{}}
		return s, func(name string) ids.UUID {
			id := ids.New()
			s.Names[id] = name
			return id
		}
	})
}
