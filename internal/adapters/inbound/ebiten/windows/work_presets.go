// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"strings"

	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/hudlayout"
	"rimworld-go/internal/adapters/inbound/ebiten/lang"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// The Work window's toolbar (#22): search and group filter beside the mode
// button, and a row of work presets under it. Every button leaves as one
// typed EditWorkPreset or ApplyToPawns command; the presets are read back
// from World().PawnGroups.
const (
	WorkSearchID       = "work.search"
	WorkGroupSelID     = "work.group.sel"
	WorkPresetSelID    = "work.preset.sel"
	WorkPresetNameID   = "work.preset.name"
	WorkPresetSaveID   = "work.preset.save"
	WorkPresetOverID   = "work.preset.over"
	WorkPresetRenameID = "work.preset.rename"
	WorkPresetDeleteID = "work.preset.delete"
	WorkPresetApplyID  = "work.preset.apply"
	workDeleteDialogID = "work.preset.delete.confirm"
	workApplyDialogID  = "work.preset.apply.confirm"

	workBarH   = 30 // the preset row added under the mode button row
	workBarRow = 25
	workBarGap = 6
)

// workPresetBtn is one button of the preset row: width, label, tip.
type workPresetBtn struct {
	id, label, tip string
	w              float32
}

// presetByID is the preset with that id.
func presetByID(ps []pawngroup.PresetView, id uint32) (pawngroup.PresetView, bool) {
	for _, p := range ps {
		if p.ID == id {
			return p, true
		}
	}
	return pawngroup.PresetView{}, false
}

// nextPresetID is the preset after cur in ps (id order); the one after the
// last (or an unknown one) is none (0), which comes before the first.
func nextPresetID(ps []pawngroup.PresetView, cur uint32) uint32 {
	if cur == 0 {
		return ps[0].ID
	}
	for i, p := range ps {
		if p.ID == cur {
			if i+1 < len(ps) {
				return ps[i+1].ID
			}
			return 0
		}
	}
	return 0
}

// presetName is raw normalised, or why it cannot name a preset: invalid, or
// the name of a preset other than self.
func presetName(tr lang.Tr, ps []pawngroup.PresetView, raw string, self uint32) (name, reason string) {
	n, ok := command.NormalGroupName(raw)
	if !ok {
		return "", tr.T("Type a preset name of 1 to 24 characters.")
	}
	for _, p := range ps {
		if p.ID != self && strings.EqualFold(p.Name, n) {
			return "", tr.T("A preset with that name already exists.")
		}
	}
	return n, ""
}

// pickedPawn is the colonist selected on the map when the Work rows show it.
func (w Work) pickedPawn() (entity.EntityID, bool) {
	id, ok := w.sh.Selected()
	if !ok {
		return 0, false
	}
	for _, p := range w.rows() {
		if p.ID == id && p.Status != "dead" {
			return id, true
		}
	}
	return 0, false
}

// hiddenSelected reports a living colonist selected on the map whom the
// search or group filter hides from the rows.
func (w Work) hiddenSelected() bool {
	id, ok := w.sh.Selected()
	if !ok {
		return false
	}
	for _, p := range w.sh.Pawns() {
		if p.ID == id && p.Status != "dead" {
			return true
		}
	}
	return false
}

// declareToolbar declares the search, the group filter and the preset row.
func (w Work) declareToolbar() {
	if !w.live() || !w.Open || (w.Mode != "work" && w.Mode != "") {
		return
	}
	r := w.Rect()
	if r.W <= 0 {
		return
	}
	defer leaveTabOrder(w.kit(), len(w.kit().Cur))
	x0 := r.X + hudlayout.WorkPadL
	y := r.Y + 31
	rows, total := w.rows(), len(w.sh.Pawns())
	w.searchBar(mgmtWork, WorkSearchID, gfx.Rect{X: x0 + 188, Y: y, W: 380, H: workBarRow}, len(rows), total)
	w.groupSelect(WorkGroupSelID, gfx.Rect{X: x0 + 188 + 388, Y: y, W: 220, H: workBarRow})
	w.presetRow(gfx.Rect{X: x0, Y: y + workBarH, W: r.W - 2*hudlayout.WorkPadL, H: workBarRow})
}

// leaveTabOrder takes the widgets declared since k.Cur had from entries out
// of the Tab order. The kit's Tab sees the last frame's widgets, so a
// toolbar that was up when its window closed would swallow the next Tab
// (the Architect's key); a click still focuses a field.
func leaveTabOrder(k *uikit.Kit, from int) {
	for i := from; i < len(k.Cur); i++ {
		k.Cur[i].Focusable = false
	}
}

// btn declares a button that is disabled, with reason, when reason is set.
func (w Work) btn(b workPresetBtn, x, y float32, reason string) bool {
	o := uikit.BtnOpts{Tip: b.tip}
	if reason != "" {
		o.Disabled, o.Reason = true, reason
	}
	return w.kit().Button(b.id, gfx.Rect{X: x, Y: y, W: b.w, H: workBarRow}, b.label, o)
}

