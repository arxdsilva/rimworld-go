// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

// journey_large_colony_test.go: the large-colony management journeys (#22).
// Each drives the real loop: colonists are picked with the mouse, the
// windows are used through their widgets, and the asserts read the commands
// that left the client and the read models after the simulation took them.

import (
	"strconv"
	"strings"
	"testing"

	"rimworld-go/internal/adapters/inbound/ebiten/inputframe"
	windowspkg "rimworld-go/internal/adapters/inbound/ebiten/windows"
	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/domain/pawn/medcare"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"rimworld-go/internal/platform/input"
)

// lcColony starts a journey with n colonists in a row, well apart.
func lcColony(t *testing.T, n int) (*journey, []entity.EntityID) {
	t.Helper()
	var at [][2]int
	for i := 0; i < n; i++ {
		at = append(at, [2]int{8 + 2*i, 4})
	}
	j := newJourney(t, jPawns(at...))
	return j, selPawnIDs(j)
}

// lcSelectAll box-selects every colonist with the mouse.
func lcSelectAll(j *journey, n int) {
	j.t.Helper()
	j.dragTiles(inputframe.Left, 7, 3, 8+2*n, 5, 0)
	if got := len(j.a.sel.PawnIDs()); got != n {
		j.t.Fatalf("the box selected %d colonists, want %d", got, n)
	}
}

// lcSelectOne clicks colonist i (spawn order), then lets the double-click
// window pass.
func lcSelectOne(j *journey, i int) {
	j.t.Helper()
	j.settle()
	x, y := tileOf(j, i)
	j.clickTile(x, y, inputframe.Left, 0)
	if ids := j.a.sel.PawnIDs(); len(ids) != 1 || ids[0] != selPawnIDs(j)[i] {
		j.t.Fatalf("a click on colonist %d selected %v", i, ids)
	}
}

// lcType focuses a text field with the mouse and types into it.
func lcType(j *journey, id, s string) {
	j.t.Helper()
	if !j.clickID(id) {
		j.t.Fatalf("field %s is disabled", id)
	}
	j.update(1)
	j.typeText(s)
	j.update(1)
}

// lcClick presses a widget that must be enabled.
func lcClick(j *journey, id string) {
	j.t.Helper()
	if !j.clickID(id) {
		j.t.Fatalf("%s is disabled", id)
	}
}

// lcCreateGroup types a name and presses New group in the open Assign
// window and returns the group the read model lists afterwards.
func lcCreateGroup(j *journey, name string) pawngroup.GroupView {
	j.t.Helper()
	before := len(j.world().PawnGroups.Groups)
	j.reset()
	lcType(j, windowspkg.AssignGroupNameID, name)
	lcClick(j, windowspkg.AssignGroupNewID)
	c, ok := j.lastCmd(command.EditPawnGroup)
	if !ok || c.Mode != command.GroupCreate {
		j.t.Fatalf("New group sent %+v (%v), want EditPawnGroup GroupCreate", c, ok)
	}
	j.update(2)
	gs := j.world().PawnGroups.Groups
	if len(gs) != before+1 {
		j.t.Fatalf("%d groups after New, want %d", len(gs), before+1)
	}
	return gs[len(gs)-1]
}

// lcOthers is ids without skip.
func lcOthers(ids []entity.EntityID, skip entity.EntityID) []entity.EntityID {
	var out []entity.EntityID
	for _, id := range ids {
		if id != skip {
			out = append(out, id)
		}
	}
	return out
}

