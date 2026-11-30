// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"strings"

	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/lang"
	"rimworld-go/internal/adapters/inbound/ebiten/ports"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/domain/pawn/medcare"
	"rimworld-go/internal/domain/sim/command"
)

// The Assign window's toolbar (#22): search and group filter, group
// management, and the bulk outfit, food, medical and area pickers. Every
// button leaves as one typed EditPawnGroup or ApplyToPawns command; the
// window only reads the groups back from World().PawnGroups.
const (
	assignBarRows = 4 // search row, group row, bulk row, area report

	AssignSearchID       = "assign.search"
	AssignGroupSelID     = "assign.group.sel"
	AssignGroupNameID    = "assign.group.name"
	AssignGroupNewID     = "assign.group.new"
	AssignGroupRenameID  = "assign.group.rename"
	AssignGroupDeleteID  = "assign.group.delete"
	AssignGroupSetID     = "assign.group.set"
	AssignGroupSelectID  = "assign.group.select"
	AssignBulkOutfitID   = "assign.bulk.outfit"
	AssignBulkFoodID     = "assign.bulk.food"
	AssignBulkMedicalID  = "assign.bulk.medical"
	AssignBulkAreaID     = "assign.bulk.area"
	assignDeleteDialogID = "assign.group.delete.confirm"
	assignPickDialogID   = "assign.bulk.pick"
	assignPickListID     = "pick" // its rows are pick.<i>
	assignPickMargin     = 60     // the dialog stays this far inside the screen's height

	assignBarGap = 6
)

// barRow is toolbar row i of bar.
func barRow(bar gfx.Rect, i int) gfx.Rect {
	return gfx.Rect{X: bar.X, Y: bar.Y + float32(i)*AssignRowH, W: bar.W, H: AssignRowH - 4}
}

// barCell is the i-th of n equal cells of row r.
func barCell(r gfx.Rect, i, n int) gfx.Rect {
	w := (r.W - float32(n-1)*assignBarGap) / float32(n)
	return gfx.Rect{X: r.X + float32(i)*(w+assignBarGap), Y: r.Y, W: w, H: r.H}
}

// toolbar declares the four rows above the header for the shown of total
// colonists.
func (w Assign) toolbar(bar gfx.Rect, shown, total int) {
	r := barRow(bar, 0)
	w.searchBar(mgmtAssign, AssignSearchID, gfx.Rect{X: r.X, Y: r.Y, W: 380, H: r.H}, shown, total)
	w.groupSelect(AssignGroupSelID, gfx.Rect{X: r.X + 388, Y: r.Y, W: 220, H: r.H})
	nr := gfx.Rect{X: r.X + 616, Y: r.Y, W: r.W - 616, H: r.H}
	w.kit().TextField(AssignGroupNameID, nr, &w.mgmt.name, uikit.TextFieldSpec{MaxLen: command.MaxGroupNameRunes, Placeholder: w.sh.T("Group name"),
		Tip: w.sh.T("Group name\nThe name a new group gets, or the one Rename gives the selected group.")})
	w.groupButtons(barRow(bar, 1))
	w.bulkRow(barRow(bar, 2))
	if s := w.areaReport(); s != "" {
		br := barRow(bar, 3)
		w.kit().Label(br.X, float32(gfx.CenterTop(float64(br.Y), float64(br.H), gfx.Body)), s, uikit.DimText())
	}
}

// areaReport is the line after a group's area apply that skipped members
// ("" when nobody was skipped).
func (w Assign) areaReport() string {
	la := w.sh.World().PawnGroups.LastArea
	if la.Skipped <= 0 {
		return ""
	}
	return lang.Tf(w.sh, "Area set for %d; %d skipped (on another map)", la.Applied, la.Skipped)
}

// btn declares a button that is disabled, with reason, when reason is set.
func (w Assign) btn(id string, r gfx.Rect, label, tip, reason string) bool {
	o := uikit.BtnOpts{Tip: tip}
	if reason != "" {
		o.Disabled, o.Reason = true, reason
	}
	return w.kit().Button(id, r, label, o)
}

