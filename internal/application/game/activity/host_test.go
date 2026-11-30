// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package activity

import "rimworld-go/internal/domain/world/chunk"

// fakeBurner is a fuel-capable building and the fuel it holds.
type fakeBurner struct {
	X, Y int32
	fuel int
}

// fakeHost is an in-memory Host. Its mutators that name an index call the
// matching hook, the way the game's choke points do; writing the slices
// directly is a bypass (a load, a fixture or a dev hook). The stack list
// holds every present stack, carried ones with Loose false, so Stamp's
// Stacks is the number of present stacks.
type fakeHost struct {
	w, h      int
	plants    []Cell
	stacks    []StackAt
	burners   []fakeBurner
	creatures []Mark
	frames    []Cell
	fires     []uint16
	grass     []bool

	plantStore, stackStore, bldgStore *int
	fuelGen                           int
	structVer, lightVer               uint64
	selfCheck                         bool
}

func newFakeHost(w, h int) *fakeHost {
	return &fakeHost{w: w, h: h, plantStore: new(int), stackStore: new(int), bldgStore: new(int)}
}

func (f *fakeHost) Creatures(buf []Mark) []Mark { return append(buf, f.creatures...) }

func (f *fakeHost) Frames(buf []Cell) []Cell { return append(buf, f.frames...) }

func (f *fakeHost) FireChunks() []uint16 { return f.fires }

func (f *fakeHost) GrowingGrass(c int) bool { return c < len(f.grass) && f.grass[c] }

func (f *fakeHost) Plants(buf []Cell) []Cell { return append(buf, f.plants...) }

func (f *fakeHost) Stacks(buf []StackAt) []StackAt { return append(buf, f.stacks...) }

func (f *fakeHost) Burners(buf []Cell) []Cell {
	for _, b := range f.burners {
		if b.fuel > 0 {
			buf = append(buf, Cell{b.X, b.Y})
		}
	}
	return buf
}

func (f *fakeHost) Stamp() Stamp {
	return Stamp{
		W: f.w, H: f.h,
		PlantStore: f.plantStore, StackStore: f.stackStore, BldgStore: f.bldgStore,
		Plants: len(f.plants), Stacks: len(f.stacks), Bldgs: len(f.burners), Fuel: f.fuelGen,
		StructVer: f.structVer, LightVer: f.lightVer,
	}
}

func (f *fakeHost) SelfCheck() bool { return f.selfCheck }

// addPlant puts a plant on (x, y) through the hook.
func (f *fakeHost) addPlant(ix *Index, x, y int, now uint64) {
	f.plants = append(f.plants, Cell{int32(x), int32(y)})
	ix.PlantAdded(x, y, now)
}

// removePlant removes plant i through the hook.
func (f *fakeHost) removePlant(ix *Index, i int) {
	p := f.plants[i]
	f.plants = append(f.plants[:i], f.plants[i+1:]...)
	ix.PlantRemoved(int(p.X), int(p.Y))
}

// spawnStack adds a present stack through the hook.
func (f *fakeHost) spawnStack(ix *Index, to StackAt, now uint64) {
	to.Present = true
	f.stacks = append(f.stacks, to)
	ix.StackMoved(StackAt{}, to, now)
}

// moveStack changes stack i's tile or state through the hook.
func (f *fakeHost) moveStack(ix *Index, i int, to StackAt, now uint64) {
	to.Present = true
	from := f.stacks[i]
	f.stacks[i] = to
	ix.StackMoved(from, to, now)
}

// deleteStack removes stack i through the hook.
func (f *fakeHost) deleteStack(ix *Index, i int, now uint64) {
	from := f.stacks[i]
	f.stacks = append(f.stacks[:i], f.stacks[i+1:]...)
	ix.StackMoved(from, StackAt{}, now)
}

// setFuel sets burner i's fuel, which bumps the light version as a lit
// campfire does; no hook, so the caller runs SyncBurners as burnFuel does.
func (f *fakeHost) setFuel(i, fuel int) {
	f.burners[i].fuel = fuel
	f.lightVer++
}

// truth is the true upkeep per chunk of g, counted from the fake's lists.
func (f *fakeHost) truth(g chunk.Grid) (plants, perish, fuel []int) {
	plants, perish, fuel = make([]int, g.Count()), make([]int, g.Count()), make([]int, g.Count())
	on := func(x, y int32) (int, bool) {
		if x < 0 || y < 0 || int(x) >= g.W || int(y) >= g.H {
			return 0, false
		}
		return g.Of(int(x), int(y)), true
	}
	for _, p := range f.plants {
		if c, ok := on(p.X, p.Y); ok {
			plants[c]++
		}
	}
	for _, s := range f.stacks {
		if c, ok := on(s.X, s.Y); ok && s.Present && s.Loose && s.Perishable {
			perish[c]++
		}
	}
	for _, b := range f.burners {
		if c, ok := on(b.X, b.Y); ok && b.fuel > 0 {
			fuel[c]++
		}
	}
	return plants, perish, fuel
}

// tileOf is a tile inside chunk (cx, cy).
func tileOf(cx, cy int) (x, y int) { return cx*chunk.Size + 3, cy*chunk.Size + 5 }