// presetRow is the preset row: the picker, the name field and the buttons.
func (w Work) presetRow(r gfx.Rect) {
	st := &w.workView
	ps := w.sh.World().PawnGroups.Presets
	cur, has := presetByID(ps, st.preset)
	if !has {
		st.preset = 0
	}
	label := w.sh.T("No preset")
	if has {
		label = cur.Name
	}
	pick := uikit.BtnOpts{Selected: has, Tip: w.sh.T("Work preset\nA saved set of work priorities. A click picks the next preset.")}
	if len(ps) == 0 {
		pick.Disabled, pick.Reason = true, w.sh.T("There are no presets yet. Save one from a selected colonist.")
	}
	pr := gfx.Rect{X: r.X, Y: r.Y, W: 200, H: r.H}
	if w.kit().Button(WorkPresetSelID, pr, gfx.Ellipsize(label, gfx.Body, float64(pr.W)-12), pick) && len(ps) > 0 {
		st.preset = nextPresetID(ps, st.preset)
	}
	x := pr.Right() + workBarGap
	nr := gfx.Rect{X: x, Y: r.Y, W: 160, H: r.H}
	w.kit().TextField(WorkPresetNameID, nr, &st.pname, uikit.TextFieldSpec{MaxLen: command.MaxGroupNameRunes, Placeholder: w.sh.T("Preset name"),
		Tip: w.sh.T("Preset name\nThe name Save gives a new preset, or the one Rename gives the picked preset.")})
	x = nr.Right() + workBarGap

	pawn, hasPawn := w.pickedPawn()
	noPawn := ""
	if !hasPawn {
		noPawn = w.sh.T("Select a colonist on the map whose priorities to save.")
		if w.hiddenSelected() {
			noPawn = w.sh.T("Clear the group filter or select a visible colonist whose priorities to save.")
		}
	}
	noPreset := ""
	if !has {
		noPreset = w.sh.T("Pick a preset first.")
	}

	name, why := presetName(w.sh, ps, st.pname, 0)
	if why == "" && len(ps) >= pawngroup.MaxPresets {
		why = w.sh.T("There are already as many presets as there can be.")
	}
	if why == "" && noPawn != "" {
		why = noPawn
	}
	b := workPresetBtn{WorkPresetSaveID, w.sh.T("Save"), w.sh.T("Save\nSave the selected colonist's priorities as a new preset with the typed name."), 70}
	if w.btn(b, x, r.Y, why) {
		w.sh.Enqueue(command.Command{Kind: command.EditWorkPreset, Mode: command.PresetSave, Pawn: uint64(pawn), Name: name})
		st.pname = ""
	}
	x += b.w + workBarGap

	why = noPreset
	if why == "" {
		why = noPawn
	}
	b = workPresetBtn{WorkPresetOverID, w.sh.T("Overwrite"), w.sh.T("Overwrite\nReplace the picked preset with the selected colonist's priorities."), 90}
	if w.btn(b, x, r.Y, why) {
		w.sh.Enqueue(command.Command{Kind: command.EditWorkPreset, Mode: command.PresetSave, Pawn: uint64(pawn), Index: int(cur.ID)})
	}
	x += b.w + workBarGap

	rn, rwhy := presetName(w.sh, ps, st.pname, cur.ID)
	if noPreset != "" {
		rwhy = noPreset
	}
	b = workPresetBtn{WorkPresetRenameID, w.sh.T("Rename"), w.sh.T("Rename\nGive the picked preset the typed name."), 74}
	if w.btn(b, x, r.Y, rwhy) {
		w.sh.Enqueue(command.Command{Kind: command.EditWorkPreset, Mode: command.PresetRename, Index: int(cur.ID), Name: rn})
	}
	x += b.w + workBarGap

	b = workPresetBtn{WorkPresetDeleteID, w.sh.T("Delete"), w.sh.T("Delete\nRemove the picked preset. Colonists keep their priorities."), 70}
	if w.btn(b, x, r.Y, noPreset) {
		id := cur.ID
		w.kit().Confirm(workDeleteDialogID, w.sh.T("Delete preset"), lang.Tf(w.sh, "Delete the preset %s?", cur.Name), w.sh.T("Delete"), true, func() {
			w.sh.Enqueue(command.Command{Kind: command.EditWorkPreset, Mode: command.PresetDelete, Index: int(id)})
		})
	}
	x += b.w + workBarGap

	g, hasGroup := w.groupFilter()
	awhy := noPreset
	if awhy == "" && !hasGroup {
		awhy = w.sh.T("Pick a group in the filter first.")
	}
	if awhy == "" && len(g.Members) == 0 {
		awhy = w.sh.T("This group has no members.")
	}
	b = workPresetBtn{WorkPresetApplyID, w.sh.T("Apply to group"), w.sh.T("Apply to group\nGive every member of the picked group the picked preset's priorities."), 130}
	if w.btn(b, x, r.Y, awhy) {
		gid, pid := g.ID, cur.ID
		w.kit().Confirm(workApplyDialogID, w.sh.T("Apply preset"), lang.Tf(w.sh, "Give the group %s the preset %s?", g.Name, cur.Name), w.sh.T("Apply"), false, func() {
			w.sh.Enqueue(command.Command{Kind: command.ApplyToPawns, Mode: command.ApplyWorkPreset, Index: int(gid), Count: int(pid)})
		})
	}
}
