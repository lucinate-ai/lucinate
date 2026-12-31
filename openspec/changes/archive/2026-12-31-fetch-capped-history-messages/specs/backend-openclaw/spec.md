## ADDED Requirements

### Requirement: Whole transcript entry fetch

The OpenClaw backend SHALL fetch one whole transcript entry through the gateway's `chat.message.get`
method, addressed by session key, session id and message id.

#### Scenario: Entry returned

- **WHEN** `ChatMessageGet` is called for a capped entry
- **THEN** the gateway receives `sessionKey`, `messageId` and, when known, `sessionId`
- **AND** the returned message is passed back unchanged

#### Scenario: Entry unavailable

- **WHEN** the gateway answers `ok: false` with an `unavailableReason`
- **THEN** the reason is passed back to the caller rather than reported as an error
