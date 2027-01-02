## Why

Cancelling a reply does nothing on Hermes 1.1.2. The gateway fences `session.interrupt` by
execution generation and refuses a request without one (`stale_generation`, code 4001), so the
turn runs to completion while the chat reports it cancelled.

## What Changes

- `ChatAbort` names the execution generation of the turn it stops.
- An abort made before the gateway has started the turn waits for it to start.
- A gateway that reports no generations is interrupted as before.

## Capabilities

### New Capabilities

### Modified Capabilities

- `backend-hermes`: how an abort identifies the turn to interrupt.

## Impact

`internal/backend/hermes` only.
