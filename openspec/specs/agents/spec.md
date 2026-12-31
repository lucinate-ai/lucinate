# Agent Picker Specification

## Purpose

The agent picker (`selectModel` in `internal/tui/select.go`) is shown after a connection is
established — either directly on startup when the connection is unambiguous, or after the user
picks one from the connections picker (see the `connections` spec). It loads the list of
configured agents from the active backend and either presents a selection UI or auto-selects
when only one agent exists. This spec covers where agents come from, how the list is loaded,
filtered, and navigated, the managed-mode and OpenClaw action affordances, auto-selection
drivers, and the create, select, and delete flows.

## Requirements

### Requirement: Picker entry and managed-mode actions

The agent picker SHALL be shown after a connection is established. In managed mode it SHALL
surface a **Connections** action (key `c`) and a **Settings** action (key `s`) that emits
`showConfigMsg{}`. On OpenClaw connections it SHALL surface a **View crons** action (key `k`,
gated on `backend.CronBackend`) that emits `showCronsMsg{filterAgentID: ""}`, and `k` SHALL be
dropped from the list's up-navigation to make room.

#### Scenario: Picker shown once a connection is established

- **GIVEN** a connection has just been established
- **WHEN** it was unambiguous on startup, or the user picked it from the connections picker
- **THEN** the agent picker is shown
- **AND** see the `connections` spec for how the connection is chosen

#### Scenario: Connections action in managed mode

- **GIVEN** the picker is running in managed mode
- **WHEN** the user presses `c`
- **THEN** the connections picker is opened so the user can switch connection without first entering chat

#### Scenario: Settings action in managed mode

- **GIVEN** the picker is running in managed mode
- **WHEN** the user presses `s`
- **THEN** `showConfigMsg{}` is emitted to open the settings screen
- **AND** the `s` action is gated on the same managed-mode flag as `c`

#### Scenario: View crons action on an OpenClaw connection

- **GIVEN** an OpenClaw connection whose backend implements `backend.CronBackend`
- **WHEN** the user presses `k`
- **THEN** `showCronsMsg{filterAgentID: ""}` is emitted to open the cron browser across all agents
- **AND** `k` is dropped from the list's up-navigation while `↑` still scrolls up
- **AND** this is the one place to reach crons before entering a chat; see the `key-conventions`
  spec for the `k` trade-off

### Requirement: Agent source per backend

Agents SHALL come from the active backend (`backend.Backend.ListAgents`). For OpenClaw, that is
the gateway's agent list. For OpenAI-compatible connections, agents are local — see the
`connections` spec (OpenAI agent storage). For Hermes connections the list SHALL be one synthetic
entry (the connected profile is the agent — see the `backend-hermes` spec, one-profile-one-agent)
and the create-agent affordance SHALL be hidden via `Capabilities.AgentManagement`.

#### Scenario: OpenClaw agents come from the gateway

- **GIVEN** an OpenClaw connection
- **WHEN** the picker lists agents
- **THEN** the agents are the gateway's agent list via `backend.Backend.ListAgents`

#### Scenario: Hermes shows a single synthetic agent

- **GIVEN** a Hermes connection
- **WHEN** the picker lists agents
- **THEN** the list is one synthetic entry for the connected profile
- **AND** the create-agent affordance is hidden via `Capabilities.AgentManagement`

### Requirement: Loading agents

The picker SHALL load agents via `loadAgents()`, which calls `client.ListAgents()` and returns an
`agentsLoadedMsg`. Each agent SHALL be an `agentItem` wrapping a `protocol.AgentSummary`. The
list SHALL be displayed using a Bubble Tea list component with a custom delegate that shows the
agent name, falling back to ID if no name is set.

#### Scenario: Agents loaded into the list

- **WHEN** `loadAgents()` runs
- **THEN** `client.ListAgents()` is called and an `agentsLoadedMsg` is returned
- **AND** each agent is an `agentItem` wrapping a `protocol.AgentSummary` shown by name, falling back to ID when no name is set

### Requirement: Fuzzy filtering with opt-in activation

The picker SHALL filter with `fuzzyFilter`: `/` SHALL open it, typing SHALL narrow it, `esc`
SHALL clear it; `agentItem.FilterValue()` SHALL concatenate name and ID. It SHALL start in plain
list mode. While filtering, `handleKey` SHALL forward every key except `enter` to the list;
`enter` SHALL pick the highlighted agent from any filter state. `selectModel.filtering()` SHALL
report filter focus; `AppModel.Update` SHALL call `selectModel.resetFilter()` on each
transition into `viewSelect`.

#### Scenario: Fuzzy filter shared with the model picker

