// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game_test

import (
	"fmt"
	"testing"
	"time"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/world/chunk"
)

// BenchmarkChunkActivity (40.1, AC-5): the plants phase per tick with the
// activity gates on against always-on, on a grown colony.
//
//	go test ./internal/application/game -run '^$' -bench ChunkActivity -benchtime 200x -count 8
//
// plants-ns/tick is the plants phase's time per tick, skipped/tick the
// visits the gates skipped. The gated run fails when under 15% of the
// map's chunks sleep after warm-up: the fixture would prove nothing.
// modeRuns: the grown 500 and 750 fixtures reach under 15% sleeping chunks
// (84 of 2209 at 750), so only the always-on side runs them (the A/B
// baseline); the gated claim case is sparse750.
func modeRuns(mode string, sparse bool) bool { return sparse || mode == "alwayson" }

func BenchmarkChunkActivity(b *testing.B) {
	for _, mode := range []string{"gated", "alwayson"} {
		for _, c := range []struct {
			name   string
			side   int
			sparse bool
		}{{"500", 500, false}, {"750", 750, false}, {"sparse750", 750, true}} {
			side := c.side
			if !modeRuns(mode, c.sparse) {
				continue
			}
			b.Run(fmt.Sprintf("%s/%s", mode, c.name), func(b *testing.B) {
				g := loadFixture(b, side, false)
				if c.sparse {
					game.ClearPlantsFrom(g, side/2) // the east half has no plants: its chunks can sleep
				}
				game.SetActivityAlwaysOn(g, mode == "alwayson")
				g.Step(3 * chunk.BackgroundStride) // warm-up: census, holds, rebuild
				if mode == "gated" {
					v := game.ActivityView(g)
					if total := v.CW * v.CH; total == 0 || v.Counts[chunk.ActivitySleeping]*100 < 15*total {
						b.Fatalf("only %d of %d chunks sleep after warm-up, want at least 15%%: the fixture cannot show the gate (add a sparse case)",
							v.Counts[chunk.ActivitySleeping], total)
					}
				}
				var plants time.Duration
				g.SetPhaseObserver(func(p string, d time.Duration) {
					if p == game.PhasePlants {
						plants += d
					}
				})
				before := game.ActivityView(g)
				benchTicks(b, g)
				g.SetPhaseObserver(nil)
				after := game.ActivityView(g)
				var skipped uint64
				for s := range after.Skipped {
					skipped += after.Skipped[s] - before.Skipped[s]
				}
				b.ReportMetric(float64(plants.Nanoseconds())/float64(b.N), "plants-ns/tick")
				b.ReportMetric(float64(skipped)/float64(b.N), "skipped/tick")
			})
		}
	}
}
