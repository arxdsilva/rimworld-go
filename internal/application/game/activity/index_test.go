// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package activity

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"rimworld-go/internal/domain/world/chunk"
)

// levelLetters is chunk.Activity as one letter: Sleeping, Background,
// Active, Critical.
const levelLetters = "SBAC"

// levels is the index's levels over grid g, one letter per chunk, rows
// separated by '|'.
func levels(ix *Index, g chunk.Grid) string {
	var b strings.Builder
	for cy := range g.CH {
		if cy > 0 {
			b.WriteByte('|')
		}
		for cx := range g.CW {
			b.WriteByte(levelLetters[ix.Level(cx, cy)])
		}
	}
	return b.String()
}

// panicOf runs fn and returns its panic message, or "" when it returns.
func panicOf(fn func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	fn()
	return ""
}

// synced is a 64x64 (4x4-chunk) fake host and an index synced at tick 0.
func synced(t *testing.T) (*fakeHost, *Index) {
	t.Helper()
	f := newFakeHost(64, 64)
	ix := &Index{}
	ix.Sync(f, 0)
	if v := ix.View(); v.CW != 4 || v.CH != 4 || v.Counts[chunk.ActivitySleeping] != 16 || v.Rebuilds != 1 {
		t.Fatalf("after the first Sync: view %+v, want a 4x4 grid, 16 sleeping, 1 rebuild", v)
	}
	return f, ix
}

// C1: whatever sequence of hooks, bypasses and censuses, a Sleeping chunk
// holds no plant, perishable loose stack or fuelled burner.
func TestSleepingImpliesNoUpkeep(t *testing.T) {
	r := rand.New(rand.NewPCG(40, 1))
	f := newFakeHost(128, 128) // 8x8 chunks
	g := chunk.New(f.w, f.h)
	ix := &Index{}
	tile := func() (int, int) { return r.IntN(f.w), r.IntN(f.h) }
	stack := func() StackAt {
		x, y := tile()
		return StackAt{X: int32(x), Y: int32(y), Loose: r.IntN(4) != 0, Perishable: r.IntN(2) == 0}
	}
	now, falls, woke := uint64(0), 0, 0
	prev := make([]chunk.Activity, g.Count())
	for step := range 10000 {
		now += uint64(r.IntN(20))
		switch op := r.IntN(12); {
		case op == 0 && len(f.plants) < 24:
			x, y := tile()
			f.addPlant(ix, x, y, now)
		case op <= 1 && len(f.plants) > 0:
			f.removePlant(ix, r.IntN(len(f.plants)))
		case op == 2 && len(f.stacks) < 24:
			f.spawnStack(ix, stack(), now)
		case op == 3 && len(f.stacks) > 0:
			f.moveStack(ix, r.IntN(len(f.stacks)), stack(), now)
		case op <= 4 && len(f.stacks) > 0:
			f.deleteStack(ix, r.IntN(len(f.stacks)), now)
		case op == 5 && len(f.burners) < 6:
			x, y := tile()
			f.burners = append(f.burners, fakeBurner{X: int32(x), Y: int32(y), fuel: r.IntN(2)})
			f.structVer++
			ix.SyncBurners(f, now)
		case op == 6 && len(f.burners) > 0:
			f.setFuel(r.IntN(len(f.burners)), r.IntN(2))
			ix.SyncBurners(f, now)
		case op == 7 && len(f.plants) < 24: // bypass: a fixture adds a plant
			x, y := tile()
			f.plants = append(f.plants, Cell{int32(x), int32(y)})
			ix.Sync(f, now)
		case op == 8 && len(f.stacks) > 0: // bypass: a dev hook deletes a stack
			f.stacks = f.stacks[:len(f.stacks)-1]
			ix.Sync(f, now)
		case op == 9:
			f.creatures = f.creatures[:0]
			for range r.IntN(4) {
				x, y := tile()
				f.creatures = append(f.creatures, Mark{X: int32(x), Y: int32(y), Hostile: r.IntN(8) == 0})
			}
		default:
			ix.Census(f, now)
		}
		plants, perish, fuel := f.truth(g)
		v := ix.View()
		if sum := v.Counts[0] + v.Counts[1] + v.Counts[2] + v.Counts[3]; v.CW != g.CW || v.CH != g.CH || sum != g.Count() {
			t.Fatalf("step %d: view %dx%d with %d chunks counted, want %dx%d and %d", step, v.CW, v.CH, sum, g.CW, g.CH, g.Count())
		}
		for c := range g.Count() {
			lvl := ix.Level(c%g.CW, c/g.CW)
			if lvl == chunk.ActivitySleeping && plants[c]+perish[c]+fuel[c] != 0 {
				t.Fatalf("step %d: chunk %d sleeping with %d plants, %d perishables, %d fuelled burners",
					step, c, plants[c], perish[c], fuel[c])
			}
			if lvl == chunk.ActivitySleeping && prev[c] != chunk.ActivitySleeping {
				falls++
			}
			if lvl != chunk.ActivitySleeping && prev[c] == chunk.ActivitySleeping {
				woke++
			}
			prev[c] = lvl
		}
	}
	if falls == 0 || woke == 0 {
		t.Fatalf("the sequence never woke (%d) and settled (%d) a chunk: it proves nothing", woke, falls)
	}
}

