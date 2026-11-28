# One-Shot Mode Specification

## Purpose

`lucinate send` is a non-TUI entry point that dispatches a single chat turn through a stored connection / agent / session and (by default) prints the assistant's first complete reply to stdout. It is the scripting surface alongside the interactive TUI, and it deliberately reuses the TUI's connection store, backend factory, and event channel so retry / auth / capability behaviour stays consistent across both modes. This spec covers the `app.Send` lifecycle, the default-session rule, detach semantics, the `ask` alias, the embedder seam, reply-text extraction, and the deliberate non-goals. The user-facing CLI shape is documented in the README's one-shot-mode section.

## Requirements

### Requirement: Send lifecycle pipeline

`app.Send` (`app/send.go`) SHALL run an eight-step pipeline: resolve the connection, build the backend, connect, mark the connection as last-used, resolve the agent, default the session key, create or resume the session, then subscribe before send and dispatch. A missing connection SHALL be a clean error — the resolver MUST NOT fall through to the TUI-only entry-view decision tree (`config.ResolveEntryConnection`). A connect failure SHALL tear the backend back down before returning.

#### Scenario: Missing connection is a clean error
- **GIVEN** connections loaded via `LoadConnections()` from `internal/config`
- **WHEN** `--connection` names a connection that `resolveSendConnection` matches against neither an ID (tried first) nor a case-insensitive `Name`
- **THEN** `resolveSendConnection` returns a clean error
- **AND** it does NOT fall through to the entry-view decision tree `config.ResolveEntryConnection`, which is TUI-only

#### Scenario: Backend built by the shared factory
- **WHEN** `app.Send` builds the backend
- **THEN** `DefaultBackendFactory` (`app/factory.go`) dispatches by `Connection.Type` — the same factory the TUI uses, with the same auth wiring (per-connection secrets store, env-var fallback for OpenAI, etc.)

#### Scenario: Connection marked last-used
- **WHEN** `backend.Backend.Connect` succeeds
- **THEN** `Connections.MarkUsed` + `config.SaveConnections` record the connection, mirroring the TUI's "last used = default" pattern so the next launch (TUI or `send`) picks the same connection by default

#### Scenario: Agent resolved by ID then name
- **WHEN** agents are listed via `ListAgents`
- **THEN** `resolveSendAgent` matches first by ID and then by case-insensitive `Name`

#### Scenario: Session key defaulted unless explicit
- **WHEN** the session key is chosen
- **THEN** `defaultSessionKey` mirrors the TUI's pick in `internal/tui/select.go` — `AgentsListResult.MainKey` when the chosen agent is the default agent (`agent.ID == list.DefaultID`), otherwise the literal string `"main"`
- **AND** an explicit `--session` flag short-circuits this

#### Scenario: Canonical session key from CreateSession
- **WHEN** `CreateSession` round-trips through the backend
- **THEN** the canonical key it returns is what `ChatSend` uses
- **AND** OpenClaw asks the gateway; OpenAI-compat returns `agentID` (agent ≡ session); Hermes returns the synthetic agent ID

#### Scenario: Full happy-path turn
- **GIVEN** a valid connection, agent, and message
- **WHEN** `app.Send` runs
- **THEN** it resolves the connection, builds the backend via `DefaultBackendFactory`, connects, marks the connection last-used via `Connections.MarkUsed` + `config.SaveConnections`, resolves the agent, defaults the session key, creates or resumes the session, and dispatches `ChatSend`
- **AND** the `replyCollector` goroutine begins draining `backend.Events()` before `ChatSend` is called so the final event cannot race past the consumer

#### Scenario: Connect failure tears down the backend
- **WHEN** `backend.Backend.Connect` fails
- **THEN** the backend is torn back down before returning
- **AND** the auth error surfaces as a normal error with a non-zero process exit, with no auth-recovery modal

#### Scenario: Run-ID filtering of concurrent turns
- **GIVEN** the `replyCollector` is draining events before dispatch
- **WHEN** `ChatSend` returns its RPC ack containing the run ID
- **THEN** the collector is told the run ID after the ack lands
- **AND** events from concurrent turns on the same session are filtered out

### Requirement: No supervision for one-shot turns

`Send` SHALL NOT run `Backend.Supervise`. A one-shot turn is short-lived enough that auto-reconnect is dead weight; a dropped socket SHALL surface as a clean failure ("backend event channel closed before reply") rather than triggering exponential backoff. The TUI's `app.Program` keeps Supervise — the lifetimes are different.

