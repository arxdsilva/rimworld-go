// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"reflect"
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

func TestDeterministicSequence(t *testing.T) {
	cmds := []command.Command{
		{Kind: command.EditPawnGroup, Mode: command.GroupCreate, Name: command.GroupPayload("A", ids(5, 3, 8, 1))},
		{Kind: command.EditPawnGroup, Mode: command.GroupCreate, Name: command.GroupPayload("B", ids(2, 3))},
		{Kind: command.EditWorkPreset, Mode: command.PresetSave, Pawn: 3, Name: "Std"},
		{Kind: command.ApplyToPawns, Mode: command.ApplyWorkPreset, Index: 1, Count: 1},
		{Kind: command.ApplyToPawns, Mode: command.ApplyArea, Index: 2, Count: 4},
		{Kind: command.EditPawnGroup, Mode: command.GroupSetMembers, Index: 2, Name: "9,7,3"},
		{Kind: command.ApplyToPawns, Mode: command.ApplySchedule, Index: 2, Pawn: 3},
		{Kind: command.EditPawnGroup, Mode: command.GroupRename, Index: 1, Name: "Alpha"},
		{Kind: command.EditPawnGroup, Mode: command.GroupDelete, Index: 2},
	}
	run := func() (*Save, [][]command.Command) {
		col := newColony()
		col.away[8] = true
		h := col.host()
		var b Book
		var out [][]command.Command
		for _, c := range cmds {
			out = append(out, b.Apply(c, h))
		}
		return b.Export(h), out
	}
	s1, e1 := run()
	s2, e2 := run()
	if !reflect.DeepEqual(s1, s2) || !reflect.DeepEqual(e1, e2) {
		t.Fatal("same command sequence gave different books or expansions")
	}
	if s1 == nil || len(s1.Groups) != 1 || len(e1[3]) == 0 {
		t.Fatalf("sequence did nothing: %+v", s1)
	}
}
