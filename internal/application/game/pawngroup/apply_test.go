// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"reflect"
	"testing"

	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/pawn/medcare"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/command"
)

func pawnsOf(cs []command.Command) []uint64 {
	var out []uint64
	for _, c := range cs {
		if len(out) == 0 || out[len(out)-1] != c.Pawn {
			out = append(out, c.Pawn)
		}
	}
	return out
}

func checkInherited(t *testing.T, cs []command.Command) {
	t.Helper()
	for i, c := range cs {
		if c.Map != 7 || !c.MapSet || c.Tick != 99 {
			t.Fatalf("cmd %d did not inherit Map/MapSet/Tick: %+v", i, c)
		}
		switch c.Kind {
		case command.EditPawnGroup, command.EditWorkPreset, command.ApplyToPawns:
			t.Fatalf("cmd %d is a group kind: %v", i, c.Kind)
		}
	}
}

// An activity or care level that does not fit a command's uint8 is refused.
func TestApplyRefusesOutOfRange(t *testing.T) {
	col := newColony()
	h := col.host()
	var b Book
	create(&b, h, "G", 1, 2)
	sched := command.Command{Kind: command.ApplyToPawns, Mode: command.ApplySchedule, Index: 1, Pawn: 1}
	if len(b.Apply(sched, h)) != 24 {
		t.Fatal("valid schedule must expand")
	}
	for _, bad := range []schedule.Activity{-1, 256} {
		col.grid[5] = bad
		if got := b.Apply(sched, h); got != nil {
			t.Fatalf("activity %d gave %d commands", bad, len(got))
		}
	}
	for _, n := range []int{-1, 256, 1 << 40} {
		if got := applyGroup(&b, h, command.ApplyMedical, 1, n); got != nil {
			t.Fatalf("care level %d gave %d commands", n, len(got))
		}
	}
	if r := b.Apply(command.Command{Kind: command.ApplyToPawns, Mode: command.ApplyArea, Index: 1, Count: 2}, h); len(r) != 2 || b.lastArea.Group != 1 {
		t.Fatalf("area: %d commands, report %+v", len(r), b.lastArea)
	}
}

