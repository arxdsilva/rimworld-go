// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package activity

import (
	"fmt"

	"rimworld-go/internal/domain/world/chunk"
)

// upkeep is one chunk's exact upkeep counts: standing plants, perishable
// loose stacks and fuel-capable buildings holding fuel.
type upkeep struct{ plants, perish, fuel int32 }

// any reports upkeep. A negative count (a hook out of step) counts as
// upkeep, so drift keeps a chunk awake rather than asleep.
func (u upkeep) any() bool { return u.plants != 0 || u.perish != 0 || u.fuel != 0 }

// state is one chunk's level, the tick it was entered and its upkeep.
type state struct {
	since uint64
	up    upkeep
	level chunk.Activity
}

// burnerStamp is the part of a Stamp only the fuel counters depend on.
type burnerStamp struct {
	structVer, lightVer uint64
	bldgs, fuel         int
}

// scratch holds the buffers reused across calls, so nothing allocates once
// they have grown to the map.
type scratch struct {
	marks             []Mark
	cells             []Cell
	stacks            []StackAt
	check             []upkeep
	occupied, hostile chunk.Set
}

// Index is one map's chunk activity index: derived, never saved. The zero
// value is ready to use.
//
// Invariant: a chunk is Sleeping only if its three upkeep counters are
// zero. Every counter increment raises its chunk to at least Background in
// the same call, a census lets a chunk fall to Sleeping only when it sees
// no upkeep, and a stamp mismatch rebuilds every counter from the host, so
// writes that bypassed the hooks (loads, fixtures, dev hooks) are caught.
// Store identities in the Stamp are compared with ==, so a host passes
// comparable values (pointers), as haul.Ground does.
type Index struct {
	grid              chunk.Grid
	chunks            []state
	counts            [chunk.NumActivities]int
	stamp             Stamp       // the stamp of the last rebuild
	burners           burnerStamp // the burner stamp of the last fuel count
	nPlants, nStacks  int         // the totals the hooks have seen
	skipped           [NumSystems]uint64
	changes, rebuilds uint64
	buf               scratch
	ok, alwaysOn      bool
}

// Sync verifies the plant and stack stamp, rebuilds all counters on a
// change and raises chunks holding upkeep.
func (ix *Index) Sync(h Contents, now uint64) { ix.sync(h, now) }

// sync is Sync, returning the stamp it read.
func (ix *Index) sync(h Contents, now uint64) Stamp {
	s := h.Stamp()
	if ix.ok && s.W == ix.stamp.W && s.H == ix.stamp.H &&
		s.PlantStore == ix.stamp.PlantStore && s.StackStore == ix.stamp.StackStore &&
		s.BldgStore == ix.stamp.BldgStore && s.Plants == ix.nPlants && s.Stacks == ix.nStacks {
		return s
	}
	ix.rebuild(h, s, now)
	return s
}

// SyncBurners, after Sync, recounts the fuel counters when the burner
// stamp moved and raises chunks that hold fuel. Only burnFuel and Census
// call it, never the per-tick plant gate.
func (ix *Index) SyncBurners(h Contents, now uint64) {
	b := burnersOf(ix.sync(h, now))
	if b == ix.burners {
		return
	}
	ix.burners = b
	for c := range ix.chunks {
		ix.chunks[c].up.fuel = 0
	}
	ix.buf.cells = h.Burners(ix.buf.cells[:0])
	for _, p := range ix.buf.cells {
		if c, ok := ix.at(int(p.X), int(p.Y)); ok {
			ix.chunks[c].up.fuel++
		}
	}
	for c := range ix.chunks {
		if ix.chunks[c].up.fuel > 0 {
			ix.raise(c, now)
		}
	}
}

// Census reclassifies every chunk from creatures, frames, fires and grass.
func (ix *Index) Census(h Host, now uint64) {
	ix.SyncBurners(h, now)
	if h.SelfCheck() {
		ix.selfCheck(h)
	}
	occ, hot := ix.buf.occupied, ix.buf.hostile
	occ.Clear()
	hot.Clear()
	ix.buf.marks = h.Creatures(ix.buf.marks[:0])
	for _, m := range ix.buf.marks {
		if c, ok := ix.at(int(m.X), int(m.Y)); ok {
			occ.Add(c)
			if m.Hostile {
				ix.halo(hot, c)
			}
		}
	}
	ix.buf.cells = h.Frames(ix.buf.cells[:0])
	for _, p := range ix.buf.cells {
		if c, ok := ix.at(int(p.X), int(p.Y)); ok {
			occ.Add(c)
		}
	}
	fires := h.FireChunks()
	for c := range min(len(fires), len(ix.chunks)) {
		if fires[c] > 0 {
			ix.halo(hot, c)
		}
	}
	for c := range ix.chunks {
		st := &ix.chunks[c]
		raw := chunk.Classify(hot.Has(c), occ.Has(c), st.up.any() || h.GrowingGrass(c))
		lvl, since := chunk.Settle(st.level, raw, st.since, now)
		ix.set(c, lvl)
		st.since = since
	}
}

