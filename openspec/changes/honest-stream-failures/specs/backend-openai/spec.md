## ADDED Requirements

### Requirement: A successful status is not a successful reply

A `200` response whose body is not an event stream SHALL fail the run with an error event naming
the content type and the first bytes of the body, instead of emitting an empty final. A response
that claims to be an event stream but yields no parseable data frame SHALL likewise fail, naming
that fact. An empty answer that does speak the protocol (a finish-only chunk, a `[DONE]`) SHALL
remain a success.

#### Scenario: An HTML page instead of a stream

- **GIVEN** an OpenAI-compatible connection
- **WHEN** the endpoint replies `200` with `Content-Type: text/html`
- **THEN** the run emits a `state="error"` chat event naming `text/html`
- **AND** no assistant message is appended to history
- **AND** no `final` event is emitted

#### Scenario: An empty event stream

- **GIVEN** an OpenAI-compatible connection
- **WHEN** the endpoint replies `200` with `Content-Type: text/event-stream` and the body carries
  no parseable data frame
- **THEN** the run emits a `state="error"` chat event stating that no data frames arrived

#### Scenario: A protocol-speaking empty answer

- **GIVEN** an OpenAI-compatible connection
- **WHEN** the stream carries a finish-only chunk (valid JSON, empty delta) and `[DONE]`
- **THEN** the run completes with a `final` event whose text is empty
- **AND** no error is raised

#### Scenario: `/compact` against a non-streaming endpoint

- **GIVEN** an OpenAI-compatible connection with history to compact
- **WHEN** the summarisation request receives `200` with a non-event-stream content type
- **THEN** the compaction fails with an error naming the content type
- **AND** the previous summary and transcript are left unchanged

### Requirement: The wait for response headers is bounded

The HTTP transport SHALL bound the wait for response headers with
`httpcommon.ResponseHeaderTimeout` (60 s), because a server that accepts the connection and then
says nothing is otherwise indistinguishable from a slow answer.

#### Scenario: Headers never arrive

- **GIVEN** an OpenAI-compatible connection
- **WHEN** the server accepts the request and sends no response headers within the header bound
- **THEN** the request fails
- **AND** the run emits a `state="error"` chat event

### Requirement: A silent stream is cancelled

The backend SHALL cancel a run whose event stream stays silent for `streamIdleTimeout`
(5 minutes), reset by every frame, and SHALL emit an error event that names the silence rather
than the raw read error.

#### Scenario: The stream goes quiet mid-answer

- **GIVEN** a streaming run that has received at least one frame
- **WHEN** nothing arrives for the idle bound
- **THEN** the run is cancelled
- **AND** the error event states that the endpoint sent nothing for the idle bound
- **AND** no `final` event is emitted
