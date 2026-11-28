## RENAMED Requirements

- FROM: `### Requirement: One profile, one agent`
- TO: `### Requirement: Profiles are agents`

## MODIFIED Requirements

### Requirement: Profiles are agents

`ListAgents` SHALL report the profiles the gateway serves (`profiles.list`), one agent per
profile, using the profile name as the agent identifier and carrying the profile's model. When
the gateway does not answer `profiles.list`, the backend SHALL fall back to a single synthetic
entry (ID `hermes`) named after the profile the gateway reports. The profile list SHALL be read
from the gateway, never from the local filesystem. `CreateAgent` and `DeleteAgent` SHALL both be
rejected with clear errors pointing the user at server-side profile configuration on the host.

#### Scenario: The agent picker lists the gateway's profiles

- **GIVEN** a connected gateway serving profiles `default`, `kowal` and `librarian`
- **WHEN** the TUI lists agents
- **THEN** three agents are reported, one per profile, each named by the profile and carrying
  its model
- **AND** the agent identifier is the profile name

#### Scenario: Single synthetic agent listed

- **GIVEN** a gateway that answers `-32601` to `profiles.list`
- **WHEN** the backend lists agents
- **THEN** a single synthetic entry with ID `hermes` is reported
- **AND** the display name reflects the profile the gateway reports

#### Scenario: Agent creation and deletion rejected

- **GIVEN** a connected Hermes backend
- **WHEN** `CreateAgent` or `DeleteAgent` is called
- **THEN** it is rejected with a clear error pointing the user at server-side profile
  configuration on the host

### Requirement: Capabilities reporting

`Backend.Capabilities()` SHALL report `AuthRecovery: AuthRecoveryAPIKey` (the gateway token
prompt), `AgentManagement: false` (profiles are configured server-side, and listing them as
agents SHALL NOT imply they can be created or deleted from the client), and
`GatewayStatus: true`. The backend SHALL implement `StatusBackend`, `UsageBackend` and
`CompactBackend`, and SHALL NOT implement `ExecBackend`, `ThinkingBackend` or `CronBackend`.

#### Scenario: Agent management is disabled

- **GIVEN** a connected Hermes backend
- **WHEN** the TUI reads `Backend.Capabilities()`
- **THEN** `AgentManagement` is `false` and the "new agent" and "delete agent" affordances are
  hidden
- **AND** `CreateAgent` and `DeleteAgent` return clear errors if called regardless

#### Scenario: Agent management stays disabled while profiles are listed

- **GIVEN** a gateway serving five profiles
- **WHEN** the TUI reads `Capabilities()`
- **THEN** `AgentManagement` is `false`
- **AND** the five profiles are still listed as agents

#### Scenario: Usage and compact are supported

- **GIVEN** a connected Hermes backend
- **WHEN** the user invokes `/stats` or `/compact`
- **THEN** the command succeeds because the backend implements `UsageBackend` and
  `CompactBackend`

#### Scenario: Out-of-phase commands are rejected with a message

- **GIVEN** a connected Hermes backend
- **WHEN** the user invokes `/think`, `/crons`, or `!!`
- **THEN** a "not available on this connection" system message is rendered

#### Scenario: Auth recovery uses the API-key modal for the gateway token

- **GIVEN** a Hermes backend
- **WHEN** capabilities are reported
- **THEN** `AuthRecovery` is `AuthRecoveryAPIKey`, driving the auth-recovery modal relabelled as
  the "gateway token" prompt
- **AND** the stored secret slot holds the gateway session token
  (`HERMES_DASHBOARD_SESSION_TOKEN`)

#### Scenario: Status reports the gateway

- **GIVEN** a connected Hermes backend
- **WHEN** the user invokes `/status`
- **THEN** it reports the gateway endpoint, auth mode, model, and active session

## ADDED Requirements

### Requirement: Sessions run as the selected profile

`CreateSession` SHALL send the selected profile as `profile` on `session.create` and
`session.resume`, and `SessionsList` SHALL pass it on `session.list`. A session's identity in the
client SHALL be profile-qualified (`<profile>::<stored id>`), so two sessions with the same
stored id in different profiles cannot collide.

#### Scenario: A new session runs as the selected profile

- **GIVEN** the user selects the `librarian` profile
- **WHEN** the backend creates a session
- **THEN** `session.create` carries `profile: "librarian"`
- **AND** the session's reported profile is `librarian`

#### Scenario: Sessions are listed per profile

- **GIVEN** the `librarian` profile is selected
- **WHEN** the session browser loads
- **THEN** `session.list` carries `profile: "librarian"`
- **AND** only that profile's sessions are shown

### Requirement: Session model switching

`SessionPatchModel` SHALL switch the session model through the gateway's own command dispatcher
(`slash.exec`, command `/model <reference>`), because the gateway has no dedicated model-patch
RPC. The reference SHALL be the qualified `<provider>/<id>` form the model picker produced. The
gateway's answer SHALL be surfaced verbatim when it refuses, and a successful switch SHALL update
the session's reported model.

#### Scenario: A model switch reaches the gateway

- **GIVEN** a live session on model `deepseek/deepseek-v4.1-flash`
- **WHEN** the user selects `xiaomi/mimo-v2.6-flash`
- **THEN** `slash.exec` is called with `/model xiaomi/mimo-v2.6-flash`
- **AND** the header model becomes `xiaomi/mimo-v2.6-flash`

#### Scenario: The gateway's refusal is shown

- **GIVEN** a model reference the gateway rejects
- **WHEN** the switch is attempted
- **THEN** the gateway's message is returned to the user unchanged
- **AND** the previously reported model stays in place

### Requirement: Model options accept both entry shapes

`ModelsList` SHALL accept a provider's `models` entries from `model.options` both as plain
`"provider/model"` strings and as `{id, name}` objects, and SHALL take the active model from the
top-level `model` field.

#### Scenario: A current gateway sends string entries

- **GIVEN** `model.options` returns a provider whose `models` is a list of strings
- **WHEN** the model picker loads
- **THEN** every string is offered as a model

#### Scenario: An older gateway sends object entries

- **GIVEN** `model.options` returns a provider whose `models` is a list of `{id, name}` objects
- **WHEN** the model picker loads
- **THEN** every object is offered as a model
