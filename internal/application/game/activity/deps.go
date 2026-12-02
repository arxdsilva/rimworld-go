// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package activity

import "rimworld-go/internal/domain/world/chunk"

// The systems an index gates.
const (
	Plants System = iota
	Items
	Buildings
	NumSystems
)

// Host is everything the index reads from the simulation, as
// consumer-owned roles (.agents/specs/SOLID_GO.md §7, §10). Every method
// appends to the caller's buffer, so a host call moves nothing to the heap.
type Host interface {
	Census
	Contents
}

// Census is read once per census.
type Census interface {
	// Creatures lists every pawn, raider and animal with a tile, in list
	// order, with Hostile set for raiders.
	Creatures(buf []Mark) []Mark
	// Frames lists construction frames and blueprints.
	Frames(buf []Cell) []Cell
	// FireChunks is the fire count per chunk, or nil.
	FireChunks() []uint16
	// GrowingGrass reports whether chunk c has growing grass.
	GrowingGrass(c int) bool
}

// Contents is read on a stamp change (a rebuild) and by the self-check.
type Contents interface {
	// Plants lists every standing plant.
	Plants(buf []Cell) []Cell
	// Stacks lists every present stack, carried ones included with Loose
	// false, so the hook totals follow pickups without a rebuild.
	Stacks(buf []StackAt) []StackAt
	// Burners lists fuel-capable buildings holding fuel, in building
	// order.
	Burners(buf []Cell) []Cell
	// Stamp is the contents' change stamp.
	Stamp() Stamp
	// SelfCheck is the game's index check.
	SelfCheck() bool
}

// Mark is a creature's tile; Hostile is set for raiders.
type Mark struct {
	X, Y    int32
	Hostile bool
}

// Cell is a tile.
type Cell struct{ X, Y int32 }

// StackAt is a stack's tile and upkeep state: Loose is Carrier == 0
// (frames' stacks included, as the rot gate tests it), Perishable is
// Shelf() > 0.
type StackAt struct {
	X, Y                       int32
	Present, Loose, Perishable bool
}

// Stamp identifies the contents the counters were built from: store
// identities, list lengths and versions. The store identities must be
// pointer values: the index compares them with ==, which panics on an
// uncomparable dynamic type. The map size W×H lays out the chunk grid.
type Stamp struct {
	W, H                              int
	PlantStore, StackStore, BldgStore any
	Plants, Stacks, Bldgs, Fuel       int
	StructVer, LightVer               uint64
}

// System is an upkeep pass the index gates.
type System uint8

// View is the index's read model: chunk grid size, chunks per level,
// visits skipped per system, level changes and full counter rebuilds (a
// bypassed hook shows up in Rebuilds).
type View struct {
	CW, CH            int
	Counts            [chunk.NumActivities]int
	Skipped           [NumSystems]uint64
	Changes, Rebuilds uint64
}
