// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package starlarkhost

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"go.starlark.net/starlark"

	"rimworld-go/internal/adapters/outbound/starlarkhost/starstate"
	"rimworld-go/internal/application/game/modstate"
	"rimworld-go/internal/application/pluginapi"
	"rimworld-go/internal/application/scripting"
	"rimworld-go/internal/domain/sim/command"
)

const stateFile = "scripts/a.star"

// stateHost is one plugin "p" with every capability and src as its one
// file, under a step limit of steps (0: MaxSteps).
func stateHost(t *testing.T, src string, steps uint64) *Host {
	t.Helper()
	if steps == 0 {
		steps = scripting.MaxSteps
	}
	h := newHost([]Plugin{declared("p", allCaps, stateFile, src)}, steps)
	if p := h.Problems(); len(p) != 0 {
		t.Fatalf("New problems: %+v", p)
	}
	return h
}

// hour fires on_hour for in-game hour n.
func hour(h *Host, n int) scripting.Result {
	return h.Fire(scripting.Event{Hook: scripting.OnHour, Tick: uint64(n) * 2500, Seed: 7}, &fakeWorld{}, nil)
}

// committed is the committed state of h's first file, "None" when it has
// none.
func committed(h *Host) string {
	if v := h.mods[0].state.value; v != nil {
		return v.String()
	}
	return "None"
}

// names are res's command names.
func names(res scripting.Result) []string {
	var out []string
	for _, c := range res.Commands {
		out = append(out, c.Name)
	}
	return out
}

