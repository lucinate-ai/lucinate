## Design

### New state machine: syncing

`selectModel` gains three fields:

```
syncing  bool   // true while waiting for the gateway to index the change
syncName string // display name of the agent being synced
syncOp   string // "created" or "deleted"
```

These are orthogonal to `loading` (which remains the initial-load flag) and `creating` /
`deleting` (which gate the RPC-in-flight freeze). The lifecycle is:

1. `agentCreatedMsg` or `agentDeletedMsg` arrives with success → `syncing` set to true,
   `syncName`/`syncOp` filled, the form stays visible, and `waitForSync()` is dispatched.
2. `waitForSync()` runs in a tea.Cmd goroutine, retrying `ListAgents` up to 10 times with
   progressive backoff (100ms, 200ms, 300ms, …, 1000ms). It returns `agentsLoadedMsg` on the
   first match (or on exhaustion).
3. `agentsLoadedMsg` handler detects `m.syncing` → clears syncing fields, transitions
   `subState` to `subStateList`, and cleans up delete-form pending state. If `timedOut` is
   true, sets `m.err` with a warning message.

### Why progressive backoff instead of fixed interval

The first retry at 100ms catches the vast majority of cases — the gateway usually indexes
within a few milliseconds. Escalating to 1000ms by the 10th attempt gives a total wait of
~5.5 seconds before falling through to the warning. This is long enough to survive transient
gateway load spikes but short enough that the user isn't left staring at a spinner indefinitely.

### Why `timedOut` on the message instead of a separate status

Carrying the timeout as a field on `agentsLoadedMsg` keeps one code path: the handler always
clears syncing and builds the list. The only difference is whether it also sets `m.err`. A
separate message type would duplicate the list-building logic.

### View changes

- `viewCreateForm()`: when `m.syncing && m.syncOp == "created"`, the footer shows
  `statusStyle("Syncing '<name>' with gateway...")` instead of the normal help row.
- `viewConfirmDelete()`: when `m.syncing && m.syncOp == "deleted"`, the footer shows
  `statusStyle("Syncing '<name>' with gateway...")` instead of the normal confirm/delete row.

In both cases the form body (name input, workspace, etc.) remains visible so the user can
still read what they just created/deleted. The spinner replaces only the action row.

### Fallback: reload on re-entry

If the sync exhausts its retries, the user sees a warning banner on the list. Navigating
away and back to the picker implicitly refreshes the list because `AppModel.Update` already
reloads agents when re-entering `viewSelect` (the existing `resetFilter()` call ensures the
picker loads fresh data). No additional wiring is needed — the existing re-entry path is the
natural user recovery.
