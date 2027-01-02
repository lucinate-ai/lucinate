## Why

Newer OpenClaw gateways send the full `message` snapshot only on the first text frame of a run
that a connection receives. Every later `delta` frame carries just the appended `deltaText`.
Lucinate reads only `message`, so a streaming reply stops at its first fragment until the `final`
event arrives.

## What Changes

- Build a streaming reply from `deltaText` appends and `replace` frames, while still honouring
  full `message` snapshots (older gateways and the other backends send one on every frame).
- Deliver gateway events to the TUI in transport `seq` order. The SDK hands each event to its own
  goroutine, which was harmless for cumulative snapshots but would scramble appended fragments.
- Treat a gap in transport `seq` as a broken base: stop appending until the next snapshot or the
  `final` event, so a lost frame never produces corrupted text.
- Keep applying deltas to the live reply while another view is open.
- A snapshot that arrives after other rows (for example after a reconnect) moves the run's live
  row to the end instead of adding a second copy of the reply.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `chat-ux`: how delta events build a streaming reply.

## Impact

`internal/client` (event ordering) and `internal/tui` (delta handling and event routing). No
dependency or SDK changes; `deltaText` and `replace` are decoded from the raw payload.