// TestStateCommitsOnlyOnSuccess (C6): a staged set_state is committed
// where the call's commands are, and dropped with them.
func TestStateCommitsOnlyOnSuccess(t *testing.T) {
	t.Parallel()
	t.Run("visible next call and frozen", func(t *testing.T) {
		t.Parallel()
		h := stateHost(t, `
STATE_VERSION = 1
def on_hour(ctx):
    s = ctx.state
    if s == None:
        ctx.set_state({"a": [1]})
    elif ctx.tick == 5000:
        ctx.message("saw %s" % s)
    else:
        s["a"].append(2)
`, 0)
		hour(h, 1)
		if got := names(hour(h, 2)); !slices.Equal(got, []string{`saw {"a": [1]}`}) {
			t.Errorf("hour 2 = %q", got)
		}
		res := hour(h, 3)
		if len(res.Disabled) != 1 || !strings.Contains(res.Disabled[0].Msg, "frozen") {
			t.Errorf("mutating ctx.state: %+v, want a frozen error", res.Disabled)
		}
		if got := committed(h); got != `{"a": [1]}` {
			t.Errorf("state = %s", got)
		}
	})
	t.Run("error keeps the previous state", func(t *testing.T) {
		t.Parallel()
		h := stateHost(t, `
STATE_VERSION = 1
def on_hour(ctx):
    n = (ctx.state or 0) + 1
    ctx.set_state(n)
    if n == 2:
        fail("boom")
`, 0)
		hour(h, 1)
		if res := hour(h, 2); len(res.Disabled) != 1 {
			t.Fatalf("hour 2 = %+v, want the file off", res)
		}
		if got := committed(h); got != "1" {
			t.Errorf("state = %s, want 1", got)
		}
	})
	t.Run("step budget keeps the previous state", func(t *testing.T) {
		t.Parallel()
		h := stateHost(t, `
STATE_VERSION = 1
def on_hour(ctx):
    n = (ctx.state or 0) + 1
    ctx.set_state(n)
    if n == 2:
        for i in range(100000):
            pass
`, 5000)
		hour(h, 1)
		res := hour(h, 2)
		if len(res.Disabled) != 1 || !strings.Contains(res.Disabled[0].Msg, "too many steps") {
			t.Fatalf("hour 2 = %+v, want the step budget", res)
		}
		if got := committed(h); got != "1" {
			t.Errorf("state = %s, want 1", got)
		}
	})
	t.Run("read your writes", func(t *testing.T) {
		t.Parallel()
		h := stateHost(t, `
STATE_VERSION = 1
def on_hour(ctx):
    if ctx.tick == 2500:
        ctx.set_state([1])
    else:
        ctx.set_state(None)
    ctx.message("%s" % ctx.state)
`, 0)
		if got := names(hour(h, 1)); !slices.Equal(got, []string{"[1]"}) {
			t.Errorf("hour 1 = %q", got)
		}
		if got := names(hour(h, 2)); !slices.Equal(got, []string{"None"}) {
			t.Errorf("hour 2 = %q, a staged None reads over the committed [1]", got)
		}
		if b, err := h.SaveState("p", stateFile); b != nil || err != nil {
			t.Errorf("SaveState after set_state(None) = %x, %v", b, err)
		}
	})
	t.Run("on_pawn stages across pawns", func(t *testing.T) {
		t.Parallel()
		h := stateHost(t, `
STATE_VERSION = 1
def on_pawn(ctx, pawn):
    s = (ctx.state or 0) + pawn.id
    if pawn.id == 12 and s > 40:
        fail("too much")
    ctx.set_state(s)
`, 0)
		fireWith(h, scripting.OnPawn, 60, nil, colonists())
		if got := committed(h); got != "24" {
			t.Errorf("after one tick: %s, want 3+9+12", got)
		}
		if res := fireWith(h, scripting.OnPawn, 120, nil, colonists()); len(res.Disabled) != 1 {
			t.Fatalf("second tick = %+v, want the file off", res)
		}
		if got := committed(h); got != "24" {
			t.Errorf("after a failed tick: %s, want 24 (3 and 9 dropped with it)", got)
		}
	})
	t.Run("map_generated commits through collect", func(t *testing.T) {
		t.Parallel()
		h := stateHost(t, `
STATE_VERSION = 1
EVENTS = ["map_generated"]
def on_event(ctx, event):
    ctx.set_state({"seed": event.seed})
def on_hour(ctx):
    ctx.message("seed %d" % ctx.state["seed"])
`, 0)
		res := h.Event(scripting.Event{Kind: scripting.MapGenerated, Map: scripting.MapGen{Seed: 42, W: 10, H: 10}}, &fakeWorld{}, nil)
		if len(res.Disabled) != 0 {
			t.Fatalf("Event = %+v", res)
		}
		if got := names(hour(h, 1)); !slices.Equal(got, []string{"seed 42"}) {
			t.Errorf("hour 1 = %q", got)
		}
		if b, _ := h.SaveState("p", stateFile); b == nil {
			t.Error("SaveState after map_generated = nil")
		}
	})
	t.Run("run_incident and on_action commit", func(t *testing.T) {
		t.Parallel()
		h := stateHost(t, `
STATE_VERSION = 1
def run_incident(ctx, incident):
    ctx.set_state(incident.key)
    return True
def on_action(ctx, id):
    ctx.set_state(id)
`, 0)
		if _, ok := h.RunIncident(scripting.Event{Incident: scripting.Incident{Key: "p.storm"}}, &fakeWorld{}, nil); !ok {
			t.Fatal("run_incident did not run")
		}
		if got := committed(h); got != `"p.storm"` {
			t.Errorf("after run_incident: %s", got)
		}
		h.Act(scripting.Event{Plugin: "p", Action: "go"}, &fakeWorld{}, nil)
		if got := committed(h); got != `"go"` {
			t.Errorf("after on_action: %s", got)
		}
	})
}