// PlantAdded records a plant at (x, y).
func (ix *Index) PlantAdded(x, y int, now uint64) {
	ix.nPlants++
	if c, ok := ix.at(x, y); ok {
		ix.chunks[c].up.plants++
		ix.raise(c, now)
	}
}

// PlantRemoved records a plant gone from (x, y).
func (ix *Index) PlantRemoved(x, y int) {
	ix.nPlants--
	if c, ok := ix.at(x, y); ok {
		ix.chunks[c].up.plants--
	}
}

// StackMoved records a stack changing from one state or tile to another:
// Present counts towards the stack total, a present loose perishable
// stack towards its chunk's upkeep.
func (ix *Index) StackMoved(from, to StackAt, now uint64) {
	if from.Present {
		ix.nStacks--
	}
	if to.Present {
		ix.nStacks++
	}
	if perishable(from) {
		if c, ok := ix.at(int(from.X), int(from.Y)); ok {
			ix.chunks[c].up.perish--
		}
	}
	if perishable(to) {
		if c, ok := ix.at(int(to.X), int(to.Y)); ok {
			ix.chunks[c].up.perish++
			ix.raise(c, now)
		}
	}
}

// Skip reports whether system s may skip tile (x, y) this tick.
func (ix *Index) Skip(s System, x, y int) bool {
	c, ok := ix.at(x, y)
	return ok && ix.SkipChunk(s, c)
}

// SkipChunk reports whether system s may skip chunk c this tick: only a
// Sleeping chunk (the one level with stride 0) is skipped.
func (ix *Index) SkipChunk(s System, c int) bool {
	if ix.alwaysOn || !ix.ok || s >= NumSystems || c < 0 || c >= len(ix.chunks) ||
		ix.chunks[c].level.Stride() != 0 {
		return false
	}
	ix.skipped[s]++
	return true
}

// SetAlwaysOn disables (on) or enables every gate.
func (ix *Index) SetAlwaysOn(on bool) { ix.alwaysOn = on }

// View is the index's read model; it never builds or mutates the index.
func (ix *Index) View() View {
	return View{
		CW: ix.grid.CW, CH: ix.grid.CH,
		Counts:  ix.counts,
		Skipped: ix.skipped,
		Changes: ix.changes, Rebuilds: ix.rebuilds,
	}
}

// Level is chunk (cx, cy)'s activity; Sleeping off the grid.
func (ix *Index) Level(cx, cy int) chunk.Activity {
	if !ix.ok || cx < 0 || cy < 0 || cx >= ix.grid.CW || cy >= ix.grid.CH {
		return chunk.ActivitySleeping
	}
	return ix.chunks[cy*ix.grid.CW+cx].level
}

// rebuild recounts every counter from h and resets the totals and both
// stamps from s. A new map size lays out a fresh grid at each chunk's
// upkeep level; otherwise levels are kept and chunks holding upkeep raised.
func (ix *Index) rebuild(h Contents, s Stamp, now uint64) {
	ix.rebuilds++
	fresh := !ix.ok || s.W != ix.grid.W || s.H != ix.grid.H
	if fresh {
		ix.layout(max(s.W, 0), max(s.H, 0))
	}
	ix.ok = true
	chk := ix.tally(h)
	for c := range ix.chunks {
		st := &ix.chunks[c]
		st.up = chk[c]
		switch {
		case fresh:
			st.level, st.since = chunk.Classify(false, false, st.up.any()), now
			ix.counts[st.level]++
		case st.up.any():
			ix.raise(c, now)
		}
	}
	ix.stamp, ix.burners = s, burnersOf(s)
	ix.nPlants, ix.nStacks = s.Plants, s.Stacks
}

