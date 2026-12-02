// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"strings"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// workWindow opens the Work window over colonists named names, with the
// groups Haulers (1, 2) and Cooks (3) and the presets Fast and Slow.
func workWindow(t *testing.T, names ...string) (*fakeShell, *Set) {
	t.Helper()
	sh, w := newFake()
	sh.env.Game = fakeReader{}
	for i, n := range names {
		sh.pawns = append(sh.pawns, game.PawnView{ID: entity.EntityID(i + 1), Name: n})
	}
	sh.world.PawnGroups = pawngroup.View{
		Groups: []pawngroup.GroupView{
			{ID: 1, Name: "Haulers", Members: []entity.EntityID{1, 2}, Stored: 2},
			{ID: 2, Name: "Cooks", Members: []entity.EntityID{3}, Stored: 1},
		},
		Presets: []pawngroup.PresetView{{ID: 1, Name: "Fast"}, {ID: 2, Name: "Slow"}},
	}
	w.Show("work")
	sh.intents = nil
	workFrame(sh, w)
	return sh, w
}

func workFrame(sh *fakeShell, w *Set) {
	sh.kit.Begin()
	w.Work().Tips(0, 0)
}

func workPress(t *testing.T, sh *fakeShell, w *Set, id string) {
	t.Helper()
	workFrame(sh, w)
	if !sh.kit.Click(id) {
		t.Fatalf("no widget %s", id)
	}
	workFrame(sh, w)
}

func workRowIDs(w *Set) []entity.EntityID {
	var ids []entity.EntityID
	for _, p := range w.Work().rows() {
		ids = append(ids, p.ID)
	}
	return ids
}

// C1: the search and the group filter restrict rows(), and the count says
// "N of M shown".
func TestWorkSearchAndGroupFilter(t *testing.T) {
	t.Parallel()
	sh, w := workWindow(t, "Ada Vell", "bobby", "Cleo")
	if got := workRowIDs(w); !sameIDs(got, []entity.EntityID{1, 2, 3}) {
		t.Fatalf("no filter: %v", got)
	}
	w.mgmt.q[mgmtWork].text = " BO"
	workFrame(sh, w)
	if got := workRowIDs(w); !sameIDs(got, []entity.EntityID{2}) {
		t.Fatalf("search: %v", got)
	}
	if got := w.mgmt.cnt[mgmtWork].text; got != "1 of 3 shown" {
		t.Fatalf("count %q", got)
	}
	w.mgmt.q[mgmtWork].text = ""
	workPress(t, sh, w, WorkGroupSelID)
	if got := workRowIDs(w); !sameIDs(got, []entity.EntityID{1, 2}) {
		t.Fatalf("group: %v", got)
	}
	w.mgmt.q[mgmtWork].text = "ada"
	if got := workRowIDs(w); !sameIDs(got, []entity.EntityID{1}) {
		t.Fatalf("group and search: %v", got)
	}
	// the header's sort keeps the filter
	w.workView.sorted, w.workView.column = true, -1
	if got := workRowIDs(w); !sameIDs(got, []entity.EntityID{1}) {
		t.Fatalf("sorted: %v", got)
	}
	if len(sh.cmds) != 0 {
		t.Fatalf("filters send nothing: %+v", sh.cmds)
	}
}

func disabledReason(t *testing.T, sh *fakeShell, w *Set, id string) bool {
	t.Helper()
	workFrame(sh, w)
	wd, ok := sh.kit.Find(id)
	if !ok {
		t.Fatalf("no widget %s", id)
	}
	if wd.Disabled && wd.Reason == "" {
		t.Fatalf("%s is disabled without a reason", id)
	}
	return wd.Disabled
}

// C2: Save, Overwrite, Rename, Delete (after the confirm) and Apply (after
// the confirm) each enqueue exactly their command.
func TestWorkPresetCommands(t *testing.T) {
	t.Parallel()
	sh, w := workWindow(t, "Ada", "Bob", "Cleo")
	sh.sel = 1
	w.workView.pname = " Crew "
	workPress(t, sh, w, WorkPresetSaveID)
	want := command.Command{Kind: command.EditWorkPreset, Mode: command.PresetSave, Pawn: 1, Name: "Crew"}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Save: %+v, want %+v", sh.cmds, want)
	}
	if w.workView.pname != "" {
		t.Fatalf("name field emptied: %q", w.workView.pname)
	}

	sh.cmds = nil
	workPress(t, sh, w, WorkPresetSelID) // picks Fast
	if w.workView.preset != 1 {
		t.Fatalf("picked %d", w.workView.preset)
	}
	workPress(t, sh, w, WorkPresetOverID)
	want = command.Command{Kind: command.EditWorkPreset, Mode: command.PresetSave, Pawn: 1, Index: 1}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Overwrite: %+v, want %+v", sh.cmds, want)
	}

	sh.cmds = nil
	w.workView.pname = "Quick"
	workPress(t, sh, w, WorkPresetRenameID)
	want = command.Command{Kind: command.EditWorkPreset, Mode: command.PresetRename, Index: 1, Name: "Quick"}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Rename: %+v, want %+v", sh.cmds, want)
	}

	sh.cmds = nil
	workPress(t, sh, w, WorkPresetDeleteID)
	if len(sh.cmds) != 0 || !sh.kit.ModalOpen() {
		t.Fatalf("Delete asks first: %+v", sh.cmds)
	}
	sh.kit.Modals[len(sh.kit.Modals)-1].Buttons[0].OnClick()
	want = command.Command{Kind: command.EditWorkPreset, Mode: command.PresetDelete, Index: 1}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Delete: %+v, want %+v", sh.cmds, want)
	}
	sh.kit.Modals = nil

	sh.cmds = nil
	w.mgmt.group = 2
	workPress(t, sh, w, WorkPresetApplyID)
	if len(sh.cmds) != 0 || !sh.kit.ModalOpen() {
		t.Fatalf("Apply asks first: %+v", sh.cmds)
	}
	sh.kit.Modals[len(sh.kit.Modals)-1].Buttons[0].OnClick()
	want = command.Command{Kind: command.ApplyToPawns, Mode: command.ApplyWorkPreset, Index: 2, Count: 1}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Apply: %+v, want %+v", sh.cmds, want)
	}
}

