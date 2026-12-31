# Proposal

## Why

OpenClaw sessions have a permission mode (`read-only`, `guarded`, `workspace`, `full`) that bounds
the session's filesystem access and decides who reviews exec escalations. lucinate can patch a
session's model and thinking level only, so the mode can be neither seen nor changed from the TUI.

## What Changes

- `/permissions` shows the current session's permission mode.
- `/permissions <mode>` changes it, with Tab completion for the modes. `default` removes the
  session override.
- Raising a session to `full` asks for a y/n confirmation first.
- A gateway refusal (missing scope, policy) is shown as returned.
- The chat header shows the mode next to the thinking level when the session carries an override.
- Connections without permission modes report that the command is not available.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `commands`: the catalogue gains `/permissions`, with requirements for showing, changing,
  confirming, refusal reporting and completion.
- `chat-ux`: the header bar shows the session permission mode.
- `backend-openclaw`: the session permission mode is read with `sessions.describe` and written with
  `sessions.patch`.

## Impact

- `internal/backend` — new optional `PermissionModeBackend` interface.
- `internal/backend/openclaw`, `internal/client` — two RPCs sent with `Send`, because the pinned
  SDK's `SessionsPatchParams` has no `permissionMode` field.
- `internal/tui` — the command, its completion and the header segment.
- No dependency or configuration changes, and nothing breaking.