// C2: an increment into a Sleeping chunk lifts its gate in the same call.
func TestIncrementRaisesAtOnce(t *testing.T) {
	f, ix := synced(t)
	if !ix.SkipChunk(Plants, 5) || !ix.SkipChunk(Items, 6) {
		t.Fatal("chunks 5 and 6 should start skippable")
	}
	if v := ix.View(); v.Skipped != [NumSystems]uint64{1, 1, 0} {
		t.Fatalf("Skipped = %v, want [1 1 0]", v.Skipped)
	}
	x, y := tileOf(1, 1) // chunk 5
	f.addPlant(ix, x, y, 10)
	if ix.SkipChunk(Plants, 5) || ix.Level(1, 1) != chunk.ActivityBackground {
		t.Fatalf("PlantAdded left chunk 5 at %v, still skippable", ix.Level(1, 1))
	}
	// A stack that is not upkeep (carried, or not perishable) does not wake.
	x, y = tileOf(2, 1) // chunk 6
	f.spawnStack(ix, StackAt{X: int32(x), Y: int32(y), Loose: true}, 20)
	f.spawnStack(ix, StackAt{X: int32(x), Y: int32(y), Perishable: true}, 20)
	if !ix.SkipChunk(Items, 6) {
		t.Fatal("a non-perishable or carried stack woke chunk 6")
	}
	f.moveStack(ix, 1, StackAt{X: int32(x), Y: int32(y), Loose: true, Perishable: true}, 30) // set down
	if ix.SkipChunk(Items, 6) || ix.Level(2, 1) != chunk.ActivityBackground {
		t.Fatalf("a perishable stack set down left chunk 6 at %v, still skippable", ix.Level(2, 1))
	}
	// A decrement never lowers a level.
	f.removePlant(ix, 0)
	f.deleteStack(ix, 1, 40)
	v := ix.View()
	if ix.Level(1, 1) != chunk.ActivityBackground || ix.Level(2, 1) != chunk.ActivityBackground {
		t.Fatal("a decrement lowered a level")
	}
	if v.Changes != 2 || v.Rebuilds != 1 || v.Skipped != [NumSystems]uint64{1, 2, 0} {
		t.Fatalf("view %+v: want 2 changes, 1 rebuild, skipped [1 2 0]", v)
	}
	ix.Sync(f, 50)
	if ix.View().Rebuilds != 1 {
		t.Fatal("hook-only steps left the totals out of step with the stamp (Sync rebuilt)")
	}
}

