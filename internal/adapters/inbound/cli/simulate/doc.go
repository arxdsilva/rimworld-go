// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package simulate runs a headless colony for a number of ticks and prints
// its pawns and a final hash=0x<16 hex> state-hash line, for smoke checks and determinism comparisons.
// With -record it writes a version 2 replay stamped with the core content hash.
package simulate