func TestApplyToPawnsExpands(t *testing.T) {
	col := newColony()
	col.away[3] = true
	col.gone[4] = true
	col.notMember[5] = true
	col.incapable[work.Doctor] = true
	h := col.host()
	var b Book
	create(&b, h, "Crew", 2, 3, 1)
	b.groups[0].ids = append(b.groups[0].ids, 4, 5) // stored, no longer members
	p := work.Priorities{}
	p[work.Doctor], p[work.Cook], p[work.Haul] = 2, 1, 4
	col.prio[9] = p
	savePreset(&b, h, 9, 0, "Mix")

	t.Run("work preset", func(t *testing.T) {
		got := applyGroup(&b, h, command.ApplyWorkPreset, 1, 1)
		checkInherited(t, got)
		if want := []uint64{2, 3, 1}; !reflect.DeepEqual(pawnsOf(got), want) {
			t.Fatalf("pawns = %v", pawnsOf(got))
		}
		if len(got) != 3*(int(work.NumTypes)-1) { // Doctor is skipped: incapable and > 0
			t.Fatalf("len = %d", len(got))
		}
		i := 0
		for wt := work.Type(0); wt < work.NumTypes; wt++ {
			if wt == work.Doctor {
				continue
			}
			c := got[i]
			if c.Kind != command.SetWorkPriority || c.Work != wt.Command() || c.Count != int(p[wt]) {
				t.Fatalf("cmd %d = %+v, want work type %d", i, c, wt)
			}
			i++
		}
		// A priority of 0 on an incapable type is still sent.
		col.prio[9] = work.Priorities{}
		savePreset(&b, h, 9, 1, "")
		all := applyGroup(&b, h, command.ApplyWorkPreset, 1, 1)
		if len(all) != 3*int(work.NumTypes) {
			t.Fatalf("zero preset len = %d", len(all))
		}
	})
	t.Run("schedule", func(t *testing.T) {
		col.grid[3], col.grid[23] = schedule.Sleep, schedule.Work
		src := b.Apply(command.Command{Kind: command.ApplyToPawns, Mode: command.ApplySchedule,
			Index: 1, Pawn: 2, Map: 7, MapSet: true, Tick: 99}, h)
		checkInherited(t, src)
		if want := []uint64{3, 1}; !reflect.DeepEqual(pawnsOf(src), want) {
			t.Fatalf("pawns = %v (source is skipped)", pawnsOf(src))
		}
		if len(src) != 48 || src[3].Kind != command.SetSchedule || src[3].Index != 3 ||
			src[3].Mode != uint8(schedule.Sleep) || src[23].Mode != uint8(schedule.Work) {
			t.Fatalf("schedule expansion wrong: %+v", src[:4])
		}
		for _, bad := range []uint64{0, 4, 5, 901} {
			if got := b.Apply(command.Command{Kind: command.ApplyToPawns, Mode: command.ApplySchedule,
				Index: 1, Pawn: bad}, h); got != nil {
				t.Fatalf("source %d gave %d cmds", bad, len(got))
			}
		}
	})
	t.Run("area counts and skips off-map members", func(t *testing.T) {
		got := applyGroup(&b, h, command.ApplyArea, 1, 6)
		checkInherited(t, got)
		if want := []uint64{2, 1}; !reflect.DeepEqual(pawnsOf(got), want) {
			t.Fatalf("pawns = %v", pawnsOf(got))
		}
		if got[0].Kind != command.AssignArea || got[0].Index != 6 {
			t.Fatalf("cmd = %+v", got[0])
		}
		if want := (AreaReport{Group: 1, Ref: 6, Applied: 2, Skipped: 1}); b.lastArea != want {
			t.Fatalf("LastArea = %+v", b.lastArea)
		}
		if v := b.View(h); v.LastArea != b.lastArea {
			t.Fatalf("view LastArea = %+v", v.LastArea)
		}
	})
	t.Run("outfit food medical reach every member", func(t *testing.T) {
		for _, tc := range []struct {
			mode  uint8
			count int
			kind  command.Kind
		}{
			{command.ApplyOutfit, 3, command.SetApparelPolicy},
			{command.ApplyFood, 2, command.SetFoodPolicy},
			{command.ApplyMedical, int(medcare.NumPolicies) - 1, command.SetMedicalCare},
		} {
			got := applyGroup(&b, h, tc.mode, 1, tc.count)
			checkInherited(t, got)
			if len(got) != 3 || got[1].Pawn != 3 || got[0].Kind != tc.kind {
				t.Fatalf("mode %d: %+v", tc.mode, got)
			}
			if tc.mode == command.ApplyMedical && got[0].Mode != uint8(tc.count) ||
				tc.mode != command.ApplyMedical && got[0].Index != tc.count {
				t.Fatalf("mode %d payload: %+v", tc.mode, got[0])
			}
		}
	})
	t.Run("list target", func(t *testing.T) {
		got := b.Apply(command.Command{Kind: command.ApplyToPawns, Mode: command.ApplyFood, Count: 1,
			Name: command.PackIDs(ids(7, 4, 5, 3, 7)), Map: 7, MapSet: true, Tick: 99}, h)
		checkInherited(t, got)
		if want := []uint64{7, 3}; !reflect.DeepEqual(pawnsOf(got), want) {
			t.Fatalf("pawns = %v", pawnsOf(got))
		}
	})
	t.Run("nothing to do gives nil", func(t *testing.T) {
		list := func(mode uint8, name string, idx, count int) []command.Command {
			return b.Apply(command.Command{Kind: command.ApplyToPawns, Mode: mode, Index: idx, Count: count, Name: name}, h)
		}
		for name, got := range map[string][]command.Command{
			"unknown group":    list(command.ApplyFood, "", 9, 1),
			"negative index":   list(command.ApplyFood, "1", -1, 1),
			"bad list":         list(command.ApplyFood, "x", 0, 1),
			"empty list":       list(command.ApplyFood, "", 0, 1),
			"no member":        list(command.ApplyFood, "4,5", 0, 1),
			"unknown preset":   list(command.ApplyWorkPreset, "1", 0, 9),
			"medical too high": list(command.ApplyMedical, "1", 0, int(medcare.NumPolicies)),
			"medical negative": list(command.ApplyMedical, "1", 0, -1),
			"unknown mode":     list(77, "1", 0, 1),
		} {
			if got != nil {
				t.Errorf("%s: got %d commands", name, len(got))
			}
		}
	})
	t.Run("missing host callbacks refuse", func(t *testing.T) {
		bare := Host{Member: h.Member}
		for _, mode := range []uint8{command.ApplyWorkPreset, command.ApplySchedule, command.ApplyArea} {
			if got := b.Apply(command.Command{Kind: command.ApplyToPawns, Mode: mode, Index: 1, Count: 1, Pawn: 2}, bare); got != nil {
				t.Errorf("mode %d with no callbacks gave %d commands", mode, len(got))
			}
		}
		var none Host
		if none.member(1) || none.gone(1) {
			t.Error("nil predicates must mean nobody, nobody gone")
		}
	})
}
