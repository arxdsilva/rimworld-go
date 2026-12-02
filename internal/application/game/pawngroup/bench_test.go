// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package pawngroup

import (
	"strconv"
	"testing"

	"rimworld-go/internal/domain/sim/command"
)

// bigBook is n groups of 500 members each (ids 1..500) over h.
func bigBook(n int) (*Book, Host) {
	col := newColony()
	h := col.host()
	all := make([]uint64, 500)
	for i := range all {
		all[i] = uint64(i + 1)
	}
	b := &Book{}
	for i := 0; i < n; i++ {
		create(b, h, "group"+strconv.Itoa(i), all...)
	}
	return b, h
}

func BenchmarkApplyPreset500(bm *testing.B) {
	b, h := bigBook(1)
	savePreset(b, h, 1, 0, "p")
	bm.ReportAllocs()
	bm.ResetTimer()
	for i := 0; i < bm.N; i++ {
		if len(applyGroup(b, h, command.ApplyWorkPreset, 1, 1)) == 0 {
			bm.Fatal("empty expansion")
		}
	}
}

func BenchmarkView32x500(bm *testing.B) {
	b, h := bigBook(MaxGroups)
	bm.ReportAllocs()
	bm.ResetTimer()
	for i := 0; i < bm.N; i++ {
		if len(b.View(h).Groups) != MaxGroups {
			bm.Fatal("short view")
		}
	}
}

func TestApplyAllocsBounded(t *testing.T) {
	b, h := bigBook(1)
	c := command.Command{Kind: command.ApplyToPawns, Mode: command.ApplyMedical, Index: 1, Count: 1}
	if n := testing.AllocsPerRun(20, func() { b.Apply(c, h) }); n > 3 {
		t.Fatalf("500-member ApplyMedical allocs = %v, want <= 3", n)
	}
}