// layout resets the grid to a w×h map, reusing the buffers' capacity.
func (ix *Index) layout(w, h int) {
	ix.grid = chunk.New(w, h)
	n := ix.grid.Count()
	if cap(ix.chunks) < n {
		ix.chunks = make([]state, n)
	}
	ix.chunks = ix.chunks[:n]
	clear(ix.chunks)
	ix.counts = [chunk.NumActivities]int{}
	if words := (n + 63) / 64; len(ix.buf.occupied) != words {
		ix.buf.occupied, ix.buf.hostile = chunk.NewSet(n), chunk.NewSet(n)
	}
}

// tally counts h's upkeep per chunk of the current grid into the scratch
// check buffer and returns it.
func (ix *Index) tally(h Contents) []upkeep {
	n := len(ix.chunks)
	if cap(ix.buf.check) < n {
		ix.buf.check = make([]upkeep, n)
	}
	chk := ix.buf.check[:n]
	clear(chk)
	ix.buf.cells = h.Plants(ix.buf.cells[:0])
	for _, p := range ix.buf.cells {
		if c, ok := ix.at(int(p.X), int(p.Y)); ok {
			chk[c].plants++
		}
	}
	ix.buf.stacks = h.Stacks(ix.buf.stacks[:0])
	for _, st := range ix.buf.stacks {
		if c, ok := ix.at(int(st.X), int(st.Y)); ok && perishable(st) {
			chk[c].perish++
		}
	}
	ix.buf.cells = h.Burners(ix.buf.cells[:0])
	for _, p := range ix.buf.cells {
		if c, ok := ix.at(int(p.X), int(p.Y)); ok {
			chk[c].fuel++
		}
	}
	ix.buf.check = chk
	return chk
}

// selfCheck recounts every counter from h and panics, naming the chunk and
// system, when a chunk the index holds as Sleeping has upkeep.
func (ix *Index) selfCheck(h Contents) {
	chk := ix.tally(h)
	for c, u := range chk {
		if ix.chunks[c].level != chunk.ActivitySleeping {
			continue
		}
		for s, n := range [NumSystems]int32{Plants: u.plants, Items: u.perish, Buildings: u.fuel} {
			if n != 0 {
				panic(fmt.Sprintf("activity: self-check: sleeping chunk %d (%d,%d) holds %d %s upkeep the index did not count",
					c, c%ix.grid.CW, c/ix.grid.CW, n, systemName(System(s))))
			}
		}
	}
}

// systemName names s in self-check panics.
func systemName(s System) string {
	switch s {
	case Plants:
		return "plants"
	case Items:
		return "items"
	}
	return "buildings"
}

// raise lifts chunk c to at least Background, entered at now.
func (ix *Index) raise(c int, now uint64) {
	if ix.chunks[c].level < chunk.ActivityBackground {
		ix.set(c, chunk.ActivityBackground)
		ix.chunks[c].since = now
	}
}

// set moves chunk c to level lvl, keeping the per-level counts and the
// change counter.
func (ix *Index) set(c int, lvl chunk.Activity) {
	old := ix.chunks[c].level
	if old == lvl {
		return
	}
	ix.counts[old]--
	ix.counts[lvl]++
	ix.chunks[c].level = lvl
	ix.changes++
}

// halo marks chunk c and its 8 neighbours on the grid.
func (ix *Index) halo(s chunk.Set, c int) {
	cx, cy := c%ix.grid.CW, c/ix.grid.CW
	for y := max(cy-1, 0); y <= min(cy+1, ix.grid.CH-1); y++ {
		for x := max(cx-1, 0); x <= min(cx+1, ix.grid.CW-1); x++ {
			s.Add(y*ix.grid.CW + x)
		}
	}
}

// at is the chunk holding tile (x, y), false before the first Sync or off
// the grid.
func (ix *Index) at(x, y int) (int, bool) {
	if !ix.ok || x < 0 || y < 0 || x >= ix.grid.W || y >= ix.grid.H {
		return 0, false
	}
	return ix.grid.Of(x, y), true
}

// perishable reports a present, loose, perishable stack: the rot pass's
// upkeep.
func perishable(s StackAt) bool { return s.Present && s.Loose && s.Perishable }

// burnersOf is the burner part of s.
func burnersOf(s Stamp) burnerStamp {
	return burnerStamp{structVer: s.StructVer, lightVer: s.LightVer, bldgs: s.Bldgs, fuel: s.Fuel}
}
