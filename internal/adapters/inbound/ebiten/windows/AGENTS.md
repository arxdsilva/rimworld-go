# internal/adapters/inbound/ebiten/windows

## Purpose
The colony's main-tab windows: Work, Schedule, Assign, Animals (with the wildlife list), Research, Quests, History and Factions, and the window chrome they share. `Set` owns which window is open and its mode, declares the widgets, draws and handles clicks; it reaches the simulation and the rest of the client through `Shell`. Feature package (ARCH-005 wave 5.3, agent A5).

## Owns
- `Set` (39 methods, 26 exported; the 40-method limit): the kit window, `Want`, `Rect`, `Anchor`, `Buttons`, `Click`, `Show`, `Declare`, `Draw`, and the wild-row focus cycle (`focus`). Five unexported methods came with the management screens (`mgmt.go`): `rowShown`, `groupFilter`, `groupSelect`, `searchBar`, `selection`.
- Eight window types, each `struct{*Set}`: `Work`, `Schedule`, `Assign`, `Animals` (14 methods), `Research` (16: the RSCH-2 tech tree; its state is `researchState` in `research_tree.go`, the layout `layoutTree` in `research_layout.go`, the info panel in `research_panel.go`), `Quests` (QST-3: `quests.go` the 3-tab list and `Select` for `ports.ShowQuest`, `quests_layout.go` the 1010 x 641 rects, `quests_detail.go` the detail pane, `quests_rich.go` coloured runs built from the typed args, `quests_pawncard.go` the pawn reward chip and card, `quests_prefs.go` the frameless Reward preferences dialog, `quests_text.go` the lang keys), `History`, `Factions`. The launch method is `Launch`, not `Open`, so it does not hide the field.
- Interfaces: `Reader` (`Wildlife`, `History`, `IncapableReason`), `Labels` (8, at the cap: `PawnLabel`, `AnimalLabel`, `AnimalHealth`, `CareShort`, `Factions`, `FactionName`, `DrawAnimalIcon`, `DrawPassion`), `Host` (7: `Env`, `WindowRect`, `CenterOnMap`, `AreaDropdown`, `ManageAreas`, `Float`, `DrawPortrait`); `PawnPicks` (1: `PawnIDs`, deps.go:50), the `Env.Picks` field at deps.go:43.
- `Shell` = `Chrome (Sizer + Dispatcher + Texts) + Commands + World + PawnSel + Widgets + Labels + Host`. Every label goes through `Shell.T`/`lang.Tf` (OPT-001); the exported text helpers (`AnimalDoing`, `FollowCell`, `DrawGoodwillChart`, ...) keep their English signatures and wrap an unexported `tr lang.Tr` variant; the Work header texts live in `Work.help`/`colName` (`WorkHelp`/`WorkColumns` stay the English reference).
- Management screens (`mgmt.go`, `assign_groups.go`, `work_presets.go`, `schedule_groups.go`): `mgmtState` holds each screen's search text (`matchQuery`, allocation-free), the group filter, the group name field, the bulk Area choice and a reused selection buffer. Assign's toolbar and bulk rows emit `EditPawnGroup` and `ApplyToPawns`; Work's preset row emits `EditWorkPreset`; Schedule's Copy to group emits `ApplyToPawns` (`ApplySchedule`). Groups and presets are read only from `WorldView.PawnGroups`; the map's selection comes from `Env.Picks`.
- Mouse painting (CTL-013..015, 019), `paint.go`: one `painter` on `Set` (one window is open at a time): a first click arms it with its value, and `Drag` spreads that value over the cells the held mouse enters, once each. Schedule, Work and Assign use it; `Assign.Drag` covers Drugs, Medical and Food. Work: `RightClick` lowers a cell or runs a header with the right button, `HeadClick` needs Shift, incapable colonists are skipped silently. `Animals.WildArrow` is the arrow to a hovered wild row; it needs the shell's `WorldToScreenF` through the consumer-owned `mapProjector`.
- History (`history.go`, `combat_log.go`, `records.go`): five tabs in the order Events, Combat, Threats, Records, Wealth (`history.go:82`). Combat and Threats are typed rows from `CombatRows` and `ThreatRows` (`combat_log.go:22`, `:27`; no reflection); Records has a Damage taken column (`records.go:76`).

