// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

package game

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"rimworld-go/internal/application/game/pawngroup"
	"rimworld-go/internal/domain/ai/work"
	"rimworld-go/internal/domain/pawn/backstory"
	"rimworld-go/internal/domain/pawn/health"
	"rimworld-go/internal/domain/pawn/medcare"
	"rimworld-go/internal/domain/pawn/pawngen"
	"rimworld-go/internal/domain/pawn/schedule"
	"rimworld-go/internal/domain/sim/command"
	"rimworld-go/internal/domain/sim/entity"
)

// The game side of pawn groups and work presets (#22): group commands
// expand into the per-pawn commands, the read model, the save.

func groupIDs(ids ...entity.EntityID) []uint64 {
	out := make([]uint64, len(ids))
	for i, id := range ids {
		out[i] = uint64(id)
	}
	return out
}

func createGroup(name string, ids ...entity.EntityID) command.Command {
	return command.Command{Kind: command.EditPawnGroup, Mode: command.GroupCreate, Name: command.GroupPayload(name, groupIDs(ids...))}
}

func savePreset(from entity.EntityID, name string) command.Command {
	return command.Command{Kind: command.EditWorkPreset, Mode: command.PresetSave, Pawn: uint64(from), Name: name}
}

func applyTo(group int, mode uint8, count int, pawn entity.EntityID) command.Command {
	return command.Command{Kind: command.ApplyToPawns, Index: group, Mode: mode, Count: count, Pawn: uint64(pawn)}
}

// pawnSettings is everything a group apply can change for one pawn.
type pawnSettings struct {
	prio    work.Priorities
	sched   schedule.Grid
	area    int
	outfit  int
	food    int
	care    medcare.Policy
	ownCare bool
}

func settingsOf(g *Game, id entity.EntityID) pawnSettings {
	c, own := g.care.Policy.Own(id)
	return pawnSettings{prio: g.prioOf(id), sched: g.scheduleOf(id), area: g.AreaOf(id),
		outfit: outfitBook(g).Of(id).ID, food: g.sk.diet.Of(id, false).ID, care: c, ownCare: own}
}

// otherPolicies are an apparel and a food policy id that ada does not hold.
func otherPolicies(t *testing.T, g *Game, ada entity.EntityID) (outfitID, foodID int) {
	t.Helper()
	outfitID, foodID = -1, -1
	for _, p := range outfitBook(g).Policies() {
		if p.ID != outfitBook(g).Of(ada).ID {
			outfitID = p.ID
		}
	}
	for _, p := range g.sk.diet.Named() {
		if p.ID != g.sk.diet.Of(ada, false).ID {
			foodID = p.ID
		}
	}
	if outfitID < 0 || foodID < 0 {
		t.Fatalf("no second policy: outfit %d food %d", outfitID, foodID)
	}
	return outfitID, foodID
}

func incapableToasts(g *Game) int {
	n := 0
	for _, m := range g.messages {
		if strings.HasPrefix(m.Text, "Incapable:") {
			n++
		}
	}
	return n
}

// groupColony is twoMaps plus, on the first map, Pip (incapable of
// mining), Cal and Pris; ada is on the first map, bo on the second.
func groupColony(t *testing.T) (g *Game, ada, bo, pip, cal, pris entity.EntityID) {
	t.Helper()
	g, bo, _, _, _, _ = twoMaps(t)
	ada = g.maps[0].pawnIDs[0]
	bs := backstoryWith(t, backstory.Mining)
	pip = spawnGen(t, g, 4, 8, genPawn("Pip", func(p *pawngen.Pawn) { p.Adulthood = bs.ID }))
	var err error
	if cal, err = g.SpawnNamedPawn(8, 8, "Cal"); err != nil {
		t.Fatal(err)
	}
	if pris, err = g.SpawnNamedPawn(10, 8, "Pris"); err != nil {
		t.Fatal(err)
	}
	if !g.incapableWork(pip).Enabled(work.Mine) {
		t.Fatal("pip can mine")
	}
	return g, ada, bo, pip, cal, pris
}

