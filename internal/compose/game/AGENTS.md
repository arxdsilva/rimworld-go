# internal/compose/game

## Purpose
The client's composition root, moved out of `cmd/game` (2026-11, GAR; SOLID_GO.md §8a, HEXAGONAL_ARCHITECTURE.md §28). `Run` builds every concrete adapter the Ebitengine App needs and hands them over as its ports; `cmd/game/main.go` only parses the command line and calls `Run`.

## Owns
- `Run(opts, version, Display)` (`run.go`): log file, profiles, the fps probe, the capture, seed and biome, then the `AppConfig` and the window.
- `Report(opts, version, out)` (`selfcheck.go`): `-version` and `-selfcheck` answer before any log, config dir or window; `-selfcheck` lists every asset lookup (translations, art, splash, sounds, window icon) and the settings folder and returns 1 when one is missing (REL-003). `ConsoleOut` (`console_{windows,other}.go`) gives a `-H=windowsgui` build a stdout: a redirected one is kept, else the parent terminal's console.
- `Display` (`display.go`, 6 methods): the window and monitor, filled by `ebiten/display.Screen`; the helpers take the narrow `scaler` and `sizer`.
- Content (`content.go`, PLG-*): the plugin catalog built once at start from `modloader.DefaultRoots()` and `Settings.Plugins.Enabled` (`runContent`): its books go to new colonies, set pieces, loaded saves and the wizard; `contentid.Of` stamps saves; `view()` feeds the Plugins screens. Captures load no plugin, except the `plugins` captures (shipped `mods/` plus an in-memory fixture and in-memory settings).
- Hooks: scripts (`scripts.go`, `scriptmux.go`, PLG-060/PLG-063): `scriptHost` builds one `scriptMux` per run (nil for captures) over the loaded plugins in load order, a plugin's Starlark host before its Wasm view (`wasmhost.Host.Plugin`), one `wasmhost.Host` for every Wasm file. `withScripts` gives it to wizard colonies and loads (Reset, `UseScripts`, `UseModState`, literal nils when there is no segment, or no Wasm and no Starlark file that keeps state), restores a loaded save's plugin state (`TakeLoadedModState`; a Starlark file that keeps state → `starlarkhost.LoadState`, else a Wasm file → `wasmhost.Load`; a refusal, newer, no migrate or a failed migrate, is the note "mod state not restored: …"), takes what a save dropped after `Saves.Save` onto `Plugins.Late` only (no save changes the run; load notes also post one in-game message), and fills `Plugins.Late`, `Plugins.Stats` (with Wasm) and `Plugins.States` (with state). A failed build or load leaves the mux and the running game alone. Only the simulation owner calls Fire, SaveBlobs, Reset and restore; Late, Stats and States read locked copies and never call a host.
- Plugin state (38.4, `scriptmux_state.go`): the Starlark files that keep state are listed once, at build (`StateFiles`), fixed for the run. `SaveBlobs` saves per plugin in load order its Starlark blobs (path order) then its Wasm blobs, so a Wasm-only run saves as before, and keeps each blob's size for `States`. `Reset` also drops every Starlark state (`ResetState`) before `attach`, so a state set in `map_generated` survives a new game.
- Hooks: settings and the dev graphics overrides (`settings.go`), saves, colonist card presets and custom scenarios (`files.go`), sound and hardware (`sound.go`), usage data (`usage.go`), the update check (`update.go`), the wizard's colony builder and the dev scenes (`colony.go`).

## Depends on
Every adapter the client wires, `internal/application/game` and `devscene`, `internal/platform/{logfile,profiling,config,sysinfo,openfolder}`.

## Must not depend on
Any third-party module: Ebitengine calls go through `Display` (`internal/adapters/inbound/ebiten/display`). Nothing but `cmd/` imports this package (`TestOnlyCmdImportsCompose`).

## Contracts
- Captures read and write none of the player's files (settings, card presets, scenarios) and get no hardware reader (`TestCapturesUseTheDefaultSettings`).
- A dev graphics flag applies for the run only and is never saved (`TestDevGraphicsOverridesAreNeverSaved`).
- No usage data or update check for `dev` builds and developer runs (`TestUsageEndpoint`, `TestUpdateCheckIsOffForDevBuildsAndDevRuns`); the install ID is made once (`TestInstallIDIsMadeOnceAndKept`).
- Scripted plugins interleave in load order across runtimes (`TestMuxInterleavesPluginsInLoadOrder`); save, load and continue equals a continuous run (`TestTallyContinueEqualsContinuous`); a new game or load after a game equals one on a fresh mux (`TestNewGameAfterGame`, `TestLoadAfterGame`, Wasm and Starlark rows).
- Starlark plugin state (`starstate_game_test.go`, fixtures `testdata/starstate/<variant>/`: `v1`, `v2`, `failing`, `nomigrate`, `nocap`, `seeded`): save, load and continue equals a continuous run (`TestStarStateContinueEqualsContinuous`); saving changes nothing (`TestStarStateSaveChangesNothing`); an old save starts fresh (`TestStarStateOldSaveStartsFresh`); an older state migrates, Starlark and Wasm (`TestStarStateMigratesOnLoad`); a state the plugin cannot take is one note and one message (`TestStarStateDropNotes`); `States` is race-free and shows the saved sizes (`TestMuxStatesRace`, `TestMuxStatesReportsSavedSizes`).
- A nil concrete adapter (`*Engine`, `*Tracker`, `*Checker`) never goes into a port: the port stays nil.

## Extension API wiring
- `content.go` builds the content with the script hooks (`modding.BuildWith`) and `scriptmux.go` hands the game the plugins' capabilities and the `gameread.New` readers; the Starlark host serves the extension points, the Wasm host none.
- `TestExtE2E` (`ext_e2e_test.go`, fixtures `testdata/extapi/`, about 24 s under `-race`) proves each extension point through a real game: API refusal, capabilities, queries, defs, events, validation, panels and actions, incidents, orders, stat mods, and a deterministic state hash.

## Notes
`Run` ends the process with `log.Fatal` on a bad `-biome`, `-graphics` or `-render-scale`, a window error or a failed capture, as `cmd/game` did.
