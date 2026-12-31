## Why

An OpenClaw session can be used from several clients at once, and runs can be
started by cron jobs, heartbeats or channels. The chat view only reloads history
after a turn of its own, so anything added to the open session from elsewhere
stays invisible until the chat is reopened.

## What Changes

- The OpenClaw backend subscribes the connection to session events when a chat
  opens, and again after a reconnect.
- A `session.message` or `sessions.changed` event for the open session re-reads
  the canonical history and applies it to the transcript.
- A model change made elsewhere updates the header.
- Runs started elsewhere never write into the reply this client is streaming.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `chat-ux`: the open chat follows changes made to its session from elsewhere.
- `backend-openclaw`: the backend subscribes to gateway session events.

## Impact

- New optional `backend.LiveSessionBackend`, implemented by OpenClaw only.
  Other backends behave as before.
- `internal/tui/live.go` holds the event handling and the live merge.
- No new dependency and no change to the gateway SDK.