// TestPawnGroupCommandsApply (C1): each mode changes the real per-pawn state
// of every live member; a dead member and a prisoner are left alone; a
// member on the second map gets everything but the area, and LastArea
// counts it as skipped.
func TestPawnGroupCommandsApply(t *testing.T) {
	t.Parallel()
	g, ada, bo, pip, cal, pris := groupColony(t)
	g.Enqueue(command.Command{Kind: command.SetWorkPriority, Pawn: uint64(ada), Work: command.WorkMine, Count: 1})
	g.Enqueue(command.Command{Kind: command.SetWorkPriority, Pawn: uint64(ada), Work: command.WorkCook, Count: 4})
	g.Enqueue(command.Command{Kind: command.SetSchedule, Pawn: uint64(ada), Index: 3, Mode: uint8(schedule.Recreation)})
	g.Enqueue(createGroup("Crew", ada, pip, bo, cal, pris))
	g.Enqueue(savePreset(ada, "Diggers"))
	g.Step(1)
	if v := g.World().PawnGroups; len(v.Groups) != 1 || len(v.Presets) != 1 || len(v.Groups[0].Members) != 5 {
		t.Fatalf("book after setup: %+v", v)
	}
	g.die(cal, health.CauseInjury)
	g.makePrisoner(pris, ada)
	calWas, prisWas := settingsOf(g, cal), settingsOf(g, pris)
	outfitID, foodID := otherPolicies(t, g, ada)
	toasts := incapableToasts(g)

	for _, c := range []command.Command{
		applyTo(1, command.ApplyWorkPreset, 1, 0),
		applyTo(1, command.ApplySchedule, 0, ada),
		applyTo(1, command.ApplyArea, command.AreaHome, 0),
		applyTo(1, command.ApplyOutfit, outfitID, 0),
		applyTo(1, command.ApplyFood, foodID, 0),
		applyTo(1, command.ApplyMedical, int(medcare.HerbalMax), 0),
	} {
		g.Enqueue(c)
	}
	g.Step(1)

	preset := g.World().PawnGroups.Presets[0].Priorities
	for _, id := range []entity.EntityID{ada, pip, bo} {
		s := settingsOf(g, id)
		for tp := work.Type(0); tp < work.NumTypes; tp++ {
			want := int(preset[tp])
			if g.incapableWork(id).Enabled(tp) {
				want = 0
			}
			if int(s.prio[tp]) != want {
				t.Errorf("pawn %d work %v: %d, want %d", id, tp, s.prio[tp], want)
			}
		}
		if s.sched != g.scheduleOf(ada) || s.sched.At(3) != schedule.Recreation {
			t.Errorf("pawn %d schedule %v", id, s.sched)
		}
		if s.outfit != outfitID || s.food != foodID || s.care != medcare.HerbalMax || !s.ownCare {
			t.Errorf("pawn %d policies %+v, want outfit %d food %d", id, s, outfitID, foodID)
		}
	}
	if preset[work.Mine] != 1 || preset[work.Cook] != 4 || g.prioOf(pip)[work.Mine] != 0 || g.prioOf(bo)[work.Mine] != 1 {
		t.Errorf("preset %v, pip %v, bo %v", preset, g.prioOf(pip), g.prioOf(bo))
	}
	if n := incapableToasts(g); n != toasts {
		t.Errorf("%d incapable toasts, want %d", n, toasts)
	}
	if g.AreaOf(ada) != command.AreaHome || g.AreaOf(pip) != command.AreaHome || g.AreaOf(bo) != command.AreaUnrestricted {
		t.Errorf("areas ada %d pip %d bo %d", g.AreaOf(ada), g.AreaOf(pip), g.AreaOf(bo))
	}
	if got, want := g.World().PawnGroups.LastArea, (pawngroup.AreaReport{Group: 1, Ref: command.AreaHome, Applied: 2, Skipped: 1}); got != want {
		t.Errorf("LastArea %+v, want %+v", got, want)
	}
	if got := settingsOf(g, cal); !reflect.DeepEqual(got, calWas) {
		t.Errorf("dead member changed: %+v, was %+v", got, calWas)
	}
	if got := settingsOf(g, pris); !reflect.DeepEqual(got, prisWas) {
		t.Errorf("prisoner changed: %+v, was %+v", got, prisWas)
	}
}

// TestPawnGroupWorldView (C2): after the applying tick, and at once through
// ApplyPending, World lists the group with its members and stored count,
// with the view cache on.
func TestPawnGroupWorldView(t *testing.T) {
	t.Parallel()
	g, ada, bo, pip, cal, _ := groupColony(t)
	g.SetViewCache(true)
	if v := g.World().PawnGroups; len(v.Groups) != 0 || len(v.Presets) != 0 {
		t.Fatalf("a new colony has groups: %+v", v)
	}
	g.Enqueue(createGroup("Crew", bo, ada, cal))
	g.Step(1)
	v := g.World().PawnGroups
	if len(v.Groups) != 1 || v.Groups[0].ID != 1 || v.Groups[0].Name != "Crew" || v.Groups[0].Stored != 3 ||
		!slices.Equal(v.Groups[0].Members, []entity.EntityID{bo, ada, cal}) {
		t.Fatalf("after the tick: %+v", v)
	}
	g.die(cal, health.CauseInjury)
	g.Step(1)
	if gv := g.World().PawnGroups.Groups[0]; gv.Stored != 3 || !slices.Equal(gv.Members, []entity.EntityID{bo, ada}) {
		t.Fatalf("after a death: %+v", gv)
	}
	g.Enqueue(command.Command{Kind: command.EditPawnGroup, Index: 1, Mode: command.GroupSetMembers, Name: command.PackIDs(groupIDs(pip, ada))})
	g.Enqueue(savePreset(ada, "Ada's"))
	g.ApplyPending()
	v = g.World().PawnGroups
	if gv := v.Groups[0]; gv.Stored != 2 || !slices.Equal(gv.Members, []entity.EntityID{pip, ada}) || len(v.Presets) != 1 || v.Presets[0].Name != "Ada's" {
		t.Fatalf("paused, after ApplyPending: %+v", v)
	}
}

