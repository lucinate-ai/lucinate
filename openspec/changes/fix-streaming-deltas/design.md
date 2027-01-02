## Context

Observed against OpenClaw 2026.12.23 with a slow model. For one connection:

```
seq 6  {"state":"delta","deltaText":"w01","message":{…"w01"}}
seq 7  {"state":"delta","deltaText":" w02"}
seq 8  {"state":"delta","deltaText":" w03"}
```

A second connection joining mid-run received `message` with the whole text on its first frame,
then `deltaText` only. The gateway tracks delivery per connection and sends a fresh snapshot when
a recipient missed a publication. `replace: true` means `deltaText` is the entire text, possibly
empty.

The payload's `seq` is per run and has normal gaps (status and agent events share it). The event
frame's `seq` is per connection and contiguous.

## Decisions

- **Snapshot wins.** A frame with `message` sets the content; `deltaText` is then ignored, so it
  is never applied twice. This leaves older gateways, Hermes and OpenAI-compatible backends on
  the same path as before.
- **Append only onto a known base.** The base is the live row of the same run with no frame lost
  since its last update. Without one (first frame lost, or a chat opened mid-run) the fragment is
  dropped, because showing a suffix on its own would be wrong.
- **Restore order in the client, per connection.** Events are held until their predecessors
  arrive. A hole that does not fill within a short wait is skipped, so a lost frame cannot stall
  delivery; the TUI then sees the jump in `seq`. Events without `seq` pass straight through.
  Changing the SDK would fix this at source but needs a new tag of the fork.
- **No history-based resync.** `chat.history` exposes the in-flight text, but its response cannot
  be ordered against delta events already on their way, so splicing the two risks duplication.
  The `final` event and the history refresh that follows restore the full reply.

## Risks / Trade-offs

- After a loss inside Lucinate (full event buffer) the reply stops growing until `final`.
- A chat opened while a run is already in progress still shows no partial text.
