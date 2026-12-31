## ADDED Requirements

### Requirement: Gateway slash commands

The Hermes backend SHALL implement `backend.CommandBackend`. It SHALL list commands with
`commands.catalog`, including plugin commands, and SHALL leave out entries the gateway marks as
runnable only by a client-local handler. It SHALL run a command with `slash.exec`.

#### Scenario: Client-only commands are not listed
- **WHEN** the catalogue marks a command `slash_exec: false`
- **THEN** that command is not offered

#### Scenario: Plugin command output
- **WHEN** `slash.exec` answers a plugin command with output
- **THEN** the output is returned as the inline reply

#### Scenario: Refused command
- **WHEN** the gateway refuses a command and names a detail
- **THEN** the error shows both the reason and the detail

### Requirement: Command directives are followed

When `slash.exec` or `command.dispatch` answers with a directive, the backend SHALL turn it into
the matching reply: a prompt to submit for `send` and `skill`, composer text for `prefill`, a
further command for `alias`, and output for `exec` and `plugin`.

#### Scenario: Skill on a standalone dashboard
- **WHEN** `slash.exec` refuses a skill and names `command.dispatch`
- **THEN** the command is run with `command.dispatch`
- **AND** the returned message is submitted as the turn

#### Scenario: Alias
- **WHEN** the reply is an `alias` with a target
- **THEN** the target is run with the typed arguments