// groupName is name normalised, or why it cannot name a group: invalid, or
// the name of a group other than self.
func (w Assign) groupName(gs []pawngroup.GroupView, raw string, self uint32) (name, reason string) {
	n, ok := command.NormalGroupName(raw)
	if !ok {
		return "", w.sh.T("Type a group name of 1 to 24 characters.")
	}
	for _, g := range gs {
		if g.ID != self && strings.EqualFold(g.Name, n) {
			return "", w.sh.T("A group with that name already exists.")
		}
	}
	return n, ""
}

// groupButtons is the group row: New, Rename, Delete, Set members, Select
// members.
func (w Assign) groupButtons(r gfx.Rect) {
	st := w.mgmt
	gs := w.sh.World().PawnGroups.Groups
	cur, has := w.groupFilter()
	noGroup := ""
	if !has {
		noGroup = w.sh.T("Pick a group in the filter first.")
	}
	sel := w.selection()

	name, why := w.groupName(gs, st.name, 0)
	if why == "" && len(gs) >= pawngroup.MaxGroups {
		why = w.sh.T("There are already as many groups as there can be.")
	}
	if w.btn(AssignGroupNewID, barCell(r, 0, 5), w.sh.T("New group"),
		w.sh.T("New group\nMake a group named as typed, holding the colonists selected on the map."), why) {
		w.sh.Enqueue(command.Command{Kind: command.EditPawnGroup, Mode: command.GroupCreate, Name: command.GroupPayload(name, st.packed(sel))})
		st.name = ""
	}

	rn, rwhy := w.groupName(gs, st.name, cur.ID)
	if noGroup != "" {
		rwhy = noGroup
	}
	if w.btn(AssignGroupRenameID, barCell(r, 1, 5), w.sh.T("Rename"),
		w.sh.T("Rename\nGive the picked group the typed name."), rwhy) {
		w.sh.Enqueue(command.Command{Kind: command.EditPawnGroup, Mode: command.GroupRename, Index: int(cur.ID), Name: rn})
	}

	if w.btn(AssignGroupDeleteID, barCell(r, 2, 5), w.sh.T("Delete"),
		w.sh.T("Delete\nRemove the picked group. Its colonists stay."), noGroup) {
		id := cur.ID
		w.kit().Confirm(assignDeleteDialogID, w.sh.T("Delete group"), lang.Tf(w.sh, "Delete the group %s? Its colonists stay.", cur.Name), w.sh.T("Delete"), true, func() {
			w.sh.Enqueue(command.Command{Kind: command.EditPawnGroup, Mode: command.GroupDelete, Index: int(id)})
		})
	}

	swhy := noGroup
	if swhy == "" && len(sel) == 0 {
		swhy = w.sh.T("Select colonists on the map first.")
	}
	if w.btn(AssignGroupSetID, barCell(r, 3, 5), w.sh.T("Set members"),
		w.sh.T("Set members\nMake the colonists selected on the map the picked group's members."), swhy) {
		w.sh.Enqueue(command.Command{Kind: command.EditPawnGroup, Mode: command.GroupSetMembers, Index: int(cur.ID), Name: command.PackIDs(st.packed(sel))})
	}

	qwhy := noGroup
	if qwhy == "" && len(cur.Members) == 0 {
		qwhy = w.sh.T("This group has no members.")
	}
	if w.btn(AssignGroupSelectID, barCell(r, 4, 5), w.sh.T("Select members"),
		w.sh.T("Select members\nSelect the picked group's colonists on the map."), qwhy) {
		w.sh.Do(ports.ClearSelection{})
		for i, id := range cur.Members {
			if i == 0 {
				w.sh.Do(ports.SelectPawn{ID: id})
			} else {
				w.sh.Do(ports.TogglePawnInSet{ID: id})
			}
		}
	}
}

// bulkCmd is the ApplyToPawns of mode and count for the picked group, or,
// with no group picked, for the colonists selected on the map.
func (w Assign) bulkCmd(mode uint8, count int) command.Command {
	c := command.Command{Kind: command.ApplyToPawns, Mode: mode, Count: count}
	if g, ok := w.groupFilter(); ok {
		c.Index = int(g.ID)
	} else {
		c.Name = command.PackIDs(w.mgmt.packed(w.selection()))
	}
	return c
}

