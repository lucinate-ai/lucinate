## Context

Hermes numbers each execution of a session. Event frames of a running turn carry
`execution_generation` beside `session_id`; `session.create` and `session.resume` report the
latest one. `prompt.submit` usually answers `queued` with no generation.

## Goals / Non-Goals

**Goals:** a cancel stops the turn the user is watching.

**Non-Goals:** managing the gateway's queue, or changing the TUI's cancel flow.

## Decisions

- The backend tracks, per session, the highest generation seen and the highest one that predates
  the latest submission. Only a newer generation identifies the submitted turn.
- Waiting for the turn to start is required, not defensive: an interrupt naming the previous
  generation is accepted and does nothing, and the new turn then runs.
- The wait is bounded at ten seconds and ends in an error.
- A generation is recorded only once a gateway has reported one, so older gateways keep the plain
  `session.interrupt`.

## Risks / Trade-offs

- If another client's turn is ahead in the queue and runs longer than the wait, the abort fails
  rather than stopping that turn.
