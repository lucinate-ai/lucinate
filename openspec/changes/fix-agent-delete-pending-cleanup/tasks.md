## 1. Classify pending-cleanup delete errors

- [ ] 1.1 Add `backend.ErrAgentDeletionCleanupPending` and document its meaning on the backend
  delete contract.
- [ ] 1.2 Wrap only the two known OpenClaw pending-cleanup wordings in the OpenClaw adapter,
  preserving the original error chain and passing other errors through unchanged.
- [ ] 1.3 Add adapter tests for both wordings, unrelated errors, and error-chain preservation.

## 2. Add the pending-cleanup state and finish action

- [ ] 2.1 Add `deleteCleanupPending` and `deleteCleanupRetried` to `selectModel`, resetting them
  with the existing delete-form lifecycle.
- [ ] 2.2 Handle the sentinel in `agentDeletedMsg` without treating it as an ordinary delete
  failure; preserve pending state for a different finish-cleanup error.
- [ ] 2.3 Add `finish-cleanup` to `Actions()` and `TriggerAction()`, reusing the original agent ID
  and files choice and respecting the in-flight and syncing guards.
- [ ] 2.4 Route Enter/Esc in the pending view, disable the ordinary confirmation and files toggle,
  and clear the new state on cancellation and sync completion.

## 3. Render the pending-cleanup outcome

- [ ] 3.1 Replace the confirmation body while pending with the outcome-first text from `design.md`.
- [ ] 3.2 Distinguish first and repeated pending responses, in-flight retry, and successful sync.
- [ ] 3.3 Keep a different retry error inline without showing the raw classified gateway refusal or
  adding restart advice.

## 4. Add regression coverage

- [ ] 4.1 Test first and repeated pending responses and the exact finish-cleanup request parameters.
- [ ] 4.2 Test action availability, key routing, cancellation, success, and a different retry error.
- [ ] 4.3 Test the rendered outcome text and that the raw classified gateway error is absent.

## 5. Update developer documentation

- [ ] 5.1 Update `docs/agents.md` with the pending-cleanup outcome, retry semantics, and limits.

## 6. Verify

- [ ] 6.1 Run `make fmt` and `make test`.
- [ ] 6.2 Run `openspec validate fix-agent-delete-pending-cleanup --strict`.
- [ ] 6.3 Run `concord check` and `concord overlap` and resolve any findings.
