// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package wasmhost

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/tetratelabs/wazero/api"
)

const (
	blobMagic  = "RWMS"
	blobHeader = 16 // magic, ABI, state_version, len
)

// find is the live-or-off module for plugin and path.
func (h *Host) find(plugin, path string) *module {
	for _, m := range h.mods {
		if m.plugin == plugin && m.path == path {
			return m
		}
	}
	return nil
}

// stateModule finds the module and checks that it keeps state and is on.
func (h *Host) stateModule(plugin, path string) (*module, error) {
	m := h.find(plugin, path)
	switch {
	case m == nil:
		return nil, fmt.Errorf("wasmhost: no file %s in plugin %s", path, plugin)
	case m.save == nil:
		return nil, fmt.Errorf("wasmhost: %s/%s has no save and load exports", plugin, path)
	case m.off:
		return nil, fmt.Errorf("wasmhost: %s/%s is off", plugin, path)
	}
	return m, nil
}

// Save returns the save blob of the plugin's file at path:
// "RWMS" | u32 ABIVersion | u32 state_version | u32 len | data.
// save runs on a throwaway copy of the live instance (saveCopy) with its
// own fuel budget, so saving never changes the run: the live memory,
// globals, counters, off-state and Problems stay as they were. Any failure
// (trap, out of fuel, oversize, outside memory) is the error only; the
// caller reports it.
func (h *Host) Save(plugin, path string) ([]byte, error) {
	m, err := h.stateModule(plugin, path)
	if err != nil {
		return nil, err
	}
	c, err := h.saveCopy(m)
	if err != nil {
		return nil, err
	}
	defer func() { _ = c.inst.Close(h.ctx) }()
	r, msg := h.once(c, "save", c.save)
	if msg != "" {
		return nil, errors.New("wasmhost: " + msg)
	}
	return c.blob(r)
}

// blob reads the n = r[0] bytes save left in m's buffer and returns them
// under the blob header.
func (m *module) blob(r []uint64) ([]byte, error) {
	data, err := m.out(r)
	if err != nil {
		return nil, errors.New("wasmhost: save " + err.Error())
	}
	le := binary.LittleEndian
	blob := make([]byte, 0, blobHeader+len(data))
	blob = append(blob, blobMagic...)
	blob = le.AppendUint32(blob, ABIVersion)
	blob = le.AppendUint32(blob, m.version)
	blob = le.AppendUint32(blob, uint32(len(data))) // #nosec G115 -- len(data) <= MaxState (out)
	return append(blob, data...), nil
}

// out is the view of the n = r[0] bytes a save or migrate call left in m's
// buffer, 0 <= n <= min(MaxState, rw_buf_size); the error has no prefix.
func (m *module) out(r []uint64) ([]byte, error) {
	n := api.DecodeI32(r[0])
	if n < 0 || uint32(n) > MaxState || uint32(n) > m.bufSize { // #nosec G115 -- n >= 0 by the first operand
		return nil, fmt.Errorf("returned %d bytes (limit %d, buffer %d)", n, MaxState, m.bufSize)
	}
	data, ok := m.mem.Read(m.buf, uint32(n)) // #nosec G115 -- 0 <= n <= MaxState, checked above
	if !ok {
		return nil, errors.New("data is outside memory")
	}
	return data, nil
}

