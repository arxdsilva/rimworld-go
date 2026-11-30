// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/activity"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/chunk"
)

// TestActivityRebuildsStayFlat (40.1): on a 120x120 colony the activity
// index rebuilds its counters once, at its first sync, and never again
// over 3000 live ticks of pickups, drops and plant changes: every plant and
// stack write on the tick path goes through a hook (spawnPlant, dropPlant,
// putStack, deleteItem), so no stamp mismatch forces a recount. The index
// self-check stays on, so each census also proves no Sleeping chunk hides
// upkeep. A store write that bypasses the hooks then shows as a rebuild.
// A new colony, not the grown fixture: building that takes minutes under
// -race.
func TestActivityRebuildsStayFlat(t *testing.T) {
	g := NewColony(Config{Seed: 1, Width: 120, Height: 120})
	p, _ := g.positions.Get(g.pawnIDs[0])
	g.Apply(command.Command{Kind: command.DesignateStockpile, X: p.X - 2, Y: p.Y - 2, X2: p.X + 2, Y2: p.Y + 2})
	g.Apply(command.Command{Kind: command.DesignateCut, X: p.X - 20, Y: p.Y - 20, X2: p.X + 20, Y2: p.Y + 20}) // removals, drops and hauls
	for i := range 6 {                                                                                         // perishable loose stacks for the haulers: pickups and drops
		if _, err := g.SpawnStack(item.Meat, 10, p.X+3+i, p.Y+6); err != nil {
			t.Fatal(err)
		}
	}
	g.Step(chunk.CensusEvery) // the first census
	v := g.ChunkActivity()
	if v.CW*v.CH == 0 || v.Rebuilds != 1 {
		t.Fatalf("after the first census: %dx%d chunks, %d rebuilds, want a grid and exactly 1", v.CW, v.CH, v.Rebuilds)
	}
	moves, plants := 0, map[int]bool{} // stack spawns, removals, pickups and moves; plant counts seen
	prev := map[entity.EntityID][3]int{}
	for tick := range 3000 {
		g.Step(1)
		if r := g.ChunkActivity().Rebuilds; r != 1 {
			t.Fatalf("tick +%d: %d rebuilds, want 1: a write bypassed the hooks", chunk.CensusEvery+tick+1, r)
		}
		cur := map[entity.EntityID][3]int{}
		g.stacks.All(func(id entity.EntityID, st item.Stack) { cur[id] = [3]int{st.X, st.Y, int(st.Carrier)} })
		for id, s := range cur {
			if o, ok := prev[id]; !ok || o != s {
				moves++
			}
		}
		for id := range prev {
			if _, ok := cur[id]; !ok {
				moves++
			}
		}
		prev, plants[g.plants.Len()] = cur, true
	}
	if moves < 12 || len(plants) < 2 {
		t.Fatalf("fixture: %d stack changes, plant counts %v: want hauls and plant changes", moves, plants)
	}
	t.Logf("%d stack changes, %d plant counts, %+v", moves, len(plants), g.ChunkActivity())
	if v := g.ChunkActivity(); v.Changes == 0 {
		t.Fatalf("no level changed in 3000 ticks: %+v", v)
	}
	g.stacks.Set(g.entities.Next(), item.Stack{Kind: item.Meat, Qty: 1, X: 1, Y: 1}) // bypasses putStack
	g.Step(1)
	if r := g.ChunkActivity().Rebuilds; r != 2 {
		t.Fatalf("a store write past the hooks: %d rebuilds, want 2", r)
	}
}

// TestActivityWarmPathDoesNotAllocate (40.1): once the index has grown its
// buffers to the map, the census, both syncs, the gates and the stack hook
// allocate nothing.
func TestActivityWarmPathDoesNotAllocate(t *testing.T) {
	g := NewColony(Config{Seed: 1, Width: 120, Height: 120})
	g.Step(2 * chunk.BackgroundStride)
	act, h, w, now := activityOf(g), activityHost{g}, craftWeather{g}, uint64(g.clock.Now())
	id := g.itemIDs[0]
	st, _ := g.stacks.Get(id)
	if n := testing.AllocsPerRun(50, func() {
		act.Census(h, now)
		act.Sync(h, now)
		act.SyncBurners(h, now)
		g.putStack(id, st)
		_ = act.SkipChunk(activity.Plants, 0) || act.Skip(activity.Buildings, 1, 1) || w.Asleep(1, 1)
	}); n != 0 {
		t.Fatalf("warm activity path: %v allocations per run, want 0", n)
	}
}
