// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package combat

import (
	"slices"

	"rimworld-go/internal/domain/building/construction"
	"rimworld-go/internal/domain/sim/entity"
)

// Sleeping emplacements (checklist 40.1). A turret, mortar or rocket battery
// with nothing to do is not stepped. An engaged one (it holds a target, a
// spray, an order or a crew) is stepped every tick. An idle turret or mortar
// is looked at on its scan tick only, the tick it could pick a target on,
// and stepped when one is in reach; an idle battery never picks a target, so
// only an order wakes it. Every step left out would have changed nothing:
// Sleep.SetAlwaysOn steps them all, and both games stay the same
// (TestSleepingEmplacementsMatchAlwaysOn).

// watch is which emplacements of one list are due a step. Derived, never
// saved: rebuilt with the list, then kept by the one place each state is
// stored (Turrets.setAim, Mortars.set).
type watch struct {
	// slots are the emplacements that look for a target, by the scan tick
	// they do it on (id % TurretScanEvery); awake the engaged ones. All
	// ascending.
	slots [TurretScanEvery][]entity.EntityID
	awake []entity.EntityID
	due   []entity.EntityID // dueAt's reused result
}

// reset empties the watch for a new list.
func (w *watch) reset() {
	for i := range w.slots {
		w.slots[i] = w.slots[i][:0]
	}
	w.awake = w.awake[:0]
}

// add puts id, higher than any before it, on the watch: engaged or not, and
// whether it looks for targets itself.
func (w *watch) add(id entity.EntityID, engaged, looks bool) {
	if engaged {
		w.awake = append(w.awake, id)
	}
	if looks {
		i := uint64(id) % TurretScanEvery
		w.slots[i] = append(w.slots[i], id)
	}
}

// mark wakes id (engaged) or lets it sleep. One not in ids, the list the
// watch was built from, waits for the next list.
func (w *watch) mark(ids []entity.EntityID, id entity.EntityID, engaged bool) {
	i, awake := slices.BinarySearch(w.awake, id)
	switch {
	case engaged == awake:
	case awake:
		w.awake = slices.Delete(w.awake, i, i+1)
	default:
		if _, ok := slices.BinarySearch(ids, id); ok {
			w.awake = slices.Insert(w.awake, i, id)
		}
	}
}

// dueAt is the emplacements of ids to look at on tick now, ascending: the
// engaged ones and those whose scan tick it is, or all of them (always).
// Valid until the next call.
func (w *watch) dueAt(ids []entity.EntityID, now uint64, always bool) []entity.EntityID {
	if always {
		w.due = append(w.due[:0], ids...)
		return w.due
	}
	w.due = append(w.due[:0], w.awake...)
	if scan := w.slots[(TurretScanEvery-now%TurretScanEvery)%TurretScanEvery]; len(scan) > 0 {
		w.due = append(w.due, scan...)
		if len(w.awake) > 0 {
			slices.Sort(w.due)
			w.due = slices.Compact(w.due)
		}
	}
	return w.due
}

// Sleep decides which of the due emplacements are stepped.
type Sleep struct {
	turrets *Turrets
	mortars *Mortars
	always  bool // step everything (SetAlwaysOn)
}

// SetAlwaysOn steps every turret, mortar and battery on every tick (on), or
// lets the idle ones sleep: the reference a sleeping game must match.
func (s *Sleep) SetAlwaysOn(on bool) { s.always = on }

// engaged: turret id with this aim is stepped every tick: it holds a
// target, or a foam turret is in mid-spray (a gun's burst waits for its
// next target).
func (a Aim) engaged(h Ground, id entity.EntityID) bool {
	if a.Target != 0 || a.Burst == 0 {
		return a.Target != 0
	}
	b, _ := h.Building(id)
	return b.Kind == construction.FoamTurret
}

// turret: turret b has something to do on tick now, one it is due on. An
// idle one does when it can fire and a target (for a foam turret, a fire) is
// in reach.
func (s *Sleep) turret(id entity.EntityID, b construction.Building, now uint64) bool {
	t := s.turrets
	a := t.aims[id]
	if s.always || a.engaged(t.h, id) {
		return true
	}
	if now < a.StunnedUntil || t.off(id, b, now) {
		return false
	}
	lock, _ := reachOf(b.Kind)
	if b.Kind == construction.FoamTurret {
		return t.foam != nil && t.foam.FiresNear(b.X, b.Y, lock)
	}
	t.near = t.h.Near(b.X, b.Y, lock, searchOf(b), t.near[:0])
	for _, c := range t.near {
		if t.aimsAt(b, c, now) {
			return true
		}
	}
	return false
}

// engaged: the mortar or battery is stepped every tick: it is crewed, has
// the player's target or follows one of its own.
func (st Mortar) engaged() bool { return st.Crew != 0 || st.Forced || st.Target != 0 }

// mortar is turret for mortar or battery b.
func (s *Sleep) mortar(id entity.EntityID, b construction.Building, now uint64) bool {
	m := s.mortars
	st := m.states[id]
	if s.always || st.engaged() {
		return true
	}
	if b.Kind != construction.Mortar {
		return false
	}
	m.look(b, st.Hostile)
	for _, c := range m.near {
		if m.prey(b, st.Hostile, c, now) {
			return true
		}
	}
	return false
}
