# internal/application/game/activity

## Purpose
Per-map chunk activity index (40.1): each 16×16 chunk is Sleeping, Background, Active or Critical, and upkeep passes (plant scan, loose-stack rot, fuel burn) skip Sleeping chunks. Derived only, never saved. A consumer sub-package of `internal/application/game` (`.agents/specs/SOLID_GO.md` §10). The level rules (strides, holds, `Classify`, `Settle`) are domain rules in `internal/domain/world/chunk/activity.go`.

## Owns
- `Index` (index.go): one map's counters and chunk levels. `Sync` (rebuild on a stamp change), `SyncBurners`, `Census` (reclassifies every chunk, every `chunk.CensusEvery` = 60 ticks, system "activity" in PhasePlants), the O(1) hooks `PlantAdded`, `PlantRemoved` and `StackMoved`, the gates `Skip` and `SkipChunk`, `SetAlwaysOn` (turns every gate off, for A/B proofs), and the read model `View` and `Level`.
- `Host`, `Census`, `Contents` (deps.go): the roles the index reads through. `Host` embeds `Census` and `Contents`; each interface stays at or under 8 methods.
- `Mark`, `Cell`, `StackAt`, `Stamp`, `System` (`Plants`, `Items`, `Buildings`) and `View` (deps.go): the value types that cross the roles.

## Depends on
- `internal/domain/world/chunk` (levels, strides, holds, `Classify`, `Settle`, `CensusEvery`).

## Must not depend on
- `internal/application/game` (the game root): the roles in deps.go are the only way in. The game implements them in `chunk_view.go`.

## Contracts
- Gate invariant: a chunk is skipped only when Sleeping, which holds only when its three upkeep counters (plants, perishable loose stacks, fuelled burners) are zero. A skipped visit is therefore a no-op, and gated and always-on runs must hash equal.
- Any increment (a plant, a loose perishable stack, a fuel refill) raises its chunk to Background at once; only a hold-expired fall lowers it.
- Not saved. Rebuilt from the simulation on a stamp change (grid size, store identity, counts); a map switch changes the stores, so it rebuilds.
- `game.go` holds one `Index` by value (`chunkAct`, `game.go:479`) and reads it through `activityOf` (`chunk_view.go`).

## Invariants
- Stamp store identities are compared with `==`; hosts pass pointer-shaped values only.
- The hooks never rebuild: pickups and drops keep the counters, and a bypassed hook shows up in `View.Rebuilds`.
- `selfCheck` (only when `Host.SelfCheck` is true) recounts every counter and panics naming the chunk; a hidden upkeep fails it (`TestSelfCheckPanicsOnHiddenUpkeep`).
- Hysteresis: a chunk holds its level for the hold before a fall, so it never flaps (`TestIndexDoesNotFlap`, `TestRaisedChunkHoldsBeforeFalling`).

## Hot paths
- `Skip` and `SkipChunk` run per tile or chunk visit: one bounds check and one array read, no allocation.
- Hooks (`PlantAdded`, `PlantRemoved`, `StackMoved`) are O(1) counter updates plus one raise.
- `Census` runs every 60 ticks per map and walks creatures, frames, fires and grass through the roles; buffers are reused, so the warm path allocates nothing (`TestCensusFixtureCountsAndAllocs`).

## Tests
- Unit tests run against fakes (`index_test.go`, `host_test.go`); the census fixture and benchmark are in `index_bench_test.go`.
- Whole-game tests stay in `internal/application/game`: `activity_*_test.go` (gate, no-flap, save, read model, rebuild, benchmark, and the StateHash equality against always-on).

## Notes
- Idle turrets, mortars and batteries are not gated here: their reach is wider than a chunk and its neighbours, so `game/combat` keeps its own wake sets (`combat/sleep.go`).
- Analytical item rot (40.2) would let Background strides exceed 250; the current Background stride is 250.
