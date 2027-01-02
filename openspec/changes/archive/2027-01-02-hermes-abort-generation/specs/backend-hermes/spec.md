## ADDED Requirements

### Requirement: An abort names the turn it stops

`ChatAbort` SHALL send `execution_generation` on `session.interrupt` when the gateway reports
execution generations.

#### Scenario: Aborting a running turn

- **GIVEN** a running turn whose event frames carry `execution_generation`
- **WHEN** `ChatAbort` is called
- **THEN** `session.interrupt` carries that generation

#### Scenario: A gateway without generations

- **GIVEN** a gateway whose replies and events carry no `execution_generation`
- **WHEN** `ChatAbort` is called
- **THEN** `session.interrupt` carries the session id alone

### Requirement: An early abort waits for its turn to start

`ChatAbort` SHALL NOT name a generation that predates the latest submission.

#### Scenario: Aborting before the turn starts

- **GIVEN** a submitted turn that the gateway has not yet started
- **WHEN** `ChatAbort` is called
- **THEN** it waits and interrupts with the new turn's generation

#### Scenario: The turn never starts

- **GIVEN** a submitted turn that does not start within the wait
- **WHEN** `ChatAbort` is waiting
- **THEN** it returns an error and sends no `session.interrupt`
