// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package windows

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	ebiten "github.com/hajimehoshi/ebiten/v2"

	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/hudlayout"
	"rimworld-go/internal/adapters/inbound/ebiten/lang"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"rimworld-go/internal/application/game"
	"rimworld-go/internal/domain/sim/command"
)

// Animals tab: the colony's tame animals, with slaughter and release.

const animalRowH = 30

func (w Animals) tame() []game.AnimalView {
	var out []game.AnimalView
	for _, an := range w.sh.World().Animals {
		if an.Tame {
			out = append(out, an)
		}
	}
	return out
}

// Column x offsets (px from the panel's left) of the Colony list.
const (
	colName    = 52
	colSpecies = 134
	colSex     = 232
	colAge     = 258
	colFood    = 322
	colProduct = 396
	colPreg    = 468
	colHealth  = 512
	colMaster  = 558 // a dropdown button (PLAY-015)
	colFollow  = 650 // follows its drafted master
	colArea    = 706 // area dropdown, or the pen's name
	colTrain   = 828
	colDoing   = 932
	colBtn     = 1040         // Slaughter, then Release
	colDiet    = colBtn + 202 // FOOD-5: the food policy button
	dietW      = 120
)

const animalsRowTop = 60 // Colony list: pad 18, the 24-high button row, the column heads

// The Wild list (UIS-064) is WildW wide with a WildHeadH header; its rows are
// species, drawn by wildRowRect. x offsets from the window's left:
const (
	wildIconX    = 16
	wildLabelX   = 50
	wildCountX   = 164
	wildTameX    = 204
	wildWarnX    = 284
	wildBtnGap   = 4
	wildHuntW    = 66
	wildTameW    = 70
	wildCancelW  = 54
	wildPad      = 6 // between the buttons and the scroll bar
	wildScrollID = "animals.wild.scroll"
)

// animalCol is a column of the Colony or Wild list that is left out when
// the window is narrow: its x in the full layout (the constants above) and
// its width.
type animalCol struct {
	id   string
	x, w int
}

// The columns left out first when the window is narrower than the full
// layout, in that order, and the full layouts' widths (right padding
// included). The ones kept are the ones the buttons need.
var (
	colonyDrops = []animalCol{{cDoing, colDoing, colBtn - colDoing}, {cTrain, colTrain, colDoing - colTrain}, {cPreg, colPreg, colHealth - colPreg},
		{cProduct, colProduct, colPreg - colProduct}, {cAge, colAge, colFood - colAge}, {cSex, colSex, colAge - colSex}, {cDiet, colDiet, dietW + 6}}
)

const (
	colonyFullW = colDiet + dietW + 12
)

// animalCols are the columns of a list left out to fit a window.
type animalCols []animalCol

// animalColsFor is the columns the Colony (or Wild) list leaves out in a
// window w px wide.
func animalColsFor(w float32, wild bool) animalCols {
	if wild {
		return nil // UIS-064: the Wild list is WildW wide and keeps one column set
	}
	drops, full := colonyDrops, colonyFullW
	var out animalCols
	for _, d := range drops {
		if float32(full) <= w {
			break
		}
		out = append(out, d)
		full -= d.w
	}
	return out
}

// shown reports the column at full-layout x is kept.
func (c animalCols) shown(x int) bool {
	for _, h := range c {
		if h.x == x {
			return false
		}
	}
	return true
}

// at is the x of the column at full-layout x once the left-out columns
// before it are gone.
func (c animalCols) at(x int) int {
	out := x
	for _, h := range c {
		if h.x < x {
			out -= h.w
		}
	}
	return out
}

// want is the Animals (or Wildlife) window's wanted size: the full
// layout, and a row per tame animal or wild species.
func (w Animals) want() (float32, float32) {
	if w.Wild { // UIS-064: 515 wide, down to the tab bar (the layout caps the height)
		_, sh := w.sh.Size()
		return hudlayout.WildW, float32(sh)
	}
	rows := 0
	if w.live() {
		rows = len(w.tame())
	}
	return float32(colonyFullW), float32(max(160, animalsRowTop+rows*animalRowH+hudlayout.WindowPad))
}

// wildlife is the game's wild species list, read again only when the
// simulation tick moves.
func (w Animals) wildlife() []game.WildlifeRow {
	if !w.live() {
		return nil
	}
	t := w.sh.Tick()
	if !w.wildRead || t != w.wildTick {
		w.wildRows, w.wildTick, w.wildRead = w.sh.Env().Game.Wildlife(), t, true
	}
	return w.wildRows
}

// tameShown is the tame animals that pass the search (name or species).
func (w Animals) tameShown() []game.AnimalView {
	all := w.tame()
	q := w.mgmt.lowered(mgmtAnimals)
	if q == "" {
		return all
	}
	out := all[:0:0]
	for _, an := range all {
		if matchQuery(q, an.Name) || matchQuery(q, w.sh.AnimalLabel(an)) {
			out = append(out, an)
		}
	}
	return out
}

