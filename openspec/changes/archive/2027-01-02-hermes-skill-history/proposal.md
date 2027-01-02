## Why

The Hermes backend prepends the local skills catalogue to a session's first turn. Two things go
wrong. A resumed session is treated as new, so the catalogue is sent again on the first turn after
every reopen. And only the first line of the block carries the `System:` mark that history
rendering strips, so the skill list shows in the transcript as if the user had typed it.

## What Changes

- A resumed session no longer receives the catalogue.
- Every line of the catalogue, including the lines of a multi-line description, is marked
  `System:`.
- Transcripts already stored with unmarked skill lines are hidden on rendering.

## Capabilities

### New Capabilities

### Modified Capabilities

- `backend-hermes`: when the skills catalogue is sent and how it appears in history.

## Impact

`internal/backend/hermes` and history rendering in `internal/tui`. The catalogue header is matched
exactly, so other user text and lists are untouched.
