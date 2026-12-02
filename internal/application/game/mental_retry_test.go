// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/aging"
	"rimworld-go/internal/application/game/mind"
	"rimworld-go/internal/domain/pawn/mentalbreak"
	"rimworld-go/internal/domain/sim/entity"
)

// TestBreaksStartedOutsideMindOpenTheRetryWindow: a dementia wander (aging
// writes g.breaks itself) and a social fight, run to their end by Step,
// leave the retry window of any other break (#411).
func TestBreaksStartedOutsideMindOpenTheRetryWindow(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		start func(g *Game, a, b entity.EntityID)
		both  bool
	}{
		{"dementia wander", func(g *Game, a, _ entity.EntityID) {
			aging.ConfusedWander(agingHost{g}, a, uint64(g.clock.Now()), "dementia")
		}, false},
		{"social fight", func(g *Game, a, b entity.EntityID) { g.mind.StartFight(b, a) }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			g, a, b := fightPair(t, 1)
			c.start(g, a, b)
			if g.Breaking(a) == "" {
				t.Fatal("no break started")
			}
			for i := 0; g.Breaking(a) != ""; i++ {
				if i > 2*mentalbreak.DementiaWanderTicks {
					t.Fatal("the break never ended")
				}
				g.Step(1)
			}
			ids := []entity.EntityID{a}
			if c.both {
				ids = append(ids, b)
			}
			now := uint64(g.clock.Now())
			for _, id := range ids {
				next := g.mind.Export().Track[id].Next
				if next+1 < now+mind.BreakRetryTicks || next > now+mind.BreakRetryTicks {
					t.Fatalf("pawn %d: window ends at %d, want %d ticks after %d", id, next, mind.BreakRetryTicks, now)
				}
			}
		})
	}
}
