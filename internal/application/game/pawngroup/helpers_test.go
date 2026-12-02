// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// colony is the in-memory Host the tests run against.
type colony struct {
	away      map[entity.EntityID]bool // member, but not on the command's map
	gone      map[entity.EntityID]bool
	notMember map[entity.EntityID]bool // alive, but a guest or prisoner
	prio      map[entity.EntityID]work.Priorities
	incapable map[work.Type]bool
	grid      schedule.Grid
}

func newColony() *colony {
	return &colony{
		away: map[entity.EntityID]bool{}, gone: map[entity.EntityID]bool{},
		notMember: map[entity.EntityID]bool{}, prio: map[entity.EntityID]work.Priorities{},
		incapable: map[work.Type]bool{},
	}
}

// host builds a Host over c; pawns 1..900 exist, the others are unknown.
func (c *colony) host() Host {
	known := func(id entity.EntityID) bool { return id >= 1 && id <= 900 }
	return Host{
		Member: func(id entity.EntityID) bool { return known(id) && !c.gone[id] && !c.notMember[id] },
		Gone:   func(id entity.EntityID) bool { return !known(id) || c.gone[id] },
		Here:   func(id entity.EntityID) bool { return !c.away[id] },
		Priorities: func(id entity.EntityID) work.Priorities {
			if p, ok := c.prio[id]; ok {
				return p
			}
			return work.DefaultPriorities()
		},
		Schedule:  func(entity.EntityID) schedule.Grid { return c.grid },
		Incapable: func(_ entity.EntityID, t work.Type) bool { return c.incapable[t] },
	}
}

func ids(v ...uint64) []uint64 { return v }

func eids(v ...uint64) []entity.EntityID {
	out := make([]entity.EntityID, len(v))
	for i, x := range v {
		out[i] = entity.EntityID(x)
	}
	return out
}

func create(b *Book, h Host, name string, members ...uint64) {
	b.Apply(command.Command{Kind: command.EditPawnGroup, Mode: command.GroupCreate,
		Name: command.GroupPayload(name, members)}, h)
}

func savePreset(b *Book, h Host, pawn uint64, index int, name string) {
	b.Apply(command.Command{Kind: command.EditWorkPreset, Mode: command.PresetSave,
		Pawn: pawn, Index: index, Name: name}, h)
}

func applyGroup(b *Book, h Host, mode uint8, index, count int) []command.Command {
	return b.Apply(command.Command{Kind: command.ApplyToPawns, Mode: mode, Index: index, Count: count,
		Map: 7, MapSet: true, Tick: 99}, h)
}
