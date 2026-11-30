// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package pawngroup keeps the colony's pawn groups and work presets (#22).
//
// A pawn group is a named, colony-scoped, ordered set of colonist ids; a work
// preset is a named, saved work-priority vector keyed by work key. Book takes
// the pawn-group command kinds of package command: group and preset edits
// change the book, and a bulk apply becomes its expansion, the per-pawn
// commands the game runs through its usual path, so every per-pawn rule
// keeps one path. Book reads the colony only through Host, the game's
// callbacks; it knows no map, renderer or clock, and is deterministic.
//
// View is the read model the windows draw (WorldView.PawnGroups); Save is the
// book in the save file. Ids that are gone (Host.Gone) are pruned.
package pawngroup
