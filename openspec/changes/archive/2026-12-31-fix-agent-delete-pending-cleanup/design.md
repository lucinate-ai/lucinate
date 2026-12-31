## Design

### Classify at the OpenClaw backend boundary

The pinned gateway SDK flattens RPC errors into text, so the OpenClaw adapter SHALL recognise only
responses that contain both:

- `deletion cleanup is still pending`; and
- either `removed from configuration` or `no longer configured`.

The adapter SHALL wrap those errors with `backend.ErrAgentDeletionCleanupPending` while retaining
the original error in the wrap chain. Every other error SHALL pass through unchanged. Other
backends SHALL NOT emit this sentinel.

### Pending state and actions

`selectModel` SHALL gain two fields:

- `deleteCleanupPending` records that the gateway accepted the agent removal but has not finished
  cleaning up its stored conversations.
- `deleteCleanupRetried` records whether a classified response has repeated after finish-cleanup,
  allowing the view to say "still" only for that repeated refusal.

The existing `deleteErr` SHALL remain the inline error for ordinary failures and for a different
error returned by finish-cleanup. A classified pending response SHALL clear `deleteErr` so its raw
gateway text and filesystem paths are not rendered as the primary error.

The state flow is:

`confirmed delete → pending cleanup → finish-cleanup → syncing/list on success, or pending cleanup again`

While pending:

- Enter SHALL dispatch `finish-cleanup`; Esc SHALL dispatch `cancel-delete` as Close.
- `finish-cleanup` SHALL call the existing `deleteAgent` command with the snapshotted agent ID and
  the unchanged files choice. It SHALL NOT require the hidden name input to be edited again.
- The name input, files toggle, and ordinary `confirm-delete` action SHALL be unavailable.
- Keystrokes other than Enter and Esc SHALL be ignored. All actions and keystrokes SHALL be
  ignored while `m.deleting` or the post-success `m.syncing` refresh is true.
- Cancelling or completing the existing sync flow SHALL clear both new fields with the other
  delete-form state.

### Outcome-first rendering

The pending view SHALL replace the delete-confirmation body rather than showing "Delete `<name>`?"
again. Its initial text SHALL be:

```
"<name>" was deleted
The gateway could not finish removing its stored conversations.
Cleanup is pending.
enter: finish cleanup  ·  esc: close
```

After a repeated classified response, the second line SHALL become:

```
The gateway still has not finished removing its stored conversations.
```

and the status SHALL remain `Cleanup is still pending.` While the retry is in flight the view
SHALL show `Finishing cleanup...`; after success it SHALL show that cleanup finished and the agent
list is refreshing until the existing sync completes.

A different finish-cleanup error SHALL appear below the pending outcome. The view SHALL NOT
revert to the initial confirmation and SHALL NOT include automatic retry or restart advice.

### Verification

- Adapter unit tests SHALL cover both known wordings, unrelated errors, and preservation of the
  original error chain.
- Model tests SHALL cover first and repeated pending responses, the finish-cleanup request
  parameters, hidden/disabled actions, success, cancellation, and a different retry error.
- View tests SHALL assert the exact outcome text and that the raw pending gateway error is not
  rendered.
- Run `make fmt`, `make test`, strict OpenSpec validation, and concord checks.
