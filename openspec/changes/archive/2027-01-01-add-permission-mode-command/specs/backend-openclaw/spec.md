# OpenClaw Backend delta

## ADDED Requirements

### Requirement: Session permission mode

The backend SHALL implement `PermissionModeBackend`, reading `permissionMode` from the
`sessions.describe` row and writing it with `sessions.patch`. It SHALL send `permissionMode: null`
to remove the override.

#### Scenario: Reading a session without an override
- **WHEN** the described row has no `permissionMode`, or there is no row yet
- **THEN** the mode is reported as empty

#### Scenario: Removing the override
- **WHEN** an empty mode is patched
- **THEN** `sessions.patch` is sent with `permissionMode: null`

#### Scenario: Refused patch
- **WHEN** the gateway answers with an error
- **THEN** its code and message are returned to the caller