// wildShown is the wild species rows that pass the search.
func (w Animals) wildShown() []game.WildlifeRow {
	all := w.wildlife()
	q := w.mgmt.lowered(mgmtAnimals)
	if q == "" {
		return all
	}
	var out []game.WildlifeRow
	for _, r := range all {
		if matchQuery(q, r.Label) || matchQuery(q, r.Species) {
			out = append(out, r)
		}
	}
	return out
}

// emptyMsg is the text of an empty list: no matches when the search hid
// the raw list's animals, the plain empty text when there are none.
func (w Animals) emptyMsg() string {
	switch {
	case w.Wild && len(w.wildlife()) > 0:
		return w.sh.T("No wild animals match the search.")
	case w.Wild:
		return w.sh.T("No wild animals in sight.")
	case len(w.tame()) > 0:
		return w.sh.T("No tame animals match the search.")
	}
	return w.sh.T("No tame animals yet.")
}

// animalSearchRect is the search's place in the header row, or empty when
// the window is too narrow for it. The Wild list's header is short, so it
// gets the bare field.
func (w Animals) animalSearchRect(r uikit.Button) gfx.Rect {
	y := w.headBtnY(r)
	if w.Wild {
		return gfx.Rect{X: r.X + 170, Y: y, W: r.W - 192 - 8 - 170, H: 24}
	}
	room := r.W - 340 - hudlayout.WindowPad - 220 // the title keeps 220 px
	if room < 260 {
		return gfx.Rect{}
	}
	bw := min(room, 380)
	return gfx.Rect{X: r.X + r.W - 340 - bw, Y: y, W: bw, H: 24}
}

// declareSearch declares the search field of the open list.
func (w Animals) declareSearch() {
	r := w.Rect()
	sr := w.animalSearchRect(r)
	if sr.Empty() {
		return
	}
	defer leaveTabOrder(w.kit(), len(w.kit().Cur))
	if w.Wild {
		w.kit().TextField("animals.search", sr, &w.mgmt.q[mgmtAnimals].text, uikit.TextFieldSpec{MaxLen: 32, Placeholder: w.sh.T("Search"),
			Tip: w.sh.T("Search\nShow only the wild species whose name contains the text.")})
		return
	}
	w.searchBar(mgmtAnimals, "animals.search", sr, len(w.tameShown()), len(w.tame()))
}

// WildRow is the Wild list's row of a species.
func (w Animals) WildRow(species string) (game.WildlifeRow, bool) {
	for _, r := range w.wildlife() {
		if r.Species == species {
			return r, true
		}
	}
	return game.WildlifeRow{}, false
}

func (w Animals) Buttons() []uikit.Button {
	r := w.Rect()
	cols := animalColsFor(r.W, w.Wild)
	hy := w.headBtnY(r)
	win := gfx.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
	var buf [colonyColN]uikit.TableCell
	out := []uikit.Button{
		{ID: "animals.view.colony", Label: w.sh.T("Colony"), X: r.X + r.W - 192, Y: hy, W: 84, H: 24, Selected: !w.Wild,
			Tip: w.sh.T("Colony animals\nTame with Architect > Orders > Tame (hunters do it). Handle work tames, trains, milks and shears; pens keep animals in place. Pick a master and training in the inspector.")},
		{ID: "animals.view.wild", Label: w.sh.T("Wild"), X: r.X + r.W - 102, Y: hy, W: 84, H: 24, Selected: w.Wild,
			Tip: w.sh.T("Wild animals\nWild animals on the map. Click a row to look at one; Hunt all marks every animal of it, Tame one marks a single animal.")},
	}
	if !w.Wild {
		out = append(out, uikit.Button{ID: AutoSlaughterBtnID, Label: w.sh.T("Auto-slaughter"), X: r.X + r.W - 332, Y: hy, W: 130, H: 24,
			Tip: w.sh.T("Auto-slaughter\nKeep each tame species at a herd size: handlers slaughter the surplus once a day.")})
	}
	if w.Wild {
		return append(out, w.wildButtons(r)...)
	}
	for i, an := range w.tameShown() {
		y := r.Y + animalsRowTop + float32(i*animalRowH)
		if y+animalRowH > r.Y+r.H {
			break
		}
		cells := colonyCellsFor(buf[:0], win, cols, i)
		id := strconv.FormatUint(uint64(an.ID), 10)
		slaughter := w.sh.T("Slaughter")
		if an.Designated {
			slaughter = w.sh.T("Spare")
		}
		out = append(out,
			uikit.Button{ID: "animals.master." + id, Label: AnimalMasterCell(an), X: colonyCell(cells, cMaster).X, Y: y, W: 88, H: 24,
				Tip: w.sh.T("Master\nPick the colonist who handles this animal.")},
			uikit.Button{ID: "animals.slaughter." + id, Label: slaughter, X: colonyCell(cells, cActions).X, Y: y, W: 100, H: 24, Selected: an.Designated},
			uikit.Button{ID: "animals.release." + id, Label: w.sh.T("Release"), X: colonyCell(cells, cActions).X + 106, Y: y, W: 90, H: 24},
		)
		if diet := colonyCell(cells, cDiet); !diet.Empty() {
			label := an.FoodPolicy
			if label == "" {
				label = "-"
			}
			out = append(out, uikit.Button{ID: AnimalDietID(an.ID), Label: label, X: diet.X, Y: y, W: diet.W, H: 24,
				Tip: w.sh.T("Food policy\nWhat this animal may eat. A click picks the next policy.")})
		}
		if an.CanFollow { // PLAY-015: follow the drafted master, on or off
			out = append(out, uikit.Button{ID: "animals.follow." + id, Label: animalFollowCell(w.sh, an), X: colonyCell(cells, cFollow).X, Y: y,
				W: colonyCell(cells, cFollow).W, H: 24, Selected: an.Follows,
				Tip: w.sh.T("Follow drafted\nWhether it follows its master while the master is drafted.")})
		}
	}
	return out
}

