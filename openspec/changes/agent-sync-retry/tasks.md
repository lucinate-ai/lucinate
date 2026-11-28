## 1. Add syncing state to selectModel

- [ ] 1.1 Add `syncing bool`, `syncName string`, `syncOp string` fields to `selectModel`.
- [ ] 1.2 Add `time` import to `internal/tui/select.go`.

## 2. Implement waitForSync retry loop

- [ ] 2.1 Add `waitForSync(name, id string, created bool) tea.Cmd` — retries `ListAgents`
  up to 10 times with 100ms–1000ms progressive backoff. Returns `agentsLoadedMsg` on first
  match or exhaustion, setting `timedOut: true` on exhaustion.
- [ ] 2.2 Add `timedOut bool` field to `agentsLoadedMsg`.

## 3. Wire create and delete handlers

- [ ] 3.1 Modify `agentCreatedMsg` handler: on success, set `syncing`, `syncName`, `syncOp`
  and dispatch `waitForSync` instead of immediately calling `loadAgents()`.
- [ ] 3.2 Modify `agentDeletedMsg` handler: on success, set `syncing`, `syncName`, `syncOp`,
  clear `deleting`, and dispatch `waitForSync` instead of immediately calling `loadAgents()`.

## 4. Handle sync completion in agentsLoadedMsg

- [ ] 4.1 When `m.syncing` is true on entry: capture `syncName`, clear syncing fields,
  transition `subState` to `subStateList`, clean up delete-form pending state.
- [ ] 4.2 If `msg.timedOut`, set `m.err` with a descriptive warning using the captured
  `syncName`.

## 5. Update views for syncing spinner

- [ ] 5.1 In `viewCreateForm()`, add a `m.syncing && m.syncOp == "created"` branch to the
  footer that renders `statusStyle("Syncing '<name>' with gateway...")`.
- [ ] 5.2 In `viewConfirmDelete()`, add a `m.syncing && m.syncOp == "deleted"` branch to
  the footer that renders `statusStyle("Syncing '<name>' with gateway...")`.

## 6. Update tests

- [ ] 6.1 Update `TestSelectModel_AgentCreatedSuccess` to assert syncing state after create,
  then feed `agentsLoadedMsg` and assert transition to list with auto-select.
- [ ] 6.2 Update `TestSelectModel_AgentDeletedSuccessReloads` to assert syncing state after
  delete, then feed `agentsLoadedMsg` and assert transition to list with pending fields
  cleared.

## 7. Verify

- [ ] 7.1 Run `make fmt` and `make test`.
- [ ] 7.2 Run `openspec validate agent-sync-retry`.
