// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package ebiten

import (
	"fmt"
	"rimworld-go/internal/adapters/inbound/ebiten/devtools"
	"rimworld-go/internal/adapters/inbound/ebiten/gfx"
	"rimworld-go/internal/adapters/inbound/ebiten/hudlayout"
	"rimworld-go/internal/adapters/inbound/ebiten/uikit"
	"testing"

	ebiten "github.com/hajimehoshi/ebiten/v2"

	"rimworld-go/internal/platform/config"
)

func perfApp(t *testing.T, on bool) (*App, *fakeInput) {
	a, f := colonyApp(t, &stubSim{})
	a.settings.Graphics.PerfOverlay = on
	return a, f
}

func traceDraw(a *App, w, h int, draw func(*ebiten.Image)) []gfx.TraceEvent {
	var evs []gfx.TraceEvent
	gfx.SetDrawTrace(func(e gfx.TraceEvent) { evs = append(evs, e) })
	defer func() { gfx.SetDrawTrace(nil) }()
	draw(ebiten.NewImage(w, h))
	return evs
}

func TestPerfOverlayDrawsOnlyWhenOn(t *testing.T) {
	for _, on := range []bool{false, true} {
		a, _ := perfApp(t, on)
		a.meter.SeedCapture()
		evs := traceDraw(a, 1280, 720, func(img *ebiten.Image) { a.drawPerfOverlay(img, 1280, 720) })
		if (len(evs) > 0) != on {
			t.Fatalf("on=%v: %d draws", on, len(evs))
		}
		if !on && !a.hud().Perf.Empty() {
			t.Fatal("off but the layout reserves a rect")
		}
	}
}

func TestPerfOverlayShowsWithHiddenUI(t *testing.T) {
	a, _ := perfApp(t, true)
	a.meter.SeedCapture()
	a.chrome.Hidden = true
	if a.hud().Perf.Empty() {
		t.Fatal("no rect")
	}
	evs := traceDraw(a, 1280, 720, func(img *ebiten.Image) { a.Draw(img) })
	found := false
	for _, e := range evs {
		found = found || (e.Kind == "text" && e.Text == a.meter.Clock.Lines.FPS)
	}
	if !found {
		t.Fatal("hidden UI hides the overlay")
	}
}

func TestPerfOverlayStaysInsideItsRect(t *testing.T) {
	for _, s := range []float64{1, 1.5, 2} {
		t.Run(fmt.Sprintf("x%v", s), func(t *testing.T) {
			a, f := perfApp(t, true)
			pw, ph := rightAtScale(t, a, f, s)
			a.meter.SeedCapture()
			l := a.hud()
			if l.Perf.Empty() {
				t.Fatal("no Perf rect")
			}
			evs := traceDraw(a, pw, ph, func(img *ebiten.Image) { a.drawPerfOverlay(img, a.sw, a.sh) })
			texts := 0
			for _, e := range evs {
				x, y, w, h := e.X/float32(s), e.Y/float32(s), e.W/float32(s), e.H/float32(s)
				const eps = 0.6
				if x < l.Perf.X-eps || y < l.Perf.Y-eps || x+w > l.Perf.Right()+eps || y+h > l.Perf.Bottom()+eps {
					t.Errorf("%s %q at %g,%g %gx%g leaves %+v", e.Kind, e.Text, x, y, w, h, l.Perf)
				}
				if e.Kind == "text" {
					texts++
				}
			}
			if texts != 6 { // perf.All(): five meter lines plus the 40.1 chunk activity line
				t.Errorf("%d text runs, want 6", texts)
			}
		})
	}
}

