## MODIFIED Requirements

### Requirement: Slash command interception and dispatch

The system SHALL intercept `/`-prefixed input via `handleSlashCommand()` before any backend
send, returning `(handled bool, cmd tea.Cmd)`; handled input SHALL NOT take the message send
path. Space-free input SHALL match the built-in `switch` case-insensitively; argument-bearing
commands SHALL match by prefix after it. A loaded skill SHALL return `(false, nil)`. Otherwise
a backend command SHALL be forwarded, and any other token SHALL show an error.

#### Scenario: Non-built-in slash input checked against skills
- **GIVEN** slash input that is not a built-in
- **WHEN** `handleSlashCommand` checks it
- **THEN** the first token (`/foo` from `/foo bar`) is compared against the loaded skill names (see the `skills` spec)
- **AND** `handleSlashCommand()` lives in `internal/tui/commands.go`

#### Scenario: Built-in command consumed locally
- **WHEN** the user submits a built-in slash command such as `/clear`
- **THEN** `handleSlashCommand()` returns `handled = true` and the input is consumed locally
- **AND** it is never forwarded to the gateway

#### Scenario: Command with an argument matched by prefix
- **WHEN** the user submits `/model sonnet`
- **THEN** the case-insensitive switch does not match the whole token, so the argument-bearing prefix check matches `/model ` and handles it
- **AND** the same prefix matching applies to other argument-bearing commands such as `/agent foo` and `/think high`

#### Scenario: Slash input matching a loaded skill
- **GIVEN** a loaded skill named `foo`
- **WHEN** the user submits `/foo bar`
- **THEN** `handleSlashCommand` returns `(false, nil)`
- **AND** the regular send path expands it via `expandSkillReferences`

#### Scenario: Slash input matching neither built-in nor skill
- **WHEN** the user submits a slash token that matches no built-in, no skill and no backend command
- **THEN** an error system message is shown
- **AND** the input is not sent to the model

## ADDED Requirements

### Requirement: Backend commands are forwarded

A slash token that names a command the backend advertises, by its name or an alias and in any
letter case, SHALL be run through `backend.CommandBackend`. The line SHALL be forwarded exactly
as typed. Built-in names SHALL NOT be forwarded in any form, and local skills SHALL take
precedence over a backend command of the same name.

#### Scenario: Arguments are forwarded verbatim
- **GIVEN** the backend advertises `/policy`
- **WHEN** the user submits `/Policy s /Some/Dir`
- **THEN** the backend receives exactly `/Policy s /Some/Dir`

#### Scenario: Built-in name with an unexpected argument
- **GIVEN** the backend advertises `/reset`
- **WHEN** the user submits `/reset now`
- **THEN** nothing is forwarded and the unknown-command error is shown

#### Scenario: Backend without commands
- **GIVEN** a backend that does not implement `CommandBackend`
- **WHEN** the user submits a slash token that matches no built-in and no skill
- **THEN** the unknown-command error is shown immediately

### Requirement: The catalogue is re-read before a command is reported unknown

The chat view SHALL load the backend's commands on init and again after a reconnect. A slash
token absent from the loaded catalogue SHALL cause the catalogue to be read again before the
unknown-command error is shown.

#### Scenario: Command added after the catalogue loaded
- **GIVEN** a command the backend gained after the chat opened
- **WHEN** the user submits it
- **THEN** the catalogue is read again and the command is forwarded

#### Scenario: Catalogue cannot be read
- **WHEN** reading the catalogue fails while resolving a slash token
- **THEN** the error shows the unknown-command message and the reason the catalogue could not be read

### Requirement: Backend commands appear in help and completion

`/help` SHALL list the backend's commands with their descriptions after the built-in list.
Tab completion SHALL offer their names when the slash token starts the input. Names that a
built-in or local skill owns SHALL be left out of both.

#### Scenario: Help lists backend commands
- **GIVEN** the backend advertises `/policy`
- **WHEN** the user submits `/help`
- **THEN** the output lists `/policy` with its description

#### Scenario: Completion at the start of the input
- **GIVEN** the backend advertises `/policy`
- **WHEN** the input is `/pol` and the user presses Tab
- **THEN** the input becomes `/policy`

#### Scenario: No backend completion mid-message
- **GIVEN** the backend advertises `/policy`
- **WHEN** the input is `run /pol`
- **THEN** `/policy` is not offered

### Requirement: A forwarded command always settles

A forwarded command SHALL show the typed line and a pending reply, and the pending state SHALL
end when the reply arrives in any of its forms: a streamed turn, a `final` chat event with no
preceding delta, an inline RPC result, a side result, or an error.

#### Scenario: Reply without an agent run
- **GIVEN** a forwarded command awaiting its reply
- **WHEN** a `final` chat event for its run arrives with a message and no delta preceded it
- **THEN** the message is shown as the reply and the view is no longer sending
- **AND** history is not refreshed for that turn

#### Scenario: Command with no reply
- **WHEN** the `final` event for a forwarded command carries no message and no delta preceded it
- **THEN** the pending reply is replaced by a `(no reply)` system row

#### Scenario: Command that starts a run
- **WHEN** a forwarded command streams deltas before its `final`
- **THEN** the turn finalises as an ordinary message turn does

#### Scenario: Reply returned inline
- **WHEN** the backend answers the command with output
- **THEN** the output is shown as a system row and the view is no longer sending

#### Scenario: Reply asks for a prompt to be submitted
- **WHEN** the backend answers with a prompt to submit
- **THEN** the prompt is sent as a turn while the transcript keeps the typed line

#### Scenario: Reply pre-fills the composer
- **WHEN** the backend answers with text to edit
- **THEN** the text is placed in the empty composer and nothing is submitted

#### Scenario: Cancelled before the backend answers
- **GIVEN** a forwarded command whose run id is not yet confirmed and whose backend returns replies inline
- **WHEN** the user presses Esc
- **THEN** the client stops waiting and says the gateway may still complete the command

#### Scenario: Connection lost
- **WHEN** the connection drops while a command is pending
- **THEN** the pending reply is removed and the input is usable

### Requirement: Backend commands wait for the running turn

A backend command submitted while a turn is running SHALL be queued with other messages and run
as a command when the queue reaches it.

#### Scenario: Command queued behind a turn
- **GIVEN** a turn is streaming
- **WHEN** the user submits `/policy status`
- **THEN** it appears in the queued-message footer
- **AND** it is forwarded as a command after the turn ends