func (w Animals) Click(id string) {
	if id == AutoSlaughterBtnID {
		w.OpenAutoSlaughter()
		return
	}
	parts := strings.Split(id, ".")
	if len(parts) < 3 || !w.live() {
		return
	}
	switch parts[1] {
	case "view":
		w.Wild = parts[2] == "wild"
		return
	case "focus":
		w.focusWild(parts[2])
		return
	case "wild":
		if len(parts) == 4 {
			w.wildAction(parts[2], parts[3])
		}
		return
	}
	n, err := strconv.ParseUint(parts[2], 10, 64)
	if err != nil {
		return
	}
	for _, an := range w.tame() {
		if uint64(an.ID) != n {
			continue
		}
		switch parts[1] {
		case "master":
			w.masterMenu(an)
		case "slaughter":
			c := command.Command{Kind: command.DesignateHunt, X: an.X, Y: an.Y, X2: an.X, Y2: an.Y}
			if an.Designated { // only the mark: the pen stays
				c.Kind, c.Order = command.Undesignate, command.OrderHunt
			}
			w.sh.Enqueue(c)
		case "release":
			uikit.ConfirmIf(w.sh.Kit(), "animals.release.confirm", w.sh.T("Release this animal?"),
				w.sh.T("It goes wild again and is no longer yours. A bonded colonist will mind."),
				w.sh.T("Release"), true, func() { w.sh.Enqueue(command.Command{Kind: command.ReleaseAnimal, Pawn: n}) })
		case "diet":
			if next, ok := NextFoodPolicy(w.sh.World().FoodPolicies, an.FoodPolicy); ok {
				w.sh.Enqueue(command.Command{Kind: command.SetFoodPolicy, Pawn: n, Index: next})
			}
		case "follow":
			w.sh.Enqueue(command.Command{Kind: command.SetAnimalFollow, Target: n, Enabled: !an.Follows})
		}
	}
}

// wildOf lists the wild (not tame) animals of a species.
func (w Animals) wildOf(species string) []game.AnimalView {
	var out []game.AnimalView
	for _, an := range w.sh.World().Animals {
		if !an.Tame && an.Species == species {
			out = append(out, an)
		}
	}
	return out
}

// wildAction emits the existing designation commands for a species
// row: hunt every animal of it, tame one, or cancel its marks.
func (w Animals) wildAction(verb, species string) {
	at := func(kind command.Kind, an game.AnimalView) command.Command {
		return command.Command{Kind: kind, X: an.X, Y: an.Y, X2: an.X, Y2: an.Y}
	}
	switch verb {
	case "hunt":
		for _, an := range w.wildOf(species) {
			if !an.Designated {
				w.sh.Enqueue(at(command.DesignateHunt, an))
			}
		}
	case "tame":
		for _, an := range w.wildOf(species) {
			if !an.TameMark && !an.Manhunter {
				w.sh.Enqueue(at(command.DesignateTame, an))
				return
			}
		}
	case "cancel":
		for _, an := range w.wildOf(species) {
			if an.Designated {
				c := at(command.Undesignate, an)
				c.Order = command.OrderHunt
				w.sh.Enqueue(c)
			}
			if an.TameMark {
				c := at(command.Undesignate, an)
				c.Order = command.OrderTame
				w.sh.Enqueue(c)
			}
		}
	}
}

// focusWild centres the camera on the next animal of a species, cycling.
func (w Animals) focusWild(species string) {
	list := w.wildOf(species)
	if len(list) == 0 {
		return
	}
	if w.focus == nil {
		w.focus = map[string]int{}
	}
	key := "wild." + species
	an := list[w.focus[key]%len(list)]
	w.focus[key]++
	w.sh.CenterOnMap(float64(an.X)+0.5, float64(an.Y)+0.5)
}