// A hook raise holds Background for a full hold before a census lets it
// fall, and an empty chunk then settles to Sleeping.
func TestRaisedChunkHoldsBeforeFalling(t *testing.T) {
	f, ix := synced(t)
	x, y := tileOf(3, 0) // chunk 3
	f.addPlant(ix, x, y, 1000)
	f.removePlant(ix, 0)
	for now := uint64(1060); now < 1000+chunk.ActivityBackground.Hold(); now += chunk.CensusEvery {
		ix.Census(f, now)
		if ix.Level(3, 0) != chunk.ActivityBackground {
			t.Fatalf("tick %d: chunk 3 fell to %v before its hold", now, ix.Level(3, 0))
		}
	}
	ix.Census(f, 1300)
	if ix.Level(3, 0) != chunk.ActivitySleeping || !ix.SkipChunk(Plants, 3) {
		t.Fatalf("tick 1300: chunk 3 at %v, want sleeping after the hold", ix.Level(3, 0))
	}
	if v := ix.View(); v.Changes != 2 {
		t.Fatalf("Changes = %d, want 2 (the raise and the fall)", v.Changes)
	}
}

// A fresh grid enters each chunk at the tick of the Sync that laid it out,
// so its hold runs from there.
func TestFreshRebuildEntersAtSyncTick(t *testing.T) {
	f := newFakeHost(64, 64)
	x, y := tileOf(2, 0) // chunk 2
	f.plants = []Cell{{int32(x), int32(y)}}
	ix := &Index{}
	ix.Sync(f, 1000)
	f.removePlant(ix, 0)
	for now := uint64(1060); now < 1250; now += chunk.CensusEvery {
		ix.Census(f, now)
		if ix.Level(2, 0) != chunk.ActivityBackground {
			t.Fatalf("tick %d: chunk 2 fell to %v before its hold from tick 1000", now, ix.Level(2, 0))
		}
	}
	ix.Census(f, 1300)
	if ix.Level(2, 0) != chunk.ActivitySleeping {
		t.Fatalf("tick 1300: chunk 2 at %v, want sleeping", ix.Level(2, 0))
	}
}

// Picking up and setting down stacks is hook-only: the totals follow the
// stamp's present-stack count and nothing rebuilds.
func TestPickupAndDropNeverRebuild(t *testing.T) {
	f, ix := synced(t)
	x, y := tileOf(0, 0)
	f.spawnStack(ix, StackAt{X: int32(x), Y: int32(y), Loose: true, Perishable: true}, 1)
	for i := range 20 {
		now := uint64(2 + i)
		f.moveStack(ix, 0, StackAt{X: int32(x), Y: int32(y), Perishable: true}, now) // picked up
		ix.Sync(f, now)
		x, y = tileOf(i%4, (i/4)%4)
		f.moveStack(ix, 0, StackAt{X: int32(x), Y: int32(y), Loose: true, Perishable: true}, now) // set down
		ix.SyncBurners(f, now)
		if ix.SkipChunk(Items, chunk.New(64, 64).Of(x, y)) {
			t.Fatalf("drop %d: the stack's chunk is skippable", i)
		}
	}
	if r := ix.View().Rebuilds; r != 1 {
		t.Fatalf("Rebuilds = %d after hook-only pickups and drops, want 1", r)
	}
}

