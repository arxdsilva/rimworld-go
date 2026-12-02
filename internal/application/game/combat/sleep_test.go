// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package combat

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"rimworld-go/internal/domain/ai/job"
	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/combat/weapon"
	"rimworld-go/internal/domain/economy/item"
	"rimworld-go/internal/domain/sim/entity"
)

// sortedHost is a fakeHost whose Near lists by id, so two games see their
// creatures in one order; it counts the looks.
type sortedHost struct {
	*fakeHost
	looks int
}

func (s *sortedHost) Near(x, y, r int, who Who, buf []Seen) []Seen {
	s.looks++
	n := len(buf)
	buf = s.fakeHost.Near(x, y, r, who, buf)
	slices.SortFunc(buf[n:], func(a, b Seen) int { return int(a.ID) - int(b.ID) })
	return buf
}

// The sleep rig's emplacements.
const (
	slSentry  = entity.EntityID(50)
	slCannon  = entity.EntityID(51)
	slFoam    = entity.EntityID(52)
	slSettler = entity.EntityID(53) // a settlement's turret
	slMortar  = entity.EntityID(70)
	slBattery = entity.EntityID(71)
	slSiege   = entity.EntityID(72) // a raiders' mortar
)

// sleepRig has one emplacement of every kind, powered and loaded, and two
// calm animals among them.
func sleepRig() (*sortedHost, *fakeFoam, *Combat) {
	f := newFake(120, 120)
	f.build(slSentry, construction.SentryTurret, 20, 20)
	f.build(slCannon, construction.Autocannon, 30, 20)
	f.build(slFoam, construction.FoamTurret, 40, 20)
	f.build(slSettler, construction.SentryTurret, 100, 100)
	b := f.bldgs[slSettler]
	b.Hostile = true
	f.bldgs[slSettler] = b
	f.build(slMortar, construction.Mortar, 20, 40)
	f.build(slBattery, construction.RocketBattery, 30, 40)
	f.build(slSiege, construction.Mortar, 90, 20)
	f.defense = []entity.EntityID{slSentry, slCannon, slFoam, slSettler}
	f.wired, f.armed, f.gen = true, true, 1
	for _, id := range []entity.EntityID{slSentry, slCannon, slFoam, slBattery} {
		f.powered[id] = true
	}
	f.beast(20, 25, 25, animal.State{})
	f.beast(21, 35, 25, animal.State{})
	h := &sortedHost{fakeHost: f}
	fm := &fakeFoam{fires: map[[2]int]int{}, spills: map[[2]int]int{}}
	c := New(h, Roles{MortarAim: f, Power: f, Flight: f, Hunts: f, Breach: f, Field: f, Supply: f, Draft: f, Foam: fm})
	c.Mortars.load(slMortar, item.MortarShells, 5)
	c.Mortars.Raise(slSiege)
	return h, fm, c
}

// stepped is the emplacements the next Phase would step at tick now.
func stepped(h *sortedHost, c *Combat, now uint64) []entity.EntityID {
	var out []entity.EntityID
	t, m := c.Turrets, c.Mortars
	for _, id := range t.watch.dueAt(t.list(), now, false) {
		if c.Sleep.turret(id, h.bldgs[id], now) {
			out = append(out, id)
		}
	}
	for _, id := range m.watch.dueAt(m.list(now), now, false) {
		if c.Sleep.mortar(id, h.bldgs[id], now) {
			out = append(out, id)
		}
	}
	return out
}

