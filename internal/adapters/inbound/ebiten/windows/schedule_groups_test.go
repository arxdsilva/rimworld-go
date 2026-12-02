// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

func scheduleWindow(t *testing.T, names ...string) (*fakeShell, *Set) {
	t.Helper()
	sh, w := newFake()
	sh.env.Game = fakeReader{}
	for i, n := range names {
		st := "alive"
		if n == "Dead" {
			st = "dead"
		}
		sh.pawns = append(sh.pawns, game.PawnView{ID: entity.EntityID(i + 1), Name: n, Status: st})
	}
	sh.world.PawnGroups = pawngroup.View{Groups: []pawngroup.GroupView{{ID: 1, Name: "Haulers", Members: []entity.EntityID{1, 2}, Stored: 2}}}
	w.Show("schedule")
	sh.intents = nil
	workFrame(sh, w)
	return sh, w
}

// C3: Rows keeps row 0 first and filters the colonists; the dead never show.
func TestScheduleRowsFilter(t *testing.T) {
	t.Parallel()
	sh, w := scheduleWindow(t, "Ada", "bobby", "Cleo", "Dead")
	rows := func() []uint64 { return w.Schedule().Rows() }
	if got := rows(); len(got) != 4 || got[0] != 0 {
		t.Fatalf("no filter: %v", got)
	}
	w.mgmt.q[mgmtSchedule].text = "BO"
	if got := rows(); len(got) != 2 || got[0] != 0 || got[1] != 2 {
		t.Fatalf("search: %v", got)
	}
	workFrame(sh, w)
	if got := w.mgmt.cnt[mgmtSchedule].text; got != "1 of 3 shown" {
		t.Fatalf("count %q", got)
	}
	w.mgmt.q[mgmtSchedule].text = "zzz"
	if got := rows(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("no match keeps Everyone: %v", got)
	}
	w.mgmt.q[mgmtSchedule].text = ""
	w.mgmt.group = 1
	if got := rows(); len(got) != 3 || got[1] != 1 || got[2] != 2 {
		t.Fatalf("group: %v", got)
	}
	// the window keeps its size while a filter is on, and the area column of
	// the Architect follows Rows through the grown SchedTop
	w.mgmt.group = 0
	_, h0 := w.Schedule().want()
	w.mgmt.group = 1
	if _, h1 := w.Schedule().want(); h0 != h1 {
		t.Fatalf("height %v then %v", h0, h1)
	}
	if SchedTop < 70+schedBarH {
		t.Fatalf("SchedTop %d leaves no room for the toolbar", SchedTop)
	}
}

// C3: Copy to group sends ApplySchedule after the confirm, and says why not
// when it cannot.
func TestScheduleCopyToGroup(t *testing.T) {
	t.Parallel()
	sh, w := scheduleWindow(t, "Ada", "Bob", "Cleo")
	if !disabledReason(t, sh, w, ScheduleCopyID) {
		t.Fatal("no group: disabled")
	}
	w.mgmt.group = 1
	if !disabledReason(t, sh, w, ScheduleCopyID) {
		t.Fatal("nobody selected: disabled")
	}
	sh.sel = 3 // outside the group: still a valid source
	if disabledReason(t, sh, w, ScheduleCopyID) {
		t.Fatal("a colonist the group filter hides is still a source")
	}
	sh.sel = 99 // absent
	if !disabledReason(t, sh, w, ScheduleCopyID) {
		t.Fatal("an absent colonist: disabled")
	}
	sh.sel = 1
	workPress(t, sh, w, ScheduleCopyID)
	if len(sh.cmds) != 0 || !sh.kit.ModalOpen() {
		t.Fatalf("Copy asks first: %+v", sh.cmds)
	}
	sh.kit.Modals[len(sh.kit.Modals)-1].Buttons[0].OnClick()
	want := command.Command{Kind: command.ApplyToPawns, Mode: command.ApplySchedule, Pawn: 1, Index: 1}
	if len(sh.cmds) != 1 || sh.cmds[0] != want {
		t.Fatalf("Copy: %+v, want %+v", sh.cmds, want)
	}
	sh.kit.Modals = nil
	sh.world.PawnGroups.Groups[0].Members = nil
	if !disabledReason(t, sh, w, ScheduleCopyID) {
		t.Fatal("an empty group: disabled")
	}
}