// C3: the stamp decides when the counters are rebuilt, and which part of it
// only the burner recount reads.
func TestStampMismatchRebuilds(t *testing.T) {
	rebuilds := []struct {
		name   string
		change func(f *fakeHost)
	}{
		{"plant store", func(f *fakeHost) { f.plantStore = new(int) }},
		{"stack store", func(f *fakeHost) { f.stackStore = new(int) }},
		{"building store", func(f *fakeHost) { f.bldgStore = new(int) }},
		{"plant list length", func(f *fakeHost) { f.plants = append(f.plants, Cell{1, 1}) }},
		{"stack list length", func(f *fakeHost) { f.stacks = append(f.stacks, StackAt{Present: true}) }},
		{"map width", func(f *fakeHost) { f.w = 80 }},
		{"map height", func(f *fakeHost) { f.h = 48 }},
	}
	for _, tc := range rebuilds {
		t.Run(tc.name, func(t *testing.T) {
			f, ix := synced(t)
			ix.Sync(f, 1)
			tc.change(f)
			ix.Sync(f, 2)
			if r := ix.View().Rebuilds; r != 2 {
				t.Fatalf("Rebuilds = %d, want 2", r)
			}
			ix.Sync(f, 3)
			if r := ix.View().Rebuilds; r != 2 {
				t.Fatalf("Rebuilds = %d after a second Sync, want still 2", r)
			}
		})
	}
	burnerOnly := []struct {
		name   string
		change func(f *fakeHost)
	}{
		{"structure version", func(f *fakeHost) { f.structVer++ }},
		{"light version", func(f *fakeHost) { f.lightVer++ }},
		{"building count", func(f *fakeHost) { f.burners = append(f.burners, fakeBurner{X: 60, Y: 60}) }},
		{"fuel", func(f *fakeHost) { f.fuelGen++ }},
	}
	for _, tc := range burnerOnly {
		t.Run(tc.name, func(t *testing.T) {
			f, ix := synced(t)
			x, y := tileOf(2, 2) // chunk 10
			f.burners = append(f.burners, fakeBurner{X: int32(x), Y: int32(y)})
			f.bldgStore = new(int)
			ix.Sync(f, 1) // rebuild: an unfuelled burner, chunk 10 sleeping
			f.burners[0].fuel = 5
			tc.change(f)
			ix.Sync(f, 2)
			if !ix.SkipChunk(Buildings, 10) {
				t.Fatal("Sync alone recounted fuel")
			}
			ix.SyncBurners(f, 3)
			if ix.SkipChunk(Buildings, 10) {
				t.Fatal("SyncBurners did not recount fuel after the burner stamp moved")
			}
			if r := ix.View().Rebuilds; r != 2 {
				t.Fatalf("Rebuilds = %d, want 2 (the burner recount is not a rebuild)", r)
			}
		})
	}
	t.Run("bypassed write is reflected", func(t *testing.T) {
		f, ix := synced(t)
		x, y := tileOf(3, 3) // chunk 15
		f.stacks = append(f.stacks, StackAt{X: int32(x), Y: int32(y), Present: true, Loose: true, Perishable: true})
		ix.Sync(f, 7)
		if ix.SkipChunk(Items, 15) || ix.Level(3, 3) != chunk.ActivityBackground {
			t.Fatalf("a stack written past the hooks left chunk 15 at %v", ix.Level(3, 3))
		}
	})
	t.Run("resize lays out a fresh grid", func(t *testing.T) {
		f, ix := synced(t)
		x, y := tileOf(1, 0)
		f.addPlant(ix, x, y, 1)
		f.w, f.h = 100, 20
		ix.Sync(f, 2)
		v := ix.View()
		if v.CW != 7 || v.CH != 2 || v.Counts[chunk.ActivityBackground] != 1 || v.Counts[chunk.ActivitySleeping] != 13 {
			t.Fatalf("view %+v: want a 7x2 grid with 1 background chunk", v)
		}
	})
}

