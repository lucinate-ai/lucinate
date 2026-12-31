## ADDED Requirements

### Requirement: Session event subscription

The OpenClaw backend SHALL subscribe the connection to gateway session events
when a chat opens. Because a subscription ends with its connection, the backend
MUST subscribe again after a reconnect.

#### Scenario: Chat opens

- **WHEN** a chat is opened on an OpenClaw connection
- **THEN** the connection subscribes to session events

#### Scenario: Reconnect

- **GIVEN** an open chat whose gateway connection dropped
- **WHEN** the connection is re-established
- **THEN** the connection subscribes again
- **AND** the transcript picks up messages added while it was away
