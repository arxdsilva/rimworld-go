// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"cmp"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
	"slices"
)

// Save is the book in the save file. A nil *Save is an older save: an empty
// book.
type Save struct {
	NextGroup, NextPreset uint32
	Groups                []GroupSave
	Presets               []PresetSave
}

// GroupSave is one saved group, its members in order.
type GroupSave struct {
	ID      uint32
	Name    string
	Members []entity.EntityID
}

// PresetSave is one saved work preset.
type PresetSave struct {
	ID         uint32
	Name       string
	Priorities []PresetEntry
}

// PresetEntry is one work type's priority in a saved preset; Work is the
// work key, so a preset survives work types being added or reordered.
type PresetEntry struct {
	Work     string
	Priority uint8
}

// Export is the book for the save file, nil until the book is first used.
// Groups and presets go in id order, members minus the ids that are gone,
// presets as work key and priority (non-zero only) in work type order.
func (b *Book) Export(h Host) *Save {
	if b.nextGroup == 0 && b.nextPreset == 0 {
		return nil
	}
	s := &Save{NextGroup: b.nextGroup, NextPreset: b.nextPreset}
	for _, g := range b.groups {
		gs := GroupSave{ID: g.id, Name: g.name}
		for _, id := range g.ids {
			if !h.gone(id) {
				gs.Members = append(gs.Members, id)
			}
		}
		s.Groups = append(s.Groups, gs)
	}
	for _, p := range b.presets {
		ps := PresetSave{ID: p.id, Name: p.name}
		for t := work.Type(0); t < work.NumTypes; t++ {
			if p.prio[t] > 0 {
				ps.Priorities = append(ps.Priorities, PresetEntry{Work: t.Key(), Priority: p.prio[t]})
			}
		}
		s.Presets = append(s.Presets, ps)
	}
	return s
}

// Import replaces the book with s; nil (an older save) leaves it empty. It
// enforces every bound (names, counts, ids, work keys, priorities) the same
// way each time and never panics: what does not fit is dropped, the lowest
// id winning a name.
func (b *Book) Import(s *Save) {
	*b = Book{}
	if s == nil {
		return
	}
	b.nextGroup, b.nextPreset = s.NextGroup, s.NextPreset
	gs := slices.Clone(s.Groups)
	slices.SortStableFunc(gs, func(x, y GroupSave) int { return cmp.Compare(x.ID, y.ID) })
	for _, g := range gs {
		name, ok := command.NormalGroupName(g.Name)
		if !ok || g.ID == 0 || len(b.groups) >= MaxGroups || b.groupNameTaken(name, -1) ||
			(len(b.groups) > 0 && b.groups[len(b.groups)-1].id == g.ID) {
			continue
		}
		b.groups = append(b.groups, group{id: g.ID, name: name, ids: importIDs(g.Members)})
		b.nextGroup = max(b.nextGroup, g.ID)
	}
	ps := slices.Clone(s.Presets)
	slices.SortStableFunc(ps, func(x, y PresetSave) int { return cmp.Compare(x.ID, y.ID) })
	for _, p := range ps {
		name, ok := command.NormalGroupName(p.Name)
		if !ok || p.ID == 0 || len(b.presets) >= MaxPresets || b.presetNameTaken(name, -1) ||
			(len(b.presets) > 0 && b.presets[len(b.presets)-1].id == p.ID) {
			continue
		}
		var prio work.Priorities
		for _, e := range p.Priorities {
			if t, ok := work.ParseType(e.Work); ok {
				prio[t] = min(e.Priority, work.Lowest)
			}
		}
		b.presets = append(b.presets, preset{id: p.ID, name: name, prio: prio})
		b.nextPreset = max(b.nextPreset, p.ID)
	}
	b.ver++
}

// importIDs keeps the first command.MaxGroupMembers distinct non-zero ids.
func importIDs(in []entity.EntityID) []entity.EntityID {
	var out []entity.EntityID
	seen := make(map[entity.EntityID]struct{}, min(len(in), command.MaxGroupMembers))
	for _, id := range in {
		if len(out) >= command.MaxGroupMembers {
			break
		}
		if _, dup := seen[id]; dup || id == 0 {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
