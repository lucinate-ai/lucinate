## ADDED Requirements

### Requirement: Gateway slash commands

The OpenClaw backend SHALL implement `backend.CommandBackend`. It SHALL list the agent's text
commands with `commands.list`, including plugin commands and their aliases, and SHALL run a
command as `chat.send` text exactly as typed, without the skill catalogue preamble.

#### Scenario: Catalogue lists text aliases
- **WHEN** `commands.list` returns an entry with several `textAliases`
- **THEN** the first is the command's name and the rest are its aliases

#### Scenario: Command on a session's first turn
- **GIVEN** local skills whose catalogue has not yet been sent for the session
- **WHEN** a command is run
- **THEN** the `chat.send` message is the command line alone
- **AND** the catalogue is still sent with the next ordinary message

#### Scenario: Command answered in the acknowledgement
- **WHEN** the `chat.send` acknowledgement carries no run id, as for `/stop`
- **THEN** the command settles with an inline reply
