// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/lang"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// The management screens (#22): one search field per screen and one group
// filter shared by the Work, Schedule and Assign windows. Everything here is
// presentation state: it is never enqueued and never saved.
const (
	mgmtWork = iota
	mgmtSchedule
	mgmtAssign
	mgmtAnimals
	mgmtScreens
)

const (
	mgmtCountW = 118 // the "N of M shown" label
	mgmtClearW = 58  // the clear button
)

// queryState is one screen's search: the field's text and its lower-cased
// copy, rebuilt only when the text changed.
type queryState struct{ text, from, lower string }

// mgmtState is the management screens' UI state: search text, the group
// filter and the group and preset toolbar.
type mgmtState struct {
	q    [mgmtScreens]queryState
	cnt  [mgmtScreens]countLabel
	name string // the group name field
	area int    // the area the bulk Area picker shows

	group uint32 // the group filter: 0 is All (work, schedule and assign share it)

	// The filter group's members as a set, rebuilt only when the groups'
	// slice or the filter changes.
	set       map[entity.EntityID]struct{}
	setGroups []pawngroup.GroupView
	setFor    uint32

	sel []entity.EntityID // the selection, reused between frames
	ids []uint64
}

// countLabel caches one "N of M shown" text.
type countLabel struct {
	shown, total int
	text         string
}

// matchQuery reports whether label contains the lower-cased query q,
// ignoring case. It never allocates.
func matchQuery(q, label string) bool {
	if q == "" {
		return true
	}
	for i := 0; i < len(label); {
		if hasFoldPrefix(label[i:], q) {
			return true
		}
		_, n := utf8.DecodeRuneInString(label[i:])
		i += n
	}
	return false
}

// hasFoldPrefix reports whether s starts with the lower-cased q, ignoring
// case.
func hasFoldPrefix(s, q string) bool {
	for q != "" {
		if s == "" {
			return false
		}
		a, n := utf8.DecodeRuneInString(s)
		b, m := utf8.DecodeRuneInString(q)
		if a != b && !foldEq(a, b) {
			return false
		}
		s, q = s[n:], q[m:]
	}
	return true
}

// foldEq reports whether a and b are in the same Unicode simple-fold class
// (so a capital sigma matches the final sigma too). It never allocates.
func foldEq(a, b rune) bool {
	for f := unicode.SimpleFold(a); f != a; f = unicode.SimpleFold(f) {
		if f == b {
			return true
		}
	}
	return false
}

// lowered is the screen's query, trimmed and lower-cased.
func (st *mgmtState) lowered(screen int) string {
	q := &st.q[screen]
	if q.from != q.text {
		q.from = q.text
		q.lower = strings.ToLower(strings.TrimSpace(q.text))
	}
	return q.lower
}

// rowShown reports whether colonist id, labelled label, passes the screen's
// search and the group filter.
func (w *Set) rowShown(screen int, id entity.EntityID, label string) bool {
	st := w.mgmt
	gs := w.sh.World().PawnGroups.Groups
	if len(gs) != len(st.setGroups) || len(gs) > 0 && &gs[0] != &st.setGroups[0] || st.setFor != st.group {
		st.setGroups, st.set = gs, nil
		if g, ok := w.groupFilter(); ok {
			st.set = make(map[entity.EntityID]struct{}, len(g.Members))
			for _, m := range g.Members {
				st.set[m] = struct{}{}
			}
		}
		st.setFor = st.group // after groupFilter: a deleted group fell back to All
	}
	if st.set != nil {
		if _, in := st.set[id]; !in {
			return false
		}
	}
	return matchQuery(st.lowered(screen), label)
}

// groupFilter is the group the filter selects. A group that no longer
// exists drops the filter back to All.
func (w *Set) groupFilter() (pawngroup.GroupView, bool) {
	st := w.mgmt
	if st.group == 0 {
		return pawngroup.GroupView{}, false
	}
	for _, g := range w.sh.World().PawnGroups.Groups {
		if g.ID == st.group {
			return g, true
		}
	}
	st.group = 0
	return pawngroup.GroupView{}, false
}