// TestJourneyLargeColonyGroups (C1): two colonists picked on the map become
// a group; it is renamed, its members are selected again, the bulk pickers
// change every member, and Delete (after its confirm) removes it.
func TestJourneyLargeColonyGroups(t *testing.T) {
	t.Parallel()
	j, ids := lcColony(t, 3)
	pair := ids[:2]
	third := ids[2]
	x0, y0 := tileOf(j, 0)
	x1, y1 := tileOf(j, 1)
	j.clickTile(x0, y0, inputframe.Left, 0)
	j.settle()
	j.clickTile(x1, y1, inputframe.Left, input.ModShift)
	if got := j.a.sel.PawnIDs(); len(got) != 2 {
		t.Fatalf("Shift-click selected %v, want the pair", got)
	}

	lcOpenAssign(j)
	g := lcCreateGroup(j, "Crew")
	if g.Name != "Crew" || len(g.Members) != 2 {
		t.Fatalf("group %+v, want Crew with %v", g, pair)
	}
	for _, id := range pair {
		if !lcHas(g.Members, id) {
			t.Fatalf("group %+v lacks %d", g, id)
		}
	}

	// the group filter picks it; Rename gives it the typed name
	lcClick(j, windowspkg.AssignGroupSelID)
	j.reset()
	lcType(j, windowspkg.AssignGroupNameID, "Miners")
	lcClick(j, windowspkg.AssignGroupRenameID)
	if c, ok := j.lastCmd(command.EditPawnGroup); !ok || c.Mode != command.GroupRename || c.Name != "Miners" || c.Index != int(g.ID) {
		t.Fatalf("Rename sent %+v (%v)", c, ok)
	}
	j.update(2)
	if got := j.world().PawnGroups.Groups[0].Name; got != "Miners" {
		t.Fatalf("group is %q after Rename", got)
	}

	// Select members: one colonist is picked first, then the group's two
	j.key("Escape", 0)
	if j.a.uiModalTop() != "" {
		t.Fatalf("Escape left %q open", j.a.uiModalTop())
	}
	lcSelectOne(j, 2)
	lcOpenAssign(j)
	lcClick(j, windowspkg.AssignGroupSelectID)
	got := j.a.sel.PawnIDs()
	if len(got) != 2 || !lcHas(got, pair[0]) || !lcHas(got, pair[1]) || lcHas(got, third) {
		t.Fatalf("Select members selected %v, want %v", got, pair)
	}

	// Delete asks first, then removes the group; its colonists stay
	j.reset()
	lcClick(j, windowspkg.AssignGroupDeleteID)
	if n := len(j.cmdsOf(command.EditPawnGroup)); n != 0 {
		t.Fatalf("Delete sent %d commands before its confirm", n)
	}
	lcClick(j, "modal.assign.group.delete.confirm.ok")
	if c, ok := j.lastCmd(command.EditPawnGroup); !ok || c.Mode != command.GroupDelete || c.Index != int(g.ID) {
		t.Fatalf("Delete sent %+v (%v)", c, ok)
	}
	j.update(2)
	if gs := j.world().PawnGroups.Groups; len(gs) != 0 {
		t.Fatalf("groups after Delete: %+v", gs)
	}
	if len(j.g.Snapshot()) != 3 {
		t.Fatal("Delete removed a colonist")
	}
}

// lcOpenAssign opens the Assign window through its tab.
func lcOpenAssign(j *journey) {
	j.t.Helper()
	if j.a.uiModalTop() == windowspkg.AssignModalID {
		return
	}
	lcClick(j, "tab.assign")
	if j.a.uiModalTop() != windowspkg.AssignModalID {
		j.t.Fatalf("the Assign tab opened %q", j.a.uiModalTop())
	}
}

