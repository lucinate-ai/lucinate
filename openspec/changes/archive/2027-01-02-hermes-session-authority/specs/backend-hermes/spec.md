## MODIFIED Requirements

### Requirement: Streaming chat via prompt.submit

`ChatSend` SHALL submit each turn with `prompt.submit`, using a generated idempotency key as both run id and `submission_id`. On a session's turn 1 the skills catalogue SHALL be prepended as a system preamble. `message.delta` SHALL accumulate into delta events, and `message.complete` SHALL end the turn as final, or as aborted when its status is `"interrupted"`. `ChatAbort` SHALL interrupt server-side and leave the session usable.

#### Scenario: Streaming chat over the gateway
- **WHEN** `ChatSend` is invoked
- **THEN** it calls `prompt.submit` with `{session_id, text, submission_id}`, and streamed `message.delta` events accumulate and surface as `protocol.ChatEvent` (state=delta)
- **AND** `message.complete` produces a final event

> **Detail:** `prompt.submit` returns `{"status": "streaming"}` and the turn's output arrives as event notifications. `message.complete` carries the turn's usage inline and a `status` field. The turn-1 skills preamble mirrors the OpenAI backend.

#### Scenario: Each turn has its own submission id
- **GIVEN** a session that has completed a turn
- **WHEN** `ChatSend` is invoked again
- **THEN** the `submission_id` is non-empty, equals the returned run id, and differs from the earlier turn's

#### Scenario: Abort interrupts server-side
- **WHEN** `ChatAbort` is called mid-turn
- **THEN** it calls `session.interrupt` (which returns `{"status":"interrupted"}`) rather than merely dropping the stream, the turn ends with a `message.complete` whose `status` is `"interrupted"` which surfaces as an aborted event, and the session remains usable for the next turn

## ADDED Requirements

### Requirement: An explicitly named stored session is resumed

`CreateSession` SHALL resume, rather than create, when its key names a stored session: a key that
is not empty, not `main`, and not the agent id.

#### Scenario: A stored key is named

- **GIVEN** a stored session `default::stored-one`
- **WHEN** `CreateSession` is called with that key
- **THEN** it calls `session.resume` for `stored-one` in the `default` profile
- **AND** it returns the key unchanged

#### Scenario: A profile's default chat

- **GIVEN** a connected Hermes backend
- **WHEN** `CreateSession` is called with an empty key, `main`, or the agent id
- **THEN** it calls `session.create`

### Requirement: Events carry the caller's session key

Chat and ask events for a turn SHALL carry the session key passed to `ChatSend`.

#### Scenario: A turn in a resumed session

- **GIVEN** a stored session whose live id differs from its key
- **WHEN** a turn is submitted under the key and the gateway streams a reply or raises an approval
- **THEN** each resulting event names the key, not the live id
