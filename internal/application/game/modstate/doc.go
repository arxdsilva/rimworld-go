// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package modstate is the shape of the plugins' saved state (PLG-063,
// 38.4): one opaque, versioned blob per plugin file (Starlark or Wasm),
// the notes a load leaves, and the port the save path reads them through.
//
// A mod state blob is opaque outside its host (starlarkhost or wasmhost),
// which owns its header, version and payload. Only the save path calls
// Source; the state hash never does. The package imports nothing from
// the game root (a game sub-package consumes the root, never imports it).
package modstate
