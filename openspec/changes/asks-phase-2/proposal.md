# Proposal

## Why

When a Hermes turn blocks on a question to the client — an approval, a clarification, a sudo
password or a secret — lucinate answered it on the user's behalf and moved on. A profile
configured for manual approvals could not be used from lucinate at all: every command was denied
before the user saw it, and every clarifying question was answered with the empty string, so the
agent guessed. The notice told the user to configure the profile for autonomous approval, which is
exactly the safety setting they had turned on deliberately.

## What Changes

- **The client takes asks.** The backend advertises `client.capabilities {server_requests:
  true}`; the gateway then sends approvals and clarifications as JSON-RPC requests to the client
  rather than withdrawing them.
- **The ask reaches the TUI.** Each `approval` or `clarify` request becomes an agent event
  (`stream: "ask"`) carrying an opaque token, the kind, the question, the offered choices and, for
  an approval, the command and working directory. A panel above the composer shows it.
- **The user answers with a key.** Approval: `y` allows once, `s` allows for the session and `a`
  allows always (each only when offered), `n`/`esc` denies. Clarify: `1`–`9` for the numbered
  choices, or free text and `enter`; `esc` skips. The panel owns its keys only while the composer
  is empty, so a typed draft is never eaten.
- **The answer goes back through a new optional capability** (`backend.AskBackend`), so other
  backends are unaffected.
- **No hang.** An ask nobody answers is denied or skipped after `askTimeout` (10 minutes) with a
  notice; a late answer is dropped.
- **sudo and secret stay declined**, now with a transcript notice saying why.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `backend-hermes`: approval and clarify requests are answered by the user; sudo and secret are
  declined with a notice; the blanket auto-decline requirement is removed.
- `chat-ux`: a pending ask is shown above the composer and answered with one key.

## Impact

- `internal/backend/hermes/rpc` reads inbound requests and answers them.
- `internal/backend/hermes` advertises the capability, tracks pending asks and their timeouts.
- `internal/backend` gains `AskBackend` and `AskResponse`.
- `internal/tui` routes `ask` events, renders the panel and answers it.
- Out of scope: masked input for sudo and secret, a client-side "always allow" policy (the
  gateway owns it), and the exec flow for commands the user types with `!`.
