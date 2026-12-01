// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	uiadapter "rimworld-go/internal/adapters/inbound/ebiten"
	"rimworld-go/internal/adapters/inbound/ebiten/plugins"
	"rimworld-go/internal/adapters/outbound/modloader"
	"rimworld-go/internal/adapters/outbound/starlarkhost/starstate"
	appgame "rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/modstate"
	"rimworld-go/internal/application/modding"
)

// counterFile is the counter fixture's one script (testdata/starstate).
const counterFile = "scripts/main.star"

// starContent is the run content of testdata/starstate/<variant>, read by
// the real plugin loader, with ids enabled.
func starContent(variant string, ids ...string) runContent {
	return buildContent(modloader.New(filepath.Join("testdata", "starstate", variant)), ids, "0.1.35")
}

// starPlugins are the loaded plugins of testdata/starstate/<variant>, for
// a mux built beside other plugins.
func starPlugins(variant string, ids ...string) []modding.Plugin {
	return scriptPlugins(starContent(variant, ids...))
}

// counterLines plays g n hours, one at a time, and returns the counter's
// messages posted meanwhile, oldest first (the ticker keeps only the last
// few, so it is read every hour).
func counterLines(g *appgame.Game, n int) []string {
	seen := map[string]bool{}
	for _, m := range g.World().Messages {
		seen[fmt.Sprint(m.Tick, m.Text)] = true
	}
	var out []string
	for range n {
		hours(g, 1)
		for _, m := range g.World().Messages {
			k := fmt.Sprint(m.Tick, m.Text)
			if !seen[k] && strings.HasPrefix(m.Text, "counter ") {
				out = append(out, m.Text)
			}
			seen[k] = true
		}
	}
	return out
}

// messageTexts are g's ticker texts, oldest first.
func messageTexts(g *appgame.Game) []string {
	var out []string
	for _, m := range g.World().Messages {
		out = append(out, m.Text)
	}
	return out
}

// starBlob is the one counter blob of data's mod state, its state version
// and its value as Starlark prints it.
func starBlob(t *testing.T, data []byte) (modstate.Blob, uint32, string) {
	t.Helper()
	bs := takeState(t, data)
	if len(bs) != 1 {
		t.Fatalf("mod state: %d blobs, want 1: %+v", len(bs), bs)
	}
	v, s := blobValue(t, bs[0].Data)
	return bs[0], v, s
}

// blobValue is a Starlark state blob's version and value as Starlark
// prints it.
func blobValue(t *testing.T, blob []byte) (uint32, string) {
	t.Helper()
	v, p, err := starstate.Open(blob)
	if err != nil {
		t.Fatalf("open %x: %v", blob, err)
	}
	val, err := starstate.Decode(p)
	if err != nil {
		t.Fatalf("decode %x: %v", p, err)
	}
	return v, val.String()
}

// C1 (38.4): a Starlark plugin's state goes through the real save and
// load: 3 h, save, load, 3 h equals 6 h straight, on the hash and on the
// messages; the save holds one sealed version-1 blob for the file.
func TestStarStateContinueEqualsContinuous(t *testing.T) {
	t.Parallel()
	c := starContent("v1", "counter")
	m1 := realMux(t, c)
	g1 := started(t, m1, colony(t, 11))
	hours(g1, 6)
	m2 := realMux(t, c)
	g2 := started(t, m2, colony(t, 11))
	hours(g2, 3)
	data := saved(t, g2)
	b, version, value := starBlob(t, data)
	if b.Plugin != "counter" || b.File != counterFile || !bytes.HasPrefix(b.Data, []byte(starstate.Magic)) || version != 1 {
		t.Fatalf("blob %s/%s version %d data %x", b.Plugin, b.File, version, b.Data)
	}
	t.Logf("save holds plugin %s, file %s, version %d, %d bytes (state %s)", b.Plugin, b.File, version, len(b.Data), value)
	g3 := loaded(t, m2, data)
	hours(g3, 3)
	if g1.StateHash() != g3.StateHash() {
		t.Fatalf("continued %x, continuous %x", g3.StateHash(), g1.StateHash())
	}
	want, got := messageTexts(g1), messageTexts(g3)
	if !reflect.DeepEqual(want, got) || !strings.Contains(strings.Join(want, "\n"), "counter 4") {
		t.Fatalf("messages: continuous %q, continued %q", want, got)
	}
	if a, b := m1.SaveBlobs(), m2.SaveBlobs(); len(a) != 1 || !reflect.DeepEqual(a, b) {
		t.Fatalf("blobs: continuous %v, continued %v", a, b)
	}
}

