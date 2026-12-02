// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package starstate

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// The blob format and its limits.
const (
	Magic      = "RWSS"    // the header's first four bytes
	Format     = 1         // the header layout this package writes and reads
	HeaderLen  = 16        // bytes of header before the payload
	MaxPayload = 64 << 10  // bytes of one encoded state value
	MaxDepth   = 32        // nesting of lists, tuples and dicts in one value
	MaxVersion = 1<<31 - 1 // the highest state version a file may declare
)

// The payload's value tags.
const (
	tagNone  byte = 0x00
	tagFalse byte = 0x01
	tagTrue  byte = 0x02
	tagInt   byte = 0x03
	tagStr   byte = 0x04
	tagBytes byte = 0x05
	tagList  byte = 0x06
	tagTuple byte = 0x07
	tagDict  byte = 0x08
)

var (
	errTooLong   = fmt.Errorf("state is longer than %d bytes", MaxPayload)
	errTooDeep   = fmt.Errorf("state nests deeper than %d", MaxDepth)
	errTruncated = errors.New("state is truncated")
)

// Seal wraps payload with version in the header: Magic, then Format,
// version and len(payload) as little-endian uint32s. The result is a
// fresh slice.
func Seal(version uint32, payload []byte) []byte {
	b := make([]byte, 0, HeaderLen+len(payload))
	b = append(b, Magic...)
	b = binary.LittleEndian.AppendUint32(b, Format)
	b = binary.LittleEndian.AppendUint32(b, version)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(payload))) // #nosec G115 -- payloads are Encode's, <= MaxPayload; a longer one never Opens
	return append(b, payload...)
}

// Open is the version and payload blob seals. It refuses a blob shorter
// than the header, another magic or format, a version outside [1,
// MaxVersion], a length that is not the data's and a payload over
// MaxPayload. payload is a sub-slice of blob.
func Open(blob []byte) (version uint32, payload []byte, err error) {
	if len(blob) < HeaderLen {
		return 0, nil, fmt.Errorf("state blob of %d bytes is shorter than the %d-byte header", len(blob), HeaderLen)
	}
	if string(blob[:4]) != Magic {
		return 0, nil, errors.New("state blob has a bad magic")
	}
	if f := binary.LittleEndian.Uint32(blob[4:]); f != Format {
		return 0, nil, fmt.Errorf("state blob has unknown format %d", f)
	}
	version = binary.LittleEndian.Uint32(blob[8:])
	if version < 1 || version > MaxVersion {
		return 0, nil, fmt.Errorf("state blob version %d is out of range [1, %d]", version, MaxVersion)
	}
	payload = blob[HeaderLen:]
	if n := binary.LittleEndian.Uint32(blob[12:]); uint64(n) != uint64(len(payload)) {
		return 0, nil, fmt.Errorf("state blob header length %d does not match its %d payload bytes", n, len(payload))
	}
	if len(payload) > MaxPayload {
		return 0, nil, errTooLong
	}
	return version, payload, nil
}
