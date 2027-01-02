## ADDED Requirements

### Requirement: Tool output expansion

Alt+O in the chat view SHALL toggle between collapsed (the default) and expanded tool output for all of the current turn's tool calls. While expanded, the system SHALL show each call's header and output in a section after the last message in the scrollable transcript, without adding rows to the message list. The toggle SHALL NOT alter the composer draft.

#### Scenario: Expanding shows output

- **GIVEN** a tool call that has returned a result
- **WHEN** the user presses Alt+O
- **THEN** the transcript ends with that call's header and its output
- **AND** pressing Alt+O again removes the section

#### Scenario: Failed call shows the whole error

- **GIVEN** a failed tool call with a multi-line error
- **WHEN** output is expanded
- **THEN** every retained line of the error is shown, not only the one-line summary

#### Scenario: Partial output while running

- **GIVEN** output is expanded and a tool is running
- **WHEN** a `phase: "update"` event carries `partialResult`
- **THEN** the call's output is replaced by that partial output, and later by the final result

#### Scenario: Non-text content

- **WHEN** a result contains an image block
- **THEN** it is shown as a one-line stub naming its MIME type and size

### Requirement: Tool output bounds

The system SHALL retain at most 16 KiB and 200 lines of output per tool call, keeping the start and the end and marking what was omitted, and SHALL retain output for at most the newest 20 calls of a turn. Expanded output SHALL be wrapped to the view width.

#### Scenario: Large output

- **WHEN** a result exceeds the per-call bound
- **THEN** its first and last lines are retained with a marker between them

#### Scenario: Many calls

- **WHEN** more than 20 calls in one turn have output
- **THEN** the older calls keep their header and state that their output was not retained

### Requirement: Tool text is sanitised

The system SHALL remove terminal escape sequences and control characters from tool names, argument summaries, error summaries and output before displaying them.

#### Scenario: Escape sequences in output

- **WHEN** a result contains colour, cursor-movement or clipboard escape sequences
- **THEN** only the printable text is displayed
