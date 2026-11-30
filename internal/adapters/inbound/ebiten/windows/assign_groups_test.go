// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"testing"

	"rimworld-go/internal/adapters/inbound/ebiten/ports"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/gearview"
	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/domain/pawn/medcare"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// picker is the root's selection as the windows see it.
type picker []entity.EntityID

func (p picker) PawnIDs() []entity.EntityID { return p }

// groupWindow opens the Assign window over n colonists named Ada, Bob, Cleo,
// ... with two groups: Haulers (1, 2; one more is away) and Cooks (3).
func groupWindow(t *testing.T, names ...string) (*fakeShell, *Set) {
	t.Helper()
	sh, w := openAssignWindow(t, 0)
	for i, n := range names {
		sh.pawns = append(sh.pawns, game.PawnView{ID: entity.EntityID(i + 1), Name: n})
	}
	sh.world.PawnGroups = pawngroup.View{Groups: []pawngroup.GroupView{
		{ID: 1, Name: "Haulers", Members: []entity.EntityID{1, 2}, Stored: 3},
		{ID: 2, Name: "Cooks", Members: []entity.EntityID{3}, Stored: 1},
	}}
	assignFrame(sh, w)
	return sh, w
}

func rowIDs(w *Set) []entity.EntityID {
	var ids []entity.EntityID
	for _, r := range w.Assign().rows() {
		ids = append(ids, r.id)
	}
	return ids
}

