// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package selection

import (
	"slices"
	"testing"

	"rimworld-go/internal/domain/sim/entity"
)

// TestModelPawnIDs: the selected pawns in selection order, other kinds
// left out: a group's pawn members, or the lone selected pawn; nil on a nil
// model or a model with no shell, and when no pawn is selected.
func TestModelPawnIDs(t *testing.T) {
	var nilModel *Model
	if got := nilModel.PawnIDs(); got != nil {
		t.Fatalf("nil model: %v", got)
	}
	if got := (&Model{}).PawnIDs(); got != nil {
		t.Fatalf("model without a shell: %v", got)
	}
	m, sh := newModel()
	if got := m.PawnIDs(); got != nil {
		t.Fatalf("empty selection: %v", got)
	}

	// One pawn selected: the shell's single selection, not the group.
	m.SetMembers([]Cand{{Kind: Pawn, ID: 8}})
	if m.Grouped() || !sh.has {
		t.Fatalf("one member did not become the single selection")
	}
	if got, want := m.PawnIDs(), []entity.EntityID{8}; !slices.Equal(got, want) {
		t.Fatalf("lone pawn: PawnIDs = %v, want %v", got, want)
	}
	// A lone non-pawn selection names no pawn.
	m.SetMembers([]Cand{{Kind: Item, ID: 5}})
	if got := m.PawnIDs(); got != nil {
		t.Fatalf("lone item: %v, want none", got)
	}

	// A group: its pawns in selection order, other kinds left out.
	m.SetMembers([]Cand{
		{Kind: Pawn, ID: 9}, {Kind: Animal, ID: 4}, {Kind: Pawn, ID: 2},
		{Kind: Item, ID: 7}, {Kind: Pawn, ID: 5}, {Kind: Zone, ID: 3},
	})
	if got, want := m.PawnIDs(), []entity.EntityID{9, 2, 5}; !slices.Equal(got, want) {
		t.Fatalf("group: PawnIDs = %v, want %v", got, want)
	}
	m.SetMembers([]Cand{{Kind: Animal, ID: 1}, {Kind: Animal, ID: 2}})
	if got := m.PawnIDs(); len(got) != 0 {
		t.Fatalf("animal group: %v, want none", got)
	}
	m.SetMembers(nil)
	if got := m.PawnIDs(); got != nil {
		t.Fatalf("cleared: %v, want none", got)
	}
}
