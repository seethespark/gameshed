package mem_test

import (
	"testing"

	"gameshed/internal/feedback"
	"gameshed/internal/feedback/mem"
	"gameshed/internal/feedback/storetest"
	"gameshed/internal/ids"
)

func TestConformance(t *testing.T) {
	storetest.Run(t, func(*testing.T) (feedback.Store, func(string) ids.UUID) {
		s := &mem.Store{Games: []string{"moth", "golf"}, Names: map[ids.UUID]string{}}
		return s, func(name string) ids.UUID {
			id := ids.New()
			s.Names[id] = name
			return id
		}
	})
}
