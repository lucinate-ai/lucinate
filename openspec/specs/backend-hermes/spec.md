# Hermes Backend Specification

## Purpose

The Hermes backend (`internal/backend/hermes`) talks to a [Nous Research Hermes Agent](https://github.com/nousresearch/hermes-agent) profile via the `tui_gateway` JSON-RPC protocol over a WebSocket to the `hermes dashboard` gateway (`/api/ws`, default port 9119) — the same first-party protocol upstream's desktop app and web dashboard use. Hermes is **stateful server-side** — each profile owns its own SOUL, sessions, and memories — so this backend stays thin and lets the gateway be the source of truth for sessions, history, usage, and abort. It is a sibling of the OpenAI backend, not a subclass; it plugs into the cross-backend connection lifecycle described by the `connections` spec. The supported gateway floor is Hermes `v2026.6.5` (v0.16.0).

## Requirements

### Requirement: Backend structure and shared primitives

The Hermes backend (`internal/backend/hermes`) SHALL be a sibling of the OpenAI backend, not a subclass, and SHALL speak the Hermes `tui_gateway` JSON-RPC protocol over a WebSocket to the `hermes dashboard` gateway (`/api/ws`, default port 9119) rather than HTTP/SSE. It SHALL NOT import `internal/backend/httpcommon`. The backend SHALL layer a thin translation over the generic JSON-RPC client in `internal/backend/hermes/rpc`, and SHALL stay thin and let the server be the source of truth.

#### Scenario: WebSocket JSON-RPC transport, independent of httpcommon
- **GIVEN** the Hermes and OpenAI backends both live under `internal/backend`
- **WHEN** the Hermes backend makes requests and emits events
- **THEN** it speaks JSON-RPC over a WebSocket to the `hermes dashboard` gateway (`/api/ws`) via the `internal/backend/hermes/rpc` client
- **AND** it does not import `internal/backend/httpcommon`
- **AND** its agent model and history strategy remain independent of the OpenAI backend rather than inherited from it

> **Detail:** The OpenAI backend keeps the shared HTTP/SSE plumbing in `httpcommon`; Hermes no longer shares it. In the translation layer, `backend.Backend` calls become JSON-RPC requests and server event notifications become `protocol.Event` values. The backend stays thin because Hermes is stateful server-side: each profile owns its own SOUL, sessions, and memories, and runs the gateway on its own port. The cross-backend connection lifecycle this plugs into is covered by the `connections` spec.

### Requirement: Capabilities reporting

`Backend.Capabilities()` SHALL report `AuthRecovery: AuthRecoveryAPIKey`, `AgentManagement: false`, and `GatewayStatus: true` for this phase. `CreateAgent` and `DeleteAgent` SHALL return clear errors if called regardless. The backend SHALL implement `StatusBackend`, `UsageBackend`, and `CompactBackend`, and SHALL NOT implement `ExecBackend`, `ThinkingBackend`, or `CronBackend`, so `!!`, `/think`, and `/crons` SHALL render a "not available on this connection" system message.

#### Scenario: Agent management is disabled
- **GIVEN** a connected Hermes backend
- **WHEN** the TUI reads `Backend.Capabilities()`
- **THEN** `AgentManagement` is `false` and the "new agent" and "delete agent" affordances are hidden
- **AND** `CreateAgent` and `DeleteAgent` return clear errors if called regardless

#### Scenario: Usage and compact are supported
- **WHEN** the user invokes `/stats` or `/compact` on a Hermes connection
- **THEN** the command succeeds because the backend implements `UsageBackend` and `CompactBackend`

#### Scenario: Out-of-phase commands are rejected with a message
- **WHEN** the user invokes `/think`, `/crons`, or `!!` on a Hermes connection
- **THEN** a "not available on this connection" system message is rendered

#### Scenario: Auth recovery uses the API-key modal for the gateway token
- **WHEN** capabilities are reported
- **THEN** `AuthRecovery` is `AuthRecoveryAPIKey`, driving the auth-recovery modal relabelled as the "gateway token" prompt
- **AND** the stored secret slot holds the gateway session token (`HERMES_DASHBOARD_SESSION_TOKEN`)

#### Scenario: Gateway status is reported
- **WHEN** capabilities are reported
- **THEN** `GatewayStatus` is `true`, and `/status` reports the gateway endpoint, auth mode, model, and active session
- **AND** `/stats` (plus live header usage) works via `UsageBackend`

> **Detail:** `AgentManagement` is `false` because Hermes profiles are configured server-side.

### Requirement: Status payload

`/status` on a Hermes connection SHALL return a `BackendStatus` carrying `Type: "hermes"`, the gateway base URL, the auth mode (`"gateway token"` or `"anonymous"`), the active model, and the active session identifier when a session is open. The backend SHALL compose this from structured RPC results (`session.create` `info`, `model.options`, `session.usage`) rather than from `session.status`. The renderer SHALL omit the OpenClaw-specific gateway-health block entirely for Hermes.

#### Scenario: Status reports type, endpoint, auth, and model
- **WHEN** the user runs `/status` on a Hermes connection
- **THEN** the `BackendStatus` reports `Type: "hermes"`, the gateway base URL, and the auth mode
- **AND** the model is the one the gateway reports for the active profile via `session.create` `info.model` (or `model.options`' top-level `model`)

> **Detail:** `session.status` is avoided because its result is a single pre-rendered text blob (`{"output": "…"}`), not structured fields. There is no `verification.status` RPC.

#### Scenario: Active session shown
- **GIVEN** a session is open on the connection
- **WHEN** `/status` renders
- **THEN** the active session identifier is shown so the user can see which server-side session the next turn continues
- **AND** the OpenClaw-specific gateway-health block is omitted via the per-section gating in `formatBackendStatus` (`internal/tui/commands.go`)

### Requirement: Profiles are agents

`ListAgents` SHALL return a single synthetic entry (ID `hermes`) representing the connected Hermes profile; when `agents.list` returns no processes, the backend SHALL fall back to one synthetic profile agent named from `session.create` `info.profile_name`. `CreateAgent` and `DeleteAgent` SHALL both be rejected with clear errors pointing the user at server-side profile configuration on the host. There SHALL be no multi-agent concept within a single Hermes connection.

#### Scenario: Single synthetic agent listed
- **WHEN** `ListAgents` is called on a Hermes connection and `agents.list` returns no processes
- **THEN** it returns a single synthetic entry with ID `hermes`
- **AND** the display name reflects the profile the gateway reports

#### Scenario: Agent creation and deletion rejected
- **WHEN** `CreateAgent` or `DeleteAgent` is called
- **THEN** it is rejected with a clear error pointing the user at server-side profile configuration on the host

> **Detail:** The `agents.list` RPC returns `{"processes": [...]}`, which is empty in the common case. To talk to a different personality, the user configures a different Hermes profile (which runs on its own port) and adds it as a separate connection. Sessions within a connection are covered by the "Server-side sessions" requirement.

### Requirement: Connect and API-key authentication

`Connect(ctx)` SHALL dial the WebSocket at `/api/ws` (derived from the connection's HTTP base URL), await the server's `gateway.ready` handshake within a timeout, and issue `agents.list` to populate the agent snapshot. The gateway token SHALL be read from the per-connection secret slot and supplied as the `?token=` query parameter for a loopback bind. Connect SHALL map a 403 upgrade rejection to the canonical `api key required` error so the connecting view routes it to the auth-recovery modal.

#### Scenario: Connect dials the gateway and awaits handshake
- **WHEN** `Connect(ctx)` runs
- **THEN** it dials `ws(s)://…/api/ws?token=<gateway token>`, awaits `gateway.ready`, and issues `agents.list` to populate the agent snapshot

#### Scenario: Bad credential routes to the auth modal
- **GIVEN** the gateway rejects the WebSocket upgrade with HTTP 403
- **WHEN** `Connect` fails
- **THEN** it surfaces as the canonical `api key required` error and the connecting view routes it to the auth-recovery modal — the same flow as OpenAI

> **Detail:** A bad or missing token is rejected at the WebSocket upgrade with HTTP status 403; the socket never opens, and there is no post-open `4401`/`4403` close frame.

#### Scenario: Gateway token stored and persisted
- **WHEN** the user submits a token in the auth modal
- **THEN** `StoreAPIKey` updates the in-memory token on the live backend and persists it to `~/.lucinate/secrets/secrets.json` via the `secretAwareHermesBackend` shim in `app/factory.go`

> **Detail:** The per-connection secret slot formerly held the `API_SERVER_KEY` bearer key; it now holds the gateway token.

### Requirement: JSON-RPC over WebSocket transport

`internal/backend/hermes/rpc` SHALL provide a generic, Hermes-agnostic newline-delimited JSON-RPC 2.0 client over a WebSocket, using the existing `github.com/gorilla/websocket` dependency, with a surface of `Call`, `Notifications`, and `Close`. The backend SHALL use typed param/result structs local to the package; a generated client for the full method registry SHALL NOT be built. Server → client pushes SHALL be treated as `event` notifications carrying `{type, session_id, payload}`.

#### Scenario: Requests are id-correlated calls
- **WHEN** the backend issues an RPC via `Call(ctx, method, params, &result)`
- **THEN** the client sends a JSON-RPC request with a unique id and resolves `result` from the matching response, honouring the call context's timeout and cancellation

#### Scenario: Server events fan out on the notification channel
- **GIVEN** the server pushes a `method:"event"` frame with `params:{type, session_id, payload}`
- **THEN** it is delivered on `Notifications()` rather than matched to a pending call
- **AND** its `session_id` scopes the event to a session

#### Scenario: Small client surface
- **WHEN** the backend uses the RPC client
- **THEN** it has `Call(ctx, method, params, &result)` for id-correlated request/response with per-call timeout, `Notifications() <-chan Notification` for server-pushed `method:"event"` frames, and `Close()`

> **Detail:** `gorilla/websocket` is already required by the openclaw-go gateway SDK, so reusing it avoids a second WebSocket library. The backend calls roughly 18 methods.

### Requirement: Streaming chat via prompt.submit

`ChatSend` SHALL call `prompt.submit` with a generated idempotency key as run id. On a session's turn 1 the skills catalogue SHALL be prepended as a system preamble. `message.delta` events SHALL accumulate per session as `protocol.ChatEvent` (state=delta). `message.complete` SHALL produce a final event for `status:"complete"` and an aborted event for `status:"interrupted"`. `ChatAbort` SHALL interrupt server-side via `session.interrupt`; the session SHALL remain usable afterwards.

#### Scenario: Streaming chat over the gateway
- **WHEN** `ChatSend` is invoked
- **THEN** it calls `prompt.submit` with `{session_id, text}`, and streamed `message.delta` events accumulate and surface as `protocol.ChatEvent` (state=delta)
- **AND** `message.complete` produces a final event

> **Detail:** `prompt.submit` returns `{"status": "streaming"}` and the turn's output arrives as event notifications. `message.complete` carries the turn's usage inline and a `status` field. The turn-1 skills preamble mirrors the OpenAI backend.

#### Scenario: Abort interrupts server-side
- **WHEN** `ChatAbort` is called mid-turn
- **THEN** it calls `session.interrupt` (which returns `{"status":"interrupted"}`) rather than merely dropping the stream, the turn ends with a `message.complete` whose `status` is `"interrupted"` which surfaces as an aborted event, and the session remains usable for the next turn

### Requirement: Event translation to protocol events

Translating Hermes notifications to `protocol.Event` SHALL be a pure function. `tool.start` SHALL map to `EventAgent` stream=`tool` phase=`start` and `tool.complete` to phase=`result`, paired by the server's `tool_id`. Card success/error state SHALL derive from `result.error` (and `result.exit_code`), not an `isError` field. `thinking.delta` and `reasoning.delta` SHALL map to `EventAgent` stream=`thinking`. `error` events SHALL surface as `protocol.ChatEvent` state=`error`.

#### Scenario: Tool events render tool cards with the server-supplied id
- **GIVEN** a `tool.start` followed by a `tool.complete` sharing a `tool_id`
- **WHEN** the events are translated
- **THEN** they produce an `EventAgent` start + result pair keyed on that `tool_id`
- **AND** a `tool.complete` whose `result.error` is non-null (or `exit_code` non-zero) marks the card as an error result

> **Detail:** Payload shapes: `tool.start` carries `{tool_id, name, context}`; `tool.complete` carries `{tool_id, name, args, duration_s, result}`; `error` carries `{message}`. Hermes supplies `tool_id` on both tool events, so no id is synthesised.

#### Scenario: Translation is a pure, testable function
- **WHEN** the translation function is called with a notification
- **THEN** it returns the mapped `protocol.Event` values without requiring a live socket, so it can be table-tested exhaustively against the Phase 0 golden fixtures

#### Scenario: Thinking and error events
- **WHEN** a `thinking.delta` or `reasoning.delta` notification is translated
- **THEN** it maps to `EventAgent` stream=`thinking`
- **AND** an `error` notification maps to `protocol.ChatEvent` state=`error`

### Requirement: Server-side sessions

Sessions SHALL be backed by the gateway, not synthesised locally. `CreateSession` SHALL call `session.create` (or `session.resume`) and track both `session_id` and `stored_session_id`. `SessionsList` SHALL map `session.list` to `protocol.SessionsListResult`. `SessionDelete` SHALL first detach a live handle via `session.close`, then call `session.delete` with the stored id. `ChatHistory` SHALL return the full user and assistant transcript from `session.history`, with no client-side walk-back.

#### Scenario: A session with a turn appears in the list
- **GIVEN** `CreateSession` then a completed `ChatSend` round-trip
- **WHEN** `SessionsList` is called
- **THEN** the session appears keyed by its `stored_session_id` with a non-zero `message_count`
- **AND** `SessionDelete` calls `session.delete` and removes it

> **Detail:** `session.create` returns a short live `session_id` (the handle used by `prompt.submit`, `session.history`, `session.usage`, and `session.interrupt` during the connection) and a timestamped `stored_session_id` (the persisted id). `session.list` entries carry `{title, preview, started_at, message_count, source}`. Only sessions with at least one message appear in `session.list` — a freshly created empty session is usable but not yet listed. `session.close` comes first because the gateway refuses to delete an active session.

#### Scenario: History comes from the server
- **GIVEN** a session with one completed round-trip
- **WHEN** `ChatHistory` is called
- **THEN** it returns both the user and assistant turns from `session.history` (`{count, messages}`) with no client-side reconstruction (no walk-back or prompts log)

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

When the gateway sends a `clarify` server request, the backend SHALL surface every question not
already locked, in one `ask` event, and SHALL answer the request with
`{"answers": {qid: text|null}, "outcome": …}`. A multi-select answer SHALL be a JSON array encoded
as a string. A skipped request SHALL answer each question `null` with outcome `cancelled`.

#### Scenario: Choices are offered

- **GIVEN** a `clarify` request whose question carries `choices`
- **WHEN** the client answers with one of them
- **THEN** the event carried the choices as options, with a typed answer also allowed
- **AND** the response carries the chosen text with outcome `submitted`

#### Scenario: No choices

- **GIVEN** a `clarify` request whose question carries no `choices`
- **WHEN** the client answers with free text, or skips
- **THEN** the text is sent with outcome `submitted`, and a skip is sent with outcome `cancelled`

#### Scenario: Several questions

- **GIVEN** a `clarify` request with two questions, one of them `multi_select`
- **WHEN** the client answers both
- **THEN** the response answers each `qid` with outcome `submitted`
- **AND** the multi-select value is a string holding a JSON array

#### Scenario: A locked answer

- **GIVEN** a replayed `clarify` request whose `answers` already holds one `qid`
- **WHEN** it is surfaced
- **THEN** that question is not asked again

#### Scenario: Skipped

- **WHEN** the client skips the request
- **THEN** every asked `qid` is `null` and the outcome is `cancelled`

### Requirement: An unanswered ask still cannot hang a turn

An ask that no client answers SHALL be denied (approval) or skipped (every other kind) after a
bounded wait, with a notice in the transcript, so a turn never blocks indefinitely on a question
nobody saw.

#### Scenario: The wait expires

- **GIVEN** a pending ask
- **WHEN** it is neither answered nor cancelled within the configured wait
- **THEN** the backend answers it with `deny` or an empty answer
- **AND** the transcript states that the request timed out and whether it was denied or skipped
- **AND** an answer that arrives afterwards is reported as no longer pending rather than sent twice

#### Scenario: The gateway withdraws the ask

- **GIVEN** a pending ask
- **WHEN** a `request.cancel` notification names its request `id`
- **THEN** the backend emits an `ask` event of kind `cancel` for it
- **AND** a later answer for it is not sent

### Requirement: sudo and secret requests wait for a masked answer

The backend SHALL surface `sudo` and `secret` server requests as a secret question and SHALL answer
with `{"value": …}`, empty when skipped. The value SHALL NOT be logged.

#### Scenario: A sudo request

- **WHEN** the gateway sends a `sudo` request naming a command
- **THEN** the `ask` event holds a secret question showing the command
- **AND** no response is sent until the user answers or skips

#### Scenario: A secret request

- **WHEN** the gateway sends a `secret` request with `env_var` and `prompt`
- **THEN** the question shows the prompt and names the variable the value is stored in

#### Scenario: The send fails

- **WHEN** writing the answer fails
- **THEN** an error is returned and the ask stays pending

### Requirement: Ask events are keyed by the TUI session

An `ask` event SHALL carry the session key the TUI uses, not the gateway's live handle.

#### Scenario: A session opened from the browser

- **GIVEN** a session resumed from a stored id
- **WHEN** the gateway asks in its live session
- **THEN** the event carries the stored session key

### Requirement: Pending asks are restored

On resuming a session the backend SHALL adopt the requests in `open_requests`, and on reconnect
SHALL withdraw held asks the snapshot no longer lists. Listing a session's pending asks SHALL also
include approvals from `approval.pending`, answered with `approval.respond`, and SHALL NOT repeat
one already held.

#### Scenario: Restored after reconnect

- **GIVEN** a clarify request pending when the connection drops
- **WHEN** the backend reconnects and resumes the session
- **THEN** the session's pending asks include it and answering it responds with its request id

#### Scenario: Answered while disconnected

- **GIVEN** a held ask the resumed snapshot does not list
- **WHEN** the backend reconnects
- **THEN** it emits a `cancel` for it

#### Scenario: An approval known only to the queue

- **GIVEN** `approval.pending` lists an approval with no open request
- **WHEN** the user allows it once
- **THEN** the backend calls `approval.respond` with its `request_id` and `once`
- **AND** a `resolved` count of zero is reported as no longer pending

### Requirement: Session owner prompts are answered

The backend SHALL surface `approval.request` and `clarify.request` events and resumed `prompts` as
asks, SHALL answer them with `approval.respond` or `clarify.respond` naming `prompt_id` and
`execution_generation`, and SHALL withdraw them on `*.settled`. A prompt also received as a server
request SHALL be one ask.

#### Scenario: A clarify prompt

- **WHEN** a `clarify.request` event arrives and the user answers
- **THEN** the backend calls `clarify.respond` with the answer, a multi-selection being a JSON array
  in a string

#### Scenario: Restored on a new socket

- **GIVEN** a relayed server request held when the connection drops
- **WHEN** the resumed snapshot lists it in `prompts`
- **THEN** it is answered by RPC, not by a response frame

#### Scenario: Already resolved

- **WHEN** the respond call reports `already_resolved`
- **THEN** the answer is reported as no longer pending