func (w Animals) Draw(screen *ebiten.Image, sw, sh int) {
	r := w.Rect()
	uikit.DrawPanel(screen, r.X, r.Y, r.W, r.H)
	wv := w.sh.World()
	marked := 0
	for _, an := range wv.Animals {
		if an.TameMark {
			marked++
		}
	}
	title := lang.Tf(w.sh, "Animals  (%d tame, %d marked for taming, %d pens)", len(w.tame()), marked, len(wv.Pens)+CountZones(wv, game.ZonePen))
	if w.Wild {
		title = lang.Tf(w.sh, "Wildlife  (%d species)", len(w.wildlife()))
		if n := len(w.wildShown()); n != len(w.wildlife()) {
			title = lang.Tf(w.sh, "Wildlife  (%d of %d shown)", n, len(w.wildlife()))
		}
	}
	titleW := float64(r.W) - 2*hudlayout.WindowPad - 340
	if w.Wild {
		titleW = float64(r.W) - hudlayout.WindowPad - 210
	}
	if sr := w.animalSearchRect(r); !sr.Empty() {
		titleW = float64(sr.X-r.X) - hudlayout.WindowPad - 6
	}
	gfx.Text(screen, gfx.Ellipsize(title, gfx.Label, titleW), float64(r.X)+hudlayout.WindowPad, gfx.CenterTop(float64(w.headBtnY(r)), 24, gfx.Label), gfx.Label)
	mx, my := w.sh.Cursor()
	if w.Wild {
		w.drawWild(screen, r)
	} else {
		w.drawColony(screen, r)
	}
	for _, b := range w.Buttons() {
		if !strings.HasPrefix(b.ID, "animals.focus.") {
			uikit.DrawButton(screen, b, b.Contains(mx, my))
		}
	}
	if w.Wild {
		w.drawWildArrow(screen)
	}
}

func (w Animals) drawColony(screen *ebiten.Image, r uikit.Button) {
	win := gfx.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
	cols := animalColsFor(r.W, false)
	var buf [colonyColN]uikit.TableCell
	head := int(r.Y) + animalsRowTop - 18
	heads := colonyCellsFor(buf[:0], win, cols, 0)
	for _, h := range colonyColumns(w.sh) {
		if c := colonyCell(heads, h.ID); h.Title != "" && !c.Empty() {
			uikit.DrawLabel(screen, int(c.X)+colonyHeadInset(h.ID), head, h.Title)
		}
	}
	list := w.tameShown()
	for i, an := range list {
		y := int(r.Y) + animalsRowTop + i*animalRowH
		if y+animalRowH > int(r.Y+r.H) {
			break
		}
		cells := colonyCellsFor(buf[:0], win, cols, i)
		if ic := colonyCell(cells, cIcon); !ic.Empty() {
			w.sh.DrawAnimalIcon(screen, an, float64(ic.X), float64(int(ic.Y)), float64(ic.W))
		}
		ty := y + 6
		clip := func(id string, dx, dw int, text string) {
			if c := colonyCell(cells, id); !c.Empty() {
				uikit.DrawLabelClip(screen, int(c.X)+dx, ty, int(c.W)+dw, text)
			}
		}
		clip(cName, 0, 0, an.Name)
		clip(cSpecies, 0, 0, w.sh.AnimalLabel(an))
		clip(cSex, 0, 0, animalSexLetter(w.sh, an))
		clip(cAge, 0, 0, animalAgeText(w.sh, an))
		if c := colonyCell(cells, cFood); hasNeeds(an) && !c.Empty() {
			drawMiniBar(screen, int(c.X), y+8, int(c.W), 10, an.Food, an.Food < hungryBelow)
		}
		clip(cProduct, 0, 0, AnimalProductText(an))
		clip(cPreg, 0, 0, animalPregCell(w.sh, an))
		clip(cHealth, 0, 0, w.sh.AnimalHealth(an))
		if !an.CanFollow { // trained animals get the on/off toggle button
			clip(cFollow, 2, 2, animalFollowCell(w.sh, an))
		}
		if an.Penned { // area animals have the dropdown widget (animalsTabUI)
			clip(cArea, 2, -2, animalAreaCell(w.sh, an, ""))
		}
		clip(cTrain, 0, 0, AnimalTrainingCell(w.sh, an))
		clip(cDoing, 0, 0, animalDoing(w.sh, an))
	}
	if len(list) == 0 {
		uikit.DrawLabel(screen, int(r.X)+52, int(r.Y)+animalsRowTop, w.emptyMsg())
	}
}

// headBtnY is the top of the header row's 24 px controls: the Wild list
// has a WildHeadH band, the Colony list the window pad.
func (w Animals) headBtnY(r uikit.Button) float32 {
	if w.Wild {
		return r.Y + (hudlayout.WildHeadH-24)/2
	}
	return r.Y + hudlayout.WindowPad
}

// winRect is the Animals window as a gfx rect.
func (w Animals) winRect() gfx.Rect {
	r := w.Rect()
	return gfx.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
}

// wildListRect is where the wild rows scroll: under the header, down to the
// window's bottom, scroll track included.
func wildListRect(win gfx.Rect) gfx.Rect {
	return gfx.Rect{X: win.X, Y: win.Y + hudlayout.WildHeadH, W: win.W, H: max(0, win.H-hudlayout.WildHeadH)}
}

// wildRowRect is row i of the wild list at scroll offset off: the single
// source of the draw, the hit test, the buttons and the arrow (UIS-064).
func wildRowRect(win gfx.Rect, i int, off float32) gfx.Rect {
	l := wildListRect(win)
	return gfx.Rect{X: l.X, Y: l.Y + float32(i*animalRowH) - off, W: l.W - uikit.ScrollBarW, H: animalRowH}
}

// wildOff is the wild list's scroll offset this frame.
func (w Animals) wildOff() float32 {
	if k := w.kit(); k != nil {
		return k.Scroll[wildScrollID]
	}
	return 0
}

