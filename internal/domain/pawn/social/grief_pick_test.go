// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package social

import "testing"

// TestStrongestGrief: the relation with the deepest grief wins, the first of
// equals is kept, and relations without grief are passed over.
func TestStrongestGrief(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		ks   []Kind
		want Kind
		ok   bool
	}{
		{"none", nil, NoKind, false},
		{"spouse over parent", []Kind{Parent, Spouse}, Spouse, true},
		{"equals keep the first", []Kind{Child, Spouse}, Child, true},
		{"equals keep the first, other order", []Kind{Spouse, Child}, Spouse, true},
		{"fiance over lover", []Kind{Lover, Fiance}, Fiance, true},
		{"one", []Kind{Child}, Child, true},
	} {
		got, ok := StrongestGrief(tc.ks)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: %v %v, want %v %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
	for k := Kind(0); k < NumKinds; k++ {
		d, has := GriefFor(k, false, false, false)
		got, ok := StrongestGrief([]Kind{k})
		if ok != has || has && got != k || has && d.Mood >= 0 {
			t.Errorf("kind %v alone: %v %v (grief %v %v)", k, got, ok, d, has)
		}
	}
}

// TestHeaviestKiller: the relation with the most negative killer opinion
// wins; relations without one are passed over.
func TestHeaviestKiller(t *testing.T) {
	t.Parallel()
	if k, ok := HeaviestKiller(nil); ok || k != NoKind {
		t.Fatalf("none: %v %v", k, ok)
	}
	var best Kind
	var bestV int32
	var all []Kind
	for k := Kind(0); k < NumKinds; k++ {
		all = append(all, k)
		v := KillerOpinion(k)
		got, ok := HeaviestKiller([]Kind{k})
		if ok != (v != 0) || ok && got != k {
			t.Errorf("kind %v alone: %v %v (opinion %d)", k, got, ok, v)
		}
		if v != 0 && (bestV == 0 || v < bestV) {
			best, bestV = k, v
		}
	}
	if bestV == 0 {
		t.Fatal("no relation carries a killer opinion")
	}
	if got, ok := HeaviestKiller(all); !ok || got != best {
		t.Fatalf("all kinds: %v %v, want %v", got, ok, best)
	}
}
