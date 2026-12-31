# Shell Execution Specification

## Purpose

Lucinate supports running shell commands directly from the chat input using a prefix
convention: `!<command>` runs on the local machine (the user's shell), while `!!<command>`
runs on the gateway host (remote). Both prefixes are handled in `chat.go`'s `Update()` before
messages are sent to the gateway. This spec covers local execution, remote two-phase-approval
execution, and how command execution overlaps with in-flight chat messages.

## Requirements

### Requirement: Shell command prefix convention

The system SHALL let users run shell commands from the chat input using a prefix convention,
distinguishing local from remote execution by the prefix:

| Prefix | Where it runs |
|---|---|
| `!<command>` | Local machine (user's shell) |
| `!!<command>` | Gateway host (remote) |

Both prefixes SHALL be handled in `chat.go`'s `Update()` before messages are sent to the
gateway.

#### Scenario: Single-bang input runs locally

- **WHEN** the chat input starts with `!` but not `!!`
- **THEN** the command runs on the local machine in the user's shell

#### Scenario: Double-bang input runs remotely

- **WHEN** the chat input starts with `!!`
- **THEN** the command runs on the gateway host

### Requirement: Local execution (`!`)

Local execution SHALL be detected when the input starts with `!` but not `!!`.
`localExecCommand()` in `commands.go` SHALL spawn `exec.Command("sh", "-c", command)` and
capture combined stdout and stderr. The result SHALL be returned as
`localExecFinishedMsg{output, exitCode, err}` and displayed as a system message. Local
execution SHALL have no gateway involvement and SHALL require no approval.

#### Scenario: Local command runs in the user's shell

- **GIVEN** input that starts with `!` but not `!!`
- **WHEN** the command is executed
- **THEN** `localExecCommand()` spawns `exec.Command("sh", "-c", command)`, captures combined stdout and stderr, and returns `localExecFinishedMsg{output, exitCode, err}`
- **AND** the result is displayed as a system message
- **AND** there is no gateway involvement and no approval is required

### Requirement: Remote execution (`!!`) with two-phase approval

Remote execution SHALL be detected when the input starts with `!!`. The stripped command SHALL
be passed to `execCommand()` in `commands.go`, which SHALL run a two-phase flow: submit the
request, auto-approve it if gateway policy has not already decided, then render the result
when the `exec.finished` event arrives. If the gateway denies the request, an error SHALL be
shown immediately without waiting for the event.

#### Scenario: Submit returns immediately

- **GIVEN** input that starts with `!!`
- **WHEN** the stripped command is passed to `execCommand()`
- **THEN** `client.ExecRequest(ctx, command, sessionKey)` is called
- **AND** the gateway returns immediately with an `ExecApprovalRequestResult` containing `{ID, Status, Decision}`

#### Scenario: Submit and auto-approve an unresolved request

- **GIVEN** `client.ExecRequest` returned an `ExecApprovalRequestResult` with an empty `Decision` (not yet resolved by gateway policy)
- **WHEN** the client handles the result
- **THEN** the client auto-approves via `client.ExecResolve(ctx, id, "allow-once")`

#### Scenario: Approval already resolved by gateway policy

- **GIVEN** the gateway's own exec policy has already resolved the approval
- **WHEN** the client attempts to auto-approve
- **THEN** the `"unknown or expired"` error is silently ignored

#### Scenario: Result arrives asynchronously

- **WHEN** the `exec.finished` gateway event arrives and is processed in `handleEvent()` in `events.go`
- **THEN** the system message "running on gateway..." is replaced with the output or an error

#### Scenario: Gateway denies the request

- **GIVEN** the gateway returns `Decision == "deny"`
- **WHEN** the request is handled
- **THEN** an error is shown immediately without waiting for the `exec.finished` event

### Requirement: Message queueing during execution

Both local and remote execution MAY overlap with in-flight chat messages. New user input while
`m.sending == true` SHALL be held in `m.pendingMessages` and drained after the current exchange
completes. See the `sessions` spec (message queueing) for details.

#### Scenario: Input held while a send is in flight

- **GIVEN** `m.sending == true`
- **WHEN** new user input arrives
- **THEN** it is held in `m.pendingMessages`
- **AND** drained after the current exchange completes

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
