## Why

After `CreateAgent` or `DeleteAgent` returns successfully on an OpenClaw connection, the
gateway's agent index may not yet reflect the change, so an immediate `ListAgents` call can
return stale data. The user sees the old list and the agent they just created (or deleted)
doesn't appear until the app is restarted.

The create and delete success handlers already invalidate the cache by calling `loadAgents()`
immediately after the RPC returns. The issue is a server-side race: the gateway acknowledges
the operation before the agent index is rebuilt.

## What Changes

- After a successful create or delete, the picker SHALL enter a **syncing state** instead of
  immediately transitioning to the list. During syncing the create/delete form remains visible
  with a "Syncing `<name>` with gateway..." status line.
- The syncing state SHALL retry `ListAgents` up to 10 times with progressive 100ms–1000ms
  backoff until the gateway's index reflects the operation:
  - For a create: the new agent appears in the list.
  - For a delete: the deleted agent disappears from the list.
- If all retries are exhausted, the picker SHALL surface an inline warning on the list view:
  `"<name>" may take a moment to appear — returning to the picker will refresh the list`.
- On the first successful retry the list SHALL load and the new agent SHALL be auto-selected
  (preserving existing behaviour).

## Capabilities

### Modified Capabilities

- `agents`: "Requirement: Creating an agent" — the success path no longer immediately calls
  `loadAgents()`; it enters a syncing state with retried `ListAgents` and a spinner.
- `agents`: "Requirement: Deleting an agent" — the success path no longer immediately calls
  `loadAgents()`; it enters a syncing state with retried `ListAgents` and a spinner.

### New Capabilities

None.

## Impact

- `internal/tui/select.go` — new `syncing`, `syncName`, `syncOp` fields; new `waitForSync()`
  method; modified `agentCreatedMsg`, `agentDeletedMsg`, and `agentsLoadedMsg` handlers;
  updated `viewCreateForm()` and `viewConfirmDelete()` to render the sync spinner.
- `internal/tui/select_test.go` — updated `TestSelectModel_AgentCreatedSuccess` and
  `TestSelectModel_AgentDeletedSuccessReloads` for the sync-based flow.
- `openspec/specs/agents/spec.md` — updated create and delete success scenarios.
- No backend, protocol, or persisted-state changes.
