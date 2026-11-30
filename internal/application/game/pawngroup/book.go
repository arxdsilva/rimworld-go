// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"math"
	"slices"
	"strings"

	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// Book caps: at most this many groups and presets.
const MaxGroups, MaxPresets = 32, 32

// group is one named, ordered set of colonist ids (insertion order).
type group struct {
	id   uint32
	name string
	ids  []entity.EntityID
}

// preset is one named work-priority vector.
type preset struct {
	id   uint32
	name string
	prio work.Priorities
}

// Book is the colony's pawn groups and work presets. The zero value is an
// empty book; the simulation owner holds one and is its only caller.
type Book struct {
	groups     []group  // id order
	presets    []preset // id order
	nextGroup  uint32   // highest group id ever handed out
	nextPreset uint32   // highest preset id ever handed out
	ver        uint64   // bumped on every state change (View's cache key)
	lastArea   AreaReport
	cache      viewCache
}

// Apply runs one pawn-group command against h: edits change the book and
// return nil; a bulk apply returns its expansion, the per-pawn commands in
// member order.
func (b *Book) Apply(c command.Command, h Host) []command.Command {
	switch c.Kind {
	case command.EditPawnGroup:
		b.editGroup(c, h)
	case command.EditWorkPreset:
		b.editPreset(c, h)
	case command.ApplyToPawns:
		return b.applyToPawns(c, h)
	}
	return nil
}

// gone reports id will never return; no Gone predicate keeps everyone.
func (h Host) gone(id entity.EntityID) bool { return h.Gone != nil && h.Gone(id) }

// member reports id is a current colonist; no predicate means nobody.
func (h Host) member(id entity.EntityID) bool { return h.Member != nil && h.Member(id) }

// groupIdx finds group id (the id order allows no shortcut worth taking at
// 32 groups).
func (b *Book) groupIdx(id int) int {
	if id <= 0 {
		return -1
	}
	return slices.IndexFunc(b.groups, func(g group) bool { return int(g.id) == id })
}

func (b *Book) presetIdx(id int) int {
	if id <= 0 {
		return -1
	}
	return slices.IndexFunc(b.presets, func(p preset) bool { return int(p.id) == id })
}

// nameTaken reports another group (not index skip) already has name.
func (b *Book) groupNameTaken(name string, skip int) bool {
	for i := range b.groups {
		if i != skip && strings.EqualFold(b.groups[i].name, name) {
			return true
		}
	}
	return false
}

func (b *Book) presetNameTaken(name string, skip int) bool {
	for i := range b.presets {
		if i != skip && strings.EqualFold(b.presets[i].name, name) {
			return true
		}
	}
	return false
}

// memberIDs filters raw ids to those not gone, as entity ids in order.
func memberIDs(raw []uint64, h Host) []entity.EntityID {
	out := make([]entity.EntityID, 0, len(raw))
	for _, r := range raw {
		if id := entity.EntityID(r); r != 0 && !h.gone(id) {
			out = append(out, id)
		}
	}
	return out
}

// editGroup runs one EditPawnGroup mode; refusals leave the book unchanged.
func (b *Book) editGroup(c command.Command, h Host) {
	switch c.Mode {
	case command.GroupCreate:
		name, raw, ok := command.UnpackGroupPayload(c.Name)
		if !ok || len(b.groups) >= MaxGroups || b.nextGroup == math.MaxUint32 || b.groupNameTaken(name, -1) {
			return
		}
		b.nextGroup++
		b.groups = append(b.groups, group{id: b.nextGroup, name: name, ids: memberIDs(raw, h)})
	case command.GroupRename:
		i := b.groupIdx(c.Index)
		name, ok := command.NormalGroupName(c.Name)
		if i < 0 || !ok || b.groupNameTaken(name, i) {
			return
		}
		b.groups[i].name = name
	case command.GroupDelete:
		i := b.groupIdx(c.Index)
		if i < 0 {
			return
		}
		b.groups = slices.Delete(b.groups, i, i+1)
	case command.GroupSetMembers:
		i := b.groupIdx(c.Index)
		raw, ok := command.UnpackIDs(c.Name)
		if i < 0 || !ok {
			return
		}
		b.groups[i].ids = memberIDs(raw, h)
	default:
		return
	}
	b.prune(h)
	b.ver++
}

// prune drops ids that are gone from every group (membership edits only).
func (b *Book) prune(h Host) {
	if h.Gone == nil {
		return
	}
	for i := range b.groups {
		b.groups[i].ids = slices.DeleteFunc(b.groups[i].ids, h.gone)
	}
}

// editPreset runs one EditWorkPreset mode; refusals leave the book unchanged.
func (b *Book) editPreset(c command.Command, h Host) {
	switch c.Mode {
	case command.PresetSave:
		if !b.savePreset(c, h) {
			return
		}
	case command.PresetRename:
		i := b.presetIdx(c.Index)
		name, ok := command.NormalGroupName(c.Name)
		if i < 0 || !ok || b.presetNameTaken(name, i) {
			return
		}
		b.presets[i].name = name
	case command.PresetDelete:
		i := b.presetIdx(c.Index)
		if i < 0 {
			return
		}
		b.presets = slices.Delete(b.presets, i, i+1)
	default:
		return
	}
	b.ver++
}

// savePreset copies colonist c.Pawn's priorities into a new preset (Index 0)
// or over preset Index, and reports whether it changed anything.
func (b *Book) savePreset(c command.Command, h Host) bool {
	pawn := entity.EntityID(c.Pawn)
	if pawn == 0 || !h.member(pawn) || h.Priorities == nil {
		return false
	}
	prio := clampPriorities(h.Priorities(pawn))
	i := -1
	if c.Index != 0 {
		if i = b.presetIdx(c.Index); i < 0 {
			return false
		}
	}
	name, ok := command.NormalGroupName(c.Name)
	switch {
	case i >= 0 && strings.TrimSpace(c.Name) == "":
		name, ok = b.presets[i].name, true // overwrite keeps its name
	case !ok, b.presetNameTaken(name, i):
		return false
	}
	if i >= 0 {
		b.presets[i].name, b.presets[i].prio = name, prio
		return true
	}
	if len(b.presets) >= MaxPresets || b.nextPreset == math.MaxUint32 {
		return false
	}
	b.nextPreset++
	b.presets = append(b.presets, preset{id: b.nextPreset, name: name, prio: prio})
	return true
}

// clampPriorities limits every entry to 0..work.Lowest.
func clampPriorities(p work.Priorities) work.Priorities {
	for t := range p {
		p[t] = min(p[t], work.Lowest)
	}
	return p
}