// TestPawnGroupAreaCountsOnlyAccepted (AC-4): a downed member on the map is
// one AssignArea refuses (areas.go), so LastArea counts it skipped, not
// applied, and the Assign window's count matches what changed.
func TestPawnGroupAreaCountsOnlyAccepted(t *testing.T) {
	t.Parallel()
	g, ada, bo, pip, _, _ := groupColony(t)
	g.Enqueue(createGroup("Crew", ada, pip, bo))
	g.Step(1)
	v, _ := g.vital.Get(pip)
	v.Status = health.Downed
	g.vital.Set(pip, v)
	g.Enqueue(applyTo(1, command.ApplyArea, command.AreaHome, 0))
	g.ApplyPending()
	if g.AreaOf(ada) != command.AreaHome || g.AreaOf(pip) != command.AreaUnrestricted || g.AreaOf(bo) != command.AreaUnrestricted {
		t.Fatalf("areas ada %d pip %d bo %d", g.AreaOf(ada), g.AreaOf(pip), g.AreaOf(bo))
	}
	applied := 0
	for _, id := range []entity.EntityID{ada, pip, bo} {
		if g.AreaOf(id) == command.AreaHome {
			applied++
		}
	}
	want := pawngroup.AreaReport{Group: 1, Ref: command.AreaHome, Applied: applied, Skipped: 3 - applied}
	if got := g.World().PawnGroups.LastArea; got != want {
		t.Fatalf("LastArea %+v, want %+v", got, want)
	}
}

// TestPawnGroupRefusesNonColonists: a raider, an animal or an unknown id
// never becomes a member, whether the command is refused or filtered.
func TestPawnGroupRefusesNonColonists(t *testing.T) {
	t.Parallel()
	g, ada, _, _, _, _ := groupColony(t)
	deer, err := g.SpawnAnimal("deer", 12, 6)
	if err != nil {
		t.Fatal(err)
	}
	raider := spawnRaiderAt(t, g, 14, 6, 1)
	g.Enqueue(createGroup("Mixed", ada, raider, deer, 99999))
	g.Enqueue(createGroup("Strangers", raider, deer))
	g.Enqueue(applyTo(0, command.ApplyMedical, int(medcare.NoCare), raider))
	g.ApplyPending() // as TestColonistOrderRefuses: a bare test raider is not stepped
	if len(g.World().PawnGroups.Groups) == 0 {
		t.Fatal("the colonist's group was not made")
	}
	for _, gr := range g.World().PawnGroups.Groups {
		if gr.Stored != len(gr.Members) || slices.ContainsFunc(gr.Members, func(id entity.EntityID) bool { return id != ada }) {
			t.Errorf("group %+v holds a non-colonist", gr)
		}
	}
	if s := g.sk.groups.Export(groupHost(g)); s != nil {
		for _, gs := range s.Groups {
			if slices.ContainsFunc(gs.Members, func(id entity.EntityID) bool { return id != ada }) {
				t.Errorf("saved group %+v holds a non-colonist", gs)
			}
		}
	}
	if _, own := g.care.Policy.Own(raider); own {
		t.Error("a list apply reached a raider")
	}
}

// groupStream is a command stream using every group kind.
func groupStream(ids []entity.EntityID) []command.Command {
	return []command.Command{
		createGroup("All", ids...),
		createGroup("Two", ids[:2]...),
		{Kind: command.EditPawnGroup, Index: 2, Mode: command.GroupRename, Name: "Pair"},
		{Kind: command.SetWorkPriority, Pawn: uint64(ids[0]), Work: command.WorkCook, Count: 1},
		savePreset(ids[0], "Cooks"),
		applyTo(1, command.ApplyWorkPreset, 1, 0),
		{Kind: command.EditWorkPreset, Index: 1, Mode: command.PresetRename, Name: "Chefs"},
		{Kind: command.SetSchedule, Pawn: uint64(ids[1]), Index: 22, Mode: uint8(schedule.Work)},
		applyTo(2, command.ApplySchedule, 0, ids[1]),
		applyTo(0, command.ApplyMedical, int(medcare.NoMeds), 0),
		applyTo(1, command.ApplyArea, command.AreaHome, 0),
	}
}