- **GIVEN** the agent picker is in plain list mode
- **WHEN** the user presses `/`, types a query, then presses `esc`
- **THEN** the filter opens, narrows using the Bubble Tea list's built-in filtering with the same
  fuzzy matcher (`fuzzyFilter`) as the model picker (`internal/tui/models.go`), and is cleared

#### Scenario: Filter matches name or ID

- **GIVEN** the filter is open
- **WHEN** the user types part of a display name or part of the raw agent ID
- **THEN** `agentItem.FilterValue()` concatenates name and ID so both queries hit the same agent

#### Scenario: Filtering is opt-in

- **GIVEN** the agent picker has just opened
- **WHEN** no key has been pressed
- **THEN** it is in plain list mode with the `n`, `d`, and `c` action shortcuts reachable, and filtering starts only after `/`
- **AND** unlike the model picker it does not drop straight into filtering, because the
  single-letter action shortcuts (`n` new, `d` delete, `c` connections) must stay reachable

#### Scenario: Colliding key typed while filtering

- **GIVEN** the filter input is focused (`list.FilterState() == list.Filtering`)
- **WHEN** the user presses a key such as `n`
- **THEN** `handleKey` forwards it to the list so it types into the query instead of firing the action
- **AND** outside filtering, the normal action dispatch applies

#### Scenario: Enter picks from an active filter

- **GIVEN** the filter is active and narrows to at least one match
- **WHEN** the user presses `enter`
- **THEN** the highlighted agent is picked in one keystroke
- **AND** when the filter matches nothing, `enter` SHALL fall through to the list
- **AND** the user does not have to first apply the filter (the bubbles default while typing)

#### Scenario: Typed q treated as filter text

- **GIVEN** the filter input is focused
- **WHEN** the user types `q`
- **THEN** `computeWantsInput()` consults `selectModel.filtering()` so `q` is filter text, not a quit request
- **AND** `app.go`'s `computeWantsInput()` consults it alongside the create-agent form, so both
  the app-level `q`-to-quit shortcut and the embedder input-focus signal treat `q` as filter text

#### Scenario: Filter reset on re-entry

- **GIVEN** a narrowed filter was left active and the user navigated away to config, connections, or chat
- **WHEN** the app transitions back into `viewSelect`
- **THEN** `AppModel.Update` calls `selectModel.resetFilter()` so the list reopens showing every agent
- **AND** it SHALL be a no-op when no filter was active
- **AND** the reset exists because the picker reuses one `selectModel` across navigation, so
  coming back would otherwise restore a stale narrowed view

### Requirement: Auto-selection of a single agent and after create

If exactly one agent is returned, the picker SHALL select it automatically without user
interaction and create a session immediately. The same auto-select SHALL fire after creating a
new agent — the picker bypasses the list and proceeds straight to chat.

#### Scenario: Single agent auto-selected

- **GIVEN** exactly one agent is returned
- **WHEN** the list loads
- **THEN** that agent is selected automatically without user interaction and a session is created immediately

#### Scenario: Auto-select after create

- **GIVEN** a new agent was just created
- **WHEN** the picker reloads
- **THEN** it bypasses the list and proceeds straight to chat with the new agent

### Requirement: Command-line agent auto-pick

`lucinate chat --agent <name>` SHALL be a third auto-pick driver: `selectModel.autoPickName`
runs an ID-then-case-insensitive-name match on the first `agentsLoadedMsg` and selects the
matching agent. It SHALL run **before** the single-agent and post-create branches. The override
SHALL be one-shot: cleared on consume.

#### Scenario: --agent selects a matching agent

- **GIVEN** `lucinate chat --agent <name>` was invoked
- **WHEN** the first `agentsLoadedMsg` arrives
- **THEN** `selectModel.autoPickName` runs an ID-then-case-insensitive-name match and selects the matching agent, before the single-agent and post-create branches

#### Scenario: --agent mismatch in a single-agent connection

- **GIVEN** a single-agent connection and a `--agent` name that matches no agent
- **WHEN** the picker resolves the auto-pick
- **THEN** an error banner is shown on the picker rather than silently picking the only available agent

#### Scenario: Override is one-shot

- **GIVEN** the `--agent` override was consumed on the first `agentsLoadedMsg`
- **WHEN** a later `agentsLoadedMsg` arrives (e.g. after a user-driven create)
- **THEN** the override does not re-fire because it was cleared on consume
- **AND** see the `chat-launch` spec for the full override-consumption story

### Requirement: Selecting an agent

Pressing Enter on a highlighted agent SHALL call `client.CreateSession(agentID, key)`. On
success, `sessionCreatedMsg` SHALL carry the new session key and the app SHALL transition to the
chat view (`newChatModel(...)`). The `/agent <name>` slash command SHALL bypass the picker
entirely and reach the same `sessionCreatedMsg` path. From the chat input, `/agent ` followed by
Tab SHALL autocomplete against the cached agent list.