func sameIDs(a, b []entity.EntityID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// C1: the search keeps the rows whose label contains the text, whatever its
// case, says "N of M shown", and Clear brings every row back.
func TestAssignSearchFilters(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada Vell", "bobby", "Cleo")
	sh.intents = nil // opening the window closed the Architect
	w.mgmt.q[mgmtAssign].text = "  BO "
	assignFrame(sh, w)
	if got := rowIDs(w); !sameIDs(got, []entity.EntityID{2}) {
		t.Fatalf("search BO: rows %v", got)
	}
	if got := w.mgmt.cnt[mgmtAssign].text; got != "1 of 3 shown" {
		t.Fatalf("count label %q", got)
	}
	assignPress(t, sh, w, AssignSearchID+".clear")
	if w.mgmt.q[mgmtAssign].text != "" || len(rowIDs(w)) != 3 {
		t.Fatalf("clear: %q, rows %v", w.mgmt.q[mgmtAssign].text, rowIDs(w))
	}
	assignFrame(sh, w)
	if wd, ok := sh.kit.Find(AssignSearchID + ".clear"); !ok || !wd.Disabled || wd.Reason == "" {
		t.Fatalf("clear of an empty search is disabled with a reason: %+v", wd)
	}
	w.mgmt.q[mgmtAssign].text = "zzz"
	assignFrame(sh, w)
	if len(rowIDs(w)) != 0 || w.mgmt.cnt[mgmtAssign].text != "0 of 3 shown" {
		t.Fatalf("no match: %v %q", rowIDs(w), w.mgmt.cnt[mgmtAssign].text)
	}
	if len(sh.cmds) != 0 || len(sh.intents) != 0 {
		t.Fatalf("a search is never sent: %+v %+v", sh.cmds, sh.intents)
	}
}

// C2: the group filter shows only the live members; the selector cycles
// All, each group, All; a deleted group falls back to All.
func TestAssignGroupFilter(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada", "Bob", "Cleo", "Dev")
	assignPress(t, sh, w, AssignGroupSelID)
	if w.mgmt.group != 1 || !sameIDs(rowIDs(w), []entity.EntityID{1, 2}) {
		t.Fatalf("Haulers: group %d rows %v", w.mgmt.group, rowIDs(w))
	}
	if l := groupLabel(sh.world.PawnGroups.Groups[0]); l != "Haulers (2/3)" {
		t.Fatalf("label %q", l)
	}
	assignPress(t, sh, w, AssignGroupSelID)
	if w.mgmt.group != 2 || !sameIDs(rowIDs(w), []entity.EntityID{3}) {
		t.Fatalf("Cooks: group %d rows %v", w.mgmt.group, rowIDs(w))
	}
	// the search narrows inside the group
	w.mgmt.q[mgmtAssign].text = "zz"
	if len(rowIDs(w)) != 0 {
		t.Fatalf("group and search: %v", rowIDs(w))
	}
	w.mgmt.q[mgmtAssign].text = ""
	assignPress(t, sh, w, AssignGroupSelID)
	if w.mgmt.group != 0 || len(rowIDs(w)) != 4 {
		t.Fatalf("back to All: group %d rows %v", w.mgmt.group, rowIDs(w))
	}
	// a changed membership (a new slice) is seen at once
	w.mgmt.group = 1
	sh.world.PawnGroups.Groups = []pawngroup.GroupView{{ID: 1, Name: "Haulers", Members: []entity.EntityID{4}, Stored: 1}}
	if !sameIDs(rowIDs(w), []entity.EntityID{4}) {
		t.Fatalf("new members: %v", rowIDs(w))
	}
	// the group is deleted: the filter drops to All
	sh.world.PawnGroups.Groups = nil
	if len(rowIDs(w)) != 4 || w.mgmt.group != 0 {
		t.Fatalf("deleted group: group %d rows %v", w.mgmt.group, rowIDs(w))
	}
	assignFrame(sh, w)
	if wd, _ := sh.kit.Find(AssignGroupSelID); !wd.Disabled || wd.Reason == "" {
		t.Fatalf("no groups: the selector is disabled with a reason: %+v", wd)
	}
}

// C3: New, Rename, Delete (after the confirm) and Set members each enqueue
// exactly their command.
func TestAssignGroupCommands(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada", "Bob", "Cleo")
	sh.env.Picks = picker{3, 1}
	sh.sel = 1 // already among the picks: no repeat
	w.mgmt.name = "  Crew "
	assignPress(t, sh, w, AssignGroupNewID)
	want := command.Command{Kind: command.EditPawnGroup, Mode: command.GroupCreate, Name: command.GroupPayload("Crew", []uint64{3, 1})}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("New: %+v, want %+v", sh.cmds, want)
	}
	if w.mgmt.name != "" {
		t.Fatalf("the name field is emptied: %q", w.mgmt.name)
	}

	sh.cmds = nil
	w.mgmt.group, w.mgmt.name = 2, "Chefs"
	assignPress(t, sh, w, AssignGroupRenameID)
	want = command.Command{Kind: command.EditPawnGroup, Mode: command.GroupRename, Index: 2, Name: "Chefs"}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Rename: %+v, want %+v", sh.cmds, want)
	}

	sh.cmds = nil
	assignPress(t, sh, w, AssignGroupSetID)
	want = command.Command{Kind: command.EditPawnGroup, Mode: command.GroupSetMembers, Index: 2, Name: command.PackIDs([]uint64{3, 1})}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Set members: %+v, want %+v", sh.cmds, want)
	}

	sh.cmds = nil
	assignPress(t, sh, w, AssignGroupDeleteID)
	if len(sh.cmds) != 0 || !sh.kit.ModalOpen() {
		t.Fatalf("Delete asks first: %+v", sh.cmds)
	}
	sh.kit.Modals[len(sh.kit.Modals)-1].Buttons[0].OnClick() // OK
	want = command.Command{Kind: command.EditPawnGroup, Mode: command.GroupDelete, Index: 2}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Delete: %+v, want %+v", sh.cmds, want)
	}
}