// C2 (38.4): saving changes nothing: two saves hold the same state, a save
// of a loaded save holds the same state, and an autosave every hour leaves
// the colony as it is with none.
func TestStarStateSaveChangesNothing(t *testing.T) {
	t.Parallel()
	c := starContent("v1", "counter")
	g := started(t, realMux(t, c), colony(t, 11))
	hours(g, 2)
	a, b := saved(t, g), saved(t, g)
	sa := takeState(t, a)
	if len(sa) != 1 || !reflect.DeepEqual(sa, takeState(t, b)) {
		t.Fatalf("two saves: %v, %v", sa, takeState(t, b))
	}
	again := saved(t, loaded(t, realMux(t, c), a))
	if !reflect.DeepEqual(sa, takeState(t, again)) {
		t.Fatalf("save, load, save: %v, then %v", sa, takeState(t, again))
	}
	run := func(autosave bool) (uint64, []string) {
		g := started(t, realMux(t, c), colony(t, 11))
		for range 6 {
			hours(g, 1)
			if autosave {
				if err := appgame.EncodeSave(g, io.Discard, "autosave"); err != nil {
					t.Fatal(err)
				}
			}
		}
		return g.StateHash(), messageTexts(g)
	}
	h1, m1 := run(false)
	h2, m2 := run(true)
	if h1 != h2 || !reflect.DeepEqual(m1, m2) {
		t.Fatalf("autosaves changed the run: hash %x/%x, messages %q/%q", h1, h2, m1, m2)
	}
}

// C3 (38.4): a save with no mod state loads, on a mux that played a game
// before, and the counter starts fresh, with no note.
func TestStarStateOldSaveStartsFresh(t *testing.T) {
	t.Parallel()
	m := realMux(t, starContent("v1", "counter"))
	hours(started(t, m, colony(t, 11)), 5)
	g := loaded(t, m, savedWith(t))
	if lines := counterLines(g, 2); len(lines) == 0 || lines[0] != "counter 1" {
		t.Fatalf("after an old save: %q, want counter 1 first", lines)
	}
	if late := m.Late(); len(late) != 0 {
		t.Fatalf("Late = %+v", late)
	}
}

// C4 (38.4): a version 1 save loaded by the version 2 plugin goes through
// its migrate: it continues from the migrated count and saves version 2.
// A Wasm module with a migrate export, through the same mux, migrates too.
func TestStarStateMigratesOnLoad(t *testing.T) {
	t.Parallel()
	g1 := started(t, realMux(t, starContent("v1", "counter")), colony(t, 11))
	hours(g1, 3)
	data := saved(t, g1)
	_, version, value := starBlob(t, data)
	if version != 1 || value != "3" {
		t.Fatalf("v1 blob: version %d, state %s", version, value)
	}
	m := realMux(t, starContent("v2", "counter"))
	g := loaded(t, m, data)
	if late := m.Late(); len(late) != 0 {
		t.Fatalf("Late = %+v", late)
	}
	if ss := m.States(); len(ss) != 1 || !ss[0].Saved || ss[0].Version != 1 || ss[0].Bytes != len(data1(t, data)) {
		t.Fatalf("States after a migrating load = %+v, want the v1 blob's version and size", ss)
	}
	bs := m.SaveBlobs()
	if len(bs) != 1 {
		t.Fatalf("blobs after the migrate: %+v", bs)
	}
	if ss := m.States(); len(ss) != 1 || ss[0].Version != 2 || ss[0].Bytes != len(bs[0].Data) {
		t.Fatalf("States after the re-save = %+v, want v2 and %d bytes", ss, len(bs[0].Data))
	}
	if v, s := blobValue(t, bs[0].Data); v != 2 || s != `{"count": 3}` {
		t.Fatalf("re-saved: version %d, state %s", v, s)
	}
	if lines := counterLines(g, 3); len(lines) == 0 || lines[0] != "counter 4" {
		t.Fatalf("after the migrate: %q, want counter 4 first", lines)
	}

	t.Run("wasm", func(t *testing.T) {
		t.Parallel()
		old := savedWith(t, modstate.Blob{Plugin: "mig", File: "scripts/mig.wasm", Data: stateBlob(1, 7)})
		m := testMux(t, wasmPlugin("mig", "scripts/mig.wasm", guest{state: true, version: 2, migrate: true}.bytes()))
		loaded(t, m, old)
		if late := m.Late(); len(late) != 0 {
			t.Fatalf("Late = %+v", late)
		}
		bs := m.SaveBlobs()
		if len(bs) != 1 || binary.LittleEndian.Uint32(bs[0].Data[8:]) != 2 {
			t.Fatalf("re-saved: %+v", bs)
		}
		without := testMux(t, wasmPlugin("mig", "scripts/mig.wasm", guest{state: true, version: 2}.bytes()))
		loaded(t, without, old)
		if late := without.Late(); len(late) != 1 || !strings.Contains(late[0].Msg, "migrate") {
			t.Fatalf("without migrate: Late = %+v", late)
		}
	})
}

