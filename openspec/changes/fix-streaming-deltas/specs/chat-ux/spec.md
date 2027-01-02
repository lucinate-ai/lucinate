## ADDED Requirements

### Requirement: Streaming replies from snapshots and appends

A `delta` event carrying `message` SHALL set the streaming reply to that snapshot. A `delta` event
without `message` SHALL append its `deltaText` to the same run's reply, or, with `replace` set,
SHALL make `deltaText` the whole reply, including when it is empty.

#### Scenario: Later frames carry only the appended text
- **GIVEN** a reply that started from a snapshot reading `one`
- **WHEN** a delta without `message` carries `deltaText` ` two`
- **THEN** the reply reads `one two`

#### Scenario: Replacement
- **GIVEN** a reply reading `one two`
- **WHEN** a delta carries `replace: true` and `deltaText` `three`
- **THEN** the reply reads `three`

#### Scenario: Snapshot after later rows
- **GIVEN** a streaming reply with system rows added after it
- **WHEN** a snapshot for the same run arrives
- **THEN** the transcript holds one copy of the reply, after those rows

### Requirement: No partial text from an unknown base

The system MUST NOT append `deltaText` unless it holds the run's reply and has received every
gateway event since it last updated that reply. It SHALL resume from the next snapshot, and the
`final` event SHALL complete the turn as usual.

#### Scenario: Lost event
- **GIVEN** a streaming reply
- **WHEN** the transport `seq` jumps and a delta without `message` follows
- **THEN** the reply is left unchanged

#### Scenario: Out-of-order dispatch
- **WHEN** events reach the client in a different order from their transport `seq`
- **THEN** they are delivered to the chat view in `seq` order

### Requirement: Streaming continues behind other views

The system SHALL keep applying `delta` events to the live reply while another view is open.

#### Scenario: Returning to the chat mid-reply
- **GIVEN** a reply is streaming
- **WHEN** the user opens another view, more deltas arrive, and the user returns
- **THEN** the reply contains all of the text received
