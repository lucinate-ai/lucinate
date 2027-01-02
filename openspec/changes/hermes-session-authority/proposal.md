## Why

Against Hermes 1.1.2 the Hermes backend cannot hold a conversation. The gateway refuses a
`prompt.submit` that carries no `submission_id` (`invalid_params`, code 4001), so every turn
fails. Two related faults sit behind it: opening an explicitly named stored session calls
`session.create` and silently starts a new conversation, and chat events are labelled with the
gateway's session id rather than the key the caller used, so a resumed session's reply does not
reach the chat that asked for it.

## What Changes

- `ChatSend` sends the turn's run id as `submission_id`.
- `CreateSession` resumes an explicitly named stored session instead of creating one.
- Chat and ask events carry the session key the turn was submitted under.

## Capabilities

### New Capabilities

### Modified Capabilities

- `backend-hermes`: turn submission, opening a stored session, and event session keys.

## Impact

`internal/backend/hermes` only. Opening a profile's default chat still creates a fresh session.
