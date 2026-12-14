// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

import (
	"testing"

	windows "rimworld-go/internal/adapters/inbound/ebiten/windows"
	"rimworld-go/internal/domain/sim/command"
)

func TestJourneyAutoSlaughterDetailedCapsPreserveMode(t *testing.T) {
	j := newJourney(t, jPawns([2]int{8, 4}))
	id, err := j.g.SpawnAnimal("chicken", 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(id, "Hen")
	j.update(1)
	j.key("F4", 0)
	j.clickID(windows.AutoSlaughterBtnID)
	j.clickID(windows.AutoSlaughterStepID("chicken", 0, true))
	j.update(2)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	if top := j.a.uiModalTop(); top != windows.AutoSlaughterDetailModalID {
		t.Fatalf("detailed editor not shown: %q", top)
	}
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 0, true))
	c, ok := j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || c.Count != 1 || c.X != 0 || c.Y != -1 || c.X2 != -1 || c.Y2 != -1 {
		t.Fatalf("conversion changed the old protection: %+v", c)
	}
	j.update(2)
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 0, true))
	c, ok = j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || c.Count != 2 || c.X2 != -1 || c.Y2 != -1 {
		t.Fatalf("total cap step corrupted settings: %+v", c)
	}
	j.update(2)
	j.clickID("autoslaughter.detail.chicken.pregnant")
	c, ok = j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || !c.Enabled || c.Count != 2 || c.X != 0 {
		t.Fatalf("pregnancy toggle changed cap: %+v", c)
	}
	j.update(2)
	j.clickID("autoslaughter.detail.chicken.bonded")
	c, ok = j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || !c.Enabled || !c.Queue || c.Count != 2 || c.X != 0 {
		t.Fatalf("bonded toggle changed caps: %+v", c)
	}
	j.update(2)
	j.clickID("autoslaughter.details.back")
	if top := j.a.uiModalTop(); top != windows.AutoSlaughterModalID {
		t.Fatalf("did not return to original window: %q", top)
	}
	before := len(j.cmds)
	if j.clickID(windows.AutoSlaughterStepID("chicken", 0, true)) {
		t.Fatal("legacy stepper remained enabled for detailed limits")
	}
	if len(j.cmds) != before {
		t.Fatal("legacy stepper overwrote detailed caps")
	}
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	j.update(1)
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 4, true))
	c, ok = j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || c.Y2 != 0 || c.Count != 2 || c.X != 0 || !c.Enabled || !c.Queue {
		t.Fatalf("young-female stepper lost other detailed settings: %+v", c)
	}
}

func TestJourneyAutoSlaughterLegacyYoungCapBlocksConversion(t *testing.T) {
	j := newJourney(t, jPawns([2]int{8, 4}))
	id, err := j.g.SpawnAnimal("chicken", 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(id, "Hen")
	j.update(2)
	j.key("F4", 0)
	j.clickID(windows.AutoSlaughterBtnID)
	j.clickID(windows.AutoSlaughterStepID("chicken", 2, true))
	j.update(2)
	var legacyYoung int = -1
	for _, cap := range j.world().AutoSlaughter {
		if cap.Species == "chicken" {
			legacyYoung = cap.MaxYoung
		}
	}
	if legacyYoung != 0 {
		t.Fatalf("old combined young limit did not apply: %d", legacyYoung)
	}
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	before := len(j.cmds)
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 0, true))
	if len(j.cmds) != before {
		t.Fatalf("blocked conversion emitted a command: %+v", j.cmds[before:])
	}
}

// The detailed controls must still step after a herd has passed the
// legacy editor's 30-animal limit.
// original tuning: 40/41 checks the previously unreachable boundary.
func TestJourneyAutoSlaughterDetailedCapAboveLegacyMaximum(t *testing.T) {
	j := newJourney(t, jPawns([2]int{8, 4}))
	id, err := j.g.SpawnAnimal("chicken", 12, 5)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(id, "Hen")
	j.g.Apply(command.Command{
		Kind: command.SetAutoSlaughter, Name: "chicken", Mode: 1,
		Count: 40, X: -1, Y: -1, X2: -1, Y2: -1,
	})
	j.tick(1)
	j.update(2)
	j.key("F4", 0)
	j.clickID(windows.AutoSlaughterBtnID)
	j.clickID(windows.AutoSlaughterDetailsID("chicken"))
	j.clickID(windows.AutoSlaughterDetailStepID("chicken", 0, true))
	c, ok := j.lastCmd(command.SetAutoSlaughter)
	if !ok || c.Mode != 1 || c.Count != 41 || c.X != -1 || c.Y != -1 {
		t.Fatalf("detailed limit could not increase past 30: %+v", c)
	}
}
