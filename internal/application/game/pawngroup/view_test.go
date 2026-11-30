// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"reflect"
	"testing"

	"rimworld-go/internal/domain/ai/work"
)

func TestViewMembersAndPresets(t *testing.T) {
	col := newColony()
	h := col.host()
	var b Book
	if v := b.View(h); v.Groups != nil || v.Presets != nil {
		t.Fatalf("empty view = %+v", v)
	}
	create(&b, h, "A", 3, 1, 2)
	create(&b, h, "B")
	p := work.Priorities{}
	p[work.Cook] = 2
	col.prio[1] = p
	savePreset(&b, h, 1, 0, "Chefs")
	savePreset(&b, h, 2, 0, "Default")

	col.notMember[1] = true // away or a guest: stored, not shown
	v := b.View(h)
	if len(v.Groups) != 2 || v.Groups[0].ID != 1 || v.Groups[1].ID != 2 {
		t.Fatalf("groups = %+v", v.Groups)
	}
	if g := v.Groups[0]; !reflect.DeepEqual(g.Members, eids(3, 2)) || g.Stored != 3 || g.Name != "A" {
		t.Fatalf("group A = %+v", g)
	}
	if g := v.Groups[1]; g.Members != nil || g.Stored != 0 {
		t.Fatalf("group B = %+v", g)
	}
	if len(v.Presets) != 2 || v.Presets[0].Name != "Chefs" || v.Presets[0].Priorities != p ||
		v.Presets[1].Priorities != work.DefaultPriorities() {
		t.Fatalf("presets = %+v", v.Presets)
	}
	col.notMember[1] = false // back on the colony: shown again
	if g := b.View(h).Groups[0]; !reflect.DeepEqual(g.Members, eids(3, 1, 2)) {
		t.Fatalf("members after return = %v", g.Members)
	}
	col.gone[3] = true
	if g := b.View(h).Groups[0]; !reflect.DeepEqual(g.Members, eids(1, 2)) || g.Stored != 3 {
		t.Fatalf("members after loss = %+v (live state is not pruned)", g)
	}
}

func TestViewSteadyStateNoAllocs(t *testing.T) {
	col := newColony()
	h := col.host()
	var b Book
	for i := 0; i < 4; i++ {
		create(&b, h, "g"+string(rune('a'+i)), 1, 2, 3, 4, 5, 6)
	}
	first := b.View(h)
	if n := testing.AllocsPerRun(50, func() { b.View(h) }); n != 0 {
		t.Fatalf("steady-state View allocs = %v, want 0", n)
	}
	if again := b.View(h); &again.Groups[0] != &first.Groups[0] {
		t.Fatal("steady-state View must return the same Groups slice")
	}
	create(&b, h, "fresh")
	if next := b.View(h); len(next.Groups) != 5 {
		t.Fatalf("a change must rebuild the view: %d groups", len(next.Groups))
	}
}
