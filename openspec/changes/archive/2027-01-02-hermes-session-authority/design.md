## Context

Hermes 1.1.2 admits turns through a session authority that identifies each submission by
`submission_id`. The TUI keys its chat view on the session key it asked for, which for a stored
session is `<profile>::<stored id>` while the gateway's notifications name the live session id.

## Goals / Non-Goals

**Goals:** turns are accepted; a named stored session is continued; its events reach the view.

**Non-Goals:** changing how the session browser lists sessions, or any other backend.

## Decisions

- The run id doubles as the `submission_id`. It is already unique per turn and stable for a
  retried send, so no second identifier is needed.
- A key is "explicit" when it is not empty, not `main`, and not the agent's own id. Those three
  are what the TUI passes for a profile's default chat.
- The `Translator` records the session key beside the run id, falling back to the gateway's
  session id for sessions this client never submitted to.

## Risks / Trade-offs

- A resumed key that no longer exists now reports "session not found" where it previously opened
  an empty session.
