# OpenClaw Backend Specification

## Purpose

The OpenClaw backend (`internal/backend/openclaw`) is a thin adapter over `*client.Client` from the existing OpenClaw SDK. Every TUI call site that used to hold a `*client.Client` now holds a `backend.Backend`; the OpenClaw concrete type is recovered via type assertion at the few sites that still need gateway-only affordances. This spec covers the backend's declared capabilities, its connect and auth pass-throughs, the agent and session model, skill-catalogue injection, the pass-through method surface, and the cross-backend status payload. See the `connections` spec for the cross-backend connection lifecycle and the `authentication` spec for device pairing.

## Requirements

### Requirement: Full capability surface

`Backend.Capabilities()` SHALL report the full surface — every optional sub-interface SHALL be implemented.

#### Scenario: Every optional sub-interface is implemented

- **WHEN** `Backend.Capabilities()` is queried
- **THEN** it reports `GatewayStatus`, `RemoteExec`, `SessionCompact`, `Thinking`, `SessionUsage`, `Cron`, `AuthRecovery`, and `AgentWorkspace`
- **AND** each maps to its use site (`/status`, `!!`, `/compact`, `/think`, `/stats`, `/crons`, `AuthRecoveryDeviceToken`, and the create-agent form's workspace field)

> **Detail:** Capabilities and their use sites:
>
> | Capability        | Use site                                  |
> |-------------------|-------------------------------------------|
> | `GatewayStatus`   | `/status`                                 |
> | `RemoteExec`      | `!!` — see the `shell-execution` spec     |
> | `SessionCompact`  | `/compact`                                |
> | `Thinking`        | `/think`                                  |
> | `SessionUsage`    | `/stats`                                  |
> | `Cron`            | `/crons` — see the `crons` spec           |
> | `AuthRecovery`    | `AuthRecoveryDeviceToken` — see the connect-and-auth requirement |
> | `AgentWorkspace`  | Workspace field on the create-agent form  |

### Requirement: Connect and auth pass-through with modal auth recovery

`Connect`, `Close`, `Events`, and `Supervise` SHALL be pass-throughs to the underlying client. The TUI's connecting view SHALL route auth failures into modal sub-states. Tokens and the Ed25519 device identity SHALL live under `~/.lucinate/identity/<endpoint>/`, isolated per gateway endpoint. The first successful connect after a fresh approval SHALL re-dial transparently so the surviving connection authenticates with the issued token (see the `authentication` spec).

#### Scenario: Auth failures route into modal sub-states

- **GIVEN** a connect attempt fails with a recognised auth error
- **WHEN** the connecting view handles it
- **THEN** `NOT_PAIRED` opens the pairing-required modal: instructions to approve the device on the gateway host, then Enter to retry
- **AND** `gateway token mismatch` opens the device-token modal: clear / reset identity / cancel, with `ClearToken` and `ResetIdentity` coming from the `DeviceTokenAuth` sub-interface
- **AND** `gateway token missing` opens a device-token text prompt whose submission stores the token via `StoreToken`

#### Scenario: Transparent re-dial after fresh approval

- **GIVEN** a device has just been approved on the gateway host
- **WHEN** the first successful connect completes
- **THEN** the backend re-dials transparently so the surviving connection authenticates with the issued token stored under `~/.lucinate/identity/<endpoint>/`

> **Detail:** See the `authentication` spec for the full pairing flow and the re-dial rationale.

### Requirement: Agent and session model owned by the gateway

Agents SHALL be owned by the gateway. `ListAgents` and `CreateAgent` (with name + workspace) SHALL call straight through. Sessions SHALL be created server-side and identified by the gateway-issued session key. The gateway SHALL seed an `IDENTITY.md` file in the agent's workspace on creation; lucinate SHALL NOT author it.

#### Scenario: Agents and sessions call through to the gateway

- **WHEN** `ListAgents` or `CreateAgent` (name + workspace) is invoked
- **THEN** it calls straight through to the gateway, which owns the agents
- **AND** sessions are created server-side and identified by the gateway-issued session key
- **AND** the gateway seeds `IDENTITY.md` in the agent's workspace, which lucinate does not author

### Requirement: Agent deletion with an explicit files flag

`DeleteAgent` SHALL forward to `Client.DeleteAgent(ctx, agentID, deleteFiles)` with the `DeleteFiles` `*bool` always populated explicitly from the picker's keep-vs-delete-files toggle — the gateway's implicit "preserve files" default MUST never apply. When `deleteFiles=false` the gateway SHALL drop bindings but keep workspace files; when true the workspace SHALL be wiped along with the bindings.

#### Scenario: Delete agent always sends an explicit files flag

- **GIVEN** the picker's keep-vs-delete-files toggle
- **WHEN** `DeleteAgent` forwards to `Client.DeleteAgent(ctx, agentID, deleteFiles)`
- **THEN** it sends `protocol.AgentsDeleteParams{AgentID, DeleteFiles: &flag}` with the `*bool` populated explicitly, so the gateway's implicit "preserve files" default never applies

> **Detail:** The toggle is described in the `agents` spec (deleting an agent).

#### Scenario: Delete with files preserved versus wiped

- **WHEN** `deleteFiles=false`
- **THEN** the gateway drops bindings but leaves the agent's workspace files in place
- **AND** **WHEN** `deleteFiles=true`, the workspace is wiped along with the bindings

### Requirement: Skill catalogue injection on the first turn

The chat layer SHALL pass the active skill catalogue via `ChatSendParams.Skills`. The backend SHALL prepend a `System:`-prefixed skills block to the first turn of each session via `takePendingCatalog(sessionKey, skills)`; after the first turn, `catalogSent[sessionKey] = true` and subsequent sends SHALL omit the block.

The check-and-mark SHALL be mutex-guarded so two concurrent sends on the same session cannot both emit the catalogue. Every line of the block SHALL be prefixed with `System:`.

#### Scenario: Catalogue prepended once per session

- **GIVEN** a session's first turn with an active skill catalogue passed via `ChatSendParams.Skills`
- **WHEN** the send is processed
- **THEN** the backend prepends the `System:`-prefixed `Available agent skills (activate with /skill-name): …` block via `takePendingCatalog(sessionKey, skills)`
- **AND** sets `catalogSent[sessionKey] = true` so subsequent sends omit the block

#### Scenario: Concurrent sends cannot double-emit the catalogue

- **GIVEN** two concurrent sends on the same session
- **WHEN** the mutex-guarded check-and-mark runs
- **THEN** at most one send emits the catalogue block

#### Scenario: System-prefixed lines retained server-side and hidden client-side

- **GIVEN** every line of the catalogue block is prefixed with `System:`
- **WHEN** the gateway's prompt assembler processes it
- **THEN** it treats the block as a session-level system block retained server-side across turns
- **AND** `stripSystemLines` on the client side hides it from the visible transcript on history refresh

### Requirement: Pass-through method surface

`SessionsList`, `CreateSession`, `SessionDelete`, `ChatSend`, `ChatAbort`, `ChatHistory`, `ModelsList`, `SessionPatchModel`, and the capability-specific methods (`ExecRequest`, `ExecResolve`, `SessionCompact`, `SessionPatchThinking`, `SessionUsage`, `CronsList`, `CronRuns`, `CronAdd`, `CronUpdate`, `CronUpdateRaw`, `CronRemove`, `CronRun`) SHALL all forward to the underlying client unchanged. The adapter exists to satisfy the `backend.Backend` interface, not to add behaviour.

#### Scenario: Methods forward unchanged

- **WHEN** any of `SessionsList`, `CreateSession`, `SessionDelete`, `ChatSend`, `ChatAbort`, `ChatHistory`, `ModelsList`, `SessionPatchModel`, `ExecRequest`, `ExecResolve`, `SessionCompact`, `SessionPatchThinking`, `SessionUsage`, `CronsList`, `CronRuns`, `CronAdd`, `CronUpdate`, `CronUpdateRaw`, `CronRemove`, or `CronRun` is called
- **THEN** it forwards to the underlying client unchanged, adding no behaviour

### Requirement: Cross-backend status payload

`Status(ctx, agentID, sessionKey)` SHALL assemble the cross-backend `BackendStatus` (common header plus `Gateway` block) from a single gateway `/health` round-trip plus accessors on `*client.Client`. If the health fetch fails, `Status` SHALL still return a populated payload with `Gateway.Health = nil` and SHALL surface the error to the caller; the TUI SHALL render the body and the error as separate system messages rather than swallowing either. `agentID` and `sessionKey` SHALL be ignored.

#### Scenario: Status assembled from a single health round-trip

- **WHEN** `Status(ctx, agentID, sessionKey)` is called
- **THEN** it assembles `BackendStatus` from one gateway `/health` round-trip plus `*client.Client` accessors
- **AND** the common header carries `Type: "openclaw"`, the gateway WebSocket URL, and `"device token"` or `"anonymous"` per whether a token is loaded for this endpoint
- **AND** the `Gateway` block carries the health snapshot (sessions, agents, channels), the gateway version and uptime from the connect handshake, and the protocol version bounded by `protocol.MinProtocolVersion` and `protocol.ProtocolVersion` (matching `ConnectParams.MinProtocol`/`MaxProtocol`)

> **Detail:** The protocol bounds are the same pair advertised in `ConnectParams.MinProtocol`/`MaxProtocol`, so the displayed range matches what the handshake actually negotiated against.

#### Scenario: Health fetch failure still returns a payload

- **WHEN** the `/health` fetch fails
- **THEN** `Status` returns a populated payload with `Gateway.Health = nil` and surfaces the error to the caller
- **AND** the TUI renders the body and the error as separate system messages rather than swallowing either

#### Scenario: Agent and session identifiers are ignored

- **GIVEN** `agentID` and `sessionKey` arguments
- **WHEN** `Status` runs
- **THEN** both are ignored, because OpenClaw's per-session state lives on the gateway and is already reflected in the health snapshot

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

### Requirement: Gateway questions are listed, answered and skipped

The OpenClaw backend SHALL implement `backend.QuestionBackend`, listing pending questions with
`question.list`, answering with `question.resolve` and the selected values keyed by question ID,
and skipping with `question.resolve` and `cancel: true`. A selected option SHALL be sent as its
`value` when it has one and its label otherwise.

#### Scenario: Answering several questions

- **GIVEN** a pending request with two questions, the second allowing several answers
- **WHEN** the user's selections are submitted
- **THEN** one `question.resolve` carries an array of values for each question ID

### Requirement: Question support degrades without new permissions

The backend SHALL NOT request additional operator scopes or capabilities for questions. A
gateway without the question methods SHALL be treated as having no pending questions. A refusal
because the question is unknown or already ended SHALL be reported as
`backend.ErrQuestionGone`.

#### Scenario: Already answered

- **WHEN** the gateway refuses an answer because the question was already answered
- **THEN** the error matches `backend.ErrQuestionGone`

#### Scenario: Older gateway

- **WHEN** `question.list` is refused as an unknown method
- **THEN** no error is shown and no question is listed