// TestIdleEmplacementsSleep: with nothing to shoot at in reach no turret,
// mortar or battery is stepped, calm animals about or not, and each gun
// looks once in TurretScanEvery ticks (a battery never, an unpowered or
// held turret never). Each wakes on the scan tick its target is in reach.
func TestIdleEmplacementsSleep(t *testing.T) {
	t.Parallel()
	h, fm, c := sleepRig()
	for range 10 * TurretScanEvery {
		h.now++
		if ids := stepped(h, c, h.now); len(ids) != 0 {
			t.Fatalf("tick %d steps %v with nothing in reach", h.now, ids)
		}
		c.Turrets.Phase(h.now)
	}
	looks := func() int {
		h.looks = 0
		for range TurretScanEvery {
			h.now++
			c.Turrets.Phase(h.now)
		}
		return h.looks
	}
	// the sentry, the cannon, the settlement's turret, the two mortars; the
	// foam turret asks for fires and the battery looks for nothing
	if n := looks(); n != 5 {
		t.Fatalf("%d looks in %d ticks, want one a gun and mortar", n, TurretScanEvery)
	}
	h.powered[slSentry] = false
	c.Turrets.SetHold(slCannon, true)
	if n := looks(); n != 3 {
		t.Fatalf("%d looks, want none from an unpowered or a held turret", n)
	}
	h.powered[slSentry] = true
	c.Turrets.SetHold(slCannon, false)

	h.raider(9, 22, 30, weapon.Rifle) // ours see it; the raiders' do not
	h.raider(8, 20, 90, weapon.Rifle) // past the mortar's minimum range
	fm.fires[[2]int{42, 22}] = 30
	woke := map[entity.EntityID]uint64{}
	for range TurretScanEvery {
		h.now++
		for _, id := range stepped(h, c, h.now) {
			if woke[id] == 0 {
				woke[id] = h.now
			}
		}
		c.Turrets.Phase(h.now)
	}
	for _, id := range []entity.EntityID{slSentry, slCannon, slFoam, slMortar} {
		if at := woke[id]; at == 0 || (at+uint64(id))%TurretScanEvery != 0 {
			t.Errorf("%d woke at %d, want its scan tick", id, at)
		}
	}
	if len(woke) != 4 {
		t.Errorf("woke %v, want the sentry, cannon, foam turret and mortar only", woke)
	}

	// Gone again: each lets go and sleeps; the battery wakes for an order.
	h.raiders[8], h.raiders[9] = false, false
	clear(fm.fires)
	for range TurretLost + TurretScanEvery {
		h.now++
		c.Turrets.Phase(h.now)
	}
	if ids := stepped(h, c, h.now+1); len(ids) != 0 {
		t.Errorf("%v still stepped with the target gone", ids)
	}
	c.Mortars.SetTarget(slBattery, 30, 60, 0)
	if ids := stepped(h, c, h.now+1); !slices.Equal(ids, []entity.EntityID{slBattery}) {
		t.Errorf("stepped %v, want the ordered battery", ids)
	}
	c.Mortars.ClearTarget(slBattery)
	if ids := stepped(h, c, h.now+1); len(ids) != 0 {
		t.Errorf("stepped %v after the order was cleared", ids)
	}
}

// sleepEvent changes one thing about the rig, as the rest of the game would
// between two phases; r is drawn the same way for both games.
func sleepEvent(r *rand.Rand, h *sortedHost, fm *fakeFoam, c *Combat) {
	guns := []entity.EntityID{slSentry, slCannon, slFoam, slSettler}
	gun, x, y := guns[r.IntN(len(guns))], r.IntN(120), r.IntN(120)
	at := [2]int{x, y}
	switch r.IntN(14) {
	case 0, 1, 2: // a raider walks (or jumps) somewhere
		h.pos[entity.EntityID(1+r.IntN(3))] = at
	case 3: // a raider falls or gets up
		id := entity.EntityID(1 + r.IntN(3))
		h.raiders[id] = !h.raiders[id]
	case 4: // an animal turns on a colonist, or calms down
		id := entity.EntityID(20 + r.IntN(2))
		a := h.animals[id]
		if a.Mode == animal.Attack {
			a = animal.State{}
		} else {
			a.Mode, a.Target = animal.Attack, 10
		}
		h.animals[id] = a
	case 5: // a colonist walks
		h.pos[entity.EntityID(10+r.IntN(3))] = at
	case 6:
		h.powered[gun] = !h.powered[gun]
	case 7:
		c.Turrets.SetHold(gun, !c.Turrets.Held(gun))
	case 8:
		c.Turrets.Stun(gun, h.now+uint64(r.IntN(100)))
	case 9: // a player's order on the mortar or the battery
		id := slMortar + entity.EntityID(r.IntN(2))
		if r.IntN(3) == 0 {
			c.Mortars.ClearTarget(id)
		} else {
			c.Mortars.SetTarget(id, x, y, 0)
		}
	case 10: // fire starts, or is out
		if len(fm.fires) > 2 {
			clear(fm.fires)
		} else {
			fm.fires[[2]int{30 + r.IntN(20), 10 + r.IntN(20)}] = 30
		}
	case 11: // the raid sends a crew to its mortar
		c.Mortars.Man(1, slSiege)
	case 12: // a rearm, a reload
		c.Turrets.Rearm(gun)
		c.Mortars.load(slMortar, item.MortarShells, 3)
		c.Mortars.reload(slBattery)
	case 13: // an emplacement goes, or is built again
		ids := []entity.EntityID{slSentry, slFoam, slMortar, slBattery}
		id := ids[r.IntN(len(ids))]
		if _, ok := h.bldgs[id]; ok {
			h.RemoveBuilding(id)
		} else {
			k := map[entity.EntityID]construction.Kind{slSentry: construction.SentryTurret, slFoam: construction.FoamTurret,
				slMortar: construction.Mortar, slBattery: construction.RocketBattery}[id]
			h.build(id, k, 20+r.IntN(30), 20+r.IntN(30))
		}
		h.defense = h.defense[:0]
		for _, id := range guns {
			if _, ok := h.bldgs[id]; ok {
				h.defense = append(h.defense, id)
			}
		}
		h.gen++
	}
}