func groupStreamRun(t *testing.T) *Game {
	t.Helper()
	g := NewColony(Config{Seed: 5, Width: 40, Height: 40})
	ids := slices.Clone(g.pawnIDs)
	if len(ids) < 2 {
		t.Fatalf("%d colonists", len(ids))
	}
	for i, c := range groupStream(ids) {
		if c.Kind == command.ApplyToPawns && c.Index == 0 {
			c.Name = command.PackIDs(groupIDs(ids[1:]...))
		}
		g.Enqueue(c)
		g.Step(1 + i%3)
	}
	g.Step(30)
	return g
}

// TestPawnGroupDeterministic (C5): two games fed the same stream, with all
// three group kinds, end in the same state.
func TestPawnGroupDeterministic(t *testing.T) {
	t.Parallel()
	a, b := groupStreamRun(t), groupStreamRun(t)
	if a.sk.groups.Export(groupHost(a)) == nil {
		t.Fatal("the stream left no book")
	}
	if ha, hb := a.StateHash(), b.StateHash(); ha != hb {
		t.Fatalf("hashes %#x vs %#x", ha, hb)
	}
	if !reflect.DeepEqual(a.World().PawnGroups, b.World().PawnGroups) {
		t.Fatal("views differ")
	}
}

// TestPawnGroupSaveRoundTrip (C3): groups and presets survive a save; a
// member dead before the save is not in the loaded group; the same group
// commands after the load change both games alike.
func TestPawnGroupSaveRoundTrip(t *testing.T) {
	t.Parallel()
	g, ada, bo, pip, cal, _ := groupColony(t)
	if h := saveLoad(t, g); h.sk.groups.Export(groupHost(h)) != nil || h.StateHash() != g.StateHash() {
		t.Fatal("an unused book saved something or moved the hash")
	}
	g.Enqueue(command.Command{Kind: command.SetWorkPriority, Pawn: uint64(ada), Work: command.WorkGrow, Count: 2})
	g.Enqueue(createGroup("Crew", ada, bo, pip, cal))
	g.Enqueue(createGroup("Solo", bo))
	g.Enqueue(savePreset(ada, "Growers"))
	g.Step(1)
	g.die(cal, health.CauseInjury)
	h := saveLoad(t, g)
	want := g.sk.groups.Export(groupHost(g))
	if got := h.sk.groups.Export(groupHost(h)); !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded book %+v, want %+v", got, want)
	}
	if want == nil || len(want.Groups) != 2 || slices.Contains(want.Groups[0].Members, cal) {
		t.Fatalf("saved book %+v: want two groups, without the dead", want)
	}
	gv := h.World().PawnGroups
	if len(gv.Groups) != 2 || gv.Groups[0].Stored != 3 || !slices.Equal(gv.Groups[0].Members, []entity.EntityID{ada, bo, pip}) ||
		!reflect.DeepEqual(gv.Presets, g.World().PawnGroups.Presets) {
		t.Fatalf("loaded view %+v", gv)
	}
	if h.StateHash() != g.StateHash() {
		t.Fatal("the save moved the hash")
	}
	outfitID, foodID := otherPolicies(t, g, ada)
	for _, x := range []*Game{g, h} {
		x.Enqueue(command.Command{Kind: command.SetSchedule, Pawn: uint64(bo), Index: 5, Mode: uint8(schedule.Sleep)})
		x.Enqueue(applyTo(1, command.ApplyWorkPreset, 1, 0))
		x.Enqueue(applyTo(1, command.ApplySchedule, 0, bo))
		x.Enqueue(applyTo(1, command.ApplyOutfit, outfitID, 0))
		x.Enqueue(applyTo(1, command.ApplyFood, foodID, 0))
		x.Enqueue(applyTo(2, command.ApplyMedical, int(medcare.Best), 0))
		x.Step(2)
	}
	for _, id := range []entity.EntityID{ada, bo, pip} {
		if a, b := settingsOf(g, id), settingsOf(h, id); !reflect.DeepEqual(a, b) || a.food != foodID {
			t.Errorf("pawn %d: %+v vs loaded %+v", id, a, b)
		}
	}
	if g.StateHash() != h.StateHash() {
		t.Fatal("the reloaded game went its own way")
	}
}

// TestOldSavesLoadWithoutPawnGroups (C4): the v1, v2 and v12 fixtures load
// with no groups and no presets.
func TestOldSavesLoadWithoutPawnGroups(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"testdata/premotion_v1.sav", ng1V2Fixture, saveV12Fixture} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		g := loadBytes(t, data)
		if s := g.sk.groups.Export(groupHost(g)); s != nil {
			t.Errorf("%s: book %+v", path, s)
		}
		if v := g.World().PawnGroups; len(v.Groups) != 0 || len(v.Presets) != 0 {
			t.Errorf("%s: view %+v", path, v)
		}
	}
}
