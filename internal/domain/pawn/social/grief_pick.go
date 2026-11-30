// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package social

// StrongestGrief is the relation among ks with the strongest grief (the
// first of equals); false when none grieves.
func StrongestGrief(ks []Kind) (Kind, bool) {
	best, ok := NoKind, false
	bestMood := 0
	for _, k := range ks {
		if d, has := GriefFor(k, false, false, false); has && (!ok || d.Mood < bestMood) {
			best, bestMood, ok = k, d.Mood, true
		}
	}
	return best, ok
}

// HeaviestKiller is the relation among ks with the heaviest killer opinion
// (the first of equals); false when none has one.
func HeaviestKiller(ks []Kind) (Kind, bool) {
	best, ok := NoKind, false
	var bestV int32
	for _, k := range ks {
		if v := KillerOpinion(k); v != 0 && (!ok || v < bestV) {
			best, bestV, ok = k, v, true
		}
	}
	return best, ok
}
