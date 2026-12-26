// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"testing"

	"rimworld-go/internal/application/game/raid"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/entity"
)

// nestRig is hiveRig with an infestation risen: its hive and the
// colonist, who stands far from it.
func nestRig(t *testing.T) (*Game, raid.Hive, entity.EntityID) {
	t.Helper()
	g, ada := hiveRig(t)
	g.HiveSwarm()
	hives := g.raid.Hives.List()
	if len(hives) != 1 || len(hives[0].Brood) == 0 {
		t.Fatalf("one hive with a brood: %+v", hives)
	}
	if d := hiveDist(g, hives[0], ada); d < 20 {
		t.Fatalf("Ada starts %d tiles from the hive, not far", d)
	}
	return g, hives[0], ada
}

func hiveDist(g *Game, h raid.Hive, id entity.EntityID) int {
	p := g.posOf(id)
	return weapon.Distance(h.X, h.Y, p.X, p.Y)
}

// broodOut is how far the brood's farthest insect is from the hive and
// how many insects hunt.
func broodOut(g *Game, h raid.Hive) (far, hunting int) {
	for _, id := range h.Brood {
		if !g.animals.Has(id) {
			continue
		}
		far = max(far, hiveDist(g, h, id))
		if a := animalOf(g, id); a.Enraged(uint64(g.clock.Now())) {
			hunting++
		}
	}
	return far, hunting
}

// holdAt steps n ticks with colonist id kept at (x, y), unhurt, and
// returns the farthest an insect got from the hive.
func holdAt(g *Game, h raid.Hive, id entity.EntityID, x, y, n int) int {
	far := 0
	v, _ := g.vital.Get(id)
	for range n {
		g.positions.Set(id, Position{X: x, Y: y})
		g.vital.Set(id, v)
		g.invalidateCreatures()
		def4Step(g, 1, 1)
		d, _ := broodOut(g, h)
		far = max(far, d)
	}
	return far
}

// TestHiveBroodStaysByItsHive (wiki: Infestation): with the colonists far
// away the brood keeps to its hive, in an older save whose brood was out
// hunting for good too.
func TestHiveBroodStaysByItsHive(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	p := g.posOf(ada)
	if far := holdAt(g, h, ada, p.X, p.Y, 1500); far > 10 {
		t.Fatalf("an insect went %d tiles from its hive after a colonist far away", far)
	}
	for _, id := range h.Brood {
		a := animalOf(g, id)
		a.Dormant, a.Manhunter, a.Mode, a.Target = false, raid.HiveForever, animal.Attack, ada
		g.animals.Set(id, a)
	}
	g = saveLoad(t, g)
	holdAt(g, h, ada, p.X, p.Y, 600)
	if far, hunting := broodOut(g, h); far > 10 || hunting != 0 {
		t.Fatalf("after loading an older save %d insects hunt, up to %d tiles out", hunting, far)
	}
}

// TestHiveBroodFightsIntruderNoFlap: the brood goes for a colonist within
// 10 tiles of its hive, keeps at it a little past that, then lets go, goes
// home and does not start again for one who stays outside.
func TestHiveBroodFightsIntruderNoFlap(t *testing.T) {
	t.Parallel()
	g, h, ada := nestRig(t)
	holdAt(g, h, ada, h.X+12, h.Y, 200)
	if _, hunting := broodOut(g, h); hunting != 0 {
		t.Fatal("12 tiles off, nobody has come near the hive")
	}
	holdAt(g, h, ada, h.X+6, h.Y, 200)
	if _, hunting := broodOut(g, h); hunting != len(h.Brood) {
		t.Fatalf("%d of %d insects hunt the intruder", hunting, len(h.Brood))
	}
	if g.lastHit[ada].Tick == 0 {
		t.Fatal("no insect struck the intruder")
	}
	holdAt(g, h, ada, h.X+12, h.Y, 200)
	if _, hunting := broodOut(g, h); hunting != len(h.Brood) {
		t.Fatal("the brood gave up a step past its range")
	}
	holdAt(g, h, ada, h.X+30, h.Y, 1500)
	if far, hunting := broodOut(g, h); hunting != 0 || far > 10 {
		t.Fatalf("the intruder left: %d insects still hunt, up to %d tiles from home", hunting, far)
	}
	holdAt(g, h, ada, h.X+12, h.Y, 200)
	if _, hunting := broodOut(g, h); hunting != 0 {
		t.Fatal("the brood woke again for a colonist out of its range")
	}
}

// TestHiveStruckRousesBrood: a blow on the hive or on one insect sends the
// whole brood after the colonists however far they are, until it has seen
// none for a while.
func TestHiveStruckRousesBrood(t *testing.T) {
	t.Parallel()
	for name, strike := range map[string]func(*Game, raid.Hive, entity.EntityID){
		"hive":   func(g *Game, h raid.Hive, _ entity.EntityID) { g.damageBuilding(h.ID, 5) },
		"insect": func(g *Game, h raid.Hive, ada entity.EntityID) { g.hurt(h.Brood[0], 1, ada) },
	} {
		g, h, ada := nestRig(t)
		p := g.posOf(ada)
		holdAt(g, h, ada, p.X, p.Y, 120)
		strike(g, h, ada)
		if far := holdAt(g, h, ada, p.X, p.Y, 900); far <= 14 {
			t.Fatalf("%s struck: the brood went no farther than %d tiles", name, far)
		}
		if _, hunting := broodOut(g, h); hunting != len(h.Brood) {
			t.Fatalf("%s struck: %d of %d insects hunt", name, hunting, len(h.Brood))
		}
		kill(g, ada) // nobody left to see
		def4Step(g, 3000, 60)
		if far, hunting := broodOut(g, h); hunting != 0 || far > 10 {
			t.Fatalf("%s struck: nobody in sight, yet %d insects hunt, up to %d tiles out", name, hunting, far)
		}
	}
}

// TestHiveDestroyedRousesBrood: a hive smashed at one blow leaves no
// insect asleep; they hunt for a day, not for good.
func TestHiveDestroyedRousesBrood(t *testing.T) {
	t.Parallel()
	g, h, _ := nestRig(t)
	g.damageBuilding(h.ID, 1000)
	def4Step(g, 120, 1)
	if len(g.raid.Hives.List()) != 0 {
		t.Fatal("the hive is gone")
	}
	now := uint64(g.clock.Now())
	for _, id := range h.Brood {
		if a := animalOf(g, id); a.Dormant || !a.Enraged(now) || a.Enraged(now+clock.TicksPerDay) {
			t.Fatalf("an insect of the fallen hive: dormant %v, manhunter until %d at %d", a.Dormant, a.Manhunter, now)
		}
	}
}
