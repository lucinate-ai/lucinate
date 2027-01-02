## MODIFIED Requirements

### Requirement: A pending ask is visible above the composer

While a turn is blocked on an ask, the chat view SHALL show what is being asked — the kind, the
question, and for an approval the command and directory — in a panel above the composer, without
removing the transcript, the composer or a typed draft. The panel SHALL name the agent that asks,
not the backend, because any backend implementing `AskBackend` uses the same panel.

#### Scenario: An approval is pending

- **WHEN** an `ask` event of kind `approval` arrives
- **THEN** the panel names the agent, the command and the working directory and lists the keys
  that answer it
- **AND** the composer is still visible with whatever the user had typed

#### Scenario: A clarify is pending

- **WHEN** an `ask` event of kind `clarify` arrives
- **THEN** its questions are answered in the question panel, with the same keys, steps and
  multi-selection as gateway questions
- **AND** a question with choices also offers a typed answer

#### Scenario: A password or secret is requested

- **WHEN** an `ask` event of kind `sudo` or `secret` arrives
- **THEN** the panel shows a masked field with the command, or the prompt and where the value is
  stored
- **AND** the field takes keys only while the composer is empty and after the key hold

## ADDED Requirements

### Requirement: Pending Hermes asks are shown again

The chat SHALL load the session's pending asks after its history and after reconnecting, and SHALL
hold answer keys when a restored ask appears.

#### Scenario: Reconnect

- **GIVEN** an ask already on screen
- **WHEN** the connection is restored and the ask is still pending
- **THEN** it is shown once, keeping what had been answered

#### Scenario: Restored approval

- **WHEN** a restored approval appears
- **THEN** a `y` pressed during the key hold sends nothing
