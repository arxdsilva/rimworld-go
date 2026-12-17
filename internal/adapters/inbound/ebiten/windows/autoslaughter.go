// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"fmt"
	"sort"
	"strconv"

	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// The auto-slaughter window (FOOD-5, MAIN_UI_SCREENS Animals): each tame
// species with a cap on adult males, adult females and young. A cap steps
// from none (-1) through 0..30 for legacy caps (original tuning);
// detailed caps use the separate editor. It
// reads WorldView.AutoSlaughter and sends SetAutoSlaughter.

const (
	AutoSlaughterBtnID   = "animals.autoslaughter"
	AutoSlaughterModalID = "colony.autoslaughter"
	autoW, autoH         = 520, 400
	autoRowH             = 52 // original tuning: room for detailed policy summaries
	autoCapMax           = 30
	autoNameW            = 150
	autoCellW            = 110
)

// AnimalDietID is a tame animal's food policy button id.
func AnimalDietID(id entity.EntityID) string {
	return "animals.diet." + strconv.FormatUint(uint64(id), 10)
}

// AutoSlaughterStepID is the - or + button of cap field (0 males, 1
// females, 2 young) of species.
func AutoSlaughterStepID(species string, field int, up bool) string {
	d := "dec"
	if up {
		d = "inc"
	}
	return "autoslaughter." + species + "." + strconv.Itoa(field) + "." + d
}

// autoRow is one species line.
type autoRow struct {
	species, label string
	caps           [3]int // males, females, combined young; -1 none
	detailed       bool
	settings       game.AutoSlaughterView
}

// AutoRows are the tame species and the capped ones, by label.
func AutoRows(tame []game.AnimalView, caps []game.AutoSlaughterView) []autoRow {
	by := map[string]*autoRow{}
	for _, an := range tame {
		if _, ok := by[an.Species]; !ok {
			by[an.Species] = &autoRow{species: an.Species, label: an.Label, caps: [3]int{-1, -1, -1}}
		}
	}
	for _, c := range caps {
		r, ok := by[c.Species]
		if !ok {
			r = &autoRow{species: c.Species, label: c.Species}
			by[c.Species] = r
		}
		r.caps = [3]int{c.MaxMales, c.MaxFemales, c.MaxYoung}
		r.detailed = c.Detailed
		r.settings = c
	}
	out := make([]autoRow, 0, len(by))
	for _, r := range by {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].label < out[j].label })
	return out
}

// StepCap is cap v moved one step: none -1 then 0..autoCapMax.
func StepCap(v int, up bool) (int, bool) {
	if up {
		return v + 1, v < autoCapMax
	}
	return v - 1, v > -1
}

// The detailed editor displays both young-sex caps in the combined-young
// column. A dash means unlimited; the order is male/female.
func detailedYoungSummary(males, females int) string {
	cap := func(v int) string {
		if v < 0 {
			return "-"
		}
		return strconv.Itoa(v)
	}
	return cap(males) + "/" + cap(females)
}

// OpenAutoSlaughter opens the auto-slaughter window.
func (w Animals) OpenAutoSlaughter() {
	if !w.live() {
		return
	}
	w.OpenKit(uikit.Modal{
		ID: AutoSlaughterModalID, Title: w.sh.T("Auto-slaughter"), W: autoW, H: autoH, Anchor: w.Anchor,
		Draw: func(body gfx.Rect) { w.autoBody(body) },
	})
}