// TestStateCapsAndDeclarations (C7): the state capability gates
// ctx.state, ctx.set_state, STATE_VERSION and migrate.
func TestStateCapsAndDeclarations(t *testing.T) {
	t.Parallel()
	noState := capsWithout(pluginapi.State)
	h := New([]Plugin{declared("p", noState, stateFile, "def on_hour(ctx):\n    ctx.state\n")})
	if res := hour(h, 1); len(res.Disabled) != 1 || res.Disabled[0].Msg != "ctx.state needs capability state" {
		t.Errorf("ctx.state without state: %+v", res.Disabled)
	}

	ro := New([]Plugin{declared("p", allCaps, stateFile,
		"STATE_VERSION = 1\ndef panel(ctx):\n    ctx.set_state(1)\ndef validate_command(ctx, cmd):\n    ctx.set_state(1)\n")})
	if _, res := ro.Panels(scripting.Event{}, &fakeWorld{}, nil); len(res.Disabled) != 1 || res.Disabled[0].Msg != "ctx.set_state is read-only in panel" {
		t.Errorf("set_state in panel: %+v", res.Disabled)
	}
	ro = New([]Plugin{declared("p", allCaps, stateFile, "STATE_VERSION = 1\ndef validate_command(ctx, cmd):\n    ctx.set_state(1)\n")})
	if _, _, res := ro.ValidateCommand(scripting.CommandView{Kind: "build"}, scripting.Event{}, &fakeWorld{}, nil); len(res.Disabled) != 1 || res.Disabled[0].Msg != "ctx.set_state is read-only in validate_command" {
		t.Errorf("set_state in validate_command: %+v", res.Disabled)
	}
	reads := New([]Plugin{declared("p", allCaps, stateFile, "STATE_VERSION = 1\ndef panel(ctx):\n    return {\"title\": \"s %s\" % ctx.state, \"lines\": []}\n")})
	if ps, res := reads.Panels(scripting.Event{}, &fakeWorld{}, nil); len(res.Disabled) != 0 || len(ps) != 1 || ps[0].Title != "s None" {
		t.Errorf("ctx.state in panel: %+v %+v", ps, res.Disabled)
	}

	undeclared := New([]Plugin{declared("p", noState, stateFile, "STATE_VERSION = 1\ndef migrate(v, s):\n    return s\n")})
	want := []scripting.Problem{
		{Plugin: "p", File: stateFile, Line: 2, Msg: "defines migrate but plugin.json does not declare state; it is never called"},
		{Plugin: "p", File: stateFile, Msg: "defines STATE_VERSION but plugin.json does not declare state; it keeps no state"},
	}
	if got := undeclared.Warnings(); !slices.Equal(got, want) {
		t.Errorf("Warnings = %+v,\nwant %+v", got, want)
	}
	if undeclared.KeepsState("p", stateFile) || len(undeclared.StateFiles()) != 0 || len(undeclared.Problems()) != 0 {
		t.Error("an undeclared STATE_VERSION keeps state or turns the file off")
	}

	for _, v := range []string{`"1"`, "0", "-1", "2147483648", "True", "1.0"} {
		h := New([]Plugin{declared("p", allCaps, stateFile, "STATE_VERSION = "+v+"\n")})
		want := []scripting.Problem{{Plugin: "p", File: stateFile, Msg: "STATE_VERSION must be an int in [1, 2147483647]; it keeps no state"}}
		if got := h.Warnings(); !slices.Equal(got, want) || h.KeepsState("p", stateFile) || len(h.Problems()) != 0 {
			t.Errorf("STATE_VERSION = %s: warnings %+v, keeps %v", v, got, h.KeepsState("p", stateFile))
		}
	}
	if h := New([]Plugin{declared("p", allCaps, stateFile, "STATE_VERSION = 2147483647\n")}); !h.KeepsState("p", stateFile) || len(h.Warnings()) != 0 {
		t.Errorf("STATE_VERSION = MaxVersion: %+v", h.Warnings())
	}

	for src, msg := range map[string]string{
		"def on_hour(ctx):\n    ctx.set_state(1)\n":                            "set_state: this file declares no STATE_VERSION",
		"STATE_VERSION = 1\ndef on_hour(ctx):\n    ctx.set_state(0.5)\n":       "set_state: cannot save a float",
		"STATE_VERSION = 1\ndef on_hour(ctx):\n    ctx.set_state()\n":          "set_state: got 0 arguments, want 1",
		"STATE_VERSION = 1\ndef on_hour(ctx):\n    ctx.set_state(ctx)\n":       "set_state: cannot save a ctx",
		"STATE_VERSION = 1\ndef on_hour(ctx):\n    ctx.set_state([on_hour])\n": "set_state: cannot save a function",
	} {
		h := New([]Plugin{declared("p", allCaps, stateFile, src)})
		if res := hour(h, 1); len(res.Disabled) != 1 || res.Disabled[0].Msg != msg {
			t.Errorf("%q: %+v, want %q", src, res.Disabled, msg)
		}
	}
	pawn := New([]Plugin{declared("p", allCaps, stateFile, "STATE_VERSION = 1\ndef on_pawn(ctx, pawn):\n    ctx.set_state(pawn)\n")})
	if res := fireWith(pawn, scripting.OnPawn, 60, nil, colonists()); len(res.Disabled) != 1 || res.Disabled[0].Msg != "set_state: cannot save a pawn" {
		t.Errorf("set_state(pawn): %+v", res.Disabled)
	}
	inc := New([]Plugin{declared("p", allCaps, stateFile, "STATE_VERSION = 1\ndef run_incident(ctx, incident):\n    ctx.set_state(incident)\n")})
	if res, _ := inc.RunIncident(scripting.Event{Incident: scripting.Incident{Key: "p.x"}}, &fakeWorld{}, nil); len(res.Disabled) != 1 || res.Disabled[0].Msg != "set_state: cannot save a struct" {
		t.Errorf("set_state(incident): %+v", res.Disabled)
	}
}