#### Scenario: Dropped socket surfaces as a clean failure
- **GIVEN** a one-shot turn is in flight
- **WHEN** the backend socket drops
- **THEN** `Send` returns the clean failure "backend event channel closed before reply"
- **AND** no exponential backoff or auto-reconnect is triggered

### Requirement: Default session selection

The default-key rule SHALL be shared with the TUI agent picker so `send` and "select agent → open" land on the same session. With `--session` unset, `app.Send` SHALL prefer the external-messaging conversation (`backend.PickMessagingSessionKey`), and only when there is none SHALL it fall back to the shared default. `CreateSession` SHALL resume an existing key; otherwise the gateway SHALL provision one. Stateless backends (OpenAI, Hermes) SHALL ignore the key shape and route by `agentID`.

#### Scenario: Send and the TUI picker land on the same session
- **GIVEN** the same connection and agent
- **WHEN** `lucinate send` runs with `--session` unset, or the user selects the agent and opens it in the TUI
- **THEN** both land on the same gateway-side session

#### Scenario: Messaging conversation preferred when present
- **GIVEN** the chosen agent has an external-messaging direct conversation and `--session` is unset
- **WHEN** the session key is defaulted
- **THEN** the messaging conversation's key is passed to `CreateSession` (see the `sessions` spec, `Messaging-conversation default session`)

#### Scenario: Shared default when no messaging conversation exists
- **GIVEN** `--session` is unset and the agent has no messaging conversation
- **WHEN** the session key is defaulted
- **THEN** the key passed to `CreateSession` follows this table:

| Agent | `--session` unset, no messaging conversation → key passed to `CreateSession` |
|-------|---------------------------------------------------|
| Default agent (`agent.ID == list.DefaultID`) | `list.MainKey` |
| Any other agent                              | `"main"` (literal)                                |

#### Scenario: Default agent uses the main-session key
- **GIVEN** the chosen agent is the default agent (`agent.ID == list.DefaultID`), has no messaging conversation, and `--session` is unset
- **WHEN** the session key is defaulted
- **THEN** `list.MainKey` is passed to `CreateSession`

#### Scenario: Non-default agent falls back to literal "main"
- **GIVEN** the chosen agent is not the default agent, has no messaging conversation, and `--session` is unset
- **WHEN** the session key is defaulted
- **THEN** the literal string `"main"` is passed to `CreateSession`, matching what the TUI passes when the user opens a non-default agent with no messaging conversation

#### Scenario: Repeated sends land in the same conversation
- **GIVEN** `--session` is not supplied
- **WHEN** `lucinate send --connection X --agent Y "hello"` is run repeatedly
- **THEN** `CreateSession` resumes the existing key if present or the gateway provisions one, so the turns repeat into the same conversation forever unless `--session` is supplied

#### Scenario: Stateless backends route by agent
- **GIVEN** an OpenAI or Hermes backend that keeps no server-side session state (a stateless backend)
- **WHEN** a session key is passed
- **THEN** the backend ignores the key shape and routes by `agentID`
- **AND** it exposes no messaging conversation, so the fallback always applies

### Requirement: Detach mode

`Send` in detach mode (`--detach`) SHALL skip the final wait for the reply: after `ChatSend` returns, `Send` SHALL return nil regardless of subsequent events. `--detach` returns as soon as `ChatSend` resolves its RPC ack. Detach guarantees that validation errors surface synchronously and that the gateway has accepted the turn and assigned a run ID. It does **not** guarantee that the assistant will reply, nor that a reply, if it arrives, ever reaches stdout.

#### Scenario: Detach returns on the ack
- **GIVEN** `--detach` is set
- **WHEN** `ChatSend` resolves its RPC ack
- **THEN** `Send` returns nil immediately, skipping the reply wait, regardless of subsequent events

#### Scenario: Validation errors surface synchronously in detach
- **GIVEN** `--detach` is set
- **WHEN** there is a missing flag, no such agent, no such connection, or a wire-level rejection (auth, idempotency conflict, malformed input)
- **THEN** the error surfaces synchronously

#### Scenario: Turn accepted before detach returns
- **GIVEN** `--detach` is set
- **WHEN** `Send` returns nil
- **THEN** the gateway has accepted the turn and assigned a run ID
- **AND** there is no guarantee that the assistant will reply

#### Scenario: Detach does not guarantee a reply reaches stdout
- **GIVEN** `--detach` is set and the gateway has accepted the turn with a run ID
- **WHEN** the assistant later replies
- **THEN** the reply is not written to stdout — the run continues server-side and streaming events are consumed nowhere
- **AND** the reply is rendered the next time the user opens the TUI on that session, just as if a previous TUI window had been closed mid-turn

