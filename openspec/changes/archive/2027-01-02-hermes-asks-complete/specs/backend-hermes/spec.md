## REMOVED Requirements

### Requirement: sudo and secret requests are declined with a notice

**Reason**: the client now has masked input.

**Migration**: see "sudo and secret requests wait for a masked answer".

## MODIFIED Requirements

### Requirement: A clarify request returns the user's answer

When the gateway sends a `clarify` server request, the backend SHALL surface every question not
already locked, in one `ask` event, and SHALL answer the request with
`{"answers": {qid: text|null}, "outcome": …}`. A multi-select answer SHALL be a JSON array encoded
as a string. A skipped request SHALL answer each question `null` with outcome `cancelled`.

#### Scenario: Choices are offered

- **GIVEN** a `clarify` request whose question carries `choices`
- **WHEN** the client answers with one of them
- **THEN** the event carried the choices as options, with a typed answer also allowed
- **AND** the response carries the chosen text with outcome `submitted`

#### Scenario: No choices

- **GIVEN** a `clarify` request whose question carries no `choices`
- **WHEN** the client answers with free text, or skips
- **THEN** the text is sent with outcome `submitted`, and a skip is sent with outcome `cancelled`

#### Scenario: Several questions

- **GIVEN** a `clarify` request with two questions, one of them `multi_select`
- **WHEN** the client answers both
- **THEN** the response answers each `qid` with outcome `submitted`
- **AND** the multi-select value is a string holding a JSON array

#### Scenario: A locked answer

- **GIVEN** a replayed `clarify` request whose `answers` already holds one `qid`
- **WHEN** it is surfaced
- **THEN** that question is not asked again

#### Scenario: Skipped

- **WHEN** the client skips the request
- **THEN** every asked `qid` is `null` and the outcome is `cancelled`

### Requirement: An unanswered ask still cannot hang a turn

An ask that no client answers SHALL be denied (approval) or skipped (every other kind) after a
bounded wait, with a notice in the transcript, so a turn never blocks indefinitely on a question
nobody saw.

#### Scenario: The wait expires

- **GIVEN** a pending ask
- **WHEN** it is neither answered nor cancelled within the configured wait
- **THEN** the backend answers it with `deny` or an empty answer
- **AND** the transcript states that the request timed out and whether it was denied or skipped
- **AND** an answer that arrives afterwards is reported as no longer pending rather than sent twice

#### Scenario: The gateway withdraws the ask

- **GIVEN** a pending ask
- **WHEN** a `request.cancel` notification names its request `id`
- **THEN** the backend emits an `ask` event of kind `cancel` for it
- **AND** a later answer for it is not sent

## ADDED Requirements

### Requirement: sudo and secret requests wait for a masked answer

The backend SHALL surface `sudo` and `secret` server requests as a secret question and SHALL answer
with `{"value": …}`, empty when skipped. The value SHALL NOT be logged.

#### Scenario: A sudo request

- **WHEN** the gateway sends a `sudo` request naming a command
- **THEN** the `ask` event holds a secret question showing the command
- **AND** no response is sent until the user answers or skips

#### Scenario: A secret request

- **WHEN** the gateway sends a `secret` request with `env_var` and `prompt`
- **THEN** the question shows the prompt and names the variable the value is stored in

#### Scenario: The send fails

- **WHEN** writing the answer fails
- **THEN** an error is returned and the ask stays pending

### Requirement: Ask events are keyed by the TUI session

An `ask` event SHALL carry the session key the TUI uses, not the gateway's live handle.

#### Scenario: A session opened from the browser

- **GIVEN** a session resumed from a stored id
- **WHEN** the gateway asks in its live session
- **THEN** the event carries the stored session key

### Requirement: Pending asks are restored

On resuming a session the backend SHALL adopt the requests in `open_requests`, and on reconnect
SHALL withdraw held asks the snapshot no longer lists. Listing a session's pending asks SHALL also
include approvals from `approval.pending`, answered with `approval.respond`, and SHALL NOT repeat
one already held.

#### Scenario: Restored after reconnect

- **GIVEN** a clarify request pending when the connection drops
- **WHEN** the backend reconnects and resumes the session
- **THEN** the session's pending asks include it and answering it responds with its request id

#### Scenario: Answered while disconnected

- **GIVEN** a held ask the resumed snapshot does not list
- **WHEN** the backend reconnects
- **THEN** it emits a `cancel` for it

#### Scenario: An approval known only to the queue

- **GIVEN** `approval.pending` lists an approval with no open request
- **WHEN** the user allows it once
- **THEN** the backend calls `approval.respond` with its `request_id` and `once`
- **AND** a `resolved` count of zero is reported as no longer pending

### Requirement: Session owner prompts are answered

The backend SHALL surface `approval.request` and `clarify.request` events and resumed `prompts` as
asks, SHALL answer them with `approval.respond` or `clarify.respond` naming `prompt_id` and
`execution_generation`, and SHALL withdraw them on `*.settled`. A prompt also received as a server
request SHALL be one ask.

#### Scenario: A clarify prompt

- **WHEN** a `clarify.request` event arrives and the user answers
- **THEN** the backend calls `clarify.respond` with the answer, a multi-selection being a JSON array
  in a string

#### Scenario: Restored on a new socket

- **GIVEN** a relayed server request held when the connection drops
- **WHEN** the resumed snapshot lists it in `prompts`
- **THEN** it is answered by RPC, not by a response frame

#### Scenario: Already resolved

- **WHEN** the respond call reports `already_resolved`
- **THEN** the answer is reported as no longer pending
