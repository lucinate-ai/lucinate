## Why

OpenClaw can remove an agent from its configuration and then fail to clean up that agent's
stored sessions. Its `agents.delete` response says that deletion cleanup is still pending.
Lucinate currently treats that response like any other delete failure: it prints the raw gateway
error and offers Enter to repeat the same RPC.

This hides the important outcome from the user. The agent has already been deleted; only the
gateway's stored-conversation cleanup is unfinished. Repeating the request can finish that
cleanup, but an identical response means the gateway still has not finished, not that the
original deletion needs to be confirmed again.

## What Changes

- The OpenClaw backend SHALL classify the known pending-cleanup delete refusals as
  `backend.ErrAgentDeletionCleanupPending`, while preserving the original error for callers.
- The picker SHALL report that the agent was deleted and that the gateway could not finish
  removing its stored conversations. It SHALL show a pending-cleanup status instead of presenting
  the raw gateway refusal as an ordinary delete error.
- The pending view SHALL offer an explicit `finish-cleanup` action on Enter and a Close action on
  Esc. It SHALL hide the name input and files toggle and reuse the original agent ID and files
  choice for the retry.
- If the same classified response returns, the picker SHALL say that the gateway still has not
  finished and keep the finish-cleanup action available. It SHALL NOT start automatic retries or
  claim that restarting lucinate will help.
- A different error during finish-cleanup SHALL be shown inline without reverting to the
  not-yet-deleted confirmation. A successful retry SHALL use the existing syncing and list-reload
  flow.

## Capabilities

### Modified Capabilities

- `agents`: "Requirement: Deleting an agent" — distinguishes pending gateway cleanup from an
  ordinary delete failure and adds an explicit finish-cleanup retry with outcome-first rendering.

### New Capabilities

None.

## Impact

- `internal/backend/backend.go` — adds the shared pending-cleanup sentinel error.
- `internal/backend/openclaw/openclaw.go` and its tests — classifies only the known gateway
  refusals and wraps the original error.
- `internal/tui/select.go` and `internal/tui/select_test.go` — adds the pending state,
  finish-cleanup action, outcome-first view, and regression tests.
- `openspec/changes/fix-agent-delete-pending-cleanup/` — contains this proposal and the modified
  agents-spec delta.
- `docs/agents.md` — records the pending-cleanup behaviour and its limits.
- No automatic retry loop, gateway restart instruction, new gateway RPC, or persisted-state
  change is included.
