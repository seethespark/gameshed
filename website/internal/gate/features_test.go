package gate_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"gameshed/internal/gate"
	"gameshed/internal/gate/mem"
)

func TestFeaturesAreOnlyTheOpenOnes(t *testing.T) {
	l := &gate.Live{Store: mem.New(), Now: time.Now, Declared: []gate.Declaration{
		{Key: "feature.votes", Open: true}, {Key: "feature.secret"}, {Key: "game.moth", Open: true}}}
	if got := l.Features(context.Background(), gate.Viewer{}); !slices.Equal(got, []string{"votes"}) {
		t.Errorf("Features = %v", got)
	}
}
