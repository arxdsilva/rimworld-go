// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"math"
	"strconv"

	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
)

const AutoSlaughterDetailModalID = "colony.autoslaughter.details"

func AutoSlaughterDetailsID(species string) string {
	return "autoslaughter." + species + ".details"
}

func AutoSlaughterDetailStepID(species string, field int, up bool) string {
	d := "dec"
	if up {
		d = "inc"
	}
	return "autoslaughter.detail." + species + "." + strconv.Itoa(field) + "." + d
}

func autoDetailedCaps(c game.AutoSlaughterView) [5]int {
	return [5]int{c.MaxTotal, c.MaxMales, c.MaxFemales, c.MaxYoungMales, c.MaxYoungFemales}
}

// The detailed editor accepts herd sizes above the legacy table's cap.
func stepDetailedCap(v int, up bool) (int, bool) {
	if up {
		if v >= math.MaxInt {
			return v, false
		}
		return v + 1, true
	}
	if v <= -1 {
		return v, false
	}
	return v - 1, true
}

func autoDetailedCommand(species string, c game.AutoSlaughterView) command.Command {
	limits := autoDetailedCaps(c)
	return command.Command{
		Kind: command.SetAutoSlaughter, Name: species, Mode: 1,
		Count: limits[0], X: limits[1], Y: limits[2], X2: limits[3], Y2: limits[4],
		Enabled: c.AllowPregnant, Queue: c.AllowBonded,
	}
}

func (w Animals) autoOpenDetails(species string) {
	w.OpenKit(uikit.Modal{
		ID: AutoSlaughterDetailModalID, Title: w.sh.T("Detailed herd limits"),
		W: autoW, H: autoH, Anchor: w.Anchor,
		Draw: func(body gfx.Rect) { w.autoDetailBody(body, species) },
	})
}

func (w Animals) autoDetailBody(body gfx.Rect, species string) {
	if w.kit().Button("autoslaughter.details.back",
		gfx.Rect{X: body.Right() - 85, Y: body.Y - 2, W: 85, H: 24},
		w.sh.T("Back"), uikit.BtnOpts{}) {
		w.OpenAutoSlaughter()
		return
	}

	var selected autoRow
	found := false
	for _, r := range AutoRows(w.tame(), w.sh.World().AutoSlaughter) {
		if r.species == species {
			selected, found = r, true
			break
		}
	}
	if !found {
		return
	}
	w.kit().Label(body.X, body.Y+5, selected.label, gfx.Label)

	if !selected.detailed {
		w.kit().Label(body.X, body.Y+56,
			w.sh.T("Start detailed limits with a cap equal to today's herd size."), gfx.Body)
		blocked := selected.caps[2] >= 0
		if blocked {
			w.kit().Label(body.X, body.Y+85,
				w.sh.T("Clear the combined young limit first to keep its existing protection."), uikit.DimText())
		}
		if w.kit().Button(AutoSlaughterDetailStepID(species, 0, true),
			gfx.Rect{X: body.X, Y: body.Y + 126, W: 290, H: 28},
			w.sh.T("Start detailed limits at current herd size"),
			uikit.BtnOpts{Disabled: blocked, Reason: w.sh.T("Clear combined young limit first")}) {
			current := 0
			for _, a := range w.tame() {
				if a.Species == species {
					current++
				}
			}
			w.sh.Enqueue(command.Command{
				Kind: command.SetAutoSlaughter, Name: species, Mode: 1,
				Count: current, X: selected.caps[0], Y: selected.caps[1],
				X2: -1, Y2: -1,
			})
		}
		return
	}

	c := selected.settings
	// wiki: Animal husbandry (FOOD-3). Five independent caps and two
	// protection switches; original tuning for their layout coordinates.
	limits := autoDetailedCaps(c)
	labels := [5]string{
		w.sh.T("Total"), w.sh.T("Males"), w.sh.T("Females"),
		w.sh.T("Young males"), w.sh.T("Young females"),
	}
	for field, label := range labels {
		y := body.Y + 35 + float32(field)*34
		w.kit().Label(body.X, y+5, label, gfx.Body)
		value := w.sh.T("none")
		if limits[field] >= 0 {
			value = strconv.Itoa(limits[field])
		}
		w.kit().Label(body.X+326, y+5, value, gfx.Body)
		for j, up := range []bool{false, true} {
			next, ok := stepDetailedCap(limits[field], up)
			buttonLabel := "-"
			if up {
				buttonLabel = "+"
			}
			if w.kit().Button(AutoSlaughterDetailStepID(species, field, up),
				gfx.Rect{X: body.X + 240 + float32(j)*44, Y: y, W: 28, H: 24},
				buttonLabel, uikit.BtnOpts{Disabled: !ok, Reason: w.sh.T("limit")}) {
				limits[field] = next
				c.MaxTotal, c.MaxMales, c.MaxFemales = limits[0], limits[1], limits[2]
				c.MaxYoungMales, c.MaxYoungFemales = limits[3], limits[4]
				w.sh.Enqueue(autoDetailedCommand(species, c))
			}
		}
	}
	for i, choice := range []struct {
		id    string
		label string
		value bool
	}{
		{"pregnant", w.sh.T("Allow pregnant"), c.AllowPregnant},
		{"bonded", w.sh.T("Allow bonded"), c.AllowBonded},
	} {
		y := body.Y + 220 + float32(i)*36
		label := w.sh.T("Off")
		if choice.value {
			label = w.sh.T("On")
		}
		if w.kit().Button("autoslaughter.detail."+species+"."+choice.id,
			gfx.Rect{X: body.X + 240, Y: y, W: 94, H: 28}, label,
			uikit.BtnOpts{Selected: choice.value, Tip: choice.label}) {
			if i == 0 {
				c.AllowPregnant = !c.AllowPregnant
			} else {
				c.AllowBonded = !c.AllowBonded
			}
			w.sh.Enqueue(autoDetailedCommand(species, c))
		}
		w.kit().Label(body.X, y+6, choice.label, gfx.Body)
	}
}
