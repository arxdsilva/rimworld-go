// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"testing"

	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/command"
)

// TestSleepingEmplacementsSameGame (40.1): a raid on a colony with turrets,
// a mortar and a rocket battery is the same game, hash for hash, whether
// its idle emplacements sleep or are all stepped on every tick, and after a
// reload in the middle of it.
func TestSleepingEmplacementsSameGame(t *testing.T) {
	t.Parallel()
	run := func(always bool) (hashes []uint64, fired bool) {
		g := New(Config{Seed: 21, Width: 60, Height: 60})
		bareGround(g)
		g.combat.Turrets.SetAlwaysOn(always)
		psFuelled(t, g, 2, 2)
		psConduits(t, g, 4, 2, 40)
		buildNow(t, g, construction.SentryTurret, item.Steel, construction.South, 15, 5)
		buildNow(t, g, construction.Autocannon, item.Steel, construction.South, 25, 5)
		buildNow(t, g, construction.Mortar, item.Steel, construction.South, 20, 12)
		battery := buildNow(t, g, construction.RocketBattery, item.Steel, construction.South, 32, 5)
		ada, _ := g.SpawnNamedPawn(20, 2, "Ada")
		g.equip[ada] = item.Rifle
		for tick := range 2400 {
			switch tick {
			case 300:
				g.Raid(4)
			case 700:
				b, _ := g.bldgs.Get(battery)
				g.Apply(command.Command{Kind: command.SetMortarTarget, X: b.X, Y: b.Y, X2: 32, Y2: 30})
			case 1200:
				var buf bytes.Buffer
				if err := g.Save(&buf, "sleep"); err != nil {
					t.Fatal(err)
				}
				h, _, err := Load(&buf)
				if err != nil {
					t.Fatal(err)
				}
				g = h
				g.combat.Turrets.SetAlwaysOn(always)
			}
			g.Step(1)
			fed(g, ada)
			for _, a := range turretAimList(g) {
				fired = fired || a.ShotAt != 0
			}
			if tick%20 == 0 {
				hashes = append(hashes, g.StateHash())
			}
		}
		return hashes, fired
	}
	sleeping, fired := run(false)
	always, _ := run(true)
	if !fired {
		t.Fatal("no turret fired in the raid")
	}
	for i := range sleeping {
		if sleeping[i] != always[i] {
			t.Fatalf("hash differs at tick %d", 20*i)
		}
	}
}

// TestSleepingSiegeMortarsSameGame: a siege's mortars, aimed at colonists
// and crewed by raiders, do too.
func TestSleepingSiegeMortarsSameGame(t *testing.T) {
	t.Parallel()
	run := func(always bool) (hashes []uint64, shells int) {
		g, _ := def4Game(t, 90, 90, 45, 45)
		g.combat.Turrets.SetAlwaysOn(always)
		g.Siege(3)
		for range 400 {
			def4Step(g, 25, 25)
			if hashes = append(hashes, g.StateHash()); g.raidGroups[0].Camped {
				break
			}
		}
		for range 60 {
			def4Step(g, 25, 25)
			hashes = append(hashes, g.StateHash())
			for _, m := range g.raidGroups[0].Mortars {
				shells = max(shells, g.combat.Mortars.State(m).Fired)
			}
		}
		return hashes, shells
	}
	sleeping, shells := run(false)
	always, _ := run(true)
	if shells == 0 {
		t.Fatal("the siege never fired")
	}
	if len(sleeping) != len(always) {
		t.Fatalf("%d hashes asleep, %d always on", len(sleeping), len(always))
	}
	for i := range sleeping {
		if sleeping[i] != always[i] {
			t.Fatalf("hash %d differs", i)
		}
	}
}
