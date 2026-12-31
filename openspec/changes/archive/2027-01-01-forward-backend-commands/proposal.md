# Proposal

## Why

Lucinate handles every input starting with `/` itself. Anything that is neither a built-in nor a
local skill name ends in `unknown command: /… (try /help)`, so commands the backend provides
never reach it. OpenClaw and Hermes both run slash commands of their own, including commands
registered by plugins, and both publish a list of them. A plugin command such as a permission
switch works in other clients but not here.

## What Changes

- A slash command the backend advertises is forwarded to it, with its arguments exactly as typed,
  and its reply is shown in the transcript.
- Built-in commands and local skills keep their current precedence.
- Backend commands take part in `/help` and Tab completion.
- A command nobody provides still reports `unknown command`, so a typo is not sent to the model.
- A forwarded command that starts no agent run settles as soon as its reply arrives, whether the
  reply is a `final` chat event with no preceding delta, an RPC result, or a side result.
- A forwarded command typed while a turn is running is queued and run when the turn ends.
- Backends without commands of their own (OpenAI-compatible) are unchanged.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `commands`: slash input that names a backend command is forwarded instead of rejected; the
  catalogue appears in `/help` and completion; reply and settlement behaviour is defined.
- `skills`: the unknown-slash error applies only when no backend command answers either.
- `chat-launch`: a queued backend command is run as a command; the auto-submitted message is
  still sent literally.
- `backend-openclaw`: the adapter lists commands with `commands.list` and runs them with
  `chat.send`, without the skill catalogue preamble.
- `backend-hermes`: the adapter lists commands with `commands.catalog` and runs them with
  `slash.exec`, following the directive the gateway answers with.

## Impact

- `internal/backend` — new optional `CommandBackend` interface.
- `internal/backend/openclaw`, `internal/client` — `commands.list` and command send.
- `internal/backend/hermes` — catalogue, execution and refusal detail.
- `internal/tui` — dispatch, completion, help, reply settlement, side results.
- No dependency, gateway SDK or configuration changes. No breaking changes.
