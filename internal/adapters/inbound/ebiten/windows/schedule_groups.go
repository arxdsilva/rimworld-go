// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/hudlayout"
	"rimworld-go/internal/adapters/inbound/ebiten/lang"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// The Schedule window's toolbar (#22): search, the group filter and the copy
// of the selected colonist's schedule to a group. It sits between the brush
// row and the hour grid; SchedTop already counts it.
const (
	ScheduleSearchID   = "sched.search"
	ScheduleGroupSelID = "sched.group.sel"
	ScheduleCopyID     = "sched.group.copy"
	scheduleCopyDialog = "sched.group.copy.confirm"
	schedBarH          = 36
	schedBarY          = 48 // below the brush row
	schedBarRowH       = 26
	schedSearchW       = 380
	schedGroupW        = 220
	schedCopyW         = 220
	schedBarGap        = 8
)

// declareToolbar declares the toolbar once per Update while the Schedule
// window is open.
func (w Schedule) declareToolbar() {
	if !w.live() || !w.Open || w.Mode != "schedule" {
		return
	}
	r := w.Rect()
	if r.W <= 0 {
		return
	}
	defer leaveTabOrder(w.kit(), len(w.kit().Cur))
	x, y := r.X+hudlayout.WindowPad, r.Y+schedBarY
	rows := w.Rows()
	w.searchBar(mgmtSchedule, ScheduleSearchID, gfx.Rect{X: x, Y: y, W: schedSearchW, H: schedBarRowH}, len(rows)-1, w.living())
	x += schedSearchW + schedBarGap
	w.groupSelect(ScheduleGroupSelID, gfx.Rect{X: x, Y: y, W: schedGroupW, H: schedBarRowH})
	x += schedGroupW + schedBarGap

	g, has := w.groupFilter()
	pawn, picked := w.pickedLiving()
	why := ""
	switch {
	case !has:
		why = w.sh.T("Pick a group in the filter first.")
	case len(g.Members) == 0:
		why = w.sh.T("This group has no members.")
	case !picked:
		why = w.sh.T("Select a colonist on the map whose schedule to copy.")
	}
	o := uikit.BtnOpts{Tip: w.sh.T("Copy schedule\nGive every member of the picked group the selected colonist's schedule."), Disabled: why != "", Reason: why}
	if w.kit().Button(ScheduleCopyID, gfx.Rect{X: x, Y: y, W: schedCopyW, H: schedBarRowH}, w.sh.T("Copy to group"), o) {
		gid := g.ID
		w.kit().Confirm(scheduleCopyDialog, w.sh.T("Copy schedule"), lang.Tf(w.sh, "Give every member of %s the selected colonist's schedule?", g.Name), w.sh.T("Copy"), false, func() {
			w.sh.Enqueue(command.Command{Kind: command.ApplyToPawns, Mode: command.ApplySchedule, Pawn: uint64(pawn), Index: int(gid)})
		})
	}
}

// pickedLiving is the living colonist selected on the map, whether or not
// the search and the group filter list it.
func (w Schedule) pickedLiving() (entity.EntityID, bool) {
	id, ok := w.sh.Selected()
	if !ok {
		return 0, false
	}
	for _, p := range w.sh.Pawns() {
		if p.ID == id && p.Status != "dead" {
			return id, true
		}
	}
	return 0, false
}