## Depends on
- Leaves: `art`, `gfx`, `ids`, `inputframe`, `ports`, `uikit`.
- `application/game` read models; domain `ai/work`, `building/construction`, `faction`, `pawn/drug`, `pawn/medcare`, `pawn/schedule`, `pawn/skill`, `sim/clock`, `sim/command`, `sim/entity`.

## Must not depend on
- Feature packages (`hud`, `architect`, `inspector`, `orders`, `dialogs`, `learn`, `devtools`, `perf`, `options`, `wizard`, `mainmenu`, `selection`).
- `render/*`: windows draw UI, not the map.

## Contracts
- `Shell` is composed in the root's `windows_compat.go`; `Set` never reaches `App`.
- Window actions leave as `command.Command` through `ports.Commands`, or as `ports.Intent` (`ShowWindow`, `CloseWindows`) for navigation.
- The window mode and preset are per-session UI state.
- Group commands leave only from toolbar buttons whose disabled reason is clear (empty or duplicate name, 32 groups, no selection). Delete, Apply and Copy to group wait for a confirm. Set members is disabled while the selection is empty, so it cannot clear a group by accident.

## Invariants
- Research tab (RSCH-2): the tree's layout and texts are rebuilt only when `World().Research` hands out a different slice or the projects' set changes (`TestResearchTreeCachesAndDoesNotAllocatePerFrame`); a box click selects (`research.pick.<id>`), only Start research (`research.start`) sends SetResearch; everything draws clipped to the window (`TestResearchTreeDrawsInsideAtEveryOffset`, root).
- Quests (QST-3): the window reads only `World().Quests` and `NoGoodwill`; Accept, Dismiss, Restore and the preference checks leave as commands; links leave as `JumpTo`/`OpenWorld` intents; quest text is never parsed back (runs come from the typed args).
- Every window declares its widgets once per `Update` (`TestKitWindowOpensTogglesAndCloses`).
- Animal columns drop to fit only through the declared `colonyDrops` (`TestAnimalColumnsDropToFit`, `TestColonyColumnsDrawn`); presets cycle (`TestNextPresetCycles`).
- QA-002: a window with column headers places its cells through a free func returning `[]uikit.TableCell` that its draw, header and buttons read (one geometry source), and registers a column test (`uikit.ColumnScreens` + `uikit.ColumnGaps`) in the root `columnTests()`; `columns_helper_test.go` gives the production rects (`windowsMainTabRect`, `windowsKitBody`).
- History Threats (DEF 3.1): the tab lists only `Threat` entries, newest first (`TestThreatRowsOnlyThreatsNewestFirst`); the Combat and Threats tabs share one list drawer (`eventList`).

## Hot paths
- `Draw` paints the open window per frame from read models. Widget declaration runs once per `Update`. No allocation claim.

## Tests
- 35 source files, 31 test files, 128 `Test*` functions; `fakeShell` (11 methods) and `fakeHost` (8 methods).
- Coverage 76.2 % with `-race` (2026-11-30; was 18.1 % at ARCH-005). New functions in the management files are 83-100 % covered; the windows run mostly through the root journey tests.

## Notes
- `plugin_panels.go` is the in-colony "Plugins" main tab window: it draws the panels plugins' `panel(ctx)` hooks return (read-only text and at most 4 actions) and sends a pressed action as a typed `ScriptAction` command; it never calls a script (`plugin_panels_test.go`). Panels are empty after a load until the next in-game hour.
- `App.ng` stays on App because `Env.Planet` reads it.
- The wizard-to-factions glue stays in the root.
- Lowest coverage among the feature packages: add tests with any change to a window's click handling.
