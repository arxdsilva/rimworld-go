// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/domain/world/chunk"
)

// TestChunkActivityLevels: AC-1. A raider makes its chunk and the eight
// around it Critical within one census, a fresh plant raises a sleeping
// chunk on the same tick, and an empty chunk reads Sleeping.
func TestChunkActivityLevels(t *testing.T) {
	t.Parallel()
	g := New(Config{Seed: 3, Width: actSide, Height: actSide})
	bareGround(g)
	g.Step(2 * chunk.CensusEvery)
	if got := g.ChunkActivityAt(3, 3); got != chunk.ActivitySleeping {
		t.Fatalf("empty chunk (3,3) reads %v, want sleeping", got)
	}
	if _, err := g.SpawnPlant(56, 56); err != nil {
		t.Fatal(err)
	}
	if got := g.ChunkActivityAt(3, 3); got < chunk.ActivityBackground {
		t.Fatalf("chunk (3,3) reads %v on the tick a plant sprouted in it, want at least background", got)
	}

	id := spawnRaiderAt(t, g, 24, 24, 0)
	r := g.raiders[id]
	r.Mode = raid.Fleeing // the spawn helper gives no group; a fleeing raider needs none
	g.raiders[id] = r
	actStepToTick(g, uint64(g.Tick()), func(k uint64) bool { return k%chunk.CensusEvery == 0 })
	g.Step(1) // the census of this tick has run
	pos, _ := g.positions.Get(id)
	cx, cy := pos.X>>chunk.Shift, pos.Y>>chunk.Shift
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			x, y := cx+dx, cy+dy
			if x < 0 || y < 0 || x >= actSide/chunk.Size || y >= actSide/chunk.Size {
				continue
			}
			if got := g.ChunkActivityAt(x, y); got != chunk.ActivityCritical {
				t.Errorf("chunk (%d,%d) next to the raider at (%d,%d) reads %v, want critical", x, y, pos.X, pos.Y, got)
			}
		}
	}
	if got := g.ChunkActivityAt(3, 0); got != chunk.ActivitySleeping {
		t.Errorf("far empty chunk (3,0) reads %v, want sleeping", got)
	}
}

// TestChunkActivityReadModelIsReadOnly: AC-4. Reading never changes the
// game, and every map's chunks are counted once each.
func TestChunkActivityReadModelIsReadOnly(t *testing.T) {
	t.Parallel()
	g := NewColony(Config{Seed: 3, Width: 48, Height: 40})
	g.Step(2 * chunk.CensusEvery)
	h0 := g.StateHash()
	v := g.ChunkActivity()
	if v1 := g.ChunkActivity(); v1 != v {
		t.Fatalf("two back-to-back ChunkActivity reads differ: %+v vs %+v (a read mutated the index)", v, v1)
	}
	levels := make([]chunk.Activity, 0, v.CW*v.CH)
	for cy := 0; cy < v.CH; cy++ {
		for cx := 0; cx < v.CW; cx++ {
			levels = append(levels, g.ChunkActivityAt(cx, cy))
		}
	}
	for i := 0; i < len(levels); i++ {
		if got := g.ChunkActivityAt(i%v.CW, i/v.CW); got != levels[i] {
			t.Fatalf("chunk (%d,%d) read %v then %v with no tick between (a read mutated the index)", i%v.CW, i/v.CW, levels[i], got)
		}
	}
	if h1 := g.StateHash(); h1 != h0 {
		t.Fatalf("StateHash %x -> %x: reading the read model changed the game", h0, h1)
	}
	if v2 := g.ChunkActivity(); v2 != v {
		t.Fatalf("view changed between two reads with no tick: %+v -> %+v", v, v2)
	}
	if len(g.maps) == 0 {
		t.Fatal("no maps")
	}
	for i, m := range g.maps {
		w, h := m.grid.Width(), m.grid.Height()
		want := chunk.New(w, h).Count()
		mv := m.chunkAct.View()
		sum := 0
		for _, n := range mv.Counts {
			sum += n
		}
		if want == 0 || sum != want {
			t.Errorf("map %d: counts %v sum to %d, want %d chunks (a zero view means the census has not run)", i, mv.Counts, sum, want)
		}
		if grid := chunk.New(w, h); mv.CW != grid.CW || mv.CH != grid.CH {
			t.Errorf("map %d: view grid %dx%d, want %dx%d", i, mv.CW, mv.CH, grid.CW, grid.CH)
		}
	}
}

// TestActivityStrideIsClimateWindow: the 250-tick window has one source.
func TestActivityStrideIsClimateWindow(t *testing.T) {
	t.Parallel()
	if got := chunk.ActivityBackground.Stride(); got != uint64(climateInterval) {
		t.Fatalf("Background stride = %d, want climateInterval %d", got, climateInterval)
	}
}