// Load checks blob's magic, ABI, version and size, then hands its data to
// the module's load export. Versions are ordered as uint32, higher is
// newer: an older blob first goes through the module's migrate export on
// a save copy (migrated); a newer one, or an older one without migrate,
// is rejected. A rejected blob or a failed migrate makes no live call and
// leaves the file on and its memory untouched; a trapping load turns the
// file off.
func (h *Host) Load(plugin, path string, blob []byte) error {
	m, err := h.stateModule(plugin, path)
	if err != nil {
		return err
	}
	data, err := m.checkBlob(blob)
	if err != nil {
		return err
	}
	if from := binary.LittleEndian.Uint32(blob[8:]); from != m.version {
		if data, err = h.migrated(m, from, data); err != nil {
			return err
		}
	}
	if !m.mem.Write(m.buf, data) {
		return errors.New("wasmhost: state does not fit in memory")
	}
	r, msg := h.once(m, "load", m.load, uint64(uint32(len(data)))) // #nosec G115 -- len(data) <= MaxState (checkBlob size case, or out after migrate)
	if msg != "" {
		return h.stateFailed(m, msg)
	}
	if rc := api.DecodeI32(r[0]); rc != 0 {
		return fmt.Errorf("wasmhost: load returned %d", rc)
	}
	return nil
}

// checkBlob returns blob's data, or why the blob is rejected. Its version
// equals m's, or is older and m exports migrate.
func (m *module) checkBlob(blob []byte) ([]byte, error) {
	le := binary.LittleEndian
	switch {
	case len(blob) < blobHeader || string(blob[:4]) != blobMagic:
		return nil, errors.New("wasmhost: state blob: bad magic")
	case le.Uint32(blob[4:]) != ABIVersion:
		return nil, fmt.Errorf("wasmhost: state blob: ABI %d, want %d", le.Uint32(blob[4:]), ABIVersion)
	case le.Uint32(blob[8:]) > m.version:
		return nil, fmt.Errorf("wasmhost: state blob: saved by a newer version %d (module has %d)", le.Uint32(blob[8:]), m.version)
	case le.Uint32(blob[8:]) < m.version && m.migrate == nil:
		return nil, fmt.Errorf("wasmhost: state blob: version %d, want %d (no migrate export)", le.Uint32(blob[8:]), m.version)
	}
	n := le.Uint32(blob[12:])
	switch {
	case n > MaxState || n > m.bufSize:
		return nil, fmt.Errorf("wasmhost: state blob: %d bytes over the limit (%d, buffer %d)", n, MaxState, m.bufSize)
	case uint64(len(blob)-blobHeader) != uint64(n): // #nosec G115 -- len(blob) >= blobHeader (the bad magic case above)
		return nil, fmt.Errorf("wasmhost: state blob: %d data bytes, header says %d", len(blob)-blobHeader, n)
	}
	return blob[blobHeader:], nil
}

// migrated runs migrate(from, len(data)) on a save copy of m, with the
// copy's own fuel, and returns a clone of the bytes it left in the buffer:
// the data the live load gets. m is only read, so a failure (no copy, trap,
// out of fuel, bad length) is the error alone and the file stays on.
func (h *Host) migrated(m *module, from uint32, data []byte) ([]byte, error) {
	c, err := h.saveCopy(m)
	if err != nil {
		return nil, errors.New("wasmhost: migrate: " + strings.TrimPrefix(err.Error(), "wasmhost: "))
	}
	defer func() { _ = c.inst.Close(h.ctx) }()
	c.migrate = c.inst.ExportedFunction("migrate")
	if !c.mem.Write(c.buf, data) { // unreachable: checkBlob bounds data by rw_buf_size, inside memory
		return nil, errors.New("wasmhost: migrate: state does not fit in memory")
	}
	r, msg := h.once(c, "migrate", c.migrate, api.EncodeU32(from), api.EncodeU32(uint32(len(data)))) // #nosec G115 -- len(data) <= MaxState (checkBlob)
	if msg != "" {
		return nil, errors.New("wasmhost: migrate: " + msg)
	}
	out, err := c.out(r)
	if err != nil {
		return nil, errors.New("wasmhost: migrate: " + err.Error())
	}
	return bytes.Clone(out), nil
}

// stateFailed turns m off after a failed load; the problem also goes to
// the next Fire's Disabled, and the error is returned to the caller.
func (h *Host) stateFailed(m *module, msg string) error {
	h.unsent = append(h.unsent, h.disable(m, msg))
	return errors.New("wasmhost: " + msg)
}