// pickMenu opens the options as a kit dialog of full-width rows: a click on
// a row sends its command and closes it. (The order menu cannot be used
// here: the Assign window is not a kit modal, so the table under the menu
// would take the click.) The y argument is unused: the dialog is centred.
func (w Assign) pickMenu(_ float32, opts []game.OrderOption) {
	_, sh := w.sh.Size()
	h := min(float32(uikit.ModalTitleH+2*uikit.ModalPad)+float32(len(opts))*uikit.ListRowH, float32(sh)-assignPickMargin)
	sel := -1
	w.kit().Push(uikit.Modal{ID: assignPickDialogID, Title: w.sh.T("Pick one"), W: 320, H: h, Draw: func(body gfx.Rect) {
		if sel >= 0 { // a row was picked (a click, or Enter on the focused list)
			w.sh.Enqueue(opts[sel].Cmd)
			w.kit().CloseTop()
			return
		}
		w.kit().List(assignPickListID, body, len(opts), &sel, uikit.ListSpec{Label: func(i int) string { return opts[i].Label }})
	}})
}

// bulkRow is the bulk row: the target and the Outfit, Food, Medical and
// Area pickers.
func (w Assign) bulkRow(r gfx.Rect) {
	cur, has := w.groupFilter()
	var n int
	var target, empty string
	if has {
		n = len(cur.Members)
		target = lang.Tf(w.sh, "to %s (%d)", cur.Name, n)
		empty = w.sh.T("This group has no members.")
	} else {
		n = len(w.selection())
		target = lang.Tf(w.sh, "to %d selected", n)
		empty = w.sh.T("Select colonists on the map, or pick a group in the filter.")
	}
	if n > 0 {
		empty = ""
	}
	tr := barCell(r, 0, 5)
	w.kit().Label(tr.X, float32(gfx.CenterTop(float64(tr.Y), float64(tr.H), gfx.Body)), gfx.Ellipsize(target, gfx.Body, float64(tr.W)), uikit.DimText())

	policies := w.sh.World().Gear.Policies
	why := empty
	if why == "" && len(policies) == 0 {
		why = w.sh.T("There are no apparel policies.")
	}
	if br := barCell(r, 1, 5); w.btn(AssignBulkOutfitID, br, w.sh.T("Outfit"), w.sh.T("Outfit\nGive every colonist of the target an apparel policy."), why) {
		opts := make([]game.OrderOption, 0, len(policies))
		for _, p := range policies {
			opts = append(opts, game.OrderOption{Label: p.Name, Cmd: w.bulkCmd(command.ApplyOutfit, int(p.ID))})
		}
		w.pickMenu(br.Y, opts)
	}

	foods := w.sh.World().FoodPolicies
	why = empty
	if why == "" && len(foods) == 0 {
		why = w.sh.T("There are no food policies.")
	}
	if br := barCell(r, 2, 5); w.btn(AssignBulkFoodID, br, w.sh.T("Food"), w.sh.T("Food\nGive every colonist of the target a food policy."), why) {
		opts := make([]game.OrderOption, 0, len(foods))
		for _, p := range foods {
			opts = append(opts, game.OrderOption{Label: p.Name, Cmd: w.bulkCmd(command.ApplyFood, p.ID)})
		}
		w.pickMenu(br.Y, opts)
	}

	if br := barCell(r, 3, 5); w.btn(AssignBulkMedicalID, br, w.sh.T("Medical"), w.sh.T("Medical\nGive every colonist of the target a medical care level."), empty) {
		opts := make([]game.OrderOption, 0, medcare.NumPolicies)
		for p := medcare.Policy(0); p < medcare.NumPolicies; p++ {
			opts = append(opts, game.OrderOption{Label: p.Label(), Cmd: w.bulkCmd(command.ApplyMedical, int(p))})
		}
		w.pickMenu(br.Y, opts)
	}

	ar := barCell(r, 4, 5)
	if empty != "" {
		w.btn(AssignBulkAreaID, ar, w.sh.T("Area"), "", empty)
		return
	}
	st := w.mgmt
	w.sh.AreaDropdown(AssignBulkAreaID, ar, st.area, func(ref int) {
		st.area = ref
		w.sh.Enqueue(w.bulkCmd(command.ApplyArea, ref))
	})
}
