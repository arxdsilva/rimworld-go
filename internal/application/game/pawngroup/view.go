// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/sim/entity"
)

// View is the book as the windows read it (WorldView.PawnGroups).
type View struct {
	Groups   []GroupView
	Presets  []PresetView
	LastArea AreaReport
}

// AreaReport is the last area apply: group Group to area ref Ref, how many
// members it applied to and how many it skipped (not on the command's map,
// Host.Here). Transient: never saved.
type AreaReport struct {
	Group            uint32
	Ref              int
	Applied, Skipped int
}

// GroupView is one group: its id, name, members in insertion order (the ids
// Host.Member accepts now) and Stored, how many ids it keeps in all (for a
// members/total count).
type GroupView struct {
	ID      uint32
	Name    string
	Members []entity.EntityID
	Stored  int
}

// PresetView is one work preset: its id, name and priorities.
type PresetView struct {
	ID         uint32
	Name       string
	Priorities work.Priorities
}

// viewCache is the last View and what it was built from: the book version and
// every stored id's Member answer, in group order.
type viewCache struct {
	ver   uint64
	built bool
	flags []bool
	view  View
}

// View is the book's read model as of h. While the book and every stored
// id's Member answer are unchanged it returns the previous View, the same
// slices and no allocation, so presentation caches keep their identity.
func (b *Book) View(h Host) View {
	if b.cache.built && b.cache.ver == b.ver && b.sameMembers(h) {
		return b.cache.view
	}
	v := View{LastArea: b.lastArea}
	flags := b.cache.flags[:0]
	if len(b.groups) > 0 {
		v.Groups = make([]GroupView, len(b.groups))
	}
	for i, g := range b.groups {
		gv := GroupView{ID: g.id, Name: g.name, Stored: len(g.ids)}
		for _, id := range g.ids {
			ok := h.member(id)
			flags = append(flags, ok)
			if ok {
				gv.Members = append(gv.Members, id)
			}
		}
		v.Groups[i] = gv
	}
	if len(b.presets) > 0 {
		v.Presets = make([]PresetView, len(b.presets))
	}
	for i, p := range b.presets {
		v.Presets[i] = PresetView{ID: p.id, Name: p.name, Priorities: p.prio}
	}
	b.cache = viewCache{ver: b.ver, built: true, flags: flags, view: v}
	return v
}

// sameMembers reports every stored id's Member answer matches the cache.
func (b *Book) sameMembers(h Host) bool {
	k := 0
	for i := range b.groups {
		for _, id := range b.groups[i].ids {
			if k >= len(b.cache.flags) || b.cache.flags[k] != h.member(id) {
				return false
			}
			k++
		}
	}
	return k == len(b.cache.flags)
}