// wildBtnRects are a wild row's Hunt, Tame and Cancel buttons, right to left
// from the scroll bar.
func wildBtnRects(row gfx.Rect) (hunt, tame, cancel gfx.Rect) {
	y := row.Y + (row.H-24)/2
	x := row.Right() - wildPad - wildCancelW
	cancel = gfx.Rect{X: x, Y: y, W: wildCancelW, H: 24}
	x -= wildBtnGap + wildTameW
	tame = gfx.Rect{X: x, Y: y, W: wildTameW, H: 24}
	x -= wildBtnGap + wildHuntW
	hunt = gfx.Rect{X: x, Y: y, W: wildHuntW, H: 24}
	return hunt, tame, cancel
}

// wildRowVisible reports the whole row lies inside the list (the rows cut by
// an edge carry no buttons).
func wildRowVisible(win, row gfx.Rect) bool {
	l := wildListRect(win)
	return row.Y >= l.Y && row.Bottom() <= l.Bottom()
}

// wildTip is the row's hover card: the columns the 515 px window leaves out.
func (w Animals) wildTip(row game.WildlifeRow) string {
	s := lang.Tf(w.sh, "%s\nDiet: %s\nMeat each: %d\nMarked: hunt %d, tame %d\nClick to look at one.", row.Label, row.Diet, row.Meat, row.Hunted, row.TameMarked)
	if row.Predator {
		s += "\n" + w.sh.T("Predator: it hunts other animals.")
	}
	return s
}

// wildButtons are the visible wild rows' buttons: the look-at row, then Hunt
// all, Tame one and Cancel.
func (w Animals) wildButtons(r uikit.Button) []uikit.Button {
	win, off := w.winRect(), w.wildOff()
	var out []uikit.Button
	for i, row := range w.wildShown() {
		rr := wildRowRect(win, i, off)
		if rr.Y > wildListRect(win).Bottom() {
			break
		}
		if !wildRowVisible(win, rr) {
			continue
		}
		hunt, tame, cancel := wildBtnRects(rr)
		out = append(out,
			uikit.Button{ID: "animals.focus." + row.Species, X: rr.X + wildPad, Y: rr.Y, W: hunt.X - wildBtnGap - rr.X - wildPad, H: rr.H - 2, Tip: w.wildTip(row)},
			uikit.Button{ID: "animals.wild.hunt." + row.Species, Label: w.sh.T("Hunt all"), X: hunt.X, Y: hunt.Y, W: hunt.W, H: hunt.H, Selected: row.Hunted > 0},
			uikit.Button{ID: "animals.wild.tame." + row.Species, Label: w.sh.T("Tame one"), X: tame.X, Y: tame.Y, W: tame.W, H: tame.H, Selected: row.TameMarked > 0},
			uikit.Button{ID: "animals.wild.cancel." + row.Species, Label: w.sh.T("Cancel"), X: cancel.X, Y: cancel.Y, W: cancel.W, H: cancel.H},
		)
	}
	return out
}

func (w Animals) drawWild(screen *ebiten.Image, r uikit.Button) {
	win, off := w.winRect(), w.wildOff()
	l := wildListRect(win)
	sub := gfx.ClipTo(screen, gfx.Rect{X: l.X, Y: l.Y, W: l.W - uikit.ScrollBarW, H: l.H})
	ls := gfx.Body
	rows := w.wildShown()
	for i, row := range rows {
		rr := wildRowRect(win, i, off)
		if rr.Bottom() < l.Y || rr.Y > l.Bottom() {
			continue
		}
		uikit.RowStripe(sub, rr, i)
		w.sh.DrawAnimalIcon(sub, game.AnimalView{Species: row.Species, Label: row.Label}, float64(rr.X+wildIconX), float64(rr.Y+2), 26)
		ty := gfx.CenterTop(float64(rr.Y), float64(rr.H), ls)
		put := func(x, maxW float32, s string) {
			gfx.Text(sub, gfx.Ellipsize(s, ls, float64(maxW)), float64(rr.X+x), ty, ls)
		}
		put(wildLabelX, wildCountX-wildLabelX-6, row.Label)
		put(wildCountX, wildTameX-wildCountX-6, lang.Tf(w.sh, "x%d", row.Count))
		put(wildTameX, wildWarnX-wildTameX-4, lang.Tf(w.sh, "%d%% tame", row.TameChance))
		if row.Predator {
			drawWarning(sub, rr.X+wildWarnX+6, rr.Y+rr.H/2)
		}
	}
	if len(rows) == 0 {
		uikit.DrawLabel(screen, int(l.X)+wildLabelX, int(l.Y)+6, w.emptyMsg())
	}
}

// hasNeeds reports the animal has needs to show (a living one with a
// state; the inspector's test too).
func hasNeeds(an game.AnimalView) bool { return an.State != "" }

// hungryBelow is the food percent under which a tame animal is hungry.
const hungryBelow = 25

// AnimalSexLetter is "F" or "M".
func AnimalSexLetter(an game.AnimalView) string { return animalSexLetter(lang.English{}, an) }

func animalSexLetter(tr lang.Tr, an game.AnimalView) string {
	if an.Female {
		return tr.T("F")
	}
	return tr.T("M")
}