#### Scenario: Enter creates a session

- **GIVEN** an agent is highlighted
- **WHEN** the user presses Enter
- **THEN** `client.CreateSession(agentID, key)` is called and, on success, `sessionCreatedMsg` carries the new session key and the app transitions to the chat view via `newChatModel(...)`
- **AND** see the `sessions` spec for the session lifecycle from this point

#### Scenario: /agent slash command bypasses the picker

- **WHEN** the user runs `/agent <name>`
- **THEN** the picker is bypassed entirely and the same `sessionCreatedMsg` path is reached
- **AND** see the `commands` spec (agent)

#### Scenario: Tab autocompletes agent names

- **GIVEN** the chat input contains `/agent ` followed by Tab
- **THEN** the name is autocompleted against the cached agent list

### Requirement: Creating an agent

Pressing `n` SHALL switch to a creation form (`subStateCreate`) shaped by
`Capabilities.AgentWorkspace`. On OpenClaw, `Backend.CreateAgent` SHALL be called with name and
workspace; on OpenAI-compatible the workspace field SHALL be hidden. On success the picker SHALL
enter a syncing state with the form visible, retrying `ListAgents` up to 10 times (100ms–1000ms
backoff), then SHALL auto-select the new agent or show an inline warning. On failure the form
SHALL stay open with the error shown.

#### Scenario: OpenClaw create with workspace

- **GIVEN** an OpenClaw connection and the create form (`subStateCreate`)
- **WHEN** the user submits a valid name (starts with a lowercase letter, alphanumeric and hyphens only) and an auto-suggested but editable workspace path
- **THEN** `Backend.CreateAgent` is called with both fields and the gateway seeds an `IDENTITY.md` file in the workspace
- **AND** the name is validated on submit: it must start with a lowercase letter and contain
  only alphanumeric characters and hyphens
- **AND** the form's shape is driven by the backend's `Capabilities.AgentWorkspace` flag (see
  `backend.Capabilities`)

#### Scenario: OpenAI-compatible create hides workspace

- **GIVEN** an OpenAI-compatible connection where `Capabilities.AgentWorkspace` is not set
- **WHEN** the create form is shown and a valid name submitted
- **THEN** the workspace field is hidden and the backend seeds `IDENTITY.md` and `SOUL.md` with defaults under `~/.lucinate/agents/<connection>/<agent>/`
- **AND** the name follows the same validation rules as on OpenClaw
- **AND** users edit those files on disk to customise the agent's identity and behaviour — see
  the `connections` spec (OpenAI agent storage)

#### Scenario: Create succeeds

- **WHEN** agent creation succeeds
- **THEN** the picker enters a syncing state with a "Syncing `<name>` with gateway..." spinner, retrying `ListAgents` until the agent appears, then the list loads and the new agent is auto-selected
- **AND** it enters the syncing state instead of immediately reloading, with the create form
  remaining visible and the "Syncing `<name>` with gateway..." status line shown
- **AND** `ListAgents` is retried up to 10 times with progressive 100ms–1000ms backoff, and the
  list loads on the first successful retry

#### Scenario: Create sync retries exhausted

- **WHEN** agent creation succeeds but `ListAgents` does not return the new agent within 10 retries
- **THEN** an inline warning `"<name>" may take a moment to appear — returning to the picker will refresh the list` is shown on the list view

#### Scenario: Create fails

- **WHEN** agent creation fails
- **THEN** the form stays open and the error is shown so the user can correct and retry

### Requirement: Deleting an agent

Pressing `d` SHALL enter `subStateConfirmDelete`, gated by `Capabilities.AgentManagement`, with a loud view. `confirm-delete` SHALL be emitted only once the name matches; `tab` SHALL flip `m.keepFiles` (default keep files); Esc SHALL trigger `cancel-delete`. `agentDeletedMsg` SHALL carry the result: success SHALL enter the create syncing retry; on other errors `pendingDeleteName` SHALL be preserved and `deleteErr` SHALL surface inline. Keystrokes SHALL be ignored while `m.deleting` is true.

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

### Requirement: Pending agent deletion cleanup

An OpenClaw delete refused as `backend.ErrAgentDeletionCleanupPending` means the agent was removed but the gateway could not finish removing stored conversations. The picker SHALL report that outcome, hide the name input and files toggle, expose `finish-cleanup` on Enter and `cancel-delete` on Esc reusing the original ID and files choice, ignore actions and keystrokes while finish-cleanup or its sync is in flight, and never retry automatically or claim a restart will finish cleanup.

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
