## ADDED Requirements

### Requirement: The reply wait is bounded

`send` and `ask` SHALL bound how long they wait for the assistant's reply, since a scripted caller
cannot recover from a process that never returns. The bound SHALL be set with `--timeout`,
default to ten minutes, and treat `0` as "wait forever". Exceeding it SHALL fail with an error
naming the bound and SHALL NOT write a partial reply to the output stream.

#### Scenario: A silent backend under the default bound

- **GIVEN** `lucinate send` with no `--timeout`
- **WHEN** the run is accepted and no reply event arrives within ten minutes
- **THEN** `Send` returns an error naming the timeout
- **AND** nothing is written to the output stream

#### Scenario: Unbounded when asked

- **GIVEN** `lucinate send --timeout 0`
- **WHEN** the run is accepted
- **THEN** no deadline is applied to the reply wait

### Requirement: Signals cancel the run

`SIGINT` and `SIGTERM` SHALL cancel the in-flight one-shot run through the backend's context
rather than killing the process mid-write.

#### Scenario: The user interrupts

- **GIVEN** `Send` is waiting for a reply
- **WHEN** the user sends `SIGINT`
- **THEN** the backend's run is cancelled
- **AND** `Send` returns the cancellation error rather than the process dying mid-write
