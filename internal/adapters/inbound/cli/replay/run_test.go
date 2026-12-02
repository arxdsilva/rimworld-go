// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package replay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"rimworld-go/internal/application/game"
	"rimworld-go/internal/application/game/contentid"
	appreplay "rimworld-go/internal/application/replay"
	"rimworld-go/internal/domain/sim/command"
)

func record(t *testing.T) string {
	t.Helper()
	o := appreplay.Options{Seed: 7, Width: 24, Height: 24}
	g := game.NewColony(game.Config{Seed: o.Seed, Width: o.Width, Height: o.Height})
	r := appreplay.NewRecorder(g, o, 50, contentid.Current().Hash)
	r.Step(20)
	r.Apply(command.Command{Kind: command.DesignateStockpile, X: 3, Y: 3, X2: 5, Y2: 5})
	r.Step(60)
	r.Apply(command.Command{Kind: command.DesignateWall, X: 8, Y: 8, X2: 12, Y2: 8})
	r.Step(120)
	path := filepath.Join(t.TempDir(), "run.replay")
	var buf bytes.Buffer
	if err := appreplay.Encode(&buf, r.File()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Main(append([]string{"replay"}, args...), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestMainRecordThenVerify(t *testing.T) {
	code, out, errOut := run("verify", record(t))
	if code != 0 || !strings.Contains(out, "\nok: ") || !strings.Contains(out, "2 commands") ||
		!strings.HasPrefix(out, "content: match "+fmt.Sprintf("%016x", contentid.Current().Hash)+"\n") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

// rewrite decodes the recording at path, applies edit to its JSON map and
// writes the result to a new file in a fresh temp dir.
func rewrite(t *testing.T, path string, edit func(m map[string]any)) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	b, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "rewritten.replay")
	if err := os.WriteFile(out, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMainContentMismatchExits1(t *testing.T) {
	path := rewrite(t, record(t), func(m map[string]any) { m["content"] = "0000000000000001" })
	code, out, errOut := run("verify", path)
	want := "content hash mismatch: recorded 0000000000000001, this run " + fmt.Sprintf("%016x", contentid.Current().Hash)
	if code != 1 || !strings.Contains(out, want) || strings.Contains(out, "ok:") {
		t.Fatalf("exit %d out %q err %q, want 1 and %q", code, out, errOut, want)
	}
}

func TestMainVerifiesV1File(t *testing.T) {
	path := rewrite(t, record(t), func(m map[string]any) {
		m["version"] = 1
		delete(m, "content")
	})
	code, out, errOut := run("verify", path)
	if code != 0 || !strings.Contains(out, "content: unknown (replay version 1)") || !strings.Contains(out, "ok:") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestMainTamperedExits1(t *testing.T) {
	path := record(t)
	b, _ := os.ReadFile(path)
	f, err := appreplay.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	tick := f.Checkpoints[2].Tick
	f.Checkpoints[2].Hash = "0000000000000000"
	var buf bytes.Buffer
	if err := appreplay.Encode(&buf, f); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run("verify", path)
	want := "replay: checkpoint tick " + strconv.FormatUint(tick, 10) + ": hash "
	if code != 1 || !strings.Contains(out, "\n"+want) {
		t.Fatalf("exit %d out %q, want prefix %q", code, out, want)
	}
}

func TestMainBadInput(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := record(t)
	b, _ := os.ReadFile(good)
	cases := map[string][]string{
		"no args":     {},
		"no file":     {"verify"},
		"extra":       {"verify", good, "x"},
		"unknown sub": {"frobnicate", good},
		"bad flag":    {"-nope"},
		"missing":     {"verify", filepath.Join(dir, "absent")},
		"bad version": {"verify", write("v.json", versionBump(string(b)))},
		"malformed":   {"verify", write("m.json", "{not json")},
	}
	for name, args := range cases {
		if code, _, errOut := run(args...); code != 2 || errOut == "" {
			t.Errorf("%s: exit %d err %q, want 2 and a message", name, code, errOut)
		}
	}
	if code, _, _ := run("-h"); code != 0 {
		t.Errorf("-h exit %d, want 0", code)
	}
}

func TestVerifyFileSizeCap(t *testing.T) {
	path := record(t)
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := verify(path, st.Size()-1, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "replay: file exceeds ") {
		t.Fatalf("over cap: exit %d err %q", code, errOut.String())
	}
	errOut.Reset()
	if code := verify(path, st.Size(), &out, &errOut); code != 0 {
		t.Fatalf("at cap: exit %d err %q", code, errOut.String())
	}
}

func TestMainPreStartCommandExits2(t *testing.T) {
	path := record(t)
	b, _ := os.ReadFile(path)
	f, _ := appreplay.Decode(bytes.NewReader(b))
	f.Commands[0].At = 1
	f.Checkpoints = f.Checkpoints[:0]
	var buf bytes.Buffer
	_ = appreplay.Encode(&buf, f)
	_ = os.WriteFile(path, buf.Bytes(), 0o600)
	if code, _, errOut := run("verify", path); code != 2 {
		t.Fatalf("exit %d err %q, want 2", code, errOut)
	}
}

func versionBump(s string) string {
	return strings.Replace(s, `"version": 2`, `"version": 99`, 1)
}