// groupSelect is the shared group filter button in r: All, then each group
// as "Name (live/total)" in id order. A click picks the next one.
func (w *Set) groupSelect(id string, r gfx.Rect) {
	st := w.mgmt
	gs := w.sh.World().PawnGroups.Groups
	cur, ok := w.groupFilter()
	label := w.sh.T("All colonists")
	if ok {
		label = groupLabel(cur)
	}
	tip := w.sh.T("Group filter\nShow only the members of one group. A click picks the next group; All shows every colonist.")
	o := uikit.BtnOpts{Tip: tip, Selected: ok}
	if len(gs) == 0 {
		o.Disabled, o.Reason = true, w.sh.T("There are no groups yet. Make one in the Assign tab.")
	}
	if w.kit().Button(id, r, gfx.Ellipsize(label, gfx.Body, float64(r.W)-12), o) && len(gs) > 0 {
		st.group = nextGroupID(gs, st.group)
	}
}

// groupLabel is "Name (live/total)".
func groupLabel(g pawngroup.GroupView) string {
	return g.Name + " (" + itoa(len(g.Members)) + "/" + itoa(g.Stored) + ")"
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	var b [20]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			return string(b[i:])
		}
	}
}

// nextGroupID is the group after cur in gs (id order): All (0) comes
// first and last.
func nextGroupID(gs []pawngroup.GroupView, cur uint32) uint32 {
	if cur == 0 {
		return gs[0].ID
	}
	for i, g := range gs {
		if g.ID == cur {
			if i+1 < len(gs) {
				return gs[i+1].ID
			}
			return 0
		}
	}
	return 0
}

// searchBar is the search field of a screen in r, its "N of M shown" label
// and a button that clears the query.
func (w *Set) searchBar(screen int, id string, r gfx.Rect, shown, total int) {
	st := w.mgmt
	q := &st.q[screen]
	fr := gfx.Rect{X: r.X, Y: r.Y, W: r.W - mgmtCountW - mgmtClearW - 8, H: r.H}
	w.kit().TextField(id, fr, &q.text, uikit.TextFieldSpec{MaxLen: 32, Placeholder: w.sh.T("Search"),
		Tip: w.sh.T("Search\nShow only the colonists whose name contains the text.")})
	c := &st.cnt[screen]
	if c.text == "" || c.shown != shown || c.total != total {
		*c = countLabel{shown: shown, total: total, text: lang.Tf(w.sh, "%d of %d shown", shown, total)}
	}
	w.kit().Label(fr.Right()+6, float32(gfx.CenterTop(float64(r.Y), float64(r.H), gfx.Body)), c.text, uikit.DimText())
	cr := gfx.Rect{X: r.Right() - mgmtClearW, Y: r.Y, W: mgmtClearW, H: r.H}
	o := uikit.BtnOpts{}
	if strings.TrimSpace(q.text) == "" {
		o.Disabled, o.Reason = true, w.sh.T("The search is empty.")
	}
	if w.kit().Button(id+".clear", cr, w.sh.T("Clear"), o) {
		q.text = ""
	}
}

// selection is the colonists the map has selected: the selection's pawns
// then the lone selected pawn, in order, without repeats, keeping only the
// living colonists of the rows. The slice is reused: copy before keeping it.
func (w *Set) selection() []entity.EntityID {
	st := w.mgmt
	st.sel = st.sel[:0]
	pawns := w.sh.Pawns()
	if p := w.sh.Env().Picks; p != nil {
		for _, id := range p.PawnIDs() {
			st.pick(pawns, id)
		}
	}
	if id, ok := w.sh.Selected(); ok {
		st.pick(pawns, id)
	}
	return st.sel
}

// pick adds id to the selection when it is a living colonist not yet in it.
func (st *mgmtState) pick(pawns []game.PawnView, id entity.EntityID) {
	for _, s := range st.sel {
		if s == id {
			return
		}
	}
	for _, p := range pawns {
		if p.ID == id {
			if p.Status != "dead" && len(st.sel) < command.MaxGroupMembers {
				st.sel = append(st.sel, id)
			}
			return
		}
	}
}

// packed is ids as the wire codec's numbers.
func (st *mgmtState) packed(ids []entity.EntityID) []uint64 {
	st.ids = st.ids[:0]
	for _, id := range ids {
		st.ids = append(st.ids, uint64(id))
	}
	return st.ids
}