// C3: a disabled group button says why and sends nothing.
func TestAssignGroupDisabledReasons(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada", "Bob")
	disabled := func(id string) bool {
		t.Helper()
		assignFrame(sh, w)
		wd, ok := sh.kit.Find(id)
		if !ok {
			t.Fatalf("no widget %s", id)
		}
		if wd.Disabled && wd.Reason == "" {
			t.Fatalf("%s is disabled without a reason", id)
		}
		return wd.Disabled
	}
	// nothing typed, no group picked, nothing selected
	for _, id := range []string{AssignGroupNewID, AssignGroupRenameID, AssignGroupDeleteID, AssignGroupSetID, AssignGroupSelectID} {
		if !disabled(id) {
			t.Fatalf("%s should be disabled at the start", id)
		}
	}
	for name, ok := range map[string]bool{"": false, "   ": false, "A very very long group name": false, "bad\x07": false, "Crew": true} {
		w.mgmt.name = name
		if got := !disabled(AssignGroupNewID); got != ok {
			t.Fatalf("New with %q enabled=%v, want %v", name, got, ok)
		}
	}
	w.mgmt.name = "haulers" // a duplicate, whatever its case
	if !disabled(AssignGroupNewID) {
		t.Fatal("a duplicate name disables New")
	}
	w.mgmt.name = "Crew"
	w.mgmt.group = 1
	if disabled(AssignGroupRenameID) || disabled(AssignGroupDeleteID) || disabled(AssignGroupSelectID) {
		t.Fatal("a picked group enables Rename, Delete and Select members")
	}
	w.mgmt.name = "cooks"
	if !disabled(AssignGroupRenameID) {
		t.Fatal("renaming to another group's name is refused")
	}
	w.mgmt.name = "HAULERS"
	if disabled(AssignGroupRenameID) {
		t.Fatal("renaming a group to its own name in another case is allowed")
	}
	if !disabled(AssignGroupSetID) {
		t.Fatal("Set members needs a selection")
	}
	sh.sel = 2
	if disabled(AssignGroupSetID) {
		t.Fatal("Set members with a selection")
	}
	// the limit
	many := make([]pawngroup.GroupView, pawngroup.MaxGroups)
	for i := range many {
		many[i] = pawngroup.GroupView{ID: uint32(i + 1), Name: "G" + itoa(i)}
	}
	sh.world.PawnGroups.Groups = many
	w.mgmt.name = "One more"
	if !disabled(AssignGroupNewID) {
		t.Fatal("33 groups")
	}
	// an empty group has nobody to select
	w.mgmt.group = 1
	if !disabled(AssignGroupSelectID) {
		t.Fatal("an empty group cannot be selected")
	}
	if len(sh.cmds) != 0 {
		t.Fatalf("disabled buttons send nothing: %+v", sh.cmds)
	}
}

// C4: Select members clears, selects the first member and toggles the rest in.
func TestAssignSelectMembers(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada", "Bob", "Cleo")
	w.mgmt.group = 1
	sh.intents = nil // opening the window closed the Architect
	assignPress(t, sh, w, AssignGroupSelectID)
	want := []ports.Intent{ports.ClearSelection{}, ports.SelectPawn{ID: 1}, ports.TogglePawnInSet{ID: 2}}
	if len(sh.intents) != len(want) {
		t.Fatalf("intents %+v", sh.intents)
	}
	for i := range want {
		if sh.intents[i] != want[i] {
			t.Fatalf("intent %d: %+v, want %+v", i, sh.intents[i], want[i])
		}
	}
	if len(sh.cmds) != 0 {
		t.Fatalf("selecting sends no command: %+v", sh.cmds)
	}
}

