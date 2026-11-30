// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"math"
	"reflect"
	"strconv"
	"testing"

	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

func TestExportNilWhenUnused(t *testing.T) {
	var b Book
	if b.Export(newColony().host()) != nil {
		t.Fatal("unused book must export nil")
	}
	b.Import(&Save{Groups: []GroupSave{{ID: 1, Name: "x"}}}) // counters raised to the largest id
	if b.nextGroup != 1 || b.Export(newColony().host()) == nil {
		t.Fatalf("nextGroup = %d", b.nextGroup)
	}
	b.Import(nil)
	if b.Export(newColony().host()) != nil || len(b.groups) != 0 {
		t.Fatal("Import(nil) must reset")
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	col := newColony()
	h := col.host()
	var b Book
	create(&b, h, "Miners", 4, 2, 9)
	create(&b, h, "Cooks", 1)
	create(&b, h, "Dropped")
	b.Apply(command.Command{Kind: command.EditPawnGroup, Mode: command.GroupDelete, Index: 3}, h)
	p := work.Priorities{}
	p[work.Mine], p[work.Haul] = 1, 4
	col.prio[1] = p
	savePreset(&b, h, 1, 0, "Diggers")
	s := b.Export(h)
	if s.NextGroup != 3 || s.NextPreset != 1 || len(s.Groups) != 2 {
		t.Fatalf("export = %+v", s)
	}
	want := []PresetEntry{{Work: "haul", Priority: 4}, {Work: "mine", Priority: 1}}
	if got := s.Presets[0].Priorities; len(got) != 2 || !reflect.DeepEqual(got, sortedByType(want)) {
		t.Fatalf("preset entries = %+v", got)
	}
	var c Book
	c.Import(s)
	if again := c.Export(h); !reflect.DeepEqual(s, again) {
		t.Fatalf("round trip differs:\n%+v\n%+v", s, again)
	}
	create(&c, h, "Next")
	if c.groups[len(c.groups)-1].id != 4 {
		t.Fatalf("counter lost: %+v", c.groups)
	}
}

// sortedByType orders entries by work type, as Export writes them.
func sortedByType(in []PresetEntry) []PresetEntry {
	var out []PresetEntry
	for t := work.Type(0); t < work.NumTypes; t++ {
		for _, e := range in {
			if e.Work == t.Key() {
				out = append(out, e)
			}
		}
	}
	return out
}

// A saved counter at the top of uint32 must not wrap the next id to 0 or reuse one.
func TestImportCounterOverflowRefusesCreate(t *testing.T) {
	col := newColony()
	col.prio[1] = work.DefaultPriorities()
	h := col.host()
	var b Book
	b.Import(&Save{NextGroup: math.MaxUint32, NextPreset: math.MaxUint32,
		Groups: []GroupSave{{ID: 5, Name: "old"}}})
	create(&b, h, "new")
	savePreset(&b, h, 1, 0, "p")
	if len(b.groups) != 1 || b.groups[0].id != 5 || len(b.presets) != 0 {
		t.Fatalf("overflowed counter created: groups %+v presets %+v", b.groups, b.presets)
	}
}

func TestExportDropsGone(t *testing.T) {
	col := newColony()
	h := col.host()
	var b Book
	create(&b, h, "G", 1, 2, 3)
	col.gone[2] = true
	s := b.Export(h)
	if got := s.Groups[0].Members; !reflect.DeepEqual(got, eids(1, 3)) {
		t.Fatalf("members = %v", got)
	}
	if len(b.groups[0].ids) != 3 {
		t.Fatal("Export must not edit the book")
	}
}

func TestImportBounds(t *testing.T) {
	var gs []GroupSave
	for i := 0; i < MaxGroups+8; i++ {
		gs = append(gs, GroupSave{ID: uint32(40 - i), Name: "g" + strconv.Itoa(i)})
	}
	big := make([]entity.EntityID, 0, 3000)
	for i := 0; i < 3000; i++ {
		big = append(big, entity.EntityID(i%1500)) // zeros and duplicates
	}
	gs = append(gs,
		GroupSave{ID: 0, Name: "zero id"},
		GroupSave{ID: 41, Name: "bad\tname"},
		GroupSave{ID: 42, Name: "G0"}, // duplicate of g0 in another case: g0 has id 40, so the lower id wins
		GroupSave{ID: 43, Name: " "},
		GroupSave{ID: 40, Name: "same id"},
		GroupSave{ID: 44, Name: "Big", Members: big})
	var ps []PresetSave
	for i := 0; i < MaxPresets+3; i++ {
		ps = append(ps, PresetSave{ID: uint32(i + 1), Name: "p" + strconv.Itoa(i)})
	}
	ps = append(ps, PresetSave{ID: 99, Name: "P0"}, PresetSave{ID: 0, Name: "z"})
	ps[0].Priorities = []PresetEntry{{Work: "cook", Priority: 200}, {Work: "nope", Priority: 1}, {Work: "haul", Priority: 2}}
	var b Book
	b.Import(&Save{NextGroup: 3, NextPreset: 3, Groups: gs, Presets: ps})
	if len(b.groups) > MaxGroups || len(b.presets) > MaxPresets {
		t.Fatalf("groups %d presets %d", len(b.groups), len(b.presets))
	}
	for i := 1; i < len(b.groups); i++ {
		if b.groups[i-1].id >= b.groups[i].id {
			t.Fatalf("groups not strictly in id order at %d", i)
		}
	}
	if b.nextGroup < b.groups[len(b.groups)-1].id || b.nextPreset != 32 {
		t.Fatalf("counters %d %d", b.nextGroup, b.nextPreset)
	}
	pr := b.presets[0].prio
	if pr[work.Cook] != work.Lowest || pr[work.Haul] != 2 {
		t.Fatalf("priorities = %v", pr)
	}
	for _, g := range b.groups {
		if g.name == "G0" || g.name == "bad\tname" || g.name == "same id" || g.name == "zero id" {
			t.Fatalf("group %q should be dropped", g.name)
		}
	}
	// Group "Big" (id 44) is beyond the 32 kept when sorted, so check bounds via a fresh import.
	b.Import(&Save{Groups: []GroupSave{{ID: 1, Name: "Big", Members: big}}})
	if n := len(b.groups[0].ids); n != command.MaxGroupMembers {
		t.Fatalf("members = %d", n)
	}
	for _, id := range b.groups[0].ids {
		if id == 0 {
			t.Fatal("zero id kept")
		}
	}
	b.Import(&Save{Groups: []GroupSave{{ID: 2, Name: "B"}, {ID: 1, Name: "b"}}})
	if len(b.groups) != 1 || b.groups[0].id != 1 {
		t.Fatalf("lowest id must win a name: %+v", b.groups)
	}
}