func lcHas(ids []entity.EntityID, id entity.EntityID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// lcPickRow clicks row i of the open bulk-pick dialog with the real mouse
// and checks the dialog closed.
func lcPickRow(j *journey, i int) {
	j.t.Helper()
	if top := j.a.uiModalTop(); top != "assign.bulk.pick" {
		j.t.Fatalf("the picker opened %q, want the bulk-pick dialog", top)
	}
	lcClick(j, "pick."+strconv.Itoa(i))
	j.update(1)
	if top := j.a.uiModalTop(); top == "assign.bulk.pick" {
		j.t.Fatal("the bulk-pick dialog stayed open after a row click")
	}
}

// lcBulkJourney is a three-colonist journey with the first two made a group
// and the group picked in the Assign window's filter.
func lcBulkJourney(t *testing.T) (j *journey, members []entity.EntityID, outsider entity.EntityID) {
	t.Helper()
	j, ids := lcColony(t, 3)
	x0, y0 := tileOf(j, 0)
	x1, y1 := tileOf(j, 1)
	j.clickTile(x0, y0, inputframe.Left, 0)
	j.settle()
	j.clickTile(x1, y1, inputframe.Left, input.ModShift)
	lcOpenAssign(j)
	lcCreateGroup(j, "Crew")
	lcClick(j, windowspkg.AssignGroupSelID)
	return j, ids[:2], ids[2]
}

// TestJourneyLargeColonyBulkArea (C1): the bulk Area picker puts every
// member of the picked group on the area and leaves the others alone.
func TestJourneyLargeColonyBulkArea(t *testing.T) {
	t.Parallel()
	j, members, outsider := lcBulkJourney(t)
	j.g.Enqueue(command.Command{Kind: command.CreateArea})
	j.g.ApplyPending()
	areas := j.g.Areas()
	if len(areas) == 0 {
		t.Fatal("no area was made")
	}
	ref := int(areas[0].ID)
	j.reset()
	lcClick(j, windowspkg.AssignBulkAreaID)
	j.update(1)
	lcClick(j, "areapick.row."+strconv.Itoa(ref))
	if c, ok := j.lastCmd(command.ApplyToPawns); !ok || c.Mode != command.ApplyArea || c.Count != ref {
		t.Fatalf("Area sent %+v (%v), want area %d", c, ok, ref)
	}
	j.update(2)
	for _, id := range members {
		if got := j.g.AreaOf(id); got != ref {
			t.Fatalf("pawn %d is restricted to %d, want %d", id, got, ref)
		}
	}
	if j.g.AreaOf(outsider) == ref {
		t.Fatal("the area reached the colonist outside the group")
	}
}

// TestJourneyLargeColonyBulkMenus (C1): the bulk Outfit, Food and Medical
// pickers open a menu; a click on a row changes every member and nobody
// else. The pickers are a kit dialog (assign.bulk.pick) whose rows are
// pick.<i>, so no table cell takes the click.
func TestJourneyLargeColonyBulkMenus(t *testing.T) {
	t.Parallel()
	j, members, outsider := lcBulkJourney(t)
	outsiderBefore := j.pawn(uint64(outsider))

	// Outfit
	cur := j.pawn(uint64(members[0])).Gear.ApparelPolicy
	var outfit uint32
	outfitRow := -1
	for i, p := range j.world().Gear.Policies {
		if p.ID != cur {
			outfit, outfitRow = p.ID, i
		}
	}
	if outfitRow < 0 {
		j.t.Fatal("no second apparel policy to pick")
	}
	j.reset()
	lcClick(j, windowspkg.AssignBulkOutfitID)
	lcPickRow(j, outfitRow)
	if n := len(j.cmdsOf(command.SetDrugPolicy)); n != 0 {
		j.t.Fatalf("the click on the Outfit dialog's row also pressed the drug cell under it (%d SetDrugPolicy)", n)
	}
	if c, ok := j.lastCmd(command.ApplyToPawns); !ok || c.Mode != command.ApplyOutfit || c.Count != int(outfit) {
		j.t.Fatalf("Outfit sent %+v (%v), want policy %d", c, ok, outfit)
	}
	j.update(2)
	for _, id := range members {
		if got := j.pawn(uint64(id)).Gear.ApparelPolicy; got != outfit {
			j.t.Fatalf("pawn %d wears policy %d, want %d", id, got, outfit)
		}
	}

	// Food
	var food string
	foodID, foodRow := -1, -1
	for i, p := range j.world().FoodPolicies {
		if p.Name != j.pawn(uint64(members[0])).FoodPolicy {
			food, foodID, foodRow = p.Name, p.ID, i
		}
	}
	if food == "" {
		j.t.Fatal("no second food policy to pick")
	}
	j.reset()
	lcClick(j, windowspkg.AssignBulkFoodID)
	lcPickRow(j, foodRow)
	if c, ok := j.lastCmd(command.ApplyToPawns); !ok || c.Mode != command.ApplyFood || c.Count != foodID {
		j.t.Fatalf("Food sent %+v (%v), want policy %d", c, ok, foodID)
	}
	j.update(2)
	for _, id := range members {
		if got := j.pawn(uint64(id)).FoodPolicy; got != food {
			j.t.Fatalf("pawn %d eats %q, want %q", id, got, food)
		}
	}

	// Medical
	care := medcare.Policy(j.pawn(uint64(members[0])).CareLevel)
	want := (care + 1) % medcare.NumPolicies
	j.reset()
	lcClick(j, windowspkg.AssignBulkMedicalID)
	lcPickRow(j, int(want))
	if c, ok := j.lastCmd(command.ApplyToPawns); !ok || c.Mode != command.ApplyMedical || c.Count != int(want) {
		j.t.Fatalf("Medical sent %+v (%v), want level %d", c, ok, want)
	}
	j.update(2)
	for _, id := range members {
		if got := medcare.Policy(j.pawn(uint64(id)).CareLevel); got != want {
			j.t.Fatalf("pawn %d care %v, want %v", id, got, want)
		}
	}

	// the colonist outside the group kept everything
	after := j.pawn(uint64(outsider))
	if after.Gear.ApparelPolicy != outsiderBefore.Gear.ApparelPolicy || after.FoodPolicy != outsiderBefore.FoodPolicy ||
		after.CareLevel != outsiderBefore.CareLevel {
		t.Fatalf("a bulk apply reached the colonist outside the group: %+v", after)
	}
}

// TestJourneyLargeColonyPresetsSchedule (C2): a colonist's work priorities
// are saved as a preset and applied to a group, and its schedule is copied
// to the group.
func TestJourneyLargeColonyPresetsSchedule(t *testing.T) {
	t.Parallel()
	j, ids := lcColony(t, 3)
	src := ids[0]
	lcSelectAll(j, 3)
	lcOpenAssign(j)
	g := lcCreateGroup(j, "Crew")
	if len(g.Members) != 3 {
		t.Fatalf("group %+v, want all three", g)
	}
	j.key("Escape", 0)

	// the source's priorities differ from the others' in one column
	lcSelectOne(j, 0)
	j.key("F1", 0)
	if !j.a.win.Open || j.a.win.Mode != "work" {
		t.Fatalf("F1 opened %q (open %v)", j.a.win.Mode, j.a.win.Open)
	}
	col := -1
	for c := range j.pawn(uint64(src)).Priorities {
		cell := workCell(uint64(src), c)
		if !multiHas(j, cell) {
			continue
		}
		lcClick(j, cell)
		if j.pawn(uint64(src)).Priorities[c] != j.pawn(uint64(ids[1])).Priorities[c] {
			col = c
			break
		}
	}
	if col < 0 {
		t.Fatal("no work cell changed the source's priority")
	}
	srcPrio := j.pawn(uint64(src)).Priorities

	// save the preset from the selected source
	j.reset()
	lcType(j, windowspkg.WorkPresetNameID, "Tank")
	lcClick(j, windowspkg.WorkPresetSaveID)
	if c, ok := j.lastCmd(command.EditWorkPreset); !ok || c.Mode != command.PresetSave || c.Pawn != uint64(src) || c.Name != "Tank" {
		t.Fatalf("Save sent %+v (%v)", c, ok)
	}
	j.update(2)
	ps := j.world().PawnGroups.Presets
	if len(ps) != 1 || ps[0].Name != "Tank" {
		t.Fatalf("presets %+v, want Tank", ps)
	}

	// pick the preset and the group, apply after the confirm
	before := map[entity.EntityID][]int{}
	for _, id := range ids[1:] {
		before[id] = append([]int(nil), j.pawn(uint64(id)).Priorities...)
	}
	lcClick(j, windowspkg.WorkPresetSelID)
	lcClick(j, windowspkg.WorkGroupSelID)
	j.reset()
	lcClick(j, windowspkg.WorkPresetApplyID)
	if n := len(j.cmdsOf(command.ApplyToPawns)); n != 0 {
		t.Fatalf("Apply sent %d commands before its confirm", n)
	}
	lcClick(j, "modal.work.preset.apply.confirm.ok")
	if c, ok := j.lastCmd(command.ApplyToPawns); !ok || c.Mode != command.ApplyWorkPreset || c.Index != int(g.ID) || c.Count != int(ps[0].ID) {
		t.Fatalf("Apply sent %+v (%v)", c, ok)
	}
	j.update(2)
	for _, id := range ids[1:] {
		got := j.pawn(uint64(id)).Priorities
		if got[col] != srcPrio[col] {
			t.Fatalf("pawn %d column %d is %d, want the source's %d", id, col, got[col], srcPrio[col])
		}
		for c := range got { // equal to the source, bar the types the colonist cannot do
			if got[c] != srcPrio[c] && got[c] != before[id][c] {
				t.Fatalf("pawn %d column %d is %d: neither the source's %d nor its own %d", id, c, got[c], srcPrio[c], before[id][c])
			}
		}
	}

	// Schedule: paint the source's hour, copy it to the group
	j.key("F2", 0)
	if !j.a.win.Open || j.a.win.Mode != "schedule" {
		t.Fatalf("F2 opened %q", j.a.win.Mode)
	}
	hour, brush := 6, schedule.Recreation
	if j.pawn(uint64(src)).Schedule[hour] == brush {
		brush = schedule.Sleep
	}
	lcClick(j, "sched.brush."+strconv.Itoa(int(brush)))
	lcClick(j, "sched.cell."+strconv.FormatUint(uint64(src), 10)+"."+strconv.Itoa(hour))
	j.update(2)
	if j.pawn(uint64(src)).Schedule[hour] != brush {
		t.Fatal("the source's hour was not painted")
	}
	for _, id := range ids[1:] {
		if j.pawn(uint64(id)).Schedule[hour] == brush {
			t.Fatalf("pawn %d already has the painted hour", id)
		}
	}
	j.reset()
	lcClick(j, windowspkg.ScheduleCopyID)
	if n := len(j.cmdsOf(command.ApplyToPawns)); n != 0 {
		t.Fatalf("Copy sent %d commands before its confirm", n)
	}
	lcClick(j, "modal.sched.group.copy.confirm.ok")
	if c, ok := j.lastCmd(command.ApplyToPawns); !ok || c.Mode != command.ApplySchedule || c.Pawn != uint64(src) || c.Index != int(g.ID) {
		t.Fatalf("Copy sent %+v (%v)", c, ok)
	}
	j.update(2)
	want := j.pawn(uint64(src)).Schedule
	for _, id := range lcOthers(ids, src) {
		if got := j.pawn(uint64(id)).Schedule; len(got) != len(want) || !equalSchedules(got, want) {
			t.Fatalf("pawn %d schedule %v, want the source's %v", id, got, want)
		}
	}
}

func equalSchedules(a, b []schedule.Activity) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestJourneyLargeColonySearch (C3): typing in the Work search leaves only
// the matching rows' widgets; the same on the Animals lists.
func TestJourneyLargeColonySearch(t *testing.T) {
	t.Parallel()
	j, ids := lcColony(t, 3)
	names := map[entity.EntityID]string{}
	for _, id := range ids {
		names[id] = j.pawn(uint64(id)).Name
	}
	pick := ids[1]
	query := strings.ToLower(names[pick])
	for _, id := range ids {
		if id != pick && strings.Contains(strings.ToLower(names[id]), query) {
			t.Fatalf("names %v overlap, the query cannot single one out", names)
		}
	}
	j.key("F1", 0)
	if !j.a.win.Open || j.a.win.Mode != "work" {
		t.Fatalf("F1 opened %q", j.a.win.Mode)
	}
	cell := func(id entity.EntityID) string { return workCell(uint64(id), 1) }
	for _, id := range ids {
		if !multiHas(j, cell(id)) {
			t.Fatalf("with no search the Work window lacks %d's row", id)
		}
	}
	lcType(j, windowspkg.WorkSearchID, query)
	for _, id := range ids {
		if got := multiHas(j, cell(id)); got != (id == pick) {
			t.Fatalf("search %q: row of %d (%q) declared %v", query, id, names[id], got)
		}
	}
	lcClick(j, windowspkg.WorkSearchID+".clear")
	for _, id := range ids {
		if !multiHas(j, cell(id)) {
			t.Fatalf("Clear left %d's row hidden", id)
		}
	}
	if n := len(j.cmds); n != 0 {
		t.Fatalf("a search sent %d commands", n)
	}

	// Animals: the Wild list, then the Colony list
	if _, err := j.g.SpawnAnimal("deer", 14, 6); err != nil {
		t.Fatal(err)
	}
	if _, err := j.g.SpawnAnimal("iguana", 14, 14); err != nil {
		t.Fatal(err)
	}
	j.key("F5", 0)
	if !j.a.win.Open || j.a.win.Mode != "animals" || !j.a.win.Wild {
		t.Fatalf("F5 opened %q wild %v", j.a.win.Mode, j.a.win.Wild)
	}
	if !multiHas(j, "animals.wild.tame.deer") || !multiHas(j, "animals.wild.tame.iguana") {
		t.Fatal("the Wild list lacks a species before any search")
	}
	lcType(j, "animals.search", "deer")
	if !multiHas(j, "animals.wild.tame.deer") || multiHas(j, "animals.wild.tame.iguana") {
		t.Fatal("searching deer did not leave only the deer row")
	}

	husky, err := j.g.SpawnAnimal("husky", 12, 6)
	if err != nil {
		t.Fatal(err)
	}
	dust, err := j.g.SpawnAnimal("dustbuck", 12, 8)
	if err != nil {
		t.Fatal(err)
	}
	j.g.TameAnimal(husky, "Clover")
	j.g.TameAnimal(dust, "Bran")
	for range "deer" { // the search text is shared by both lists
		j.key("Backspace", 0)
	}
	if !multiHas(j, "animals.wild.tame.iguana") {
		t.Fatal("clearing the search did not bring the iguana row back")
	}
	lcClick(j, "animals.view.colony")
	if !j.a.win.Open || j.a.win.Mode != "animals" || j.a.win.Wild {
		t.Fatalf("F4 opened %q wild %v", j.a.win.Mode, j.a.win.Wild)
	}
	rel := func(id entity.EntityID) string { return "animals.release." + strconv.FormatUint(uint64(id), 10) }
	lcType(j, "animals.search", "clov")
	if !multiHas(j, rel(husky)) || multiHas(j, rel(dust)) {
		t.Fatal("searching clov did not leave only Clover")
	}
	if n := len(j.cmdsOf(command.Undesignate)) + len(j.cmdsOf(command.DesignateTame)); n != 0 {
		t.Fatalf("an animal search sent %d commands", n)
	}
}
