## ADDED Requirements

### Requirement: Approval capabilities are declared only by a client that can answer

When `EnableApprovals` has been called before `Connect`, the OpenClaw client SHALL advertise the
`exec-approvals` and `plugin-approvals` capabilities on that connect and on every reconnect. The
TUI SHALL call it before connecting. Other callers SHALL NOT advertise them.

#### Scenario: Interactive connection

- **GIVEN** the TUI is connecting to an OpenClaw gateway
- **WHEN** the connect request is sent
- **THEN** its capabilities include `tool-events`, `exec-approvals` and `plugin-approvals`

#### Scenario: One-shot connection

- **GIVEN** `lucinate send` or `lucinate ask`
- **WHEN** the connect request is sent
- **THEN** neither approval capability is advertised

### Requirement: Pending approvals are listed and resolved per family

The OpenClaw backend SHALL implement `backend.ApprovalBackend`, listing with `exec.approval.list`
and `plugin.approval.list` and resolving with `exec.approval.resolve` and
`plugin.approval.resolve` according to the approval's family. A gateway refusal because the
approval is unknown, expired or already resolved SHALL be reported as `backend.ErrApprovalGone`.

#### Scenario: Resolving a plugin approval

- **GIVEN** a pending plugin approval
- **WHEN** the user denies it
- **THEN** `plugin.approval.resolve` is sent with its ID and `deny`

#### Scenario: Scope not granted

- **GIVEN** a connection granted neither `operator.approvals` nor `operator.admin`
- **WHEN** pending approvals are listed
- **THEN** no request is sent and the list is empty
