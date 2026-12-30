## MODIFIED Requirements

### Requirement: Deleting an agent

Pressing `d` SHALL enter `subStateConfirmDelete`, gated by `Capabilities.AgentManagement`, with
a loud view. `confirm-delete` SHALL only be emitted once the typed name matches; `tab`
SHALL flip `m.keepFiles` (default keep files); Esc SHALL trigger `cancel-delete`.
`agentDeletedMsg` SHALL carry the result: success SHALL enter a syncing retry as for create; on
an ordinary error `pendingDeleteName` SHALL be preserved and `deleteErr` SHALL surface inline.
An OpenClaw error wrapped as `backend.ErrAgentDeletionCleanupPending` SHALL instead enter the
pending-cleanup state below. Keystrokes SHALL be ignored while `m.deleting` is true.

When cleanup is pending, the picker SHALL report that the agent was deleted and that the gateway
could not finish removing its stored conversations. It SHALL expose `finish-cleanup` on Enter and
`cancel-delete` as Close on Esc, hide the name input and files toggle, and reuse the original
agent ID and files choice for the retry. A repeated classified response SHALL say that the gateway
still has not finished and keep `finish-cleanup` available. A different error during
finish-cleanup SHALL remain inline without reverting to the not-yet-deleted confirmation. Success
SHALL use the existing syncing and list-reload flow. All actions and keystrokes SHALL be ignored
while finish-cleanup or its post-success sync is in flight. The picker SHALL NOT start automatic
retries or claim that restarting lucinate will finish cleanup.

#### Scenario: Confirm-delete view is deliberately loud

- **GIVEN** an agent is highlighted on a connection with `Capabilities.AgentManagement`
- **WHEN** the user presses `d`
- **THEN** `subStateConfirmDelete` shows a red header with the agent's name, a bullet list of
  what's about to be removed (metadata, transcript, and on OpenClaw bindings), the local backup
  path, a `Delete files | Keep files` toggle, and a textinput labelled with the agent's display
  name
- **AND** the substate is gated by the same `Capabilities.AgentManagement` flag as create, so
  Hermes connections never expose it because profiles are server-managed

#### Scenario: Confirm-delete gated on typed name

- **GIVEN** the `subStateConfirmDelete` view is showing
- **WHEN** the typed name matches the agent's display name (case-insensitive, whitespace-trimmed) and no request is in flight
- **THEN** `confirm-delete` is emitted from `Actions()`; otherwise the action is absent (the presence-toggle disable mechanism, since `Action` has no `Enabled` flag)
- **AND** `confirm-delete` SHALL only be emitted when the typed name matches and no request is in
  flight; that presence-toggle is the disable mechanism for native-platform embedders

#### Scenario: Keep-files default preserves content

- **GIVEN** the confirm-delete view with its default toggle
- **WHEN** the user confirms without toggling
- **THEN** `keepFiles=true` → `DeleteFiles=false` so the agent's file content is preserved, and the user must press `tab` to toggle off to destroy it, with the description line switching to match
- **AND** `tab` flips `m.keepFiles`, which becomes `!DeleteFiles` on the
  `backend.DeleteAgentParams` sent to the backend, and it SHALL default to **keep files** so a
  mistaken confirmation preserves the agent's file content
- **AND** the view's description line SHALL switch with the toggle so the user can read what the
  current mode will do before pressing enter

#### Scenario: Pending agent snapshotted against re-render

- **GIVEN** delete confirmation was entered from a passed `agentItem`
- **WHEN** the list re-renders mid-flight
- **THEN** `pendingDeleteID` and `pendingDeleteName` remain the snapshotted values, never re-read from `list.SelectedItem()`, so the destructive cmd cannot resolve to the wrong agent
- **AND** the pending state is snapshotted at substate entry from the passed `agentItem`

#### Scenario: Cancel and no-op enter

- **WHEN** the user presses Esc
- **THEN** `cancel-delete` fires and all pending state is cleared
- **AND** Enter without a matching name SHALL be a no-op; plain `d` is not bound because it's a
  printable character the user might type as part of the agent name

#### Scenario: Delete succeeds

- **WHEN** `agentDeletedMsg` reports success
- **THEN** the picker enters a syncing state with a "Syncing `<name>` with gateway..." spinner, retrying `ListAgents` until the deleted agent disappears, then the list loads
- **AND** it SHALL enter the syncing state instead of immediately reloading, with the
  confirm-delete form remaining visible and the "Syncing `<name>` with gateway..." status line