> **Detail:** Detach is intended for cron-style automation ("nudge the agent at 09:00 to draft the morning digest, render the result on my next browse") and for fire-and-forget shell-pipeline steps that don't care about the response text.

### Requirement: The `ask` alias

`lucinate ask` (`internal/cli/ask.go`) SHALL be a thin wrapper over the same `app.Send` pipeline — there is no second code path. It differs from `send` only in where flag defaults come from. An omitted `-c`/`-a`/`-s`/`-d` SHALL fall back to the saved value; an explicit flag SHALL still override it. After parsing, `runAsk` SHALL guard on a blank connection or agent and return an `ask:`-prefixed error pointing at `/settings ▸ Ask command defaults`. Everything else SHALL be identical to `runSend`.

#### Scenario: Omitted flag falls back to saved default
- **GIVEN** a `config.AskDefaults` block in `config.json`, loaded by `runAsk` via `config.LoadPreferences().Ask`
- **WHEN** `-c`/`-a`/`-s`/`-d` is omitted from an `ask` invocation
- **THEN** the value falls back to the saved default, because `runAsk` seeds the `ask` flag set's defaults from it before `flag` parsing — this is the only difference from `send`

#### Scenario: Explicit flag overrides the saved default
- **GIVEN** a saved `AskDefaults` value for a flag
- **WHEN** the flag is passed explicitly
- **THEN** the explicit value overrides the saved default, because `flag` parsing runs after the defaults are set

#### Scenario: Blank connection or agent yields an ask-prefixed error
- **GIVEN** an `ask` invocation whose resolved connection or agent is blank
- **WHEN** `runAsk` guards after parsing
- **THEN** it returns an `ask:`-prefixed error pointing at `/settings ▸ Ask command defaults`, rather than `app.Send`'s `send:`-prefixed "required" error for what is, in `ask`'s world, a configuration gap

#### Scenario: Everything else matches runSend
- **WHEN** an `ask` turn is dispatched
- **THEN** message join, `--`/dash handling, and the `app.Send` dispatch are identical to `runSend`

> **Detail:** `config.AskDefaults` has one field per `send` flag (`Connection`, `Agent`, `Session`, `Detach`). The three files carry mutual `KEEP IN SYNC` comments (`internal/cli/send.go`, `internal/cli/ask.go`, `internal/config/preferences.go`): a new field added to `send` should gain an `AskDefaults` field and a row in the TUI sub-screen so `ask` stays a complete alias. The defaults are edited in the TUI under `/settings ▸ Ask command defaults` (`internal/tui/askconfigview.go`); see the `commands` spec for `/settings` dispatch.

### Requirement: Embedding `app.Send` from Go

`SendOptions` SHALL be the embedder's seam set. `ConnectionsStore`, when non-nil, SHALL suppress the implicit `SaveConnections` after `MarkUsed`. The function is single-shot — there is no streaming surface and no incremental callback. Embedders that need to observe deltas, tool events, or thinking blocks SHALL drive `app.Program` directly.

#### Scenario: Nil options resolve to defaults
- **GIVEN** `SendOptions` with `BackendFactory: nil` and `ConnectionsStore: nil`
- **WHEN** `app.Send` runs
- **THEN** `BackendFactory` resolves to `DefaultBackendFactory` and `ConnectionsStore` resolves to `LoadConnections()`

```go
err := app.Send(ctx, app.SendOptions{
    Connection:       "my-con",
    Agent:            "main",
    Session:          "",       // empty → main-session default
    Message:          "hello",
    Detach:           false,
    Out:              os.Stdout,
    BackendFactory:   nil,      // nil → DefaultBackendFactory
    ConnectionsStore: nil,      // nil → LoadConnections()
})
```

#### Scenario: Reply written to Out
- **GIVEN** `SendOptions.Out` is set and `Detach` is false
- **WHEN** the reply arrives
- **THEN** it is written to `Out`

#### Scenario: Non-nil ConnectionsStore suppresses the disk write
- **GIVEN** a non-nil `ConnectionsStore`
- **WHEN** the connection is marked used
- **THEN** the implicit `SaveConnections` after `MarkUsed` is suppressed so test runs don't leave a dirty `connections.json` on disk
- **AND** production callers leave it nil

#### Scenario: Fake backend for tests
- **GIVEN** a `BackendFactory` supplied by a test (see `app/send_test.go` for the pattern)
- **WHEN** `app.Send` builds the backend
- **THEN** the fake backend is used without going through `DefaultBackendFactory`'s auth / secrets wiring