// C5: each picker sends one ApplyToPawns per pick, for the picked group or
// for the selection.
func TestAssignBulkPolicy(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada", "Bob", "Cleo")
	sh.world.Gear = gearview.World{Policies: []gearview.Policy{{ID: 7, Name: "Dress"}, {ID: 9, Name: "Work"}}}
	sh.world.FoodPolicies = []game.FoodPolicyView{{ID: 4, Name: "Raw"}, {ID: 5, Name: "Fine"}}
	sh.env.Picks = picker{2, 3}

	// pick opens the picker id as a kit dialog (never the order menu: the
	// table under a float menu would take its clicks), clicks row i and
	// returns the command it sent; nOpts is the dialog's row count.
	nOpts := 0
	pick := func(id string, i int) command.Command {
		t.Helper()
		sh.cmds = nil
		assignPress(t, sh, w, id)
		if len(sh.floatOpts) != 0 {
			t.Fatalf("%s opened the order menu", id)
		}
		top := &sh.kit.Modals[len(sh.kit.Modals)-1]
		if top.ID != assignPickDialogID {
			t.Fatalf("%s: dialog %q", id, top.ID)
		}
		nOpts = pickRows(sh, w)
		if i >= nOpts || !sh.kit.Click(uikit.OptID("pick", i)) {
			t.Fatalf("%s: no row pick.%d of %d", id, i, nOpts)
		}
		pickFrame(sh, w) // the dialog sends the pick and closes
		if sh.kit.ModalOpen() {
			t.Fatalf("%s: the dialog stays open", id)
		}
		if len(sh.cmds) != 1 {
			t.Fatalf("%s row %d sent %+v", id, i, sh.cmds)
		}
		return sh.cmds[0]
	}
	// the selection: Index 0 and the ids in Name
	sel := func(mode uint8, count int) command.Command {
		return command.Command{Kind: command.ApplyToPawns, Mode: mode, Count: count, Name: "2,3"}
	}
	if c := pick(AssignBulkOutfitID, 1); c != sel(command.ApplyOutfit, 9) {
		t.Fatalf("outfit for the selection: %+v", c)
	}
	if c := pick(AssignBulkFoodID, 0); c != sel(command.ApplyFood, 4) {
		t.Fatalf("food for the selection: %+v", c)
	}
	if got := nOpts; got != 2 {
		t.Fatalf("two food policies, %d options", got)
	}
	if c := pick(AssignBulkMedicalID, int(medcare.NumPolicies)-1); c != sel(command.ApplyMedical, int(medcare.NumPolicies)-1) {
		t.Fatalf("medical for the selection: %+v", c)
	}
	if got := nOpts; got != int(medcare.NumPolicies) {
		t.Fatalf("%d care options", got)
	}
	sh.cmds = nil
	assignFrame(sh, w)
	sh.areaPicks[AssignBulkAreaID](3)
	if len(sh.cmds) != 1 || sh.cmds[0] != sel(command.ApplyArea, 3) {
		t.Fatalf("area for the selection: %+v", sh.cmds)
	}
	if w.mgmt.area != 3 {
		t.Fatalf("the area picker keeps its pick: %d", w.mgmt.area)
	}

	// a group: Index is its id, no ids
	w.mgmt.group = 1
	grp := func(mode uint8, count int) command.Command {
		return command.Command{Kind: command.ApplyToPawns, Mode: mode, Count: count, Index: 1}
	}
	if c := pick(AssignBulkOutfitID, 0); c != grp(command.ApplyOutfit, 7) {
		t.Fatalf("outfit for a group: %+v", c)
	}
	if c := pick(AssignBulkFoodID, 1); c != grp(command.ApplyFood, 5) {
		t.Fatalf("food for a group: %+v", c)
	}
	if c := pick(AssignBulkMedicalID, 2); c != grp(command.ApplyMedical, 2) {
		t.Fatalf("medical for a group: %+v", c)
	}
	sh.cmds = nil
	assignFrame(sh, w)
	sh.areaPicks[AssignBulkAreaID](5)
	if len(sh.cmds) != 1 || sh.cmds[0] != grp(command.ApplyArea, 5) {
		t.Fatalf("area for a group: %+v", sh.cmds)
	}
}

// C5: with no target or no policy the pickers are disabled with a reason.
func TestAssignBulkDisabled(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada", "Bob")
	sh.world.FoodPolicies = nil
	assignFrame(sh, w)
	for _, id := range []string{AssignBulkOutfitID, AssignBulkFoodID, AssignBulkMedicalID, AssignBulkAreaID} {
		if wd, ok := sh.kit.Find(id); !ok || !wd.Disabled || wd.Reason == "" {
			t.Fatalf("%s with nobody selected: %+v", id, wd)
		}
	}
	if sh.areaPicks[AssignBulkAreaID] != nil {
		t.Fatal("no area dropdown without a target")
	}
	sh.sel = 1
	assignFrame(sh, w)
	if wd, _ := sh.kit.Find(AssignBulkOutfitID); !wd.Disabled || wd.Reason == "" {
		t.Fatalf("no apparel policies: %+v", wd)
	}
	if wd, _ := sh.kit.Find(AssignBulkFoodID); !wd.Disabled || wd.Reason == "" {
		t.Fatalf("no food policies: %+v", wd)
	}
	if wd, _ := sh.kit.Find(AssignBulkMedicalID); wd.Disabled {
		t.Fatalf("medical needs only a target: %+v", wd)
	}
	w.mgmt.group = 2 // Cooks: one member, then none
	sh.world.PawnGroups.Groups = []pawngroup.GroupView{{ID: 2, Name: "Cooks"}}
	assignFrame(sh, w)
	if wd, _ := sh.kit.Find(AssignBulkMedicalID); !wd.Disabled {
		t.Fatalf("an empty group is no target: %+v", wd)
	}
	if len(sh.cmds) != 0 {
		t.Fatalf("%+v", sh.cmds)
	}
}

