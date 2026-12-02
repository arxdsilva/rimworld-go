// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package starstate is the persisted form of a Starlark file's plugin
// state (38.4): Encode turns the value a file keeps through ctx.set_state
// into a canonical payload, Decode turns a payload back into frozen
// values, and Seal and Open wrap a payload with the file's state version
// in a fixed header (Magic, Format, HeaderLen). A blob is opaque outside
// starlarkhost. It imports go.starlark.net/starlark and the standard
// library only.
package starstate
