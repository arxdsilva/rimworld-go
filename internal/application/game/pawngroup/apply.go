// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"math"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/pawn/medcare"
	"rimworld-go/internal/domain/sim/clock"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// plan is one ApplyToPawns resolved: its targets, and what each gets.
type plan struct {
	c      command.Command
	h      Host
	ids    []entity.EntityID // targets in order (not yet filtered to members)
	preset work.Priorities
	hours  [clock.HoursPerDay]uint8 // ApplySchedule's source grid, range-checked
	med    uint8                    // ApplyMedical's care level, range-checked
	group  uint32                   // the target group's id (0 for a list)
	source entity.EntityID          // ApplySchedule's source colonist
}

// applyToPawns expands c into per-pawn commands: members in target order,
// then (per mode) work types ascending or hours 0-23. Nothing it returns is a
// group kind, so the game's re-entry cannot recurse.
func (b *Book) applyToPawns(c command.Command, h Host) []command.Command {
	p := plan{c: c, h: h}
	if c.Index > 0 {
		i := b.groupIdx(c.Index)
		if i < 0 {
			return nil
		}
		p.ids, p.group = b.groups[i].ids, b.groups[i].id
	} else if c.Index < 0 {
		return nil
	} else {
		raw, ok := command.UnpackIDs(c.Name)
		if !ok {
			return nil
		}
		p.ids = make([]entity.EntityID, len(raw))
		for k, r := range raw {
			p.ids[k] = entity.EntityID(r)
		}
	}
	if !b.prepare(&p) {
		return nil
	}
	n := 0
	for _, id := range p.ids {
		if h.member(id) {
			n += p.per(id)
		}
	}
	if c.Mode == command.ApplyArea {
		b.recordArea(&p)
	}
	if n == 0 {
		return nil
	}
	out := make([]command.Command, 0, n)
	for _, id := range p.ids {
		if h.member(id) {
			out = p.emit(out, id)
		}
	}
	return out
}

// toU8 is v as a uint8, ok false when it does not fit.
func toU8(v int) (uint8, bool) {
	if v < 0 || v > math.MaxUint8 {
		return 0, false
	}
	return uint8(v), true
}

// prepare reads the mode's source (preset or schedule) and reports whether
// the apply can go ahead.
func (b *Book) prepare(p *plan) bool {
	switch p.c.Mode {
	case command.ApplyWorkPreset:
		i := b.presetIdx(p.c.Count)
		if i < 0 || p.h.Incapable == nil {
			return false
		}
		p.preset = b.presets[i].prio
	case command.ApplySchedule:
		p.source = entity.EntityID(p.c.Pawn)
		if p.source == 0 || !p.h.member(p.source) || p.h.Schedule == nil {
			return false
		}
		grid := p.h.Schedule(p.source)
		for hr := range p.hours {
			v, ok := toU8(int(grid[hr]))
			if !ok {
				return false
			}
			p.hours[hr] = v
		}
	case command.ApplyArea:
		return p.h.Here != nil
	case command.ApplyMedical:
		v, ok := toU8(p.c.Count)
		p.med = v
		return ok && p.c.Count < int(medcare.NumPolicies)
	case command.ApplyOutfit, command.ApplyFood:
	default:
		return false
	}
	return true
}

// recordArea counts who the area apply reaches (members here) and skips
// (members on another map) into LastArea.
func (b *Book) recordArea(p *plan) {
	r := AreaReport{Group: p.group, Ref: p.c.Count}
	for _, id := range p.ids {
		switch {
		case !p.h.member(id):
		case p.h.Here(id):
			r.Applied++
		default:
			r.Skipped++
		}
	}
	if r != b.lastArea {
		b.lastArea = r
		b.ver++
	}
}

// skipPreset reports a preset entry is left out for id: switching on work
// the colonist cannot do would only toast.
func (p *plan) skipPreset(id entity.EntityID, t work.Type) bool {
	return p.preset[t] > 0 && p.h.Incapable(id, t)
}

// per is how many commands member id gets.
func (p *plan) per(id entity.EntityID) int {
	switch p.c.Mode {
	case command.ApplyWorkPreset:
		n := 0
		for t := work.Type(0); t < work.NumTypes; t++ {
			if !p.skipPreset(id, t) {
				n++
			}
		}
		return n
	case command.ApplySchedule:
		if id == p.source {
			return 0
		}
		return clock.HoursPerDay
	case command.ApplyArea:
		if p.h.Here(id) {
			return 1
		}
		return 0
	}
	return 1
}

// emit appends member id's commands, inheriting Map, MapSet and Tick.
func (p *plan) emit(out []command.Command, id entity.EntityID) []command.Command {
	base := command.Command{Pawn: uint64(id), Map: p.c.Map, MapSet: p.c.MapSet, Tick: p.c.Tick}
	switch p.c.Mode {
	case command.ApplyWorkPreset:
		base.Kind = command.SetWorkPriority
		for t := work.Type(0); t < work.NumTypes; t++ {
			if !p.skipPreset(id, t) {
				base.Work, base.Count = t.Command(), int(p.preset[t])
				out = append(out, base)
			}
		}
	case command.ApplySchedule:
		if id == p.source {
			break
		}
		base.Kind = command.SetSchedule
		for hr := 0; hr < clock.HoursPerDay; hr++ {
			base.Index, base.Mode = hr, p.hours[hr]
			out = append(out, base)
		}
	case command.ApplyArea:
		if p.h.Here(id) {
			base.Kind, base.Index = command.AssignArea, p.c.Count
			out = append(out, base)
		}
	case command.ApplyOutfit:
		base.Kind, base.Index = command.SetApparelPolicy, p.c.Count
		out = append(out, base)
	case command.ApplyFood:
		base.Kind, base.Index = command.SetFoodPolicy, p.c.Count
		out = append(out, base)
	case command.ApplyMedical:
		base.Kind, base.Mode = command.SetMedicalCare, p.med
		out = append(out, base)
	}
	return out
}
