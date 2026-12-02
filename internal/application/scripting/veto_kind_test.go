// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package scripting

import (
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

// TestVetoKind: the five player commands validate_command sees have their
// names; every other kind is "".
func TestVetoKind(t *testing.T) {
	t.Parallel()
	want := map[command.Kind]string{
		command.DesignateBuild: "build",
		command.AddBill:        "add_bill",
		command.SetResearch:    "research",
		command.Prioritize:     "prioritize",
		command.DraftPawn:      "draft",
	}
	for k, name := range want {
		if got := VetoKind(k); got != name {
			t.Errorf("%v: %q, want %q", k, got, name)
		}
	}
	for _, k := range []command.Kind{command.MovePawn, command.ScriptAction, command.EditPawnGroup, command.ApplyToPawns, command.SetWorkPriority} {
		if got := VetoKind(k); got != "" {
			t.Errorf("%v: %q, want none", k, got)
		}
	}
}