// TestSleepingEmplacementsMatchAlwaysOn: the same random events on a game
// whose idle emplacements sleep and on one that steps them all leave the
// same saved state, jobs, shots and rolls on every tick, over a reload too.
func TestSleepingEmplacementsMatchAlwaysOn(t *testing.T) {
	t.Parallel()
	for seed := range uint64(6) {
		type side struct {
			h  *sortedHost
			fm *fakeFoam
			c  *Combat
			r  *rand.Rand
		}
		var sides [2]side
		for i := range sides {
			h, fm, c := sleepRig()
			h.raider(1, 60, 60, weapon.Rifle)
			h.raider(2, 25, 35, weapon.Rifle)
			h.raider(3, 70, 30, weapon.Club)
			for id := entity.EntityID(10); id < 13; id++ {
				h.pawn(id, 18+int(id), 42, weapon.Rifle)
				h.drafted[id] = true
			}
			sides[i] = side{h, fm, c, rand.New(rand.NewPCG(seed, 7))}
		}
		sides[1].c.Sleep.SetAlwaysOn(true)
		shots, crewed := 0, false
		for tick := range 2500 {
			for i := range sides {
				s := &sides[i]
				s.h.now++
				s.h.droll = s.h.droll[:0]
				for range 64 {
					s.h.droll = append(s.h.droll, s.r.IntN(3))
				}
				if s.r.IntN(8) == 0 {
					sleepEvent(s.r, s.h, s.fm, s.c)
				}
				for _, id := range []entity.EntityID{1, 10, 11, 12} { // a called crew arrives
					if j := s.h.jobs[id]; j.Kind == job.ManMortar && j.State != job.Do && j.State != job.Complete && tick%30 == 0 {
						arrive(s.h.fakeHost, id)
					}
				}
				if tick%977 == 0 {
					s.c.Turrets.Import(s.c.Turrets.Export())
				}
				s.c.Turrets.Phase(s.h.now)
			}
			a, b := sides[0], sides[1]
			if x, y := a.c.Turrets.Export(), b.c.Turrets.Export(); !reflect.DeepEqual(x, y) {
				t.Fatalf("seed %d tick %d: sleeping %+v\nalways on %+v", seed, tick, x, y)
			}
			if !reflect.DeepEqual(a.h.jobs, b.h.jobs) || !reflect.DeepEqual(a.h.started, b.h.started) ||
				len(a.h.droll) != len(b.h.droll) || !reflect.DeepEqual(a.h.traces, b.h.traces) {
				t.Fatalf("seed %d tick %d: jobs, rolls or shots differ", seed, tick)
			}
			shots += len(a.h.traces)
			for i := range sides {
				sides[i].h.traces, sides[i].h.started = nil, nil
			}
			crewed = crewed || a.c.Mortars.State(slMortar).Crew != 0
		}
		if shots == 0 || !crewed {
			t.Errorf("seed %d: %d shots, crewed %v: the events never engaged the emplacements", seed, shots, crewed)
		}
	}
}

// BenchmarkIdleEmplacements is a tick of 60 idle emplacements.
func BenchmarkIdleEmplacements(b *testing.B) {
	for _, mode := range []struct {
		name   string
		always bool
	}{{"sleeping", false}, {"always_on", true}} {
		b.Run(mode.name, func(b *testing.B) {
			f := newFake(200, 200)
			f.wired, f.gen = true, 1
			for i := range 20 {
				f.build(entity.EntityID(100+i), construction.SentryTurret, 5+9*i, 20)
				f.build(entity.EntityID(200+i), construction.Mortar, 5+9*i, 40)
				f.build(entity.EntityID(300+i), construction.RocketBattery, 5+9*i, 60)
				f.powered[entity.EntityID(100+i)] = true
				f.defense = append(f.defense, entity.EntityID(100+i))
			}
			c := f.combat()
			c.Sleep.SetAlwaysOn(mode.always)
			b.ReportAllocs()
			for b.Loop() {
				f.now++
				c.Turrets.Phase(f.now)
			}
		})
	}
}