// data1 is the one blob of a save's mod state.
func data1(t *testing.T, save []byte) []byte {
	t.Helper()
	bs := takeState(t, save)
	if len(bs) != 1 {
		t.Fatalf("blobs: %+v", bs)
	}
	return bs[0].Data
}

// C5 (38.4): a state the plugin cannot take is dropped with one note
// naming the file and why, and one in-game message; the load goes on and
// the file starts fresh.
func TestStarStateDropNotes(t *testing.T) {
	t.Parallel()
	g := started(t, realMux(t, starContent("v1", "counter")), colony(t, 11))
	hours(g, 3)
	v1 := saved(t, g)
	b, _, _ := starBlob(t, v1)
	_, payload, err := starstate.Open(b.Data)
	if err != nil {
		t.Fatal(err)
	}
	newer := savedWith(t, modstate.Blob{Plugin: "counter", File: counterFile, Data: starstate.Seal(2, payload)})
	for _, tc := range []struct {
		name, variant string
		save          []byte
		reason, first string
	}{
		{"newer", "v1", newer, "mod state not restored: saved by a newer version 2", "counter 1"},
		{"no migrate", "nomigrate", v1, "mod state not restored: saved at version 1, plugin has 2 and no migrate", "counter 1"},
		{"failing migrate", "failing", v1, "mod state not restored: migrate from version 1", "counter 1"},
		{"no state capability", "nocap", v1, "mod state dropped: plugin or file not loaded", "counter without state"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := realMux(t, starContent(tc.variant, "counter"))
			g := loaded(t, m, tc.save)
			late := m.Late()
			if len(late) != 1 || !late[0].Warn || late[0].Plugin != "counter" || late[0].File != counterFile ||
				!strings.HasPrefix(late[0].Msg, tc.reason) {
				t.Fatalf("Late = %+v, want one note %q", late, tc.reason)
			}
			if lines := counterLines(g, 2); len(lines) == 0 || lines[0] != tc.first {
				t.Fatalf("after the drop: %q, want %q first", lines, tc.first)
			}
			if n, text := noticeCount(g, loadNotice); n != 1 || !strings.Contains(text, "counter/"+counterFile) {
				t.Fatalf("notices: %d %q", n, text)
			}
		})
	}
}

// Q1 (quality r1): a Starlark file that keeps state but has none yet saves
// no blob, not an empty one, and its save clears a previous save Problem.
func TestStarStateNoStateSavesNoBlob(t *testing.T) {
	t.Parallel()
	m := realMux(t, starContent("v1", "counter"))
	g := started(t, m, colony(t, 11)) // no hour yet: no state
	m.noteSave("counter", counterFile, "mod state not saved: earlier")
	if bs := m.SaveBlobs(); len(bs) != 0 {
		t.Fatalf("blobs with no state: %+v", bs)
	}
	if late := m.Late(); len(late) != 0 {
		t.Fatalf("the save Problem was not cleared: %+v", late)
	}
	if bs := takeState(t, saved(t, g)); len(bs) != 0 {
		t.Fatalf("the save's mod state: %+v", bs)
	}
	if ss := m.States(); len(ss) != 1 || ss[0].Saved {
		t.Fatalf("States: %+v", ss)
	}
}