// C4: what the census sees sets each chunk's level.
func TestCensusLevels(t *testing.T) {
	cases := []struct {
		name  string
		setup func(f *fakeHost)
		want  string
	}{
		{"empty", func(*fakeHost) {}, "SSSS|SSSS|SSSS|SSSS"},
		{"creature", func(f *fakeHost) {
			x, y := tileOf(1, 1)
			f.creatures = []Mark{{X: int32(x), Y: int32(y)}}
		}, "SSSS|SASS|SSSS|SSSS"},
		{"frame", func(f *fakeHost) {
			x, y := tileOf(2, 2)
			f.frames = []Cell{{int32(x), int32(y)}}
		}, "SSSS|SSSS|SSAS|SSSS"},
		{"hostile in column 0 does not wrap", func(f *fakeHost) {
			x, y := tileOf(0, 1)
			f.creatures = []Mark{{X: int32(x), Y: int32(y), Hostile: true}}
		}, "CCSS|CCSS|CCSS|SSSS"},
		{"hostile in the corner", func(f *fakeHost) {
			x, y := tileOf(3, 3)
			f.creatures = []Mark{{X: int32(x), Y: int32(y), Hostile: true}}
		}, "SSSS|SSSS|SSCC|SSCC"},
		{"fire in column 0", func(f *fakeHost) {
			f.fires = make([]uint16, 16)
			f.fires[8] = 2
		}, "SSSS|CCSS|CCSS|CCSS"},
		{"short fire slice", func(f *fakeHost) { f.fires = []uint16{0, 1} }, "CCCS|CCCS|SSSS|SSSS"},
		{"long fire slice", func(f *fakeHost) {
			f.fires = make([]uint16, 40)
			f.fires[39] = 1
		}, "SSSS|SSSS|SSSS|SSSS"},
		{"grass", func(f *fakeHost) {
			f.grass = make([]bool, 16)
			f.grass[10] = true
		}, "SSSS|SSSS|SSBS|SSSS"},
		{"plant", func(f *fakeHost) {
			x, y := tileOf(3, 1)
			f.plants = []Cell{{int32(x), int32(y)}}
		}, "SSSS|SSSB|SSSS|SSSS"},
		{"off-map marks are ignored", func(f *fakeHost) {
			f.creatures = []Mark{{X: -1, Y: 5, Hostile: true}, {X: 64, Y: 0}}
			f.frames = []Cell{{0, 70}}
		}, "SSSS|SSSS|SSSS|SSSS"},
		{"hostile outranks occupied and upkeep", func(f *fakeHost) {
			x, y := tileOf(1, 1)
			f.creatures = []Mark{{X: int32(x), Y: int32(y), Hostile: true}, {X: int32(x), Y: int32(y)}}
			f.plants = []Cell{{int32(x), int32(y)}}
			f.grass = []bool{3: true}
		}, "CCCB|CCCS|CCCS|SSSS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeHost(64, 64)
			tc.setup(f)
			ix := &Index{}
			ix.Census(f, 60)
			if got := levels(ix, chunk.New(64, 64)); got != tc.want {
				t.Fatalf("levels\n got %s\nwant %s", got, tc.want)
			}
			v := ix.View()
			if sum := v.Counts[0] + v.Counts[1] + v.Counts[2] + v.Counts[3]; sum != 16 {
				t.Fatalf("Counts %v sum to %d, want 16", v.Counts, sum)
			}
		})
	}
}

// C5: a creature pacing between two chunks every 90 ticks, against a
// 60-tick census, wakes each chunk once and never lets it flap.
func TestIndexDoesNotFlap(t *testing.T) {
	f := newFakeHost(64, 64)
	ix := &Index{}
	ax, ay := tileOf(0, 0)
	bx, by := tileOf(1, 0)
	changes := [2]int{}
	prev := [2]chunk.Activity{}
	for now := uint64(0); now <= 3000; now++ {
		if (now/90)%2 == 0 {
			f.creatures = []Mark{{X: int32(ax), Y: int32(ay)}}
		} else {
			f.creatures = []Mark{{X: int32(bx), Y: int32(by)}}
		}
		if now%chunk.CensusEvery != 0 {
			continue
		}
		ix.Census(f, now)
		for c := range 2 {
			if lvl := ix.Level(c, 0); lvl != prev[c] {
				changes[c]++
				prev[c] = lvl
			}
		}
	}
	for c, n := range changes {
		if n < 1 || n > 4 {
			t.Fatalf("chunk %d changed level %d times, want 1..4", c, n)
		}
	}
}

