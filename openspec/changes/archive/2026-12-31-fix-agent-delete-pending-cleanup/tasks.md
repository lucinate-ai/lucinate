## 1. Classify pending-cleanup delete errors

- [x] 1.1 Add `backend.ErrAgentDeletionCleanupPending` and document its meaning on the backend
  delete contract.
- [x] 1.2 Wrap only the two known OpenClaw pending-cleanup wordings in the OpenClaw adapter,
  preserving the original error chain and passing other errors through unchanged.
- [x] 1.3 Add adapter tests for both wordings, unrelated errors, and error-chain preservation.

## 2. Add the pending-cleanup state and finish action

- [x] 2.1 Add `deleteCleanupPending` and `deleteCleanupRetried` to `selectModel`, resetting them
  with the existing delete-form lifecycle.
- [x] 2.2 Handle the sentinel in `agentDeletedMsg` without treating it as an ordinary delete
  failure; preserve pending state for a different finish-cleanup error.
- [x] 2.3 Add `finish-cleanup` to `Actions()` and `TriggerAction()`, reusing the original agent ID
  and files choice and respecting the in-flight and syncing guards.
- [x] 2.4 Route Enter/Esc in the pending view, disable the ordinary confirmation and files toggle,
  and clear the new state on cancellation and sync completion.

## 3. Render the pending-cleanup outcome

- [x] 3.1 Replace the confirmation body while pending with the outcome-first text from `design.md`.
- [x] 3.2 Distinguish first and repeated pending responses, in-flight retry, and successful sync.
- [x] 3.3 Keep a different retry error inline without showing the raw classified gateway refusal or
  adding restart advice.

## 4. Add regression coverage

- [x] 4.1 Test first and repeated pending responses and the exact finish-cleanup request parameters.
- [x] 4.2 Test action availability, key routing, cancellation, success, and a different retry error.
- [x] 4.3 Test the rendered outcome text and that the raw classified gateway error is absent.

## 5. Update developer documentation

- [x] 5.1 Update `docs/agents.md` and `docs/backend_openclaw.md` with the pending-cleanup outcome,
  retry semantics, and limits.

## 6. Verify

- [x] 6.1 Run `make fmt` and `make test`.
- [x] 6.2 Run `openspec validate fix-agent-delete-pending-cleanup --strict`.
- [x] 6.3 Run `concord check` and `concord overlap` and resolve any findings.