// AnimalAgeText is the age in days, "young" ones marked.
func AnimalAgeText(an game.AnimalView) string { return animalAgeText(lang.English{}, an) }

func animalAgeText(tr lang.Tr, an game.AnimalView) string {
	if !hasNeeds(an) && an.AgeDays == 0 {
		return "-"
	}
	if !an.Adult {
		return lang.Tf(tr, "%dd (young)", an.AgeDays)
	}
	return lang.Tf(tr, "%dd", an.AgeDays)
}

// AnimalProductText is "milk 70%" or "-".
func AnimalProductText(an game.AnimalView) string {
	if an.Product == "" {
		return "-"
	}
	return fmt.Sprintf("%s %d%%", an.Product, an.ProductPct)
}

// AnimalPregCell is the Colony list's pregnancy column.
func AnimalPregCell(an game.AnimalView) string { return animalPregCell(lang.English{}, an) }

func animalPregCell(tr lang.Tr, an game.AnimalView) string {
	if an.Pregnant {
		return fmt.Sprintf("%d%%", an.PregPct)
	}
	if an.EggsFertile {
		return tr.T("eggs")
	}
	return "-"
}

// AnimalMasterCell is the Colony list's Master column ("-": none).
func AnimalMasterCell(an game.AnimalView) string {
	if an.Master == "" {
		return "-"
	}
	return an.Master
}