// C6: always-on disables every gate, and only while it is on.
func TestAlwaysOnNeverSkips(t *testing.T) {
	_, ix := synced(t)
	ix.SetAlwaysOn(true)
	for s := range NumSystems {
		for c := range 16 {
			if ix.SkipChunk(s, c) {
				t.Fatalf("always-on: system %d skipped chunk %d", s, c)
			}
			x, y := tileOf(c%4, c/4)
			if ix.Skip(s, x, y) {
				t.Fatalf("always-on: system %d skipped tile (%d, %d)", s, x, y)
			}
		}
	}
	if v := ix.View(); v.Skipped != [NumSystems]uint64{} {
		t.Fatalf("always-on counted skips %v", v.Skipped)
	}
	ix.SetAlwaysOn(false)
	if !ix.SkipChunk(Buildings, 0) || !ix.Skip(Items, 63, 63) {
		t.Fatal("gates stayed off after always-on was cleared")
	}
	if v := ix.View(); v.Skipped != [NumSystems]uint64{0, 1, 1} {
		t.Fatalf("Skipped = %v, want [0 1 1]", v.Skipped)
	}
}

// C6: upkeep moved into a Sleeping chunk past the hooks, with the stamp
// unchanged, panics the census self-check naming the chunk and system.
func TestSelfCheckPanicsOnHiddenUpkeep(t *testing.T) {
	cases := []struct {
		name  string
		place func(f *fakeHost, x, y int32)
		move  func(f *fakeHost, x, y int32)
	}{
		{"plants", func(f *fakeHost, x, y int32) { f.plants = []Cell{{x, y}} },
			func(f *fakeHost, x, y int32) { f.plants[0] = Cell{x, y} }},
		{"items", func(f *fakeHost, x, y int32) {
			f.stacks = []StackAt{{X: x, Y: y, Present: true, Loose: true, Perishable: true}}
		}, func(f *fakeHost, x, y int32) { f.stacks[0].X, f.stacks[0].Y = x, y }},
		{"buildings", func(f *fakeHost, x, y int32) { f.burners = []fakeBurner{{X: x, Y: y, fuel: 3}} },
			func(f *fakeHost, x, y int32) { f.burners[0].X, f.burners[0].Y = x, y }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeHost(64, 64)
			x0, y0 := tileOf(0, 0)
			tc.place(f, int32(x0), int32(y0))
			ix := &Index{}
			ix.Sync(f, 0)
			x, y := tileOf(1, 2) // chunk 9
			tc.move(f, int32(x), int32(y))
			f.selfCheck = true
			if msg := panicOf(func() { ix.Sync(f, 1); ix.SyncBurners(f, 1) }); msg != "" {
				t.Fatalf("Sync or SyncBurners self-checked: %s", msg)
			}
			f.selfCheck = false
			if msg := panicOf(func() { ix.Census(f, 60) }); msg != "" {
				t.Fatalf("census without the self-check panicked: %s", msg)
			}
			f.selfCheck = true
			msg := panicOf(func() { ix.Census(f, 120) })
			if !strings.Contains(msg, "chunk 9 ") || !strings.Contains(msg, tc.name) {
				t.Fatalf("census panic %q, want it to name chunk 9 and %s", msg, tc.name)
			}
		})
	}
}

