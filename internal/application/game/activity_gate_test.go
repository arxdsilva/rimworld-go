// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/activity"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/domain/world/chunk"
	"rimworld-go/internal/domain/world/plant"
)

// Chunk activity gates (40.1, AC-2): a gated game and an always-on game
// are the same game. The fixture is a 64x64 map (4x4 chunks) whose far
// corner holds only non-upkeep content, so its chunks can sleep.
//
//	chunk (0,0): colonist, wild plants, a perishable stack, a fuelled fire
//	chunk (3,3): a steel stack (not perishable): sleeps
//	chunk (3,2): an unfuelled campfire: sleeps
//	chunk (2,2): nothing: sleeps

const actSide = 64

// actWakeIDs are what actWake created.
type actWakeIDs struct{ stack, fire, plant entity.EntityID }

// newActGame builds the fixture; alwaysOn switches every gate off.
func newActGame(t testing.TB, alwaysOn bool) *Game {
	t.Helper()
	g := New(Config{Seed: 7, Width: actSide, Height: actSide})
	bareGround(g)
	SetActivityAlwaysOn(g, alwaysOn)
	jumpTo(g, 10, 7)
	sleepAnytime(g)
	if _, err := g.SpawnNamedPawn(8, 8, "Ada"); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		if _, err := g.SpawnPlant(2+i, 3); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := g.SpawnStack(item.Berries, 20, 5, 12); err != nil {
		t.Fatal(err)
	}
	if !g.BuildNow("campfire", "wood", "south", 10, 3) {
		t.Fatal("build the fuelled campfire")
	}
	g.FuelCampfire(10, 3)
	if _, err := g.SpawnStack(item.Steel, 50, 50, 50); err != nil {
		t.Fatal(err)
	}
	if !g.BuildNow("campfire", "wood", "south", 55, 40) {
		t.Fatal("build the unfuelled campfire")
	}
	return g
}

// actWake applies the wake events through the real game paths: a raw food
// stack dropped into a sleeping chunk (putStack), a refuelled campfire
// (setFuel) and a seedling planted in a sleeping chunk (spawnPlant).
func actWake(t testing.TB, g *Game) actWakeIDs {
	t.Helper()
	var w actWakeIDs
	var err error
	if w.stack, err = g.SpawnStack(item.Berries, 20, 60, 60); err != nil {
		t.Fatal(err)
	}
	g.FuelCampfire(55, 40)
	if w.fire = actCampfireAt(g, 55, 40); w.fire == 0 {
		t.Fatal("refuelled campfire has no fuel entry")
	}
	if w.plant, err = g.spawnPlant(plant.BerryBush, 40, 40, 100); err != nil {
		t.Fatal(err)
	}
	return w
}

// actCampfireAt finds the building at (x, y) on any layer.
func actCampfireAt(g *Game, x, y int) entity.EntityID {
	for id := range g.fuel {
		if b, ok := g.bldgs.Get(id); ok && b.X == x && b.Y == y {
			return id
		}
	}
	return 0
}

// actStep steps n ticks in windows of chunk.BackgroundStride, calling
// each at every boundary.
func actStep(n int, each func(), gs ...*Game) {
	for done := 0; done < n; {
		k := min(chunk.BackgroundStride, n-done)
		for _, g := range gs {
			g.Step(k)
		}
		done += k
		each()
	}
}

func actSkipped(v activity.View) (sum uint64) {
	for _, s := range v.Skipped {
		sum += s
	}
	return sum
}

// TestActivityGateIsOutcomePreserving: AC-2. The gates skip only work that
// is a no-op, so a gated game and an always-on game from the same seed
// agree on every window boundary, including after the real wake paths
// ran.
func TestActivityGateIsOutcomePreserving(t *testing.T) {
	t.Parallel()
	gated, ref := newActGame(t, false), newActGame(t, true)
	if a, b := gated.StateHash(), ref.StateHash(); a != b {
		t.Fatalf("fixtures differ before any step: %x vs %x", a, b)
	}
	same := func() {
		t.Helper()
		if a, b := gated.StateHash(), ref.StateHash(); a != b {
			t.Fatalf("tick %d: gated StateHash %x != always-on %x", gated.Tick(), a, b)
		}
	}
	actStep(3*chunk.BackgroundStride, same, gated, ref)

	v := ActivityView(gated)
	for s, name := range map[activity.System]string{activity.Plants: "plants", activity.Items: "items", activity.Buildings: "buildings"} {
		if v.Skipped[s] == 0 {
			t.Errorf("gate did not engage: Skipped[%s] = 0 after %d ticks (sleeping chunks: %d of %d)",
				name, gated.Tick(), v.Counts[chunk.ActivitySleeping], v.CW*v.CH)
		}
	}
	if n := actSkipped(ActivityView(ref)); n != 0 {
		t.Errorf("always-on game skipped %d visits, want 0", n)
	}
	if v.Counts[chunk.ActivitySleeping] == 0 {
		t.Error("no chunk is sleeping after three windows: the census/index is not implemented")
	}

	for _, c := range [][2]int{{3, 3}, {3, 2}, {2, 2}} {
		if got := gated.ChunkActivityAt(c[0], c[1]); got != chunk.ActivitySleeping {
			t.Fatalf("chunk (%d,%d) reads %v just before the wake events, want sleeping (else the synchronous-raise checks prove nothing)", c[0], c[1], got)
		}
	}
	wg, wr := actWake(t, gated), actWake(t, ref)
	if got := gated.ChunkActivityAt(3, 3); got < chunk.ActivityBackground {
		t.Errorf("chunk (3,3) reads %v right after a perishable stack landed in it, want at least background (synchronous raise)", got)
	}
	if got := gated.ChunkActivityAt(2, 2); got < chunk.ActivityBackground {
		t.Errorf("chunk (2,2) reads %v right after a plant sprouted in it, want at least background (synchronous raise)", got)
	}
	same()
	before, _ := gated.stacks.Get(wg.stack)
	fuel0, grow0 := gated.fuel[wg.fire], gated.plants.Ref(wg.plant).Growth
	actStep(3*chunk.BackgroundStride, same, gated, ref)

	for _, c := range []struct {
		name string
		g    *Game
		w    actWakeIDs
	}{{"gated", gated, wg}, {"always-on", ref, wr}} {
		st, ok := c.g.stacks.Get(c.w.stack)
		if !ok || st.Rot <= before.Rot {
			t.Errorf("%s: woken stack Rot = %d (present %v), want it to have advanced past %d", c.name, st.Rot, ok, before.Rot)
		}
		if f := c.g.fuel[c.w.fire]; f >= fuel0 {
			t.Errorf("%s: woken campfire fuel = %d, want it burnt below %d", c.name, f, fuel0)
		}
		if p, ok := c.g.plants.Get(c.w.plant); !ok || p.Growth <= grow0 {
			t.Errorf("%s: woken plant growth = %d (present %v), want it grown past %d", c.name, p.Growth, ok, grow0)
		}
	}
	if v := ActivityView(gated); v.Skipped[activity.Plants] == 0 || v.Skipped[activity.Items] == 0 || v.Skipped[activity.Buildings] == 0 {
		t.Errorf("skip counters after the wakes: %v, want all three above zero", v.Skipped)
	}
}
