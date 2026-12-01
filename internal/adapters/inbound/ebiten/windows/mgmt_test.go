// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"strconv"
	"testing"

	"rimworld-go/internal/application/game/pawngroup"
)

func TestMatchQuery(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		q, label string
		want     bool
	}{
		{"", "anyone", true},
		{"ada", "Ada Vell", true},
		{"vel", "Ada Vell", true},
		{"ll", "Ada Vell", true},
		{"lll", "Ada Vell", false},
		{"ada vell x", "Ada Vell", false},
		{"é", "Zoé", true},
		{"zoe", "Zoé", false},
		{"x", "", false},
		{"σ", "Νίκος", true},
		{"ς", "ΝΙΚΟΣ", true},
	} {
		if got := matchQuery(c.q, c.label); got != c.want {
			t.Errorf("matchQuery(%q, %q) = %v, want %v", c.q, c.label, got, c.want)
		}
	}
}

// C6: filtering 500 labels allocates nothing.
func TestRowFilterNoAllocs(t *testing.T) {
	labels := make([]string, 500)
	for i := range labels {
		labels[i] = "Colonist Number " + strconv.Itoa(i) + " Vell"
	}
	hits := 0
	if n := testing.AllocsPerRun(20, func() {
		hits = 0
		for _, l := range labels {
			if matchQuery("number 4", l) {
				hits++
			}
		}
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
	if hits != 111 { // 4, 40-49, 400-499
		t.Fatalf("hits %d", hits)
	}
}

func TestNextGroupIDCycles(t *testing.T) {
	t.Parallel()
	gs := []pawngroup.GroupView{{ID: 3}, {ID: 7}}
	if nextGroupID(gs, 0) != 3 || nextGroupID(gs, 3) != 7 || nextGroupID(gs, 7) != 0 || nextGroupID(gs, 99) != 0 {
		t.Fatal("All, 3, 7, All; an unknown id goes to All")
	}
}

func TestItoa(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 7, 10, 1024, -35} {
		if got := itoa(n); got != strconv.Itoa(n) {
			t.Errorf("itoa(%d) = %q", n, got)
		}
	}
}

func TestMgmtLowerIsCached(t *testing.T) {
	t.Parallel()
	st := &mgmtState{}
	st.q[mgmtWork].text = "  ABc "
	if st.lowered(mgmtWork) != "abc" {
		t.Fatal("trimmed and lower-cased")
	}
	st.q[mgmtWork].text = "X"
	if st.lowered(mgmtWork) != "x" || st.lowered(mgmtSchedule) != "" {
		t.Fatal("each screen has its own query")
	}
}