// C8: a refuelled burner in a Sleeping chunk is awake after SyncBurners;
// Sync alone neither raises it nor consumes the change.
func TestRefuelRaises(t *testing.T) {
	f := newFakeHost(64, 64)
	x, y := tileOf(2, 3) // chunk 14
	f.burners = []fakeBurner{{X: int32(x), Y: int32(y)}}
	ix := &Index{}
	ix.Sync(f, 0)
	if !ix.SkipChunk(Buildings, 14) || ix.View().Rebuilds != 1 {
		t.Fatalf("an unfuelled burner: chunk 14 not skippable or rebuilds %d", ix.View().Rebuilds)
	}
	f.setFuel(0, 10)
	ix.Sync(f, 5)
	if !ix.SkipChunk(Buildings, 14) {
		t.Fatal("Sync alone raised the refuelled chunk")
	}
	ix.Sync(f, 6)
	ix.SyncBurners(f, 7)
	if ix.SkipChunk(Buildings, 14) || ix.Level(2, 3) != chunk.ActivityBackground {
		t.Fatal("SyncBurners after Sync did not raise the refuelled chunk: Sync consumed the change")
	}
	if v := ix.View(); v.Rebuilds != 1 || v.Changes != 1 || v.Skipped != [NumSystems]uint64{0, 0, 2} {
		t.Fatalf("view %+v: want 1 rebuild, 1 change, skipped [0 0 2]", v)
	}
	// Burnt out, the burner no longer holds the chunk awake.
	f.setFuel(0, 0)
	for now := uint64(60); now <= 600; now += chunk.CensusEvery {
		ix.Census(f, now)
	}
	if !ix.SkipChunk(Buildings, 14) {
		t.Fatalf("a burnt-out burner kept chunk 14 at %v", ix.Level(2, 3))
	}
}

// Before the first Sync and off the grid the index answers safely, and
// hooks there only adjust totals.
func TestUnsyncedAndOffGrid(t *testing.T) {
	ix := &Index{}
	if ix.Skip(Plants, 0, 0) || ix.SkipChunk(Plants, 0) || ix.Level(0, 0) != chunk.ActivitySleeping {
		t.Fatal("an unsynced index gated or reported a level")
	}
	ix.PlantAdded(5, 5, 1)
	ix.PlantRemoved(5, 5)
	ix.StackMoved(StackAt{}, StackAt{X: 1, Y: 1, Present: true, Loose: true, Perishable: true}, 1)
	if v := ix.View(); v != (View{}) {
		t.Fatalf("hooks before Sync changed the view: %+v", v)
	}
	f := newFakeHost(64, 64)
	f.stacks = []StackAt{{X: 1, Y: 1, Present: true, Loose: true, Perishable: true}}
	ix.Sync(f, 2)
	if v := ix.View(); v.Rebuilds != 1 || ix.Level(0, 0) != chunk.ActivityBackground {
		t.Fatalf("first Sync: view %+v, chunk 0 at %v", v, ix.Level(0, 0))
	}
	f.addPlant(ix, -1, 3, 3)
	f.addPlant(ix, 3, 64, 3)
	f.spawnStack(ix, StackAt{X: 64, Y: 0, Loose: true, Perishable: true}, 3)
	ix.Sync(f, 4)
	if v := ix.View(); v.Rebuilds != 1 || v.Counts[chunk.ActivitySleeping] != 15 {
		t.Fatalf("off-grid hooks: view %+v, want no rebuild and 15 sleeping", v)
	}
	for _, p := range [][2]int{{-1, 0}, {0, -1}, {64, 0}, {0, 64}} {
		if ix.Skip(Plants, p[0], p[1]) {
			t.Fatalf("Skip off the grid at %v", p)
		}
	}
	if ix.SkipChunk(Plants, -1) || ix.SkipChunk(Plants, 16) || ix.SkipChunk(NumSystems, 1) {
		t.Fatal("SkipChunk off the grid or for an unknown system")
	}
	if ix.Level(-1, 0) != chunk.ActivitySleeping || ix.Level(4, 0) != chunk.ActivitySleeping || ix.Level(0, 4) != chunk.ActivitySleeping {
		t.Fatal("Level off the grid is not sleeping")
	}
}
