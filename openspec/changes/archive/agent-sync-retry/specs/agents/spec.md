## DELTA: agents spec

### Requirement: Creating an agent

Pressing `n` in the picker SHALL switch to a creation form (`subStateCreate`). The form's shape
SHALL be driven by the active backend's `Capabilities.AgentWorkspace` flag (see
`backend.Capabilities`).

**OpenClaw** (workspace-aware):

- **Name** — must start with a lowercase letter and contain only alphanumeric characters and
  hyphens. Validated on submit.
- **Workspace** — a filesystem path that is auto-suggested but editable.

On submit, `Backend.CreateAgent` SHALL be called with both fields. The gateway creates the agent
and seeds an `IDENTITY.md` file in the workspace.

**OpenAI-compatible** (local-agent backends):

- **Name** — same validation rules as above.
- The workspace field SHALL be hidden. On submit, the backend seeds `IDENTITY.md` and `SOUL.md`
  with defaults under `~/.lucinate/agents/<connection>/<agent>/`. Users edit those files on disk to
  customise the agent's identity and behaviour — see the `connections` spec (OpenAI agent storage).

On success the picker SHALL enter a syncing state instead of immediately reloading. During
syncing the create form SHALL remain visible with a "Syncing `<name>` with gateway..." status
line, and `ListAgents` SHALL be retried up to 10 times with progressive 100ms–1000ms backoff
until the new agent appears in the list. On the first successful retry the list SHALL load and
the new agent SHALL be auto-selected. If all retries are exhausted, an inline warning SHALL be
shown on the list view.

On failure the form SHALL stay open and the error SHALL be shown so the user can correct and
retry.

#### Scenario: OpenClaw create with workspace

- **GIVEN** an OpenClaw connection and the create form (`subStateCreate`)
- **WHEN** the user submits a valid name (starts with a lowercase letter, alphanumeric and hyphens only) and an auto-suggested but editable workspace path
- **THEN** `Backend.CreateAgent` is called with both fields and the gateway seeds an `IDENTITY.md` file in the workspace

#### Scenario: OpenAI-compatible create hides workspace

- **GIVEN** an OpenAI-compatible connection where `Capabilities.AgentWorkspace` is not set
- **WHEN** the create form is shown and a valid name submitted
- **THEN** the workspace field is hidden and the backend seeds `IDENTITY.md` and `SOUL.md` with defaults under `~/.lucinate/agents/<connection>/<agent>/`

#### Scenario: Create succeeds

- **WHEN** agent creation succeeds
- **THEN** the picker enters a syncing state with a "Syncing `<name>` with gateway..." spinner, retrying `ListAgents` until the agent appears, then the list loads and the new agent is auto-selected

#### Scenario: Create sync retries exhausted

- **WHEN** agent creation succeeds but `ListAgents` does not return the new agent within 10 retries
- **THEN** an inline warning `"<name>" may take a moment to appear — returning to the picker will refresh the list` is shown on the list view

#### Scenario: Create fails

- **WHEN** agent creation fails
- **THEN** the form stays open and the error is shown so the user can correct and retry

### Requirement: Deleting an agent

Pressing `d` on a highlighted agent SHALL enter `subStateConfirmDelete`. The substate SHALL be
gated by the same `Capabilities.AgentManagement` flag as create — Hermes connections never expose
it because profiles are server-managed. The view SHALL be deliberately loud: a red header with
the agent's name, a bullet list of what's about to be removed (metadata, transcript, and on
OpenClaw bindings), the local backup path, a `Delete files | Keep files` toggle, and a textinput
labelled with the agent's display name.

The following behaviours SHALL hold:

- **Type-to-confirm.** `confirm-delete` SHALL only be emitted from `Actions()` when the typed name
  matches the agent's display name (case-insensitive, whitespace-trimmed) and no request is in
  flight. That presence-toggle is the disable mechanism for native-platform embedders — the
  `Action` struct has no `Enabled` flag.
- **Keep files toggle.** `tab` SHALL flip `m.keepFiles`, which becomes `!DeleteFiles` on the
  `backend.DeleteAgentParams` sent to the backend. It SHALL default to **keep files**
  (`keepFiles=true` → `DeleteFiles=false`), so a mistaken confirmation preserves the agent's file
  content — the user has to toggle off to destroy it. The view's description line SHALL switch with
  the toggle so the user can read what the current mode will do before pressing enter.
- **Pending state is snapshotted** (`pendingDeleteID`, `pendingDeleteName`) at substate entry from
  the passed `agentItem`, never re-read from `list.SelectedItem()` afterwards. A list re-render
  mid-flight cannot resolve the destructive cmd to the wrong agent.
- **Esc** SHALL trigger `cancel-delete` and clear all pending state. **Enter** without a matching
  name SHALL be a no-op.
- **Plain `d` is not bound** inside the substate because it's a printable character the user might
  type as part of the agent name.

