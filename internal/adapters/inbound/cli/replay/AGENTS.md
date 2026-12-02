# internal/adapters/inbound/cli/replay

## Purpose
Behind `cmd/replay`: `replay verify <file>` decodes a recorded run and re-runs it on a fresh colony, checking every checkpoint hash.

## Owns
`run.go`: `Main` (exit 0 ok or help, 1 content hash or checkpoint hash mismatch, 2 usage error, unreadable or invalid file) and the colony starter. `verify` first compares the recorded content hash with `contentid.Current()` and prints `content: match <hash>` or `content: unknown (replay version 1)`; a mismatch exits 1 without re-running.

## Depends on
`application/game`, `application/game/contentid`, `application/replay`. Never `cli/simulate`.