// The selection is the picks then the lone pawn, de-duplicated, living
// colonist rows only.
func TestSelectionOrderAndFilter(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada", "Bob", "Cleo")
	sh.pawns[1].Status = "dead"
	sh.env.Picks = picker{3, 2, 99, 3, 1}
	sh.sel = 1
	if got := w.selection(); !sameIDs(got, []entity.EntityID{3, 1}) {
		t.Fatalf("selection %v", got)
	}
	sh.env.Picks = nil
	sh.sel = 3
	if got := w.selection(); !sameIDs(got, []entity.EntityID{3}) {
		t.Fatalf("no picker: %v", got)
	}
	sh.sel = 0
	if got := w.selection(); len(got) != 0 {
		t.Fatalf("nothing selected: %v", got)
	}
}

// C9: after a group area apply that skipped members the window says so.
func TestAssignAreaSkipReport(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada")
	if s := w.Assign().areaReport(); s != "" {
		t.Fatalf("nothing skipped yet: %q", s)
	}
	sh.world.PawnGroups.LastArea = pawngroup.AreaReport{Group: 1, Ref: 2, Applied: 4, Skipped: 2}
	if s := w.Assign().areaReport(); s != "Area set for 4; 2 skipped (on another map)" {
		t.Fatalf("report %q", s)
	}
	assignFrame(sh, w) // draws the report row
	sh.world.PawnGroups.LastArea.Skipped = 0
	if s := w.Assign().areaReport(); s != "" {
		t.Fatalf("all applied: %q", s)
	}
}

// pickFrame runs one frame of the window and of the dialogs over it.
func pickFrame(sh *fakeShell, w *Set) {
	assignFrame(sh, w)
	sh.kit.RunModals(nil)
}

// pickRows is how many rows of the pick dialog are declared this frame.
func pickRows(sh *fakeShell, w *Set) int {
	pickFrame(sh, w)
	n := 0
	for i := 0; i < 1000; i++ {
		if _, ok := sh.kit.Find(uikit.OptID("pick", i)); ok {
			n++
		}
	}
	return n
}

// C10: a long policy list does not outgrow the screen: the dialog is as
// tall as the screen allows, scrolls, and a row scrolled to still sends its
// ApplyToPawns.
func TestAssignBulkPickScrolls(t *testing.T) {
	t.Parallel()
	sh, w := groupWindow(t, "Ada", "Bob")
	sh.world.FoodPolicies = nil
	for i := 0; i < 60; i++ {
		sh.world.FoodPolicies = append(sh.world.FoodPolicies, game.FoodPolicyView{ID: 100 + i, Name: "Policy " + itoa(i)})
	}
	sh.sel = 2
	sh.cmds = nil
	assignPress(t, sh, w, AssignBulkFoodID)
	m := sh.kit.Modals[len(sh.kit.Modals)-1]
	_, screenH := sh.Size()
	if m.ID != assignPickDialogID || m.H > float32(screenH) || m.H >= 60*uikit.ListRowH {
		t.Fatalf("dialog %q is %v px tall on a %d px screen", m.ID, m.H, screenH)
	}
	if n := pickRows(sh, w); n == 0 || n >= 60 {
		t.Fatalf("%d of 60 rows declared: the list is not virtualised", n)
	}
	if _, ok := sh.kit.Find("pick.55"); ok {
		t.Fatal("row 55 is below the view")
	}
	sh.kit.Scroll["pick"] = 50 * uikit.ListRowH
	pickFrame(sh, w)
	if _, ok := sh.kit.Find("pick.0"); ok {
		t.Fatal("row 0 is scrolled out")
	}
	if !sh.kit.Click("pick.55") {
		t.Fatal("no row 55 after scrolling")
	}
	pickFrame(sh, w)
	want := command.Command{Kind: command.ApplyToPawns, Mode: command.ApplyFood, Count: 155, Name: "2"}
	if len(sh.cmds) != 1 || sh.cmds[0] != want || sh.kit.ModalOpen() {
		t.Fatalf("cmds %+v (want %+v), open=%v", sh.cmds, want, sh.kit.ModalOpen())
	}
}
