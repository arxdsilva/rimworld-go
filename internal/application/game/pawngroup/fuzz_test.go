// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"reflect"
	"strings"
	"testing"

	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// FuzzImport feeds arbitrary save content to Import: it must not panic and
// the book must satisfy every bound afterwards, and a re-export must be stable.
func FuzzImport(f *testing.F) {
	f.Add("Miners", "mine", uint32(1), uint32(2), uint64(7), uint8(3))
	f.Add("", "", uint32(0), uint32(0), uint64(0), uint8(255))
	f.Add("a\nb", "cook", uint32(1<<31), uint32(1), uint64(1<<63), uint8(4))
	f.Add(strings.Repeat("é", 30), "haul", uint32(5), uint32(5), uint64(5), uint8(0))
	f.Fuzz(func(t *testing.T, name, key string, id, id2 uint32, member uint64, prio uint8) {
		members := []entity.EntityID{entity.EntityID(member), entity.EntityID(member), 1, 2}
		s := &Save{
			NextGroup: id, NextPreset: id2,
			Groups: []GroupSave{
				{ID: id, Name: name, Members: members}, {ID: id2, Name: strings.ToUpper(name), Members: members},
				{ID: id + 1, Name: name + "x"},
			},
			Presets: []PresetSave{
				{ID: id, Name: name, Priorities: []PresetEntry{{Work: key, Priority: prio}, {Work: "cook", Priority: prio}}},
				{ID: id2, Name: name},
			},
		}
		var b Book
		b.Import(s)
		checkInvariants(t, &b)
		h := newColony().host()
		out := b.Export(h)
		var c Book
		c.Import(out)
		checkInvariants(t, &c)
		if !reflect.DeepEqual(out, c.Export(h)) {
			t.Fatalf("export not stable:\n%+v\n%+v", out, c.Export(h))
		}
	})
}

// checkInvariants asserts the bounds Import and the edit commands promise.
func checkInvariants(t *testing.T, b *Book) {
	t.Helper()
	if len(b.groups) > MaxGroups || len(b.presets) > MaxPresets {
		t.Fatalf("too many: %d groups, %d presets", len(b.groups), len(b.presets))
	}
	seen := map[string]bool{}
	var last uint32
	for _, g := range b.groups {
		n, ok := command.NormalGroupName(g.name)
		key := strings.ToLower(g.name)
		if g.id == 0 || g.id <= last || !ok || n != g.name || seen[key] || len(g.ids) > command.MaxGroupMembers ||
			g.id > b.nextGroup {
			t.Fatalf("bad group %+v (counter %d)", g, b.nextGroup)
		}
		seen[key], last = true, g.id
		for _, id := range g.ids {
			if id == 0 {
				t.Fatalf("zero member in %+v", g)
			}
		}
	}
	seen, last = map[string]bool{}, 0
	for _, p := range b.presets {
		n, ok := command.NormalGroupName(p.name)
		key := strings.ToLower(p.name)
		if p.id == 0 || p.id <= last || !ok || n != p.name || seen[key] || p.id > b.nextPreset {
			t.Fatalf("bad preset %+v (counter %d)", p, b.nextPreset)
		}
		seen[key], last = true, p.id
		for _, v := range p.prio {
			if v > 4 {
				t.Fatalf("priority out of range in %+v", p)
			}
		}
	}
}