// original tuning: row, button and label geometry for the auto-slaughter list.
func (w Animals) autoBody(body gfx.Rect) {
	hs := gfx.WithColor(gfx.Label, uikit.Heading)
	var buf [autoColN]uikit.TableCell
	list := autoListRect(body)
	list.H = max(0, list.H-32) // original tuning: navigation below the list
	for _, h := range autoColumns(w.sh) {
		w.kit().Label(autoCell(autoCells(buf[:0], list), h.ID).X, body.Y, h.Title, hs)
	}
	if w.kit().Button("autoslaughter.back", gfx.Rect{X: body.Right() - 90, Y: body.Bottom() - 24, W: 90, H: 24}, w.sh.T("Animals"), uikit.BtnOpts{Tip: w.sh.T("Back to the Animals window.")}) {
		w.CloseQuietly()
		w.Show("animals")
		return
	}
	rows := AutoRows(w.tame(), w.sh.World().AutoSlaughter)
	if len(rows) == 0 {
		w.kit().Label(body.X, body.Y+32, w.sh.T("No tame animals yet."), uikit.DimText())
		return
	}
	area := w.kit().ScrollArea("autoslaughter.list", list, float32(len(rows))*autoRowH, uikit.ScrollOpts{Step: autoRowH * 2})
	for i, row := range rows {
		y := area.View.Y + float32(i)*autoRowH - area.Off
		if y < area.View.Y || y+autoRowH > area.View.Bottom() {
			continue
		}
		cells := autoCells(buf[:0], area.View)
		sp := autoCell(cells, autoSpecies)
		w.kit().Label(sp.X, y+5, gfx.Ellipsize(row.label, gfx.Body, float64(sp.W)-32), gfx.Body)
		if w.kit().Button(AutoSlaughterDetailsID(row.species),
			gfx.Rect{X: sp.Right() - 28, Y: y, W: 24, H: 24}, "…",
			uikit.BtnOpts{Tip: w.sh.T("Detailed herd limits")}) {
			w.autoOpenDetails(row.species)
			return
		}
		for f := 0; f < 3; f++ {
			x := cells[1+f].R.X
			text := w.sh.T("none")
			if row.detailed && f == 2 {
				text = detailedYoungSummary(row.settings.MaxYoungMales, row.settings.MaxYoungFemales)
			} else if row.caps[f] >= 0 {
				text = fmt.Sprint(row.caps[f])
			}
			for j, up := range []bool{false, true} {
				nv, ok := StepCap(row.caps[f], up)
				bx := x + float32(j)*(autoCellW-26)
				if w.kit().Button(AutoSlaughterStepID(row.species, f, up), gfx.Rect{X: bx, Y: y, W: 24, H: 24}, map[bool]string{false: "-", true: "+"}[up],
					uikit.BtnOpts{Disabled: !ok || row.detailed, Reason: w.sh.T("Use detailed herd limits")}) {
					c := row.caps
					c[f] = nv
					w.sh.Enqueue(command.Command{Kind: command.SetAutoSlaughter, Name: row.species, X: c[0], Y: c[1], X2: c[2]})
				}
			}
			w.kit().Label(x+28, y+5, uikit.FitText(text, gfx.Body, autoCellW-56), gfx.Body)
			if row.detailed {
				w.kit().Tip(AutoSlaughterStepID(row.species, f, true)+".value", gfx.Rect{X: x + 28, Y: y, W: autoCellW - 56, H: 24}, text)
			}
		}
		if row.detailed {
			allow := func(v bool) string {
				if v {
					return w.sh.T("On")
				}
				return w.sh.T("Off")
			}
			total := autoCapText(w.sh, row.settings.MaxTotal)
			summary := w.sh.Tf("Total: %s    Allow pregnant: %s    Allow bonded: %s", total, allow(row.settings.AllowPregnant), allow(row.settings.AllowBonded))
			w.kit().Label(sp.X, y+29, gfx.Ellipsize(summary, gfx.Body, float64(area.View.W)), uikit.DimText())
			w.kit().Tip(AutoSlaughterDetailsID(row.species)+".summary", gfx.Rect{X: sp.X, Y: y + 27, W: area.View.W, H: 20}, summary)
		}
	}
}

// The auto-slaughter columns' ids.
const (
	autoSpecies = "species"
	autoMales   = "males"
	autoFemales = "females"
	autoYoung   = "young"

	autoColN = 4
)

// autoColumns declares the window's columns; the header reads its titles.
func autoColumns(sh interface{ T(string) string }) [autoColN]uikit.TableCol {
	return [autoColN]uikit.TableCol{
		{ID: autoSpecies, Title: sh.T("Species")}, {ID: autoMales, Title: sh.T("Males")},
		{ID: autoFemales, Title: sh.T("Females")}, {ID: autoYoung, Title: sh.T("Young")},
	}
}

// autoListRect is the rows' list: the body below the 28 px header.
func autoListRect(body gfx.Rect) gfx.Rect {
	return gfx.Rect{X: body.X, Y: body.Y + 28, W: body.W, H: body.H - 28}
}

// autoCells places a row's cells in the list: the species name, then the
// three cap fields (each holds its two step buttons and the value).
func autoCells(dst []uikit.TableCell, list gfx.Rect) []uikit.TableCell {
	dst = append(dst, uikit.TableCell{Col: autoSpecies, R: gfx.Rect{X: list.X, Y: list.Y, W: autoNameW - 8, H: 24}})
	for f, id := range [3]string{autoMales, autoFemales, autoYoung} {
		dst = append(dst, uikit.TableCell{Col: id, R: gfx.Rect{X: list.X + autoNameW + float32(f)*autoCellW, Y: list.Y, W: autoCellW, H: 24}})
	}
	return dst
}

// autoCell is the rect of column id among cells.
func autoCell(cells []uikit.TableCell, id string) gfx.Rect {
	for _, c := range cells {
		if c.Col == id {
			return c.R
		}
	}
	return gfx.Rect{}
}