// counterSrc keeps an hour count and the rand draws it has seen, and
// says both each hour.
const counterSrc = `
STATE_VERSION = 3
def on_hour(ctx):
    s = ctx.state or {"n": 0, "seen": []}
    n = s["n"] + 1
    seen = list(s["seen"]) + [ctx.rand(1000)]
    ctx.message("hour %d seen %s" % (n, seen))
    ctx.set_state({"seen": seen, "n": n})
`

// TestStateSaveLoadEqualsAContinuousRun (C8): saving after 3 hours and
// loading into a fresh host gives the same next 3 hours as one 6-hour
// run; saving twice gives the same bytes and changes nothing.
func TestStateSaveLoadEqualsAContinuousRun(t *testing.T) {
	t.Parallel()
	whole := stateHost(t, counterSrc, 0)
	var want []command.Command
	for n := 1; n <= 6; n++ {
		res := hour(whole, n)
		if n > 3 {
			want = append(want, res.Commands...)
		}
	}

	a := stateHost(t, counterSrc, 0)
	for n := 1; n <= 3; n++ {
		hour(a, n)
	}
	blob, err := a.SaveState("p", stateFile)
	if err != nil || blob == nil {
		t.Fatalf("SaveState = %x, %v", blob, err)
	}
	again, _ := a.SaveState("p", stateFile)
	if !bytes.Equal(blob, again) {
		t.Errorf("SaveState twice: %x then %x", blob, again)
	}
	if v, _, err := starstate.Open(blob); err != nil || v != 3 {
		t.Errorf("Open(blob) version %d, %v", v, err)
	}
	if got := hour(a, 4).Commands; !slices.Equal(got, want[:1]) {
		t.Errorf("hour 4 after SaveState = %+v, want %+v", got, want[:1])
	}

	b := stateHost(t, counterSrc, 0)
	caller := slices.Clone(blob)
	if err := b.LoadState("p", stateFile, caller); err != nil {
		t.Fatal(err)
	}
	clear(caller) // the slot owns its own copy
	out, err := b.SaveState("p", stateFile)
	if err != nil || len(out) == 0 {
		t.Fatalf("SaveState after LoadState = %x, %v", out, err)
	}
	out[len(out)-1] ^= 0xff // a returned blob is the caller's
	if again, _ := b.SaveState("p", stateFile); !bytes.Equal(again, blob) {
		t.Errorf("SaveState after the caller's writes = %x, want %x", again, blob)
	}
	var got []command.Command
	for n := 4; n <= 6; n++ {
		r := hour(b, n)
		if len(r.Commands) != 1 || len(r.Disabled) != 0 {
			t.Fatalf("hour %d after LoadState = %+v", n, r)
		}
		got = append(got, r.Commands...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("loaded run = %+v,\nwant %+v", got, want)
	}
	if fs := b.StateFiles(); !slices.Equal(fs, []StateFile{{Plugin: "p", Path: stateFile, Version: 3}}) {
		t.Errorf("StateFiles = %+v", fs)
	}
}

// sealed is v's blob at version.
func sealed(t *testing.T, version uint32, v starlark.Value) []byte {
	t.Helper()
	p, err := starstate.Encode(v)
	if err != nil {
		t.Fatal(err)
	}
	return starstate.Seal(version, p)
}

// TestStateMigrate (C9): an older blob goes through migrate; every
// refusal names its reason, empties the slot and leaves the file on.
func TestStateMigrate(t *testing.T) {
	t.Parallel()
	const head = "STATE_VERSION = 3\ndef on_hour(ctx):\n    ctx.set_state(7)\n"
	rows := []struct {
		name, migrate string
		blob          func(t *testing.T) []byte
		steps         uint64
		want, state   string // want: "" for no error
	}{
		{name: "migrated", migrate: "def migrate(v, s):\n    return {\"from\": v, \"old\": s}\n",
			blob: func(t *testing.T) []byte { return sealed(t, 1, starlark.MakeInt(5)) }, state: `{"old": 5, "from": 1}`}, // canonical: the shorter key first
		{name: "same version", blob: func(t *testing.T) []byte { return sealed(t, 3, starlark.String("x")) }, state: `"x"`},
		{name: "None is fresh", migrate: "def migrate(v, s):\n    return None\n",
			blob: func(t *testing.T) []byte { return sealed(t, 2, starlark.MakeInt(5)) }, state: "None"},
		{name: "newer", migrate: "def migrate(v, s):\n    return s\n",
			blob: func(t *testing.T) []byte { return sealed(t, 4, starlark.MakeInt(5)) }, want: "saved by a newer version 4 (plugin has 3)"},
		{name: "no migrate", blob: func(t *testing.T) []byte { return sealed(t, 1, starlark.MakeInt(5)) },
			want: "saved at version 1, plugin has 3 and no migrate"},
		{name: "migrate fails", migrate: "def migrate(v, s):\n    fail(\"nope\")\n",
			blob: func(t *testing.T) []byte { return sealed(t, 1, starlark.MakeInt(5)) }, want: "migrate from version 1: fail: nope"},
		{name: "migrate runs out of steps", migrate: "def migrate(v, s):\n    for i in range(1000000):\n        pass\n",
			blob: func(t *testing.T) []byte { return sealed(t, 1, starlark.MakeInt(5)) }, steps: 5000, want: "migrate from version 1: Starlark computation cancelled: too many steps"},
		{name: "migrate returns a float", migrate: "def migrate(v, s):\n    return 1.5\n",
			blob: func(t *testing.T) []byte { return sealed(t, 1, starlark.MakeInt(5)) }, want: "migrate from version 1 returned a value that cannot be saved: cannot save a float"},
		{name: "bad blob", blob: func(*testing.T) []byte { return []byte("RWSS") }, want: "shorter than the 16-byte header"},
		{name: "bad payload", blob: func(*testing.T) []byte { return starstate.Seal(3, []byte{0x09}) }, want: "unknown tag 0x09"},
		{name: "bad old payload", migrate: "def migrate(v, s):\n    return s\n",
			blob: func(*testing.T) []byte { return starstate.Seal(1, []byte{0x09}) }, want: "unknown tag 0x09"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			h := stateHost(t, head+r.migrate, r.steps)
			hour(h, 1) // a state set before the load
			err := h.LoadState("p", stateFile, r.blob(t))
			if errText(err) != r.want && (r.want == "" || !strings.Contains(errText(err), r.want)) {
				t.Errorf("LoadState = %v, want %q", err, r.want)
			}
			state := r.state
			if r.want != "" {
				state = "None"
			}
			if got := committed(h); got != state {
				t.Errorf("state = %s, want %s", got, state)
			}
			if !h.KeepsState("p", stateFile) || len(h.Problems()) != 0 {
				t.Errorf("the file is off: %+v", h.Problems())
			}
		})
	}
}

