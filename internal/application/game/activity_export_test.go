// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"slices"

	"rimworld-go/internal/domain/sim/entity"
)

// Test switches for the chunk activity index (40.1), exported from a
// _test.go file for the external benchmarks (as SetIndexSelfCheck is).

// SetActivityAlwaysOn switches every gate of every map's activity index off
// (on) or back on (off): an always-on game is the reference a gated game
// must match.
func SetActivityAlwaysOn(g *Game, on bool) {
	if len(g.maps) == 0 {
		activityOf(g).SetAlwaysOn(on)
		return
	}
	for _, m := range g.maps {
		m.chunkAct.SetAlwaysOn(on)
	}
}

// ActivityView is the current map's chunk activity read model.
func ActivityView(g *Game) ChunkActivityView { return g.ChunkActivity() }

// ClearPlantsFrom removes every plant standing at x >= x0 through the
// game's own removal path (dropPlant), in one pass over the plant list.
func ClearPlantsFrom(g *Game, x0 int) {
	gone := map[entity.EntityID]bool{}
	for _, id := range g.plantIDs {
		if p, ok := g.plants.Get(id); ok && p.X >= x0 {
			g.plantLightChanged(p.Species)
			g.dropPlant(id)
			g.reserve.ReleaseTarget(id)
			gone[id] = true
		}
	}
	g.plantIDs = slices.DeleteFunc(g.plantIDs, func(id entity.EntityID) bool { return gone[id] })
	g.plantsChanged()
}