func TestPerfOverlayAvoidsHUDRegions(t *testing.T) {
	t.Parallel()
	busy := hudlayout.Inputs{Colonists: 30, PaneShown: true, Commands: 13, GlobalH: 190, MinimapOn: true, LearnH: 200,
		Alerts: 8, Letters: 8, ResourcesH: 600, Messages: 5, ExpandedW: 500, ExpandedH: 300, PerfW: 215, PerfH: 120}
	idle := hudlayout.Inputs{GlobalH: 150, ResourcesH: 100, PerfW: 215, PerfH: 120}
	for _, sz := range [][2]int{{1280, 720}, {1920, 1080}, {1113, 626}} {
		for n, st := range map[string]hudlayout.Inputs{"busy": busy, "idle": idle} {
			l := hudlayout.Compute(sz[0], sz[1], st)
			if l.Perf.Empty() {
				continue
			}
			for _, r := range append(l.Chrome(), l.Minimap) {
				if r == l.Perf {
					continue
				}
				if i := l.Perf.Intersect(r); i.W > 0 && i.H > 0 {
					t.Errorf("%s %v: perf %+v collides with %+v", n, sz, l.Perf, r)
				}
			}
			if col := devtools.Column(l); !col.Empty() {
				if i := col.Intersect(l.Perf); i.W > 0 && i.H > 0 {
					t.Errorf("%s %v: dev column %+v overlaps perf %+v", n, sz, col, l.Perf)
				}
			}
		}
	}
	if !hudlayout.Compute(1280, 720, hudlayout.Inputs{ResourcesH: 100, GlobalH: 150, PerfW: 215, PerfH: 120}).Perf.Empty() == false {
		t.Error("an idle 1280x720 screen should fit the overlay")
	}
}

// The overlay adds no allocation of its own in steady state: the strings
// are cached between recomputes, so a frame costs what the canvas
// primitives it calls cost (ebiten's text and vector paths allocate by
// themselves) and nothing more.
//
// What else moves the two counts, and how each is held:
//   - Ebitengine's atlas queue (test_main_test.go): every draw appends to
//     it, and its array grows by however full it already is, which depends
//     on the tests before. quietAtlas runs a window's draws once first and
//     drains the queue, so each window starts empty with room for all of
//     its draws: neither window counts a regrowth.
//   - Ebitengine's sync.Pools (the usage-callback slices of every draw,
//     text/v2's buffers): under -race, sync.Pool.Put drops a quarter of what
//     it gets at random (sync/pool.go, race.Enabled), so each Get's New
//     runs by chance. Samples ran 905 to 937 per frame on either side
//     (pprof alloc_objects: ebiten.init.func2 under invokeUsageCallbacks),
//     inside the 5% the comparison allows.
func TestPerfOverlayDrawNoAllocs(t *testing.T) {
	a, _ := perfApp(t, true)
	a.meter.SeedCapture()
	img := ebiten.NewImage(1280, 720)
	r := a.hud().Perf
	prims := func() {
		a.hud()
		uikit.DrawPanel(img, r.X, r.Y, r.W, r.H)
		for i, l := range a.meter.Clock.Lines.All() {
			gfx.Text(img, l, 10, float64(10+i*12), gfx.Small)
		}
		uikit.DrawSparkline(img, r, a.meter.Clock.Spark, uikit.Accent)
	}
	overlay := func() { a.drawPerfOverlay(img, 1280, 720) }
	prims()
	overlay() // warm the glyph caches
	quietAtlas(prims)
	base := testing.AllocsPerRun(10, prims)
	quietAtlas(overlay)
	got := testing.AllocsPerRun(10, overlay)
	if got > base+base/20+4 {
		t.Fatalf("overlay allocates %v per frame, its primitives alone %v", got, base)
	}
}

func TestCapturePerfIsDeterministic(t *testing.T) {
	var got [2][]string
	for i := range got {
		a, _ := perfApp(t, false)
		a.captureUI("perf")
		if !a.settings.Graphics.PerfOverlay {
			t.Fatal("capture did not turn the overlay on")
		}
		got[i] = append(a.meter.Clock.Lines.All(), fmt.Sprint(a.meter.Clock.Spark))
	}
	if fmt.Sprint(got[0]) != fmt.Sprint(got[1]) {
		t.Fatalf("captures differ:\n%v\n%v", got[0], got[1])
	}
}

func TestOptionsPerfOverlayToggle(t *testing.T) {
	store := &fakeSettings{s: config.Defaults()}
	a := optionsApp(store)
	a.opt.Tab = "graphics"
	b := optionBtn(t, a, "options.perfoverlay")
	if b.Label != "Off" || b.Tip == "" {
		t.Fatalf("perf overlay button %+v", b)
	}
	a.opt.ApplyOption("options.perfoverlay")
	if !store.s.Graphics.PerfOverlay || optionBtn(t, a, "options.perfoverlay").Label != "On" {
		t.Fatal("overlay should be on and saved")
	}
}

// quietAtlas readies the atlas queue for testing.AllocsPerRun(10, f): it
// runs f as often as the window will (one warm-up and ten runs), so the
// queue's array holds that many draws, then drains it.
func quietAtlas(f func()) {
	for range 11 {
		f()
	}
	drainAtlasQueue()
}
