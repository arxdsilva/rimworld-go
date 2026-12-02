// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"testing"

	"rimworld-go/internal/domain/world/chunk"
)

// actStepToTick steps g one tick at a time to the first tick at or after
// from for which ok holds.
func actStepToTick(g *Game, from uint64, ok func(tick uint64) bool) {
	for uint64(g.Tick()) < from || !ok(uint64(g.Tick())) {
		g.Step(1)
	}
}

// TestActivitySaveLoadEquivalence: AC-3. The index is never saved: a game
// saved while its gates are engaging and loaded reaches the same state as
// one stepped straight through, including across the same wake events.
func TestActivitySaveLoadEquivalence(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		ok   func(tick uint64) bool
	}{
		{"mid-window", func(k uint64) bool { return k%chunk.BackgroundStride != 0 && k%chunk.CensusEvery != 0 }},
		{"census-tick", func(k uint64) bool { return k%chunk.CensusEvery == 0 && k%chunk.BackgroundStride != 0 }},
		{"window-tick", func(k uint64) bool { return k%chunk.BackgroundStride == 0 }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			straight := newActGame(t, false)
			from := uint64(straight.Tick()) + 4*chunk.BackgroundStride
			actStepToTick(straight, from, c.ok)
			t1 := uint64(straight.Tick())

			var buf bytes.Buffer
			if err := straight.Save(&buf, "activity"); err != nil {
				t.Fatal(err)
			}
			loaded, _, err := Load(bytes.NewReader(buf.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			if a, b := straight.StateHash(), loaded.StateHash(); a != b {
				t.Fatalf("tick %d: loaded StateHash %x != saved game's %x", t1, b, a)
			}
			actWake(t, straight)
			actWake(t, loaded)
			actStep(3*chunk.BackgroundStride, func() {
				t.Helper()
				if a, b := straight.StateHash(), loaded.StateHash(); a != b {
					t.Fatalf("tick %d: loaded run StateHash %x != straight run's %x", straight.Tick(), b, a)
				}
			}, straight, loaded)
			if n := actSkipped(ActivityView(loaded)); n == 0 {
				t.Errorf("loaded run skipped no visits in %d ticks after the load: the index is not rebuilt and engaging", 3*chunk.BackgroundStride)
			}
		})
	}
}
