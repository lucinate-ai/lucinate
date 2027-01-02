## ADDED Requirements

### Requirement: A resumed session is not sent the skills catalogue again

A turn submitted to a resumed session SHALL NOT have the skills catalogue prepended.

#### Scenario: The first turn after reopening a conversation

- **GIVEN** a stored Hermes session and a client that has not submitted to it
- **WHEN** a turn is submitted with a non-empty skills catalogue
- **THEN** the prompt text is the user's message alone

### Requirement: The skills catalogue is marked as system text

Every line of the prepended skills catalogue SHALL start with `System:`.

#### Scenario: A multi-line description

- **GIVEN** a skill whose description spans two lines
- **WHEN** the catalogue is prepended to a turn
- **THEN** both lines start with `System:`

### Requirement: Unmarked catalogue entries in stored history are hidden

History rendering SHALL hide the unmarked `- ` entries that directly follow the catalogue header,
up to the first blank line.

#### Scenario: A transcript stored with unmarked entries

- **GIVEN** a stored user turn made of the catalogue header, `- ` entries, a blank line and a
  message
- **WHEN** history is rendered
- **THEN** only the message is shown
- **AND** a list the user typed after the blank line is kept