// LoadState and SaveState answer for files that keep no state.
func TestStateUnknownFiles(t *testing.T) {
	t.Parallel()
	h := New([]Plugin{
		declared("p", allCaps, stateFile, "def on_hour(ctx):\n    pass\n"),
		declared("q", allCaps, stateFile, "STATE_VERSION = 1\ndef on_hour(ctx):\n    ctx.set_state(1)\n    fail(\"x\")\n"),
	})
	blob := sealed(t, 1, starlark.None)
	for _, f := range [][2]string{{"p", stateFile}, {"nope", stateFile}, {"p", "scripts/b.star"}} {
		if err := h.LoadState(f[0], f[1], blob); err == nil || !strings.Contains(err.Error(), "keeps no state") {
			t.Errorf("LoadState(%s) = %v", f, err)
		}
		if b, err := h.SaveState(f[0], f[1]); b != nil || err != nil {
			t.Errorf("SaveState(%s) = %x, %v", f, b, err)
		}
	}
	if !h.KeepsState("q", stateFile) {
		t.Fatal("q keeps no state")
	}
	hour(h, 1) // q fails and is turned off
	if h.KeepsState("q", stateFile) || len(h.StateFiles()) != 0 {
		t.Error("an off file still keeps state")
	}
	if b, _ := h.SaveState("q", stateFile); b != nil {
		t.Errorf("SaveState of an off file = %x", b)
	}
	if err := h.LoadState("q", stateFile, blob); err == nil {
		t.Error("LoadState into an off file")
	}
}

