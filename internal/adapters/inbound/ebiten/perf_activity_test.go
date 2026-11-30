// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

import (
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/world/chunk"
)

// The simulation doubles read no activity index: the zero view.
func (s *stubSim) ChunkActivity() game.ChunkActivityView   { return game.ChunkActivityView{} }
func (s *motionSim) ChunkActivity() game.ChunkActivityView { return game.ChunkActivityView{} }
func (s *envSim) ChunkActivity() game.ChunkActivityView    { return game.ChunkActivityView{} }
func (s *worldSim) ChunkActivity() game.ChunkActivityView  { return game.ChunkActivityView{} }
func (s *stainSim) ChunkActivity() game.ChunkActivityView  { return game.ChunkActivityView{} }
func (s *carpetSim) ChunkActivity() game.ChunkActivityView { return game.ChunkActivityView{} }
func (s *dirtSim) ChunkActivity() game.ChunkActivityView   { return game.ChunkActivityView{} }
func (s *recSim) ChunkActivity() game.ChunkActivityView    { return game.ChunkActivityView{} }

// TestPerfEnvCarriesChunkActivity: the perf host reports the game's chunk
// activity counts after a census, and reading them never changes the game.
func TestPerfEnvCarriesChunkActivity(t *testing.T) {
	j := newJourney(t)
	a, g := j.a, j.g
	g.Step(chunk.CensusEvery + 1)
	before := g.StateHash()
	e := perfHost{a}.Env()
	if !e.InGame {
		t.Fatal("the colony is not running")
	}
	sum := 0
	for _, n := range e.Activity.Counts {
		sum += n
	}
	if want := chunk.New(g.Width(), g.Height()).Count(); want == 0 || sum != want {
		t.Fatalf("activity counts sum to %d, want %d chunks", sum, want)
	}
	if after := g.StateHash(); after != before {
		t.Fatalf("Env changed the game: %x -> %x", before, after)
	}
}
