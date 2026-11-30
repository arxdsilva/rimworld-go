// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"reflect"
	"strings"
	"testing"

	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/sim/command"
)

func groupNames(b *Book) []string {
	var out []string
	for _, g := range b.groups {
		out = append(out, g.name)
	}
	return out
}

func TestEditPawnGroup(t *testing.T) {
	col := newColony()
	col.gone[5] = true
	h := col.host()
	edit := func(b *Book, mode uint8, index int, name string) {
		b.Apply(command.Command{Kind: command.EditPawnGroup, Mode: mode, Index: index, Name: name}, h)
	}
	t.Run("create keeps order, drops gone and duplicates", func(t *testing.T) {
		var b Book
		create(&b, h, "  Miners ", 3, 5, 1, 3, 2)
		if len(b.groups) != 1 || b.groups[0].id != 1 || b.groups[0].name != "Miners" {
			t.Fatalf("groups = %+v", b.groups)
		}
		if got := b.groups[0].ids; !reflect.DeepEqual(got, eids(3, 1, 2)) {
			t.Fatalf("ids = %v", got)
		}
	})
	t.Run("empty member list is legal", func(t *testing.T) {
		var b Book
		create(&b, h, "Empty")
		if len(b.groups) != 1 || len(b.groups[0].ids) != 0 {
			t.Fatalf("groups = %+v", b.groups)
		}
	})
	t.Run("refusals change nothing", func(t *testing.T) {
		var b Book
		create(&b, h, "Alpha", 1)
		before := b.ver
		for _, name := range []string{"", "   ", strings.Repeat("x", 25), "a\tb", "ALPHA"} {
			create(&b, h, name, 2)
		}
		b.Apply(command.Command{Kind: command.EditPawnGroup, Mode: command.GroupCreate, Name: "no payload"}, h)
		b.Apply(command.Command{Kind: command.EditPawnGroup, Mode: command.GroupCreate, Name: "Z\n0,x"}, h)
		edit(&b, command.GroupRename, 9, "Nine")
		edit(&b, command.GroupDelete, 9, "")
		edit(&b, command.GroupSetMembers, 9, "1")
		edit(&b, command.GroupSetMembers, 1, "bad")
		edit(&b, 99, 1, "")
		if len(b.groups) != 1 || b.ver != before || !reflect.DeepEqual(b.groups[0].ids, eids(1)) {
			t.Fatalf("book changed: %+v ver %d->%d", b.groups, before, b.ver)
		}
	})
	t.Run("33rd group refused, ids never reused", func(t *testing.T) {
		var b Book
		for i := 0; i < MaxGroups+1; i++ {
			create(&b, h, "g"+string(rune('a'+i%26))+string(rune('a'+i/26)))
		}
		if len(b.groups) != MaxGroups {
			t.Fatalf("groups = %d", len(b.groups))
		}
		edit(&b, command.GroupDelete, 3, "")
		create(&b, h, "fresh")
		if last := b.groups[len(b.groups)-1]; last.id != MaxGroups+1 || b.groupIdx(3) >= 0 {
			t.Fatalf("last id = %d", last.id)
		}
	})
	t.Run("rename", func(t *testing.T) {
		var b Book
		create(&b, h, "One")
		create(&b, h, "Two")
		edit(&b, command.GroupRename, 1, "two") // taken by group 2
		edit(&b, command.GroupRename, 1, "ONE") // own name, new case
		edit(&b, command.GroupRename, 2, " Zwei ")
		if got := groupNames(&b); !reflect.DeepEqual(got, []string{"ONE", "Zwei"}) {
			t.Fatalf("names = %v", got)
		}
	})
	t.Run("set members replaces and prunes gone", func(t *testing.T) {
		var b Book
		create(&b, h, "G", 1, 2)
		edit(&b, command.GroupSetMembers, 1, command.PackIDs(ids(4, 5, 2)))
		if got := b.groups[0].ids; !reflect.DeepEqual(got, eids(4, 2)) {
			t.Fatalf("ids = %v", got)
		}
		col.gone[2] = true
		defer delete(col.gone, 2)
		edit(&b, command.GroupRename, 1, "H") // any membership edit prunes
		if got := b.groups[0].ids; !reflect.DeepEqual(got, eids(4)) {
			t.Fatalf("after prune ids = %v", got)
		}
	})
	t.Run("delete", func(t *testing.T) {
		var b Book
		create(&b, h, "A")
		create(&b, h, "B")
		edit(&b, command.GroupDelete, 1, "")
		if got := groupNames(&b); !reflect.DeepEqual(got, []string{"B"}) {
			t.Fatalf("names = %v", got)
		}
	})
	t.Run("other kinds ignored", func(t *testing.T) {
		var b Book
		if got := b.Apply(command.Command{Kind: command.MovePawn}, h); got != nil || b.ver != 0 {
			t.Fatalf("got %v ver %d", got, b.ver)
		}
	})
}

func TestEditWorkPreset(t *testing.T) {
	col := newColony()
	p := work.DefaultPriorities()
	p[work.Cook] = 1
	p[work.Haul] = 9 // out of range: clamped
	col.prio[1] = p
	col.notMember[2] = true
	h := col.host()
	edit := func(b *Book, mode uint8, index int, name string) {
		b.Apply(command.Command{Kind: command.EditWorkPreset, Mode: mode, Index: index, Name: name}, h)
	}
	var b Book
	savePreset(&b, h, 1, 0, " Cooks ")
	if len(b.presets) != 1 || b.presets[0].name != "Cooks" || b.presets[0].prio[work.Cook] != 1 ||
		b.presets[0].prio[work.Haul] != work.Lowest {
		t.Fatalf("presets = %+v", b.presets)
	}
	ver := b.ver
	savePreset(&b, h, 2, 0, "Guest")  // not a member
	savePreset(&b, h, 950, 0, "Nope") // unknown pawn
	savePreset(&b, h, 0, 0, "Zero")   // no pawn
	savePreset(&b, h, 1, 0, "cooks")  // duplicate
	savePreset(&b, h, 1, 0, "")       // new needs a name
	savePreset(&b, h, 1, 8, "x")      // unknown index
	if len(b.presets) != 1 || b.ver != ver {
		t.Fatalf("refusals changed the book: %+v", b.presets)
	}
	col.prio[3] = work.Priorities{}
	savePreset(&b, h, 3, 1, "") // overwrite keeps the name
	if b.presets[0].name != "Cooks" || b.presets[0].prio != (work.Priorities{}) {
		t.Fatalf("overwrite = %+v", b.presets[0])
	}
	savePreset(&b, h, 3, 1, "Idle") // overwrite renames
	edit(&b, command.PresetRename, 1, "Calm")
	edit(&b, command.PresetRename, 4, "Calm")
	if b.presets[0].name != "Calm" {
		t.Fatalf("name = %q", b.presets[0].name)
	}
	for i := 0; i < MaxPresets+1; i++ {
		savePreset(&b, h, 1, 0, "p"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	if len(b.presets) != MaxPresets {
		t.Fatalf("presets = %d", len(b.presets))
	}
	edit(&b, command.PresetDelete, 1, "")
	edit(&b, command.PresetDelete, 1, "")
	edit(&b, 77, 2, "")
	if len(b.presets) != MaxPresets-1 || b.nextPreset < MaxPresets {
		t.Fatalf("presets = %d next %d", len(b.presets), b.nextPreset)
	}
	savePreset(&b, h, 1, 0, "again")
	if last := b.presets[len(b.presets)-1]; last.id <= MaxPresets {
		t.Fatalf("id reused: %d", last.id)
	}
}
