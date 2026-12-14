// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package herd

import (
	"testing"

	"rimworld-go/internal/domain/animal"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

func TestDetailedAutoSlaughterOverlappingCaps(t *testing.T) {
	f := newFake()
	h := New(f, &Settings{})
	day := uint64(clock.TicksPerDay)
	for i := range 3 {
		f.add(entity.EntityID(10+i), animal.State{Species: animal.Goat, Tame: true, Born: f.now - uint64(60-i)*day}, i, 0)
	}
	f.add(13, animal.State{Species: animal.Goat, Tame: true, Female: true, Pregnant: 1, Born: f.now - 55*day}, 4, 0)
	f.add(14, animal.State{Species: animal.Goat, Tame: true, Born: f.now - day}, 5, 0)
	f.add(15, animal.State{Species: animal.Goat, Tame: true, Female: true, Born: f.now - day}, 6, 0)
	h.Auto.Apply(command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: 4, X: 2, Y: -1, X2: -1, Y2: -1})
	if n := h.Auto.Check(); n != 2 {
		t.Fatalf("total and male caps marked %d, want 2", n)
	}
	for id, want := range map[entity.EntityID]bool{10: true, 11: true, 12: false, 13: false, 14: false, 15: false} {
		if got := f.animals[id].Designated; got != want {
			t.Errorf("goat %d designated=%v, want %v", id, got, want)
		}
	}
	if n := h.Auto.Check(); n != 0 {
		t.Fatalf("recheck designated %d additional animals", n)
	}
	f.now += day
	if n := h.Auto.Check(); n != 0 {
		t.Fatalf("next day's cap check repeated %d designations", n)
	}
}

func TestDetailedAutoSlaughterYoungSexCapsAndProtections(t *testing.T) {
	f := newFake()
	h := New(f, &Settings{})
	day := uint64(clock.TicksPerDay)
	for i := range 2 {
		f.add(entity.EntityID(20+i), animal.State{Species: animal.Goat, Tame: true, Born: f.now - uint64(3-i)*day}, i, 0)
		f.add(entity.EntityID(22+i), animal.State{Species: animal.Goat, Tame: true, Female: true, Born: f.now - uint64(3-i)*day}, i+2, 0)
	}
	cmd := command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: -1, X: -1, Y: -1, X2: 1, Y2: 1}
	h.Auto.Apply(cmd)
	if n := h.Auto.Check(); n != 2 {
		t.Fatalf("young male/female caps marked %d, want 2", n)
	}
	for id, want := range map[entity.EntityID]bool{20: true, 21: false, 22: true, 23: false} {
		if got := f.animals[id].Designated; got != want {
			t.Errorf("young goat %d designated=%v, want %v", id, got, want)
		}
	}

	g := newFake()
	h = New(g, &Settings{})
	g.add(30, animal.State{Species: animal.Goat, Tame: true, Female: true, Pregnant: 1, Born: g.now - 40*day}, 0, 0)
	g.add(31, animal.State{Species: animal.Goat, Tame: true, Female: true, Bond: 8, Born: g.now - 35*day}, 1, 0)
	g.add(32, animal.State{Species: animal.Goat, Tame: true, Female: true, Born: g.now - 30*day}, 2, 0)
	cmd = command.Command{Kind: command.SetAutoSlaughter, Name: "goat", Mode: 1, Count: -1, X: -1, Y: 0, X2: -1, Y2: -1}
	h.Auto.Apply(cmd)
	if n := h.Auto.Check(); n != 1 || g.animals[30].Designated || g.animals[31].Designated || !g.animals[32].Designated {
		t.Fatalf("protected pregnant/bonded animals culled: %d %+v", n, g.animals)
	}
	cmd.Enabled, cmd.Queue = true, true
	h.Auto.Apply(cmd)
	if n := h.Auto.Check(); n != 2 || !g.animals[30].Designated || !g.animals[31].Designated {
		t.Fatalf("explicit allowances did not apply: %d %+v", n, g.animals)
	}
	cmd.Count, cmd.Y = -1, -1
	h.Auto.Apply(cmd)
	if len(h.Auto.s.Caps) != 0 {
		t.Fatalf("unlimited detailed settings not removed: %+v", h.Auto.s.Caps)
	}
}