- **AND** `ListAgents` SHALL be retried up to 10 times with progressive 100ms–1000ms backoff until
  the deleted agent disappears, and the list SHALL load on the first successful retry

#### Scenario: Delete sync retries exhausted

- **WHEN** `agentDeletedMsg` reports success but `ListAgents` still returns the deleted agent within 10 retries
- **THEN** an inline warning `"<name>" may take a moment to appear — returning to the picker will refresh the list` is shown on the list view

#### Scenario: Delete fails

- **WHEN** `agentDeletedMsg` reports an error other than `backend.ErrAgentDeletionCleanupPending`
- **THEN** `pendingDeleteName` is preserved for retry without retyping and `deleteErr` surfaces inline
- **AND** keystrokes are ignored while `m.deleting` is true because the network call has already
  left

#### Scenario: OpenClaw delete reports pending cleanup

- **GIVEN** the gateway removed the agent from its configuration but could not finish cleaning up its stored sessions
- **WHEN** `DeleteAgent` returns a refusal containing `deletion cleanup is still pending` together with either `removed from configuration` or `no longer configured`
- **THEN** the OpenClaw backend wraps the error as `backend.ErrAgentDeletionCleanupPending`, preserving the original error chain
- **AND** the picker shows `"<name>" was deleted`, `The gateway could not finish removing its stored conversations.`, and `Cleanup is pending.` instead of rendering the raw refusal as an ordinary delete error

#### Scenario: Finish cleanup repeats the original request

- **GIVEN** the picker is in the pending-cleanup state
- **WHEN** the user presses Enter
- **THEN** `finish-cleanup` calls `DeleteAgent` with the original agent ID and unchanged files choice
- **AND** the name input, files toggle, and ordinary `confirm-delete` action are unavailable, while Esc remains available as Close

#### Scenario: Finish cleanup is still pending

- **GIVEN** the user has already requested finish-cleanup
- **WHEN** the same classified pending-cleanup response returns
- **THEN** the picker says `The gateway still has not finished removing its stored conversations.` and `Cleanup is still pending.`
- **AND** `finish-cleanup` remains available, with no automatic retry or lucinate restart instruction

#### Scenario: Finish cleanup succeeds

- **WHEN** the finish-cleanup `DeleteAgent` call succeeds
- **THEN** the picker enters the existing syncing retry and loads the list when the deleted agent is absent
- **AND** the pending-cleanup state is cleared with the other delete-form state

#### Scenario: Finish cleanup fails differently

- **GIVEN** the picker is in the pending-cleanup state
- **WHEN** finish-cleanup returns an error other than `backend.ErrAgentDeletionCleanupPending`
- **THEN** the pending-cleanup outcome remains visible and the new error is shown inline
- **AND** the picker does not revert to the not-yet-deleted confirmation

#### Scenario: OpenClaw delete sets the files pointer explicitly

- **GIVEN** an OpenClaw connection
- **WHEN** an agent is deleted
- **THEN** `Backend.DeleteAgent` forwards to `Client.DeleteAgent(ctx, agentID, deleteFiles)` sending `protocol.AgentsDeleteParams{AgentID, DeleteFiles: &flag}`, with the pointer always set so the gateway's implicit preserve-files default never applies
- **AND** the destructive vs preserve interpretation of `DeleteFiles` is per-backend

#### Scenario: OpenAI-compatible archive vs wipe

- **GIVEN** an OpenAI-compatible connection
- **WHEN** an agent is deleted with `DeleteFiles=true`
- **THEN** the agent directory is wiped via `AgentStore.Delete` (`os.RemoveAll`)
- **AND** when `DeleteFiles=false` it is moved to `<root>/.archive/<id>-<unixts>/` via `AgentStore.Archive` so IDENTITY.md, SOUL.md, and history.jsonl are recoverable on disk
- **AND** see the `backend-openai` spec (agent storage)

#### Scenario: Hermes delete is defensively rejected

- **GIVEN** a Hermes connection where the UI gate `AgentManagement=false` should keep the user away
- **WHEN** `DeleteAgent` is nonetheless reached
- **THEN** it returns a clear error pointing at `hermes profile delete`
- **AND** the user shouldn't reach it because of the UI gate; the reject is defensive
