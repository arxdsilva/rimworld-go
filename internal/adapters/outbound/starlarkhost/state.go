// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package starlarkhost

import (
	"errors"
	"fmt"
	"slices"

	"go.starlark.net/starlark"

	"rimworld-go/internal/adapters/outbound/starlarkhost/starstate"
	"rimworld-go/internal/application/pluginapi"
)

// stateAttrs are the state capability's ctx attributes.
var stateAttrs = []string{"set_state", "state"}

// StateFile is one live Starlark file that keeps plugin state: its plugin,
// its slash path and its STATE_VERSION.
type StateFile struct {
	Plugin, Path string
	Version      uint32
}

// slot is one file's plugin state: its STATE_VERSION (0: it keeps none)
// and the committed canonical payload with its frozen value (nil: no
// state).
type slot struct {
	version uint32
	payload []byte
	value   starlark.Value
}

// staged is a call's set_state, committed with the call's commands; a
// nil payload stages "no state".
type staged struct {
	payload []byte
	value   starlark.Value
}

// set makes p, decoded as v, the slot's state; a nil p is no state.
func (s *slot) set(p []byte, v starlark.Value) {
	if p == nil {
		v = nil
	}
	s.payload, s.value = p, v
}

// gateState reads m's STATE_VERSION: an int in [1, MaxVersion] in a file
// whose plugin is granted state, else a warning and no state.
func (h *Host) gateState(m *module) {
	v, ok := m.globals["STATE_VERSION"]
	if !ok {
		return
	}
	if !m.caps.Has(pluginapi.State) {
		h.warn(m, 0, "defines STATE_VERSION but plugin.json does not declare state; it keeps no state")
		return
	}
	var n int64
	exact := false
	if i, ok := v.(starlark.Int); ok {
		n, exact = i.Int64()
	}
	if !exact || n < 1 || n > starstate.MaxVersion {
		h.warn(m, 0, fmt.Sprintf("STATE_VERSION must be an int in [1, %d]; it keeps no state", starstate.MaxVersion))
		return
	}
	m.state.version = uint32(n)
}

// stateAttr serves ctx.state and ctx.set_state.
func (c *call) stateAttr(name string) (starlark.Value, bool) {
	switch name {
	case "state":
		switch {
		case c.next != nil && c.next.value != nil:
			return c.next.value, true
		case c.next == nil && c.mod != nil && c.mod.state.value != nil:
			return c.mod.state.value, true
		}
		return starlark.None, true
	case "set_state":
		return starlark.NewBuiltin("set_state", c.setState), true
	}
	return nil, false
}

// setState is ctx.set_state(v): v's canonical payload and frozen copy are
// staged for the call's commit; None stages no state.
func (c *call) setState(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var v starlark.Value
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kw, 1, &v); err != nil {
		return nil, err
	}
	if c.mod == nil || c.mod.state.version == 0 {
		return nil, errors.New("set_state: this file declares no STATE_VERSION")
	}
	p, val, err := canonical(v)
	if err != nil {
		return nil, fmt.Errorf("set_state: %w", err)
	}
	c.next = &staged{payload: p, value: val}
	return starlark.None, nil
}

// canonical is v's payload and frozen copy; None is no state (nil, nil).
func canonical(v starlark.Value) ([]byte, starlark.Value, error) {
	if v == starlark.None {
		return nil, nil, nil
	}
	p, err := starstate.Encode(v)
	if err != nil {
		return nil, nil, err
	}
	val, err := starstate.Decode(p)
	if err != nil {
		return nil, nil, err
	}
	return p, val, nil
}

// commit makes the call's staged state its file's, where the call's
// commands are committed (Fire, collect and Act on success).
func (c *call) commit() {
	if c.next != nil && c.mod != nil {
		c.mod.state.set(c.next.payload, c.next.value)
	}
}

// stateMod is the live file (plugin, path) that keeps state, or nil.
func stateMod(mods []*module, plugin, path string) *module {
	i := slices.IndexFunc(mods, func(m *module) bool { return m.plugin == plugin && m.path == path })
	if i < 0 || mods[i].off || mods[i].state.version == 0 {
		return nil
	}
	return mods[i]
}

// StateFiles lists the live files that keep state, in load order then
// path. Like Fire, it is for the simulation owner only.
func (h *Host) StateFiles() []StateFile {
	var out []StateFile
	for _, m := range h.mods {
		if !m.off && m.state.version > 0 {
			out = append(out, StateFile{Plugin: m.plugin, Path: m.path, Version: m.state.version})
		}
	}
	return out
}

// KeepsState reports that the live file (plugin, path) keeps state.
func (h *Host) KeepsState(plugin, path string) bool {
	return stateMod(h.mods, plugin, path) != nil
}

// SaveState is the file's sealed state blob, a fresh slice; nil, nil
// when the file is unknown, off, keeps no state or has none. It runs no
// Starlark and changes nothing. Simulation owner only.
func (h *Host) SaveState(plugin, path string) ([]byte, error) {
	m := stateMod(h.mods, plugin, path)
	if m == nil || m.state.payload == nil {
		return nil, nil
	}
	return starstate.Seal(m.state.version, m.state.payload), nil
}

// LoadState restores the file's state from blob: the same version as
// is, an older one through the file's migrate(version, state). Any
// error leaves the file on with no state, so a state set before the load
// never mixes with a dropped blob. Simulation owner only.
func (h *Host) LoadState(plugin, path string, blob []byte) error {
	m := stateMod(h.mods, plugin, path)
	if m == nil {
		return fmt.Errorf("starlarkhost: %s/%s keeps no state", plugin, path)
	}
	m.state.set(nil, nil)
	bv, payload, err := starstate.Open(blob)
	if err != nil {
		return err
	}
	old, err := starstate.Decode(payload)
	if err != nil {
		return err
	}
	cv := m.state.version
	switch {
	case bv == cv:
		m.state.set(slices.Clone(payload), old)
		return nil
	case bv > cv:
		return fmt.Errorf("saved by a newer version %d (plugin has %d)", bv, cv)
	}
	fn, ok := m.globals["migrate"].(starlark.Callable)
	if !ok {
		return fmt.Errorf("saved at version %d, plugin has %d and no migrate", bv, cv)
	}
	v, err := h.run(m, fn, starlark.Tuple{starlark.MakeUint64(uint64(bv)), old})
	if err != nil {
		return fmt.Errorf("migrate from version %d: %w", bv, err)
	}
	p, val, err := canonical(v)
	if err != nil {
		return fmt.Errorf("migrate from version %d returned a value that cannot be saved: %w", bv, err)
	}
	m.state.set(p, val)
	return nil
}

// ResetState drops every file's state; a state committed after it stays
// until the next ResetState or LoadState. Simulation owner only.
func (h *Host) ResetState() {
	for _, m := range h.mods {
		m.state.set(nil, nil)
	}
}
