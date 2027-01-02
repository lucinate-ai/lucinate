## Why

Hermes asks are only partly answerable: a clarify request shows its first question and takes one
choice, `sudo` and `secret` requests are declined for want of a masked input, and an ask that was
pending when the connection dropped is never shown again. Two smaller faults sit on the same path:
Hermes 1.1.2 names the withdrawn request as `id` in `request.cancel`, which is not read, and ask
events carry the live session handle, so a session opened from the browser drops them.

## What Changes

- Every clarify question is stepped through in the ask panel, including multi-select and a typed
  answer.
- `sudo` and `secret` requests are answered from a masked field.
- Asks still pending are restored after reconnecting, from the resume snapshot and
  `approval.pending`.
- `request.cancel` withdraws the ask it names, and ask events carry the TUI's session key.

## Capabilities

### New Capabilities

### Modified Capabilities

- `backend-hermes`: clarify covers every question; sudo and secret are surfaced instead of declined;
  pending asks are restored.
- `chat-ux`: Hermes clarify, sudo and secret use the question panel; restored asks are key-held.

## Impact

`internal/backend` (`AskResponse`, new optional `AskRestoreBackend`), `internal/backend/hermes`,
`internal/tui`, `docs/`.
