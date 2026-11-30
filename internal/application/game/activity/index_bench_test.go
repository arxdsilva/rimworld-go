// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package activity

import (
	"testing"

	"rimworld-go/internal/domain/world/chunk"
)

// censusFixture is a 750x750 map (47x47 = 2209 chunks) with 300 creatures:
// 299 peaceful ones, one per chunk in chunks 0..298, and one raider in
// chunk (40, 40); a plant in every chunk of row 20; ten perishable loose
// stacks in row 25 and five non-perishable ones in row 26; three fuelled
// burners in row 30. want is its settled level count per activity.
func censusFixture() (f *fakeHost, want [chunk.NumActivities]int) {
	f = newFakeHost(750, 750)
	const cw = 47
	for i := range 299 {
		x, y := tileOf(i%cw, i/cw)
		f.creatures = append(f.creatures, Mark{X: int32(x), Y: int32(y)})
	}
	x, y := tileOf(40, 40)
	f.creatures = append(f.creatures, Mark{X: int32(x), Y: int32(y), Hostile: true})
	for cx := range cw {
		x, y := tileOf(cx, 20)
		f.plants = append(f.plants, Cell{int32(x), int32(y)})
	}
	for cx := range 10 {
		x, y := tileOf(cx, 25)
		f.stacks = append(f.stacks, StackAt{X: int32(x), Y: int32(y), Present: true, Loose: true, Perishable: true})
	}
	for cx := range 5 {
		x, y := tileOf(cx, 26)
		f.stacks = append(f.stacks, StackAt{X: int32(x), Y: int32(y), Present: true, Loose: true})
	}
	for cx := range 3 {
		x, y := tileOf(cx, 30)
		f.burners = append(f.burners, fakeBurner{X: int32(x), Y: int32(y), fuel: 4})
	}
	want[chunk.ActivityCritical] = 9
	want[chunk.ActivityActive] = 299
	want[chunk.ActivityBackground] = cw + 10 + 3
	want[chunk.ActivitySleeping] = cw*cw - 9 - 299 - (cw + 10 + 3)
	return f, want
}

// C7 (test side): the fixture settles to its expected counts, and a warm
// census allocates nothing.
func TestCensusFixtureCountsAndAllocs(t *testing.T) {
	f, want := censusFixture()
	ix := &Index{}
	ix.Census(f, 0)
	if got := ix.View().Counts; got != want {
		t.Fatalf("Counts = %v, want %v", got, want)
	}
	now := uint64(0)
	allocs := testing.AllocsPerRun(20, func() {
		now += chunk.CensusEvery
		ix.Census(f, now)
	})
	if allocs != 0 {
		t.Fatalf("a warm census allocated %.1f times, want 0", allocs)
	}
	if got := ix.View().Counts; got != want {
		t.Fatalf("Counts after %d censuses = %v, want %v", now/chunk.CensusEvery, got, want)
	}
}

// C7: a census over 2209 chunks and 300 creatures, allocation-free after
// warm-up; it fails unless the fixture's levels come out.
func BenchmarkCensus2209Chunks(b *testing.B) {
	f, want := censusFixture()
	ix := &Index{}
	ix.Census(f, 0) // warm-up: first rebuild and scratch buffers
	now := uint64(0)
	b.ReportAllocs()
	for b.Loop() {
		now += chunk.CensusEvery
		ix.Census(f, now)
	}
	if got := ix.View().Counts; got != want {
		b.Fatalf("Counts = %v, want %v", got, want)
	}
}
