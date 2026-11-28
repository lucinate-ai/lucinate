## ADDED Requirements

### Requirement: The client advertises that it can answer server requests

The Hermes client SHALL call `client.capabilities {server_requests: true}` once per connection,
right after the handshake, so the gateway sends approval and clarify requests to it instead of
withdrawing them as unanswerable.

#### Scenario: Connecting

- **GIVEN** a Hermes connection
- **WHEN** the client has completed its handshake with the gateway
- **THEN** it has called `client.capabilities` with `{"server_requests": true}` and recorded the
  capabilities the gateway returned

#### Scenario: The advertisement is not sent twice

- **GIVEN** a connection that already advertises server requests
- **WHEN** further turns run on it
- **THEN** the capability call is made once per connection, not per turn

### Requirement: An approval request waits for the user instead of being withdrawn

When the gateway sends an `approval` server request (a JSON-RPC request from the gateway to the
client), the backend SHALL surface it as an agent event with `stream: "ask"` carrying an opaque
`token`, the kind, the command, the description and the choices the request offers, and SHALL
answer it with the JSON-RPC response for that request carrying the user's choice. A choice the
request did not offer SHALL be replaced by `deny`.

#### Scenario: The request reaches the client

- **GIVEN** a connected Hermes backend
- **WHEN** the gateway sends `{"id": 7, "method": "approval", "params": {prompt_id, command,
  description, choices}}`
- **THEN** the backend emits an agent event with `stream: "ask"`, kind `approval`, a `token`, the
  command, the description and the choices
- **AND** no response frame is sent before the user answers

#### Scenario: The user allows once

- **GIVEN** a pending approval that offered `once`
- **WHEN** the client answers it with `once`, echoing the event's `token`
- **THEN** the backend sends `{"id": 7, "result": {"choice": "once"}}` on the same connection

#### Scenario: The user denies

- **GIVEN** a pending approval
- **WHEN** the client answers with `deny`
- **THEN** the backend sends `{"id": 7, "result": {"choice": "deny"}}`

#### Scenario: A choice the request did not offer

- **GIVEN** a pending approval
- **WHEN** the answer names a choice outside the request's `choices`
- **THEN** the backend sends `deny` instead of an invalid value

### Requirement: A clarify request returns the user's answer

When the gateway sends a `clarify` server request, the backend SHALL surface its first question as
an `ask` event and SHALL answer the request with `{"answers": {qid: text|null}, "outcome": …}`.
Questions after the first SHALL be answered `null`, because the client renders one question at a
time. An empty answer SHALL be sent with outcome `cancelled`.

#### Scenario: Choices are offered

- **GIVEN** a `clarify` request whose first question carries `choices`
- **WHEN** the client answers with one of them
- **THEN** the event carried the choices unchanged so the client could number them
- **AND** the response carries the chosen text with outcome `submitted`

#### Scenario: No choices

- **GIVEN** a `clarify` request whose first question carries no `choices`
- **WHEN** the client answers with free text, or with an empty answer
- **THEN** the text is sent with outcome `submitted`, and an empty answer is sent with outcome
  `cancelled`

#### Scenario: Several questions

- **GIVEN** a `clarify` request with two questions
- **WHEN** the client answers the first
- **THEN** the response answers the first `qid` and sends `null` for the second

### Requirement: An unanswered ask still cannot hang a turn

An ask that no client answers SHALL be denied (approval) or skipped (clarify) after a bounded wait,
with a notice in the transcript, so a turn never blocks indefinitely on a question nobody saw.

#### Scenario: The wait expires

- **GIVEN** a pending ask
- **WHEN** it is neither answered nor cancelled within the configured wait
- **THEN** the backend answers it with `deny` or an empty answer
- **AND** the transcript states that the request timed out and whether it was denied or skipped
- **AND** an answer that arrives afterwards is dropped and logged rather than sent twice

#### Scenario: The gateway withdraws the ask

- **GIVEN** a pending ask
- **WHEN** a `request.cancel` notification names it
- **THEN** the backend emits an `ask` event of kind `cancel` for it
- **AND** a later answer for it is dropped

### Requirement: sudo and secret requests are declined with a notice

`sudo` and `secret` server requests SHALL be answered at once with JSON-RPC error `-32601`, because
the client has no password or secret input, and the transcript SHALL say that the input was
declined and why.

#### Scenario: A sudo request

- **GIVEN** a connected Hermes backend
- **WHEN** the gateway sends a `sudo` server request
- **THEN** the backend answers it with error `-32601`
- **AND** a notice in the transcript says the sudo input was declined
- **AND** no `ask` event is emitted for it

## REMOVED Requirements

### Requirement: Interactive agent requests declined in this phase

**Reason**: Approval and clarify requests are now answered by the user (see "An approval request
waits for the user instead of being withdrawn" and "A clarify request returns the user's answer").
Only `sudo` and `secret` are still declined, covered by "sudo and secret requests are declined
with a notice".

**Migration**: None for users. A profile configured for manual approvals now works from lucinate
instead of having every command denied.
