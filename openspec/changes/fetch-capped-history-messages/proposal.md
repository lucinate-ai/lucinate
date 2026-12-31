## Why

The OpenClaw gateway caps long messages in `chat.history` for transport. A capped entry ends in
`...(truncated)...` and carries `__openclaw.truncated: true` with the entry's id. Lucinate ignores
that metadata, so the history refresh after a long reply replaces the full streamed text with the
capped copy, and reopening the session or running `/export` shows the capped text too
([#256](https://github.com/lucinate-ai/lucinate/issues/256)).

## What Changes

- Fetch the whole entry with `chat.message.get` for every capped user or assistant message while
  loading or refreshing history, a few at a time and within a bounded total time.
- Remember fetched entries for the life of the chat view so later refreshes do not ask again.
- When the gateway cannot return the whole entry, keep the capped preview and say why in place of
  the gateway's marker.
- Never let a history refresh replace longer text already on screen with a capped preview.
- Complete the streamed reply from the `final` event, whose text can run past the last delta.
- Add an optional backend capability for fetching one transcript entry, implemented by the OpenClaw
  backend only.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `message-rendering`: capped history messages are recovered in full, marked when they cannot be,
  and never shorten what is already on screen.
- `backend-openclaw`: the backend can fetch one whole transcript entry.
- `export-and-recording`: transcripts carry the whole text of messages the gateway capped.

## Impact

- `internal/client`, `internal/backend`, `internal/backend/openclaw`: one new call, declared locally
  and sent through the SDK's generic request method. No dependency change.
- `internal/tui`: history fetch and the post-turn merge.
- History containing capped messages takes extra gateway requests on first load.
