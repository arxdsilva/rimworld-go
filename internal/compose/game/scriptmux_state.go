// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"rimworld-go/internal/adapters/inbound/ebiten/plugins"
	"rimworld-go/internal/adapters/outbound/starlarkhost"
	"rimworld-go/internal/application/game/modstate"
)

// starState is one Starlark file that keeps plugin state (38.4), with
// the host that runs it. The mux lists them once, at build: the list is
// fixed for the run, so States reads it from any goroutine.
type starState struct {
	h *starlarkhost.Host
	starlarkhost.StateFile
}

// heldBlob is the size of one blob the last save or restore held.
type heldBlob struct {
	plugin, file string
	bytes        int
}

// starOf is the host of the Starlark file (plugin, file) when it keeps
// state now; nil otherwise (unknown, no state, or turned off since).
// Simulation owner only.
func (m *scriptMux) starOf(plugin, file string) *starlarkhost.Host {
	for _, f := range m.starSt {
		if f.Plugin == plugin && f.Path == file && f.h.KeepsState(plugin, file) {
			return f.h
		}
	}
	return nil
}

// hold keeps the sizes of bs, the blobs the last save or restore held,
// for States.
func (m *scriptMux) hold(bs []modstate.Blob) {
	held := make([]heldBlob, len(bs))
	for i, b := range bs {
		held[i] = heldBlob{plugin: b.Plugin, file: b.File, bytes: len(b.Data)}
	}
	m.mu.Lock()
	m.held = held
	m.mu.Unlock()
}

// States is one row per file that keeps state, in save order (per plugin
// in load order its Starlark files, then its Wasm files): its state
// version and the size of its blob in the last save or restore (Saved
// false: none yet in this game). Any goroutine: it reads the fixed
// Starlark list and the copies kept under mu, never a host.
func (m *scriptMux) States() []plugins.StateStat {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []plugins.StateStat
	for _, id := range m.ids {
		for _, f := range m.starSt {
			if f.Plugin == id {
				out = append(out, m.stateStatLocked(f.Plugin, f.Path, f.Version))
			}
		}
		for _, s := range m.stats {
			if s.Plugin == id && s.State {
				out = append(out, m.stateStatLocked(s.Plugin, s.File, s.Version))
			}
		}
	}
	return out
}

// stateStatLocked is the row of one file, with its held size.
func (m *scriptMux) stateStatLocked(plugin, file string, version uint32) plugins.StateStat {
	st := plugins.StateStat{Plugin: plugin, File: file, Version: version}
	for _, h := range m.held {
		if h.plugin == plugin && h.file == file {
			st.Bytes, st.Saved = h.bytes, true
			break
		}
	}
	return st
}