On success the picker SHALL enter a syncing state instead of immediately reloading. During
syncing the confirm-delete form SHALL remain visible with a "Syncing `<name>` with gateway..."
status line, and `ListAgents` SHALL be retried up to 10 times with progressive 100ms–1000ms
backoff until the deleted agent disappears from the list. On the first successful retry the list
SHALL load. If all retries are exhausted, an inline warning SHALL be shown on the list view.

On error `pendingDeleteName` SHALL be preserved so the user can retry without retyping;
`deleteErr` SHALL surface inline. Keystrokes SHALL be ignored while `m.deleting` is true — the
network call has already left.

The destructive vs preserve interpretation is per-backend:

- **OpenClaw** — `Backend.DeleteAgent` forwards to `Client.DeleteAgent(ctx, agentID, deleteFiles)`,
  which sends `protocol.AgentsDeleteParams{AgentID, DeleteFiles: &flag}` to the gateway. The
  pointer is always set explicitly — the gateway's implicit "preserve files" default never applies.
- **OpenAI-compatible** — when `DeleteFiles=true` the agent directory is wiped via
  `AgentStore.Delete` (`os.RemoveAll`); when false it's moved to `<root>/.archive/<id>-<unixts>/`
  via `AgentStore.Archive` so IDENTITY.md, SOUL.md, and history.jsonl are recoverable on disk. See
  the `backend-openai` spec (agent storage).
- **Hermes** — `DeleteAgent` returns a clear error pointing at `hermes profile delete`. The UI gate
  (AgentManagement=false) means the user shouldn't reach it; the reject is defensive.

#### Scenario: Confirm-delete gated on typed name

- **GIVEN** the `subStateConfirmDelete` view is showing
- **WHEN** the typed name matches the agent's display name (case-insensitive, whitespace-trimmed) and no request is in flight
- **THEN** `confirm-delete` is emitted from `Actions()`; otherwise the action is absent (the presence-toggle disable mechanism, since `Action` has no `Enabled` flag)

#### Scenario: Keep-files default preserves content

- **GIVEN** the confirm-delete view with its default toggle
- **WHEN** the user confirms without toggling
- **THEN** `keepFiles=true` → `DeleteFiles=false` so the agent's file content is preserved, and the user must press `tab` to toggle off to destroy it, with the description line switching to match

#### Scenario: Pending agent snapshotted against re-render

- **GIVEN** delete confirmation was entered from a passed `agentItem`
- **WHEN** the list re-renders mid-flight
- **THEN** `pendingDeleteID` and `pendingDeleteName` remain the snapshotted values, never re-read from `list.SelectedItem()`, so the destructive cmd cannot resolve to the wrong agent

#### Scenario: Cancel and no-op enter

- **WHEN** the user presses Esc
- **THEN** `cancel-delete` fires and all pending state is cleared
- **AND** pressing Enter without a matching name is a no-op, and plain `d` is not bound inside the substate

#### Scenario: Delete succeeds

- **WHEN** `agentDeletedMsg` reports success
- **THEN** the picker enters a syncing state with a "Syncing `<name>` with gateway..." spinner, retrying `ListAgents` until the deleted agent disappears, then the list loads

#### Scenario: Delete sync retries exhausted

- **WHEN** `agentDeletedMsg` reports success but `ListAgents` still returns the deleted agent within 10 retries
- **THEN** an inline warning `"<name>" may take a moment to appear — returning to the picker will refresh the list` is shown on the list view

#### Scenario: Delete fails

- **WHEN** `agentDeletedMsg` reports an error
- **THEN** `pendingDeleteName` is preserved for retry without retyping and `deleteErr` surfaces inline, with keystrokes ignored while `m.deleting` is true

#### Scenario: OpenClaw delete sets the files pointer explicitly

- **GIVEN** an OpenClaw connection
- **WHEN** an agent is deleted
- **THEN** `Backend.DeleteAgent` forwards to `Client.DeleteAgent(ctx, agentID, deleteFiles)` sending `protocol.AgentsDeleteParams{AgentID, DeleteFiles: &flag}`, with the pointer always set so the gateway's implicit preserve-files default never applies

#### Scenario: OpenAI-compatible archive vs wipe

- **GIVEN** an OpenAI-compatible connection
- **WHEN** an agent is deleted with `DeleteFiles=true`
- **THEN** the agent directory is wiped via `AgentStore.Delete` (`os.RemoveAll`)
- **AND** when `DeleteFiles=false` it is moved to `<root>/.archive/<id>-<unixts>/` via `AgentStore.Archive` so IDENTITY.md, SOUL.md, and history.jsonl are recoverable on disk

#### Scenario: Hermes delete is defensively rejected

- **GIVEN** a Hermes connection where the UI gate `AgentManagement=false` should keep the user away
- **WHEN** `DeleteAgent` is nonetheless reached
- **THEN** it returns a clear error pointing at `hermes profile delete`
