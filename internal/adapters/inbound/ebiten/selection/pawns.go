// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package selection

import "rimworld-go/internal/domain/sim/entity"

// PawnIDs is the selected pawns in selection order, other kinds left out
// (the windows' PawnPicks, #22): a group's pawn members, or the lone
// selected pawn (SetMembers keeps one member as the shell's single
// selection). It is nil on a nil model, a model with no shell, and when no
// pawn is selected.
func (m *Model) PawnIDs() []entity.EntityID {
	if m == nil {
		return nil
	}
	if m.Grouped() {
		return m.Group.IDsOf(Pawn)
	}
	if m.sh == nil {
		return nil
	}
	if id, ok := m.sh.Selected(); ok {
		return []entity.EntityID{id}
	}
	return nil
}
