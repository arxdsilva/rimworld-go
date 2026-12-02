// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package command

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Pawn-group payload bounds (#22): what EditPawnGroup and ApplyToPawns
// accept in Command.Name.
const (
	MaxGroupMembers   = 1024 // ids in one packed list, counted before de-duplication
	MaxGroupNameRunes = 24   // runes in a group or preset name, after trimming
)

// NormalGroupName is s with surrounding white space trimmed; ok is false
// when that is empty, longer than MaxGroupNameRunes runes, not valid UTF-8,
// or holds a control rune (a line break or tab included).
func NormalGroupName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxGroupNameRunes ||
		strings.ContainsFunc(s, unicode.IsControl) {
		return "", false
	}
	return s, true
}

// PackIDs writes ids as decimal numbers joined by commas ("" for none).
// It writes what it is given; UnpackIDs is the side that checks.
func PackIDs(ids []uint64) string {
	b := make([]byte, 0, len(ids)*4)
	for i, id := range ids {
		if i > 0 {
			b = append(b, ',')
		}
		b = strconv.AppendUint(b, id, 10)
	}
	return string(b)
}

// UnpackIDs reads a PackIDs list. "" is no ids (an empty slice, ok). It
// rejects (nil, false) an empty item, anything but ASCII digits, 0, a
// number over uint64 and more than MaxGroupMembers items; a repeated id is
// dropped and its first occurrence keeps its place.
func UnpackIDs(s string) ([]uint64, bool) {
	if s == "" {
		return []uint64{}, true
	}
	n := strings.Count(s, ",") + 1
	if n > MaxGroupMembers {
		return nil, false
	}
	out := make([]uint64, 0, n)
	seen := make(map[uint64]struct{}, n)
	for item := range strings.SplitSeq(s, ",") {
		id, ok := parseID(item)
		if !ok {
			return nil, false
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, true
}

// parseID is one nonzero decimal id of ASCII digits only.
func parseID(s string) (uint64, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	id, err := strconv.ParseUint(s, 10, 64)
	return id, err == nil && id != 0
}

// GroupPayload packs GroupCreate's name and members into Command.Name:
// name, a line break, then PackIDs(ids). A name holding a line break makes
// a payload UnpackGroupPayload rejects.
func GroupPayload(name string, ids []uint64) string { return name + "\n" + PackIDs(ids) }

// UnpackGroupPayload splits a GroupPayload at its first line break. The
// name comes back normalised (NormalGroupName); ok is false (and the other
// results zero) when the name or the ids are rejected.
func UnpackGroupPayload(s string) (name string, ids []uint64, ok bool) {
	raw, list, found := strings.Cut(s, "\n")
	if !found {
		return "", nil, false
	}
	if name, ok = NormalGroupName(raw); !ok {
		return "", nil, false
	}
	if ids, ok = UnpackIDs(list); !ok {
		return "", nil, false
	}
	return name, ids, true
}
