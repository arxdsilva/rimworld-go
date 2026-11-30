// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package activity is the per-map chunk activity index (40.1): every
// 16×16 chunk is Sleeping, Background, Active or Critical, derived only
// from simulation state and never saved. Upkeep passes (plant scan, item
// rot, fuel burn) ask it to skip work it proves is a no-op, so gameplay
// is the same with the gates on or off. The level rules (strides,
// hysteresis) are pure domain rules in internal/domain/world/chunk.
//
// It is a consumer sub-package of internal/application/game
// (.agents/specs/SOLID_GO.md §10): it never imports the game package.
// Everything it reads from the simulation comes through the
// consumer-owned roles in deps.go. The game package keeps one Index by
// value on each map's state.
package activity