// genColony is a generated colony of seed, whose map_generated fires when
// the scripts are attached.
func genColony(t *testing.T, seed uint64) *appgame.Game {
	t.Helper()
	return appgame.NewColony(appgame.Config{Seed: seed, Width: 32, Height: 32})
}

// C7 (38.4): States reads the saved state's sizes from any goroutine while
// the owner fires and saves.
func TestMuxStatesRace(t *testing.T) {
	t.Parallel()
	m := testMux(t, append(starPlugins("v1", "counter"), wasmPlugin("tally", "scripts/tally.wasm", tallyWasm(t)))...)
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(done)
		for h := 1; h <= 100; h++ {
			m.Fire(hourEvent(h), fixedWorld{}, nil)
			m.SaveBlobs()
		}
	}()
	for reading := true; reading; {
		select {
		case <-done:
			reading = false
		default:
		}
		if ss := m.States(); len(ss) != 2 {
			t.Errorf("States = %+v", ss)
			break
		}
	}
	wg.Wait()
	if ss := m.States(); len(ss) != 2 || !ss[0].Saved || !ss[1].Saved {
		t.Fatalf("States after the saves: %+v", ss)
	}
}

// C7 (38.4): a state-keeping file shows "not saved yet" until a save, then
// the bytes of its blob; a load shows what it restored; a new game clears
// them. Rows come in save order: per plugin its Starlark files, then its
// Wasm files.
func TestMuxStatesReportsSavedSizes(t *testing.T) {
	t.Parallel()
	counter := starPlugins("v1", "counter")[0] // its Starlark file saves before its Wasm one
	counter.Wasm = []modding.Blob{{Path: "scripts/a.wasm", Data: guest{hour: "a", state: true, version: 3}.bytes()}}
	ps := []modding.Plugin{wasmPlugin("tally", "scripts/tally.wasm", tallyWasm(t)), counter}
	m := testMux(t, ps...)
	g := started(t, m, colony(t, 11))
	want := []plugins.StateStat{
		{Plugin: "tally", File: "scripts/tally.wasm", Version: 1},
		{Plugin: "counter", File: counterFile, Version: 1},
		{Plugin: "counter", File: "scripts/a.wasm", Version: 3},
	}
	if got := m.States(); !reflect.DeepEqual(got, want) {
		t.Fatalf("before a save: %+v, want %+v", got, want)
	}
	hours(g, 2)
	data := saved(t, g)
	bs := takeState(t, data)
	if len(bs) != len(want) {
		t.Fatalf("blobs: %+v", bs)
	}
	for i := range want {
		if bs[i].Plugin != want[i].Plugin || bs[i].File != want[i].File {
			t.Fatalf("save order: blob %d is %s/%s, want %s/%s", i, bs[i].Plugin, bs[i].File, want[i].Plugin, want[i].File)
		}
		want[i].Bytes, want[i].Saved = len(bs[i].Data), true
	}
	if got := m.States(); !reflect.DeepEqual(got, want) {
		t.Fatalf("after a save: %+v, want %+v", got, want)
	}
	f := testMux(t, ps...)
	loaded(t, f, data)
	if got := f.States(); !reflect.DeepEqual(got, want) {
		t.Fatalf("after a load: %+v, want %+v", got, want)
	}
	m.Reset()
	for i := range want {
		want[i].Bytes, want[i].Saved = 0, false
	}
	if got := m.States(); !reflect.DeepEqual(got, want) {
		t.Fatalf("after Reset: %+v, want %+v", got, want)
	}
	cfg := withScripts(uiadapter.AppConfig{}, m)
	if cfg.Plugins.States == nil {
		t.Fatal("States is not wired with state-keeping files")
	}
	if cfg := withScripts(uiadapter.AppConfig{}, testMux(t, starPlugin("plain", "scripts/a.star", randSpawner))); cfg.Plugins.States != nil {
		t.Fatal("States is wired with no state-keeping file")
	}
}