// TestResetStateStartsFresh (C10): ResetState empties every slot; a
// state committed after it (map_generated) is kept; a later failed load
// clears it.
func TestResetStateStartsFresh(t *testing.T) {
	t.Parallel()
	h := stateHost(t, `
STATE_VERSION = 1
EVENTS = ["map_generated"]
def on_event(ctx, event):
    ctx.set_state("map")
def on_hour(ctx):
    ctx.message("%s" % ctx.state)
    ctx.set_state("hour")
`, 0)
	hour(h, 1)
	h.ResetState()
	if b, _ := h.SaveState("p", stateFile); b != nil {
		t.Errorf("SaveState after ResetState = %x", b)
	}
	if got := names(hour(h, 2)); !slices.Equal(got, []string{"None"}) {
		t.Errorf("ctx.state after ResetState = %q", got)
	}
	h.ResetState()
	h.Event(scripting.Event{Kind: scripting.MapGenerated}, &fakeWorld{}, nil)
	if got := committed(h); got != `"map"` {
		t.Errorf("state after map_generated = %s", got)
	}
	if b, _ := h.SaveState("p", stateFile); b == nil {
		t.Error("the map_generated state is not saved")
	}
	if err := h.LoadState("p", stateFile, []byte("bad")); err == nil {
		t.Error("LoadState(bad) = nil")
	}
	if b, _ := h.SaveState("p", stateFile); b != nil {
		t.Errorf("a failed load left %x", b)
	}
}

// TestContractFitsModState (C5): the largest blob fits a modstate blob's
// data.
func TestContractFitsModState(t *testing.T) {
	t.Parallel()
	if starstate.HeaderLen+starstate.MaxPayload > modstate.MaxData {
		t.Errorf("HeaderLen+MaxPayload = %d, over modstate.MaxData %d", starstate.HeaderLen+starstate.MaxPayload, modstate.MaxData)
	}
	if n := len(starstate.Seal(starstate.MaxVersion, make([]byte, starstate.MaxPayload))); n > modstate.MaxData {
		t.Errorf("the largest blob is %d bytes", n)
	}
}