// C2: each disabled button says why.
func TestWorkPresetDisabledReasons(t *testing.T) {
	t.Parallel()
	sh, w := workWindow(t, "Ada", "Bob", "Cleo")
	for _, id := range []string{WorkPresetSaveID, WorkPresetOverID, WorkPresetRenameID, WorkPresetDeleteID, WorkPresetApplyID} {
		if !disabledReason(t, sh, w, id) {
			t.Fatalf("%s should start disabled", id)
		}
	}
	w.workView.pname = "Crew"
	sh.sel = 1
	if disabledReason(t, sh, w, WorkPresetSaveID) {
		t.Fatal("a name and a selected colonist enable Save")
	}
	w.workView.pname = "fast" // a duplicate, whatever its case
	if !disabledReason(t, sh, w, WorkPresetSaveID) {
		t.Fatal("a duplicate name disables Save")
	}
	w.workView.pname = "Crew"
	sh.sel = 3 // Cleo is filtered out of the rows
	w.mgmt.group = 1
	if !disabledReason(t, sh, w, WorkPresetSaveID) {
		t.Fatal("a colonist the rows hide disables Save")
	}
	if wd, _ := sh.kit.Find(WorkPresetSaveID); !strings.Contains(wd.Reason, "Clear the group filter") {
		t.Fatalf("a hidden colonist's reason: %q", wd.Reason)
	}
	w.workView.preset = 2
	if disabledReason(t, sh, w, WorkPresetDeleteID) || disabledReason(t, sh, w, WorkPresetRenameID) || disabledReason(t, sh, w, WorkPresetApplyID) {
		t.Fatal("a preset and a group enable Delete, Rename and Apply")
	}
	w.mgmt.group = 0
	if !disabledReason(t, sh, w, WorkPresetApplyID) {
		t.Fatal("no group disables Apply")
	}
	sh.world.PawnGroups.Groups[0].Members = nil
	w.mgmt.group = 1
	if !disabledReason(t, sh, w, WorkPresetApplyID) {
		t.Fatal("an empty group disables Apply")
	}
	for i := 3; i <= pawngroup.MaxPresets; i++ {
		sh.world.PawnGroups.Presets = append(sh.world.PawnGroups.Presets, pawngroup.PresetView{ID: uint32(i), Name: "P" + itoa(i)})
	}
	sh.sel = 1
	w.mgmt.group = 0
	if !disabledReason(t, sh, w, WorkPresetSaveID) {
		t.Fatal("the 33rd preset is refused")
	}
	// a preset that was deleted is dropped; the picker cycles to none
	sh.world.PawnGroups.Presets = sh.world.PawnGroups.Presets[:1]
	w.workView.preset = 2
	workFrame(sh, w)
	if w.workView.preset != 0 {
		t.Fatalf("stale preset kept: %d", w.workView.preset)
	}
	if nextPresetID(sh.world.PawnGroups.Presets, 1) != 0 || nextPresetID(sh.world.PawnGroups.Presets, 9) != 0 {
		t.Fatal("the cycle ends at none")
	}
}

// A toolbar up in a window's last frame must not take the next Tab: the
// kit's Tab reads the last frame's focusable widgets, so the Architect's key
// went to a search field after the window was closed. No toolbar widget is
// in the Tab order, and none takes focus on opening.
func TestToolbarsStayOutOfTheTabOrder(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"work", "schedule"} {
		sh, w := workWindow(t, "Ada", "Bob")
		w.Show(mode)
		workFrame(sh, w)
		if len(sh.kit.Cur) == 0 {
			t.Fatalf("%s: no toolbar declared", mode)
		}
		for _, wd := range sh.kit.Cur {
			if wd.Focusable {
				t.Fatalf("%s: %s is in the Tab order", mode, wd.ID)
			}
		}
		if sh.kit.Focus != "" || sh.kit.Edit.ID != "" {
			t.Fatalf("%s: focus %q edit %q on opening", mode, sh.kit.Focus, sh.kit.Edit.ID)
		}
	}
	for _, wild := range []bool{false, true} {
		sh, w := animalsWindow(wild)
		sh.kit.Begin()
		w.Animals().Declare(0, 0)
		found := false
		for _, wd := range sh.kit.Cur {
			if wd.ID == "animals.search" {
				found = true
			}
			if wd.Focusable {
				t.Fatalf("wild=%v: %s is in the Tab order", wild, wd.ID)
			}
		}
		if !found {
			t.Fatalf("wild=%v: no search declared", wild)
		}
	}
}
