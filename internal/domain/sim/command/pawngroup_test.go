// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package command

import (
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// TestPawnGroupKindsAppended: the pawn-group kinds come right after
// ScriptAction, whose number (as on the commit before them) does not move,
// and each mode block counts from zero in contract order.
func TestPawnGroupKindsAppended(t *testing.T) {
	const scriptAction = Kind(184) // ScriptAction's number at 76566b7ed, before #22
	if ScriptAction != scriptAction {
		t.Fatalf("ScriptAction = %d, want %d (an existing kind moved)", ScriptAction, scriptAction)
	}
	if got := []Kind{EditPawnGroup, EditWorkPreset, ApplyToPawns}; !slices.Equal(got, []Kind{scriptAction + 1, scriptAction + 2, scriptAction + 3}) {
		t.Fatalf("new kinds = %v, want %d, %d, %d", got, scriptAction+1, scriptAction+2, scriptAction+3)
	}
	modes := [][]uint8{
		{GroupCreate, GroupRename, GroupDelete, GroupSetMembers},
		{PresetSave, PresetRename, PresetDelete},
		{ApplyWorkPreset, ApplySchedule, ApplyArea, ApplyOutfit, ApplyFood, ApplyMedical},
	}
	for b, block := range modes {
		for i, m := range block {
			if int(m) != i {
				t.Errorf("mode block %d entry %d = %d, want %d", b, i, m, i)
			}
		}
	}
}

func TestPackIDs(t *testing.T) {
	if got := PackIDs(nil); got != "" {
		t.Fatalf("PackIDs(nil) = %q, want empty", got)
	}
	if got := PackIDs([]uint64{7, 42, 18446744073709551615}); got != "7,42,18446744073709551615" {
		t.Fatalf("PackIDs = %q", got)
	}
	for _, ids := range [][]uint64{{1}, {3, 1, 2}, {9, 8, 7, 6}} {
		got, ok := UnpackIDs(PackIDs(ids))
		if !ok || !slices.Equal(got, ids) {
			t.Errorf("round trip %v = %v, %v", ids, got, ok)
		}
	}
	if got, ok := UnpackIDs(""); !ok || got == nil || len(got) != 0 {
		t.Fatalf("UnpackIDs(\"\") = %#v, %v, want an empty slice and true", got, ok)
	}
	// Duplicates drop and the first occurrence keeps its place.
	if got, ok := UnpackIDs("5,3,5,1,3"); !ok || !slices.Equal(got, []uint64{5, 3, 1}) {
		t.Fatalf("UnpackIDs dedup = %v, %v", got, ok)
	}
	max := make([]uint64, MaxGroupMembers)
	for i := range max {
		max[i] = uint64(i + 1)
	}
	if got, ok := UnpackIDs(PackIDs(max)); !ok || len(got) != MaxGroupMembers {
		t.Fatalf("UnpackIDs at the cap: %d ids, %v", len(got), ok)
	}
	// The cap counts tokens before de-duplication.
	dup := strings.TrimSuffix(strings.Repeat("1,", MaxGroupMembers+1), ",")
	bad := []string{
		"0", "1,0", "00", ",", "1,", ",1", "1,,2", "-1", "+1", " 1", "1 ", "a",
		"1;2", "1\n2", "18446744073709551616", "0x10", "1.5", "٣",
		PackIDs(append(max, MaxGroupMembers+1)), dup,
	}
	for _, s := range bad {
		if got, ok := UnpackIDs(s); ok || got != nil {
			t.Errorf("UnpackIDs(%.40q) = %v, %v, want nil, false", s, got, ok)
		}
	}
}

func TestNormalGroupName(t *testing.T) {
	good := map[string]string{
		"Miners":                            "Miners",
		"  Night shift \t":                  "Night shift",
		"Équipe d'été":                      "Équipe d'été",
		strings.Repeat("é", 24):             strings.Repeat("é", 24),
		" " + strings.Repeat("x", 24) + " ": strings.Repeat("x", 24),
	}
	for in, want := range good {
		if got, ok := NormalGroupName(in); !ok || got != want {
			t.Errorf("NormalGroupName(%q) = %q, %v, want %q", in, got, ok, want)
		}
	}
	bad := []string{
		"", "   ", "\t\n", strings.Repeat("x", 25), strings.Repeat("é", 25),
		"a\nb", "a\rb", "a\tb", "a\x00b", "a\x7fb", "a\u0085b", "\xff", "ok\xc3",
	}
	for _, s := range bad {
		if got, ok := NormalGroupName(s); ok || got != "" {
			t.Errorf("NormalGroupName(%q) = %q, %v, want \"\", false", s, got, ok)
		}
	}
}

func TestGroupPayload(t *testing.T) {
	p := GroupPayload("Cooks", []uint64{4, 2})
	if p != "Cooks\n4,2" {
		t.Fatalf("GroupPayload = %q", p)
	}
	name, ids, ok := UnpackGroupPayload(p)
	if !ok || name != "Cooks" || !slices.Equal(ids, []uint64{4, 2}) {
		t.Fatalf("UnpackGroupPayload = %q, %v, %v", name, ids, ok)
	}
	// No members yet is a valid group; the name comes back normalised.
	name, ids, ok = UnpackGroupPayload(GroupPayload(" Empty ", nil))
	if !ok || name != "Empty" || ids == nil || len(ids) != 0 {
		t.Fatalf("empty group = %q, %#v, %v", name, ids, ok)
	}
	bad := []string{
		"", "Cooks", "\n1,2", "  \n1", strings.Repeat("x", 25) + "\n1",
		"Co\tks\n1", "Cooks\n0", "Cooks\n1,a",
		GroupPayload("a\nb", []uint64{1}), GroupPayload("a\n", nil), GroupPayload("a\n5", []uint64{6}),
	}
	for _, s := range bad {
		if name, ids, ok := UnpackGroupPayload(s); ok || name != "" || ids != nil {
			t.Errorf("UnpackGroupPayload(%q) = %q, %v, %v, want rejected", s, name, ids, ok)
		}
	}
}

// FuzzUnpackGroupPayload: no input panics, and what it accepts is a
// normal name with at most MaxGroupMembers distinct nonzero ids that packs
// back to the same values.
func FuzzUnpackGroupPayload(f *testing.F) {
	for _, s := range []string{"", "a\n", "Cooks\n4,2", "a\n1,1,0", "x\n18446744073709551615", "\n", "é\n1,,2", "a\nb\n1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		name, ids, ok := UnpackGroupPayload(s)
		if !ok {
			if name != "" || ids != nil {
				t.Fatalf("rejected %q but returned %q, %v", s, name, ids)
			}
			return
		}
		if n, nok := NormalGroupName(name); !nok || n != name || !utf8.ValidString(name) {
			t.Fatalf("accepted %q with a name that is not normal: %q", s, name)
		}
		if strings.ContainsFunc(name, unicode.IsControl) {
			t.Fatalf("control rune in %q", name)
		}
		if len(ids) > MaxGroupMembers {
			t.Fatalf("%d ids over the cap", len(ids))
		}
		seen := map[uint64]bool{}
		for _, id := range ids {
			if id == 0 || seen[id] {
				t.Fatalf("bad id %d in %v", id, ids)
			}
			seen[id] = true
		}
		n2, ids2, ok2 := UnpackGroupPayload(GroupPayload(name, ids))
		if !ok2 || n2 != name || !slices.Equal(ids2, ids) {
			t.Fatalf("re-pack of %q: %q, %v, %v", s, n2, ids2, ok2)
		}
	})
}
