// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"testing"

	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game"
)

// speciesShell labels an animal with its species, as the root does.
type speciesShell struct{ *fakeShell }

func (speciesShell) AnimalLabel(an game.AnimalView) string { return an.Label }

func animalsWindow(wild bool) (*speciesShell, *Set) {
	fs := &fakeShell{}
	fs.kit = uikit.New(fakeHost{fs})
	sh := &speciesShell{fs}
	w := New(sh)
	fs.env.Game = wildReader{rows: []game.WildlifeRow{{Species: "deer", Label: "Deer"}, {Species: "boar", Label: "Wild boar"}, {Species: "fox", Label: "Fox"}}}
	fs.world.Animals = []game.AnimalView{
		{ID: 1, Name: "Rex", Label: "Husky", Tame: true},
		{ID: 2, Name: "Bessie", Label: "Cow", Tame: true},
		{ID: 3, Name: "Dolly", Label: "Husky", Tame: true},
		{ID: 4, Name: "Wild", Label: "Cow"},
	}
	w.Open, w.Mode, w.Wild = true, "animals", wild
	return sh, w
}

// C4: the search filters the tame list by name or species and the wild list
// by species, whatever the case, and is never sent.
func TestAnimalsSearch(t *testing.T) {
	t.Parallel()
	sh, w := animalsWindow(false)
	a := w.Animals()
	if len(a.tameShown()) != 3 {
		t.Fatalf("no filter: %d", len(a.tameShown()))
	}
	w.mgmt.q[mgmtAnimals].text = "HUSK"
	if got := a.tameShown(); len(got) != 2 || got[0].ID != 1 || got[1].ID != 3 {
		t.Fatalf("species: %+v", got)
	}
	w.mgmt.q[mgmtAnimals].text = "bess"
	if got := a.tameShown(); len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("name: %+v", got)
	}
	sh.kit.Begin()
	a.Declare(0, 0)
	if got := w.mgmt.cnt[mgmtAnimals].text; got != "1 of 3 shown" {
		t.Fatalf("count %q", got)
	}
	if len(a.tame()) != 3 {
		t.Fatal("the raw list is whole: auto-slaughter reads it")
	}

	w.Wild = true
	w.mgmt.q[mgmtAnimals].text = "BOAR"
	if got := a.wildShown(); len(got) != 1 || got[0].Species != "boar" {
		t.Fatalf("wild: %+v", got)
	}
	w.mgmt.q[mgmtAnimals].text = ""
	if len(a.wildShown()) != 3 {
		t.Fatal("wild, no filter")
	}
	w.mgmt.q[mgmtAnimals].text = "zzz"
	sh.kit.Begin()
	a.Declare(0, 0)
	if len(a.wildShown()) != 0 || len(a.wildButtons(w.Rect())) != 0 {
		t.Fatal("no match: no wild row, no button")
	}
	if len(sh.cmds) != 0 {
		t.Fatalf("a search is never sent: %+v", sh.cmds)
	}
}

// An empty list says "no matches" when the search hid animals, and the plain
// empty text only when there are none.
func TestAnimalsEmptyMessage(t *testing.T) {
	t.Parallel()
	_, w := animalsWindow(false)
	a := w.Animals()
	w.mgmt.q[mgmtAnimals].text = "zzzz"
	if got := a.emptyMsg(); got != "No tame animals match the search." {
		t.Fatalf("tame: %q", got)
	}
	a.Wild = true
	if got := a.emptyMsg(); got != "No wild animals match the search." {
		t.Fatalf("wild: %q", got)
	}
}