// AnimalTrainingCell is the Colony list's Training column: each skill
// handlers train, with its steps ("Obedience 2/3, Guard 0/3"), or "-".
func AnimalTrainingCell(tr lang.Tr, an game.AnimalView) string {
	var parts []string
	for _, t := range an.Training {
		if t.Allowed && (t.On || t.Steps > 0) {
			parts = append(parts, lang.Tf(tr, "%s %d/%d", tr.T(t.Label), t.Steps, t.Needed))
		}
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

// AnimalDoing is what the Colony list's last column says.
func AnimalDoing(an game.AnimalView) string { return animalDoing(lang.English{}, an) }

func animalDoing(tr lang.Tr, an game.AnimalView) string {
	switch {
	case an.Downed: // too hurt to stand (it may also be marked)
		return tr.T("Downed")
	case an.Designated:
		return tr.T("marked for slaughter")
	case an.State != "":
		return an.State
	}
	return an.Mode
}

// drawMiniBar is a thin percent bar; low ones are red.
func drawMiniBar(screen *ebiten.Image, x, y, w, h, pct int, low bool) {
	pct = max(0, min(100, pct))
	gfx.FillRect(screen, float32(x), float32(y), float32(w), float32(h), uikit.Field, false)
	fill := uikit.Good
	if low {
		fill = uikit.Danger
	}
	gfx.FillRect(screen, float32(x), float32(y), float32(w*pct/100), float32(h), fill, false)
}

// drawWarning is a red "!" disc: the predator flag.
func drawWarning(screen *ebiten.Image, cx, cy float32) {
	gfx.FillCircle(screen, cx, cy, 8, uikit.Danger, true)
	uikit.DrawCentered(screen, "!", float64(cx), float64(cy), gfx.Label)
}

// AnimalRow is one line of the Animals tab: name, species label (long
// ones like "yorkshire terrier" fit), health and what it is doing.
func AnimalRow(an game.AnimalView, label string) string {
	doing := an.Mode
	if an.Designated {
		doing = "marked for slaughter"
	}
	return fmt.Sprintf("%-13s %-18s %3d%%    %s", an.Name, label, an.Health, doing)
}

// CountZones is how many zones of kind the world has.
func CountZones(w game.WorldView, kind string) int {
	n := 0
	for _, z := range w.Zones {
		if z.Kind == kind {
			n++
		}
	}
	return n
}

// FollowCell is the Follow column: "on"/"off" for an animal trained to
// follow its drafted master (the player's setting), else "-".
func FollowCell(an game.AnimalView) string { return animalFollowCell(lang.English{}, an) }

func animalFollowCell(tr lang.Tr, an game.AnimalView) string {
	switch {
	case !an.CanFollow:
		return "-"
	case an.Follows:
		return tr.T("on")
	}
	return tr.T("off")
}

// AnimalAreaCell is the Area / Pen column's text: a penned animal's pen
// ("Pen 1", "Roaming", "Being roped"), else its allowed area.
// area is the allowed area's name (the shell knows the areas).
func AnimalAreaCell(an game.AnimalView, area string) string {
	return animalAreaCell(lang.English{}, an, area)
}

func animalAreaCell(tr lang.Tr, an game.AnimalView, area string) string {
	if an.Penned {
		if an.Pen == "" {
			return tr.T("Roaming")
		}
		return an.Pen
	}
	return area
}

// Declare declares the Area dropdown of every visible non-penned
// animal row (the AREA-UI selector, keyed by the animal's id).
func (w Animals) Declare(sw, sh int) {
	if !w.live() || !w.Open || w.Mode != "animals" {
		return
	}
	w.declareSearch()
	if w.Wild { // UIS-064: the rows scroll in a 12 px track
		if l := wildListRect(w.winRect()); !l.Empty() {
			w.kit().ScrollArea(wildScrollID, l, float32(len(w.wildShown())*animalRowH), uikit.ScrollOpts{Step: animalRowH * 3})
		}
		return
	}
	r := w.Rect()
	win := gfx.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
	cols := animalColsFor(r.W, false)
	var buf [colonyColN]uikit.TableCell
	for i, an := range w.tameShown() {
		y := r.Y + animalsRowTop + float32(i*animalRowH)
		if y+animalRowH > r.Y+r.H {
			break
		}
		if an.Penned {
			continue
		}
		an := an
		area := colonyCell(colonyCellsFor(buf[:0], win, cols, i), cArea)
		w.sh.AreaDropdown("animals.area."+strconv.FormatUint(uint64(an.ID), 10), area, an.AreaRef,
			func(ref int) {
				w.sh.Enqueue(command.Command{Kind: command.AssignArea, Pawn: uint64(an.ID), Index: ref})
			})
	}
}

// masterMenu lists the colonists (and "No master") as
// SetAnimalMaster choices under the animal's Master button.
func (w Animals) masterMenu(an game.AnimalView) {
	var opts []game.OrderOption
	for _, p := range w.sh.Pawns() {
		o := game.OrderOption{Label: p.Name, Cmd: command.Command{Kind: command.SetAnimalMaster, Target: uint64(an.ID), Pawn: uint64(p.ID)}}
		if p.ID == an.MasterID {
			o.Label += " (master)"
		}
		opts = append(opts, o)
	}
	opts = append(opts, game.OrderOption{Label: w.sh.T("No master"), Cmd: command.Command{Kind: command.SetAnimalMaster, Target: uint64(an.ID)}})
	r := w.Rect()
	win := gfx.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
	cols := animalColsFor(r.W, false)
	var buf [colonyColN]uikit.TableCell
	for i, t := range w.tameShown() {
		if t.ID == an.ID {
			m := colonyCell(colonyCellsFor(buf[:0], win, cols, i), cMaster)
			w.sh.Float(m.X, m.Y+26, opts)
			return
		}
	}
}

// mapProjector is what the wild-row arrow needs of the camera: a world
// point in map pixels (consumer-owned; the root's view implements it).
type mapProjector interface {
	WorldToScreenF(wx, wy float64) (float32, float32)
}

// hoveredWildRow is the Wild list row under the cursor.
func (w Animals) hoveredWildRow() (game.WildlifeRow, float32, bool) {
	if !w.Open || !w.Wild || !w.live() {
		return game.WildlifeRow{}, 0, false
	}
	win, off := w.winRect(), w.wildOff()
	mx, my := w.sh.Cursor()
	l := wildListRect(win)
	if !l.Hit(mx, my) || float32(mx) >= l.Right()-uikit.ScrollBarW {
		return game.WildlifeRow{}, 0, false
	}
	rows := w.wildShown()
	i := int((float32(my) - l.Y + off) / animalRowH)
	if i < 0 || i >= len(rows) {
		return game.WildlifeRow{}, 0, false
	}
	rr := wildRowRect(win, i, off)
	if !rr.Hit(mx, my) {
		return game.WildlifeRow{}, 0, false
	}
	return rows[i], rr.Y + rr.H/2, true
}

// WildArrow is the arrow of the hovered Wild row (CTL-019): from the row's
// right edge to the screen spot of one of its animals, the one nearest the
// screen centre. ok is false without a hovered row, a camera, or an animal
// that is on screen and out of the fog.
func (w Animals) WildArrow() (x0, y0, x1, y1 float32, ok bool) {
	row, ry, hov := w.hoveredWildRow()
	if !hov {
		return
	}
	cam, has := w.sh.(mapProjector)
	if !has {
		return
	}
	sw, sh := w.sh.Size()
	cx, cy := float32(sw)/2, float32(sh)/2
	mw, _ := w.sh.MapSize()
	fog := w.sh.World().Fog
	scale := float32(gfx.UIScale())
	best := float32(-1)
	for _, an := range w.sh.World().Animals {
		if an.Tame || an.Species != row.Species {
			continue
		}
		if i := an.Y*mw + an.X; mw > 0 && i >= 0 && i < len(fog) && fog[i] != 0 {
			continue // under fog
		}
		px, py := cam.WorldToScreenF(float64(an.X)+0.5, float64(an.Y)+0.5)
		px, py = px/scale, py/scale
		if px < 0 || py < 0 || px >= float32(sw) || py >= float32(sh) {
			continue
		}
		if d := (px-cx)*(px-cx) + (py-cy)*(py-cy); best < 0 || d < best {
			best, x1, y1 = d, px, py
		}
	}
	if best < 0 {
		return
	}
	r := w.Rect()
	return r.X + r.W, ry, x1, y1, true
}

// drawWildArrow draws the hovered row's arrow: a line with a head at the
// animal. It allocates nothing.
func (w Animals) drawWildArrow(screen *ebiten.Image) {
	x0, y0, x1, y1, ok := w.WildArrow()
	if !ok {
		return
	}
	gfx.Line(screen, x0, y0, x1, y1, 3, uikit.Accent, true)
	dx, dy := x0-x1, y0-y1
	n := float32(math.Hypot(float64(dx), float64(dy)))
	if n < 1 {
		return
	}
	dx, dy = dx/n*14, dy/n*14                   // back along the line, 14 px
	for _, s := range [2]float32{0.45, -0.45} { // a head's two sides, turned by about 26 degrees
		hx := dx*float32(math.Cos(float64(s))) - dy*float32(math.Sin(float64(s)))
		hy := dx*float32(math.Sin(float64(s))) + dy*float32(math.Cos(float64(s)))
		gfx.Line(screen, x1, y1, x1+hx, y1+hy, 3, uikit.Accent, true)
	}
}

// The Colony list's column ids (the declared list of colonyColumns).
const (
	cIcon    = "icon"
	cName    = "name"
	cSpecies = "species"
	cSex     = "sex"
	cAge     = "age"
	cFood    = "food"
	cProduct = "product"
	cPreg    = "preg"
	cHealth  = "health"
	cMaster  = "master"
	cFollow  = "follow"
	cArea    = "area"
	cTrain   = "train"
	cDoing   = "doing"
	cActions = "actions"
	cDiet    = "diet"

	colonyColN = 16
)

// colonyColumns declares the Colony list's columns, in draw order; the
// header row reads its titles from it. The icon and the actions have none.
func colonyColumns(sh interface{ T(string) string }) [colonyColN]uikit.TableCol {
	return [colonyColN]uikit.TableCol{
		{ID: cIcon}, {ID: cName, Title: sh.T("Name")}, {ID: cSpecies, Title: sh.T("Species")}, {ID: cSex, Title: sh.T("Sex")},
		{ID: cAge, Title: sh.T("Age")}, {ID: cFood, Title: sh.T("Food")}, {ID: cProduct, Title: sh.T("Product")},
		{ID: cPreg, Title: sh.T("Preg.")}, {ID: cHealth, Title: sh.T("Health")}, {ID: cMaster, Title: sh.T("Master")},
		{ID: cFollow, Title: sh.T("Follow")}, {ID: cArea, Title: sh.T("Area / Pen")}, {ID: cTrain, Title: sh.T("Training")},
		{ID: cDoing, Title: sh.T("Doing")}, {ID: cActions}, {ID: cDiet, Title: sh.T("Diet")},
	}
}

// colonyCells places the cells of the Colony list's row (0 the first) in
// the window r: the one place the draw, the buttons and the area dropdown
// read their x and w. A column dropped to fit the width has no cell; one
// whose row has nothing to show still has its cell.
func colonyCells(dst []uikit.TableCell, r gfx.Rect, row int) []uikit.TableCell {
	return colonyCellsFor(dst, r, animalColsFor(r.W, false), row)
}

// colonyCellsFor is colonyCells with the dropped columns already known, so a
// loop over rows computes them once.
func colonyCellsFor(dst []uikit.TableCell, r gfx.Rect, cols animalCols, row int) []uikit.TableCell {
	y := r.Y + animalsRowTop + float32(row*animalRowH)
	add := func(id string, x, dx, w int, h float32) {
		if cols.shown(x) {
			dst = append(dst, uikit.TableCell{Col: id, R: gfx.Rect{X: r.X + float32(cols.at(x)+dx), Y: y, W: float32(w), H: h}})
		}
	}
	dst = append(dst, uikit.TableCell{Col: cIcon, R: gfx.Rect{X: r.X + 16, Y: y, W: 26, H: 26}})
	add(cName, colName, 0, colSpecies-colName-6, 24)
	add(cSpecies, colSpecies, 0, colSex-colSpecies-6, 24)
	add(cSex, colSex, 0, colAge-colSex-4, 24)
	add(cAge, colAge, 0, colFood-colAge-6, 24)
	add(cFood, colFood, 0, 70, 24)
	add(cProduct, colProduct, 0, colPreg-colProduct-6, 24)
	add(cPreg, colPreg, 0, colHealth-colPreg-6, 24)
	add(cHealth, colHealth, 0, colMaster-colHealth-6, 24)
	add(cMaster, colMaster, -2, 88, 24)
	add(cFollow, colFollow, -2, colArea-colFollow-8, 24)
	add(cArea, colArea, -2, colTrain-colArea-4, 24)
	add(cTrain, colTrain, 0, colDoing-colTrain-6, 24)
	add(cDoing, colDoing, 0, colBtn-colDoing-8, 24)
	add(cActions, colBtn, 0, 100+6+90, 24)
	add(cDiet, colDiet, 0, dietW, 24)
	return dst
}

// colonyCell is the rect of column id among cells; empty when it has none.
func colonyCell(cells []uikit.TableCell, id string) gfx.Rect {
	for _, c := range cells {
		if c.Col == id {
			return c.R
		}
	}
	return gfx.Rect{}
}

// colonyHeadInset is how far right of its cell a column's title starts: the
// widgets of Master, Follow and Area sit 2 px left of their column's x.
func colonyHeadInset(id string) int {
	if id == cMaster || id == cFollow || id == cArea {
		return 2
	}
	return 0
}

// colonyDropIDs are the ids of the columns the Colony list may leave out.
func colonyDropIDs() []string {
	out := make([]string, len(colonyDrops))
	for i, d := range colonyDrops {
		out[i] = d.id
	}
	return out
}
