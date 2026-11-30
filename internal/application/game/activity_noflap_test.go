// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/world/chunk"
)

// TestChunkActivityDoesNotFlap: AC-1. A colonist ordered back and forth
// across a chunk edge, staying more than a census on each side, never makes
// either chunk bounce: levels rise at once and fall one step only after
// Hold.
func TestChunkActivityDoesNotFlap(t *testing.T) {
	t.Parallel()
	const (
		dwell = chunk.CensusEvery + 30
		run   = 3000
		y     = 8
	)
	g := New(Config{Seed: 5, Width: actSide, Height: actSide})
	bareGround(g)
	sleepAnytime(g)
	id, err := g.SpawnNamedPawn(12, y, "Ada")
	if err != nil {
		t.Fatal(err)
	}
	order := func(x int) {
		g.Enqueue(command.Command{Kind: command.MovePawn, Pawn: uint64(id), X: x, Y: y})
	}
	targets := [2]int{12, 19} // chunk 0 and chunk 1 of row 0
	side := func() int {
		p, _ := g.positions.Get(id)
		return p.X >> chunk.Shift
	}
	order(targets[1])
	var last [2]int // last tick the pawn stood in each chunk
	prev := [2]chunk.Activity{}
	changes := [2]int{}
	sideSince, cur := 0, side()
	back1, back2 := cur, cur // the side one and two ticks ago
	minDwell := run
	for i := 1; i <= run; i++ {
		g.Step(1)
		s := side()
		stable := s == cur && s == back1 && s == back2 // three ticks running: a census sees it whichever tick's position it reads
		back2, back1 = back1, s
		if s != cur {
			if sideSince > 0 && i-sideSince < minDwell {
				minDwell = i - sideSince
			}
			cur, sideSince = s, i
		}
		if s >= 0 && s < 2 {
			if stable {
				last[s] = i
			}
			if i-sideSince >= dwell {
				order(targets[1-s])
			}
		}
		if g.Tick()%chunk.CensusEvery != 1 { // the census of tick T runs in the Step that ends at T+1
			continue
		}
		for c := range 2 {
			lvl := g.ChunkActivityAt(c, 0)
			if lvl != prev[c] {
				changes[c]++
			}
			prev[c] = lvl
			// a visit is seen by the census within CensusEvery ticks, and
			// keeps the chunk at Active for Hold(Active) after it
			if last[c] > 0 && i-last[c] < int(chunk.ActivityActive.Hold())-chunk.CensusEvery && lvl < chunk.ActivityActive {
				t.Fatalf("tick %d: chunk (%d,0) reads %v only %d ticks after the colonist stood in it, want active for %d", g.Tick(), c, lvl, i-last[c], chunk.ActivityActive.Hold())
			}
		}
	}
	if last[0] == 0 || last[1] == 0 {
		t.Fatalf("fixture: the colonist never stood in both chunks (last visits %v)", last)
	}
	if minDwell < dwell {
		t.Fatalf("fixture: shortest stay on one side was %d ticks, want at least %d", minDwell, dwell)
	}
	for c, n := range changes {
		if n == 0 || n > 4 {
			t.Errorf("chunk (%d,0) changed level %d times in %d ticks, want 1 to 4 (never active means the index is not implemented)", c, n, run)
		}
	}

	// the colonist leaves for good: the chunk it last stood in falls one
	// step, to Background, and only after Hold(Active)
	order(60)
	lastIn := uint64(g.Tick())
	var level chunk.Activity
	for k := 0; k < 4000; k++ {
		g.Step(1)
		if p, _ := g.positions.Get(id); p.X>>chunk.Shift == 1 && p.Y>>chunk.Shift == 0 {
			lastIn = uint64(g.Tick())
		}
		if g.Tick()%chunk.CensusEvery != 1 { // the census of tick T runs in the Step that ends at T+1
			continue
		}
		if level = g.ChunkActivityAt(1, 0); level < chunk.ActivityActive && uint64(g.Tick()) > lastIn {
			break
		}
	}
	elapsed := uint64(g.Tick()) - lastIn
	if level != chunk.ActivityBackground {
		t.Fatalf("chunk (1,0) first read %v after the colonist left, want background (one step down)", level)
	}
	if want := chunk.ActivityActive.Hold() - chunk.CensusEvery; elapsed < want {
		t.Fatalf("chunk (1,0) fell to background %d ticks after the colonist left it, want at least about Hold(Active)=%d", elapsed, chunk.ActivityActive.Hold())
	}
}
