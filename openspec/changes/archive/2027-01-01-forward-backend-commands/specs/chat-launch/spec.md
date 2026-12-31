## MODIFIED Requirements

### Requirement: No slash-command parsing on auto-submit

The auto-submitted message SHALL drain through `drainQueue`, not the Enter handler. It recognises
`!` and `!!` and expands skill references, but SHALL NOT dispatch slash commands for that message:
`/sessions` is sent to the agent literally. A backend command the user queued during a turn SHALL
still run as a command. Scripted workflows that want slash-command effects SHALL call the
corresponding RPC directly.

#### Scenario: Slash command sent as a literal string
- **GIVEN** an auto-submitted message of `/sessions`
- **WHEN** it drains through `drainQueue`
- **THEN** it is sent to the agent as the literal string `/sessions`, not routed to the sessions browser
- **AND** `drainQueue` still recognises `!` and `!!` exec prefixes and does skill-reference expansion

#### Scenario: Scripted slash-command effects use RPC directly
- **GIVEN** a scripted workflow that wants slash-command effects
- **WHEN** it needs those effects on auto-submit
- **THEN** it calls the corresponding RPC directly, the same advice as `send`
