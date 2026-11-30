# internal/adapters/outbound/starlarkhost/starstate

## Purpose
The persisted form of a Starlark file's plugin state (38.4): a canonical, bounded payload codec and the versioned blob header. Only `starlarkhost` reads a blob; to everyone else it is opaque `modstate` data.

## Owns
- `codec.go`: `Encode` (Starlark value to canonical payload) and `Decode` (payload to frozen value).
- `starstate.go`: the limits (`MaxPayload` 64 KiB, `MaxDepth` 32, `MaxVersion`), `Seal` and `Open` (header "RWSS" | u32 LE format | u32 LE version | u32 LE length | payload, `HeaderLen` 16).

## Contracts
- Tags: None 0x00, False 0x01, True 0x02, Int 0x03 (sign byte, uvarint length, big-endian magnitude, no leading zero), String 0x04, Bytes 0x05 (uvarint length, bytes), List 0x06, Tuple 0x07 (uvarint count, items), Dict 0x08 (uvarint count, pairs sorted by `bytes.Compare` of the key encodings; keys String or Int only).
- Encode refuses any other type by name, nesting over `MaxDepth` and output over `MaxPayload` as it writes (self-references and shared-reference blow-ups stop there).
- Decode accepts exactly what Encode writes: anything it accepts re-encodes to the same bytes (`FuzzDecode`). The pinned bytes are `TestEncodeGolden`; change them only with a new `Format`.
- Imports `go.starlark.net/starlark` and the standard library only.

## Tests
`starstate_test.go`: `TestEncodeGolden`, `TestDictOrderCanonical`, `TestEncodeRejects`, `TestDecodeRejects`, `TestSealOpen`, `FuzzDecode`. The host side (commit, save, load, migrate) is `starlarkhost/state_test.go`.
