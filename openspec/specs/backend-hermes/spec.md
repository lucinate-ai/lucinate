# Hermes Backend Specification

## Purpose

The Hermes backend (`internal/backend/hermes`) talks to a [Nous Research Hermes Agent](https://github.com/nousresearch/hermes-agent) profile via the `tui_gateway` JSON-RPC protocol over a WebSocket to the `hermes dashboard` gateway (`/api/ws`, default port 9119) — the same first-party protocol upstream's desktop app and web dashboard use. Hermes is **stateful server-side** — each profile owns its own SOUL, sessions, and memories — so this backend stays thin and lets the gateway be the source of truth for sessions, history, usage, and abort. It is a sibling of the OpenAI backend, not a subclass; it plugs into the cross-backend connection lifecycle described by the `connections` spec. The supported gateway floor is Hermes `v2026.6.5` (v0.16.0).

## Requirements

### Requirement: Backend structure and shared primitives

The Hermes backend (`internal/backend/hermes`) SHALL be a sibling of the OpenAI backend, not a subclass, and SHALL speak the Hermes `tui_gateway` JSON-RPC protocol over a WebSocket to the `hermes dashboard` gateway (endpoint `/api/ws`, default port 9119) rather than an HTTP/SSE transport. It SHALL NOT import `internal/backend/httpcommon`; the OpenAI backend keeps that shared HTTP/SSE plumbing but Hermes no longer shares it. The backend SHALL layer a thin translation over a generic newline-delimited JSON-RPC client in `internal/backend/hermes/rpc`: `backend.Backend` calls become JSON-RPC requests and server event notifications become `protocol.Event` values. Because Hermes is stateful server-side (each profile owns its own SOUL, sessions, memories, and runs the gateway on its own port), this backend SHALL stay thin and let the server be the source of truth. The cross-backend connection lifecycle this plugs into is covered by the `connections` spec.

#### Scenario: WebSocket JSON-RPC transport, independent of httpcommon
- **GIVEN** the Hermes and OpenAI backends both live under `internal/backend`
- **WHEN** the Hermes backend makes requests and emits events
- **THEN** it speaks JSON-RPC over a WebSocket to the `hermes dashboard` gateway (`/api/ws`) via the `internal/backend/hermes/rpc` client
- **AND** it does not import `internal/backend/httpcommon`
- **AND** its agent model and history strategy remain independent of the OpenAI backend rather than inherited from it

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

### Requirement: Status payload

`/status` on a Hermes connection SHALL return a `BackendStatus` carrying:

- `Type: "hermes"`, the gateway base URL, and the auth mode (`"gateway token"` or `"anonymous"`).
- The active model, taken from the `session.create` `info.model` field (or `model.options`' top-level `model`).
- The active session identifier when a session is open, so the user can see which server-side session the next turn continues.

The backend SHALL compose this from structured RPC results (`session.create` `info`, `model.options`, `session.usage`) rather than from `session.status`, whose result is a single pre-rendered text blob (`{"output": "…"}`), not structured fields. There is no `verification.status` RPC. The renderer SHALL omit the OpenClaw-specific gateway-health block entirely for Hermes — see the per-section gating in `internal/tui/commands.go` (`formatBackendStatus`).

#### Scenario: Status reports type, endpoint, auth, and model
- **WHEN** the user runs `/status` on a Hermes connection
- **THEN** the `BackendStatus` reports `Type: "hermes"`, the gateway base URL, and the auth mode
- **AND** the model is the one the gateway reports for the active profile via `session.create` `info.model` or `model.options`

#### Scenario: Active session shown
- **GIVEN** a session is open on the connection
- **WHEN** `/status` renders
- **THEN** the active session identifier is shown so the user can see which server-side session the next turn continues
- **AND** the OpenClaw-specific gateway-health block is omitted via the per-section gating in `formatBackendStatus`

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

### Requirement: Connect and API-key authentication

`Connect(ctx)` SHALL dial the WebSocket at `/api/ws` (derived from the connection's HTTP base URL), await the server's `gateway.ready` handshake within a timeout, and issue `agents.list` to populate the agent snapshot. The gateway session token SHALL be supplied as the `?token=` query parameter for a loopback bind; it is read from the per-connection secret slot (formerly the `API_SERVER_KEY` bearer key, now the gateway token), with `StoreAPIKey` persisting it through the `secretAwareHermesBackend` shim in `app/factory.go` to `~/.lucinate/secrets/secrets.json`.

A bad or missing token is rejected at the **WebSocket upgrade with HTTP status 403** (the socket never opens; there is no post-open `4401`/`4403` close frame). Connect SHALL map a 403 upgrade rejection to the canonical `api key required` error so the connecting view routes it to the auth-recovery modal — the same flow as OpenAI.

#### Scenario: Connect dials the gateway and awaits handshake
- **WHEN** `Connect(ctx)` runs
- **THEN** it dials `ws(s)://…/api/ws?token=<gateway token>`, awaits `gateway.ready`, and issues `agents.list` to populate the agent snapshot

#### Scenario: Bad credential routes to the auth modal
- **GIVEN** the gateway rejects the WebSocket upgrade with HTTP 403
- **WHEN** `Connect` fails
- **THEN** it surfaces as the canonical `api key required` error and the connecting view routes it to the auth-recovery modal

#### Scenario: Gateway token stored and persisted
- **WHEN** the user submits a token in the auth modal
- **THEN** `StoreAPIKey` updates the in-memory token on the live backend and persists it to `~/.lucinate/secrets/secrets.json` via the `secretAwareHermesBackend` shim in `app/factory.go`

### Requirement: JSON-RPC over WebSocket transport

`internal/backend/hermes/rpc` SHALL provide a generic, Hermes-agnostic client speaking newline-delimited JSON-RPC 2.0 over a WebSocket, using the existing `github.com/gorilla/websocket` dependency (already required by the openclaw-go gateway SDK) rather than introducing a second WebSocket library. Its surface SHALL be small: `Call(ctx, method, params, &result)` for id-correlated request/response with per-call timeout, `Notifications() <-chan Notification` for server-pushed `method:"event"` frames, and `Close()`. The backend SHALL call the ~18 methods it needs with typed param/result structs local to the package; a generated client for the full method registry SHALL NOT be built. Server → client pushes SHALL be treated as `event` notifications carrying `{type, session_id, payload}`, where `session_id` scopes the event to a session.

#### Scenario: Requests are id-correlated calls
- **WHEN** the backend issues an RPC via `Call(ctx, method, params, &result)`
- **THEN** the client sends a JSON-RPC request with a unique id and resolves `result` from the matching response, honouring the call context's timeout and cancellation

#### Scenario: Server events fan out on the notification channel
- **GIVEN** the server pushes a `method:"event"` frame with `params:{type, session_id, payload}`
- **THEN** it is delivered on `Notifications()` rather than matched to a pending call

### Requirement: Streaming chat via prompt.submit

`ChatSend` SHALL submit a turn via the `prompt.submit` RPC with `{session_id, text}`, using a generated idempotency key as the run id; the RPC returns `{"status": "streaming"}` and the turn's output arrives as event notifications. On turn 1 of a session the skills catalogue SHALL be prepended as a system preamble, as the OpenAI backend does. Streamed `message.delta` events SHALL accumulate per session and surface as `protocol.ChatEvent` (state=delta). `message.complete` carries the turn's usage inline and a `status` field: `status:"complete"` SHALL produce a final event, and `status:"interrupted"` SHALL produce an aborted event. `ChatAbort` SHALL call `session.interrupt` (which returns `{"status":"interrupted"}`) for a real server-side interrupt, not merely dropping the stream; the interrupted turn terminates with a `message.complete` whose `status` is `"interrupted"`. The session SHALL remain usable afterwards.

#### Scenario: Streaming chat over the gateway
- **WHEN** `ChatSend` is invoked
- **THEN** it calls `prompt.submit` with `{session_id, text}`, and streamed `message.delta` events accumulate and surface as `protocol.ChatEvent` (state=delta)
- **AND** `message.complete` produces a final event

#### Scenario: Abort interrupts server-side
- **WHEN** `ChatAbort` is called mid-turn
- **THEN** it calls `session.interrupt`, the turn ends with a `message.complete` whose `status` is `"interrupted"` which surfaces as an aborted event, and the session remains usable for the next turn

### Requirement: Event translation to protocol events

Translation from Hermes event notifications to `protocol.Event` SHALL be a pure function so it can be table-tested exhaustively without a socket. Tool events SHALL map to the existing tool-card events: `tool.start` (`{tool_id, name, context}`) → `EventAgent` stream=`tool` phase=`start`, `tool.complete` (`{tool_id, name, args, duration_s, result}`) → phase=`result`. Hermes supplies a `tool_id` on both `tool.start` and `tool.complete`, so the backend SHALL pair start/result by that id directly rather than synthesising one. Success/error card state SHALL be derived from `result.error` (and `result.exit_code`), not from an `isError` field. `thinking.delta` and `reasoning.delta` SHALL map to `EventAgent` stream=`thinking`. `error` events (`{message}`) SHALL surface as `protocol.ChatEvent` state=`error`.

#### Scenario: Tool events render tool cards with the server-supplied id
- **GIVEN** a `tool.start` followed by a `tool.complete` sharing a `tool_id`
- **WHEN** the events are translated
- **THEN** they produce an `EventAgent` start + result pair keyed on that `tool_id`
- **AND** a `tool.complete` whose `result.error` is non-null (or `exit_code` non-zero) marks the card as an error result

#### Scenario: Translation is a pure, testable function
- **WHEN** the translation function is called with a notification
- **THEN** it returns the mapped `protocol.Event` values without requiring a live socket, so it can be table-tested against the Phase 0 golden fixtures

### Requirement: Server-side sessions

Sessions SHALL be backed by the gateway, not synthesised locally. `session.create` returns two identifiers: a short live `session_id` (the handle used by `prompt.submit`, `session.history`, `session.usage`, and `session.interrupt` during the connection) and a timestamped `stored_session_id` (the persisted id). `CreateSession` SHALL call `session.create` (or `session.resume`) and track both. `SessionsList` SHALL map `session.list` to `protocol.SessionsListResult`; its entries are keyed by `stored_session_id` and carry `{title, preview, started_at, message_count, source}`. Only sessions that have at least one message appear in `session.list` — a freshly created empty session is usable but not yet listed. `SessionDelete` SHALL detach an attached live handle first via `session.close` (the gateway refuses to delete an active session) and then call `session.delete` with the stored id. `ChatHistory` SHALL return the full transcript from `session.history` (`{count, messages}`) — both user and assistant turns — with no client-side walk-back or prompts log.

#### Scenario: A session with a turn appears in the list
- **GIVEN** `CreateSession` then a completed `ChatSend` round-trip
- **WHEN** `SessionsList` is called
- **THEN** the session appears keyed by its `stored_session_id` with a non-zero `message_count`
- **AND** `SessionDelete` calls `session.delete` and removes it

#### Scenario: History comes from the server
- **GIVEN** a session with one completed round-trip
- **WHEN** `ChatHistory` is called
- **THEN** it returns both the user and assistant turns from `session.history` with no client-side reconstruction

### Requirement: Usage and compact over the gateway

The backend SHALL implement `UsageBackend` from the `usage` object carried inline on each `message.complete` event (`{input, output, total, calls, context_used, context_max, context_percent, cost_usd, …}`), with `session.usage` (`{calls, input, output, total}`) as the on-demand refresh for `/stats`; there is no `session.context_breakdown` RPC. It SHALL implement `CompactBackend` via `session.compress`. After a compaction the session history SHALL remain coherent.

#### Scenario: Usage totals reflect the gateway
- **WHEN** a turn completes
- **THEN** `UsageBackend` exposes the totals from the `message.complete` `usage` payload, and `/stats` can refresh them via `session.usage`

#### Scenario: Compact succeeds and history stays coherent
- **WHEN** `/compact` is invoked
- **THEN** the gateway compresses the session via `session.compress` and subsequent `ChatHistory` remains coherent

### Requirement: Reconnect and supervision

`Supervise` SHALL be a real reconnect loop (modelled on `internal/client`'s supervisor): exponential-backoff dial, `gateway.ready` as the liveness signal, and connection-state transitions notified to the TUI banner. On reconnect the backend SHALL re-issue `session.resume` for the active session before reporting healthy, because the gateway detaches or reaps sessions on WebSocket disconnect. In-flight calls SHALL fail fast with a retryable error.

#### Scenario: Reconnect resumes the active session
- **GIVEN** an active session and a dropped WebSocket
- **WHEN** the supervisor reconnects
- **THEN** it dials with backoff, awaits `gateway.ready`, re-issues `session.resume` for the active session, and only then reports healthy
- **AND** the next `ChatSend` succeeds

### Requirement: Legacy endpoint migration error

A connection whose stored URL points at the legacy Hermes API server (port `8642` or a `/v1` path) SHALL fail `Connect` with a targeted, actionable error instructing the user to run `hermes dashboard`, repoint the URL to the gateway (default `http://localhost:9119`), and paste the gateway token. There SHALL be no silent auto-migration, because the user must change the server process they run (`gateway run` → `dashboard`).

#### Scenario: Legacy URL yields a migration hint
- **GIVEN** a stored Hermes connection URL on port `8642` or with a `/v1` path
- **WHEN** `Connect` runs and the gateway WebSocket is unavailable there
- **THEN** it fails with a targeted error telling the user to run `hermes dashboard`, repoint the URL to `http://localhost:9119`, and paste the gateway token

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

### Requirement: The client advertises that it can answer server requests

The Hermes client SHALL call `client.capabilities {server_requests: true}` once per connection,
right after the handshake, so the gateway sends approval and clarify requests to it instead of
withdrawing them as unanswerable.

#### Scenario: Connecting

- **GIVEN** a Hermes connection
- **WHEN** the client has completed its handshake with the gateway
- **THEN** it has called `client.capabilities` with `{"server_requests": true}` and recorded the
  capabilities the gateway returned

#### Scenario: The advertisement is not sent twice

- **GIVEN** a connection that already advertises server requests
- **WHEN** further turns run on it
- **THEN** the capability call is made once per connection, not per turn

### Requirement: An approval request waits for the user instead of being withdrawn

When the gateway sends an `approval` server request (a JSON-RPC request from the gateway to the
client), the backend SHALL surface it as an agent event with `stream: "ask"` carrying an opaque
`token`, the kind, the command, the description and the choices the request offers, and SHALL
answer it with the JSON-RPC response for that request carrying the user's choice. A choice the
request did not offer SHALL be replaced by `deny`.

#### Scenario: The request reaches the client

- **GIVEN** a connected Hermes backend
- **WHEN** the gateway sends `{"id": 7, "method": "approval", "params": {prompt_id, command,
  description, choices}}`
- **THEN** the backend emits an agent event with `stream: "ask"`, kind `approval`, a `token`, the
  command, the description and the choices
- **AND** no response frame is sent before the user answers

#### Scenario: The user allows once

- **GIVEN** a pending approval that offered `once`
- **WHEN** the client answers it with `once`, echoing the event's `token`
- **THEN** the backend sends `{"id": 7, "result": {"choice": "once"}}` on the same connection

#### Scenario: The user denies

- **GIVEN** a pending approval
- **WHEN** the client answers with `deny`
- **THEN** the backend sends `{"id": 7, "result": {"choice": "deny"}}`

#### Scenario: A choice the request did not offer

- **GIVEN** a pending approval
- **WHEN** the answer names a choice outside the request's `choices`
- **THEN** the backend sends `deny` instead of an invalid value

### Requirement: A clarify request returns the user's answer

When the gateway sends a `clarify` server request, the backend SHALL surface its first question as
an `ask` event and SHALL answer the request with `{"answers": {qid: text|null}, "outcome": …}`.
Questions after the first SHALL be answered `null`, because the client renders one question at a
time. An empty answer SHALL be sent with outcome `cancelled`.

#### Scenario: Choices are offered

- **GIVEN** a `clarify` request whose first question carries `choices`
- **WHEN** the client answers with one of them
- **THEN** the event carried the choices unchanged so the client could number them
- **AND** the response carries the chosen text with outcome `submitted`

#### Scenario: No choices

- **GIVEN** a `clarify` request whose first question carries no `choices`
- **WHEN** the client answers with free text, or with an empty answer
- **THEN** the text is sent with outcome `submitted`, and an empty answer is sent with outcome
  `cancelled`

#### Scenario: Several questions

- **GIVEN** a `clarify` request with two questions
- **WHEN** the client answers the first
- **THEN** the response answers the first `qid` and sends `null` for the second

### Requirement: An unanswered ask still cannot hang a turn

An ask that no client answers SHALL be denied (approval) or skipped (clarify) after a bounded wait,
with a notice in the transcript, so a turn never blocks indefinitely on a question nobody saw.

#### Scenario: The wait expires

- **GIVEN** a pending ask
- **WHEN** it is neither answered nor cancelled within the configured wait
- **THEN** the backend answers it with `deny` or an empty answer
- **AND** the transcript states that the request timed out and whether it was denied or skipped
- **AND** an answer that arrives afterwards is dropped and logged rather than sent twice

#### Scenario: The gateway withdraws the ask

- **GIVEN** a pending ask
- **WHEN** a `request.cancel` notification names it
- **THEN** the backend emits an `ask` event of kind `cancel` for it
- **AND** a later answer for it is dropped

### Requirement: sudo and secret requests are declined with a notice

`sudo` and `secret` server requests SHALL be answered at once with JSON-RPC error `-32601`, because
the client has no password or secret input, and the transcript SHALL say that the input was
declined and why.

#### Scenario: A sudo request

- **GIVEN** a connected Hermes backend
- **WHEN** the gateway sends a `sudo` server request
- **THEN** the backend answers it with error `-32601`
- **AND** a notice in the transcript says the sudo input was declined
- **AND** no `ask` event is emitted for it
