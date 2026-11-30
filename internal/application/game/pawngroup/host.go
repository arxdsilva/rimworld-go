// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/entity"
)

// Host is what the book reads of the colony, as of the call (the game fills
// it; consumer-owned callbacks, not an interface, so the book needs no game
// type).
type Host struct {
	// Member: a current player colonist, on any map.
	Member func(entity.EntityID) bool
	// Gone: never coming back (dead, left for good); the book prunes it.
	Gone func(entity.EntityID) bool
	// Here: on the map the command acts on (read only by area applies).
	Here func(entity.EntityID) bool
	// Priorities is a colonist's work priorities.
	Priorities func(entity.EntityID) work.Priorities
	// Schedule is a colonist's day schedule.
	Schedule func(entity.EntityID) schedule.Grid
	// Incapable reports a colonist cannot do work type t.
	Incapable func(entity.EntityID, work.Type) bool
}