#### Scenario: Streaming observers must drive the program
- **GIVEN** an embedder that needs to observe deltas, tool events, or thinking blocks
- **WHEN** it wants incremental output
- **THEN** it drives `app.Program` directly, because `app.Send` is single-shot with no streaming surface or incremental callback

### Requirement: Reply text extraction

The shared wire-format parser SHALL live at `internal/backend/chatevent.go` as the single seam for reply-text extraction. `backend.ExtractChatText(raw)` SHALL handle the two shapes a chat event's `Message` can take — a plain JSON string (delta) or a `{ content: [{type, text}, ...] }` object (final). `backend.ExtractChatThinking(raw)` SHALL return the concatenated `type:"thinking"` blocks from a final event.

#### Scenario: Extract handles delta and final shapes
- **WHEN** `backend.ExtractChatText(raw)` receives a plain JSON string (delta) or a `{ content: [{type, text}, ...] }` object (final)
- **THEN** it returns the visible body for both shapes
- **AND** it is used by the TUI's chat view (`internal/tui/events.go`) and by `app/send.go`'s `replyCollector`, so both paths agree on what the visible body is

#### Scenario: Send ignores thinking blocks
- **GIVEN** a final event containing `type:"thinking"` blocks
- **WHEN** `Send` extracts the reply
- **THEN** it ignores the thinking blocks, because the contract for `--connection X --agent Y "msg"` is "the assistant's reply on stdout", not the deliberation that led to it
- **AND** currently only the TUI consumes `backend.ExtractChatThinking(raw)`

> **Detail:** If a backend ever changes the wire shape, both consumers update together — the parser is the single seam.

### Requirement: One-shot non-goals

`Send` SHALL deliberately omit the following TUI-only behaviours:

- **Slash-command parsing.** A message body of `/help` SHALL be sent verbatim to the agent.
- **Skill catalog injection.** `Send` SHALL omit `Skills` from `ChatSendParams`.
- **Auth recovery modals.** `Send` SHALL let `token-mismatch` / `401` errors bubble.

#### Scenario: Slash command sent verbatim
- **WHEN** a message body of `/help` is sent through `Send`
- **THEN** it is delivered verbatim to the agent, with no command dispatch — the TUI's command dispatcher is intentionally not on this path

> **Detail:** Scripts that want a command's effect should call the corresponding RPC directly rather than typing it as chat input.

#### Scenario: Skills omitted from ChatSendParams
- **WHEN** `Send` builds `ChatSendParams`
- **THEN** it omits `Skills`, unlike the TUI, which sends them so the gateway can advertise local skills to the model

> **Detail:** Skills are a TUI-discovery concept (slash-command activation, mid-message expansion); revisit if scripted workflows ever want `lucinate send … "/review the diff"` to expand the same way.

#### Scenario: Auth errors bubble instead of opening a modal
- **WHEN** a `token-mismatch` or `401` auth error occurs during `Send`
- **THEN** it bubbles up as a normal error rather than opening an auth-recovery modal (the TUI routes these into modal flows)

> **Detail:** Scripts that need to bootstrap auth should run `lucinate` once interactively and let the TUI's auth flow seed the secrets store.

### Requirement: The reply wait is bounded

`send` and `ask` SHALL bound how long they wait for the assistant's reply, since a scripted caller
cannot recover from a process that never returns. The bound SHALL be set with `--timeout`,
default to ten minutes, and treat `0` as "wait forever". Exceeding it SHALL fail with an error
naming the bound and SHALL NOT write a partial reply to the output stream.

#### Scenario: A silent backend under the default bound

- **GIVEN** `lucinate send` with no `--timeout`
- **WHEN** the run is accepted and no reply event arrives within ten minutes
- **THEN** `Send` returns an error naming the timeout
- **AND** nothing is written to the output stream

#### Scenario: Unbounded when asked

- **GIVEN** `lucinate send --timeout 0`
- **WHEN** the run is accepted
- **THEN** no deadline is applied to the reply wait

### Requirement: Signals cancel the run

`SIGINT` and `SIGTERM` SHALL cancel the in-flight one-shot run through the backend's context
rather than killing the process mid-write.

#### Scenario: The user interrupts

- **GIVEN** `Send` is waiting for a reply
- **WHEN** the user sends `SIGINT`
- **THEN** the backend's run is cancelled
- **AND** `Send` returns the cancellation error rather than the process dying mid-write
