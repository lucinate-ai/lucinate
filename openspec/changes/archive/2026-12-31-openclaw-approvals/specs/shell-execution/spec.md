## ADDED Requirements

### Requirement: `!!` raises no prompt for its own request

The approval created by a `!!` command SHALL NOT appear in the ask panel while the client is
submitting and approving it.

#### Scenario: Pending list while `!!` is in flight

- **GIVEN** a `!!` request that has not yet been approved
- **WHEN** pending approvals are listed
- **THEN** that request is left out

### Requirement: Another approval's denial does not fail `!!`

A denial of an approval shown to the user SHALL NOT mark a running `!!` command as denied.

#### Scenario: Agent approval denied during `!!`

- **GIVEN** a `!!` command is running
- **WHEN** the user denies a queued agent approval
- **THEN** the `!!` row stays pending and receives its output
