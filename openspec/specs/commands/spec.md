# Slash Commands Specification

## Purpose

Slash commands are local TUI commands that begin with `/`. They are intercepted by
`handleSlashCommand()` in `internal/tui/commands.go` before any message is sent to the
gateway, so they run entirely on the client and never reach the backend when handled.
This spec covers command dispatch, the full set of built-in commands and their individual
behaviours, tab completion, the yes/no confirmation pattern, and the routine-active
navigation gate.

## Requirements

### Requirement: Slash command interception and dispatch

The system SHALL intercept `/`-prefixed input via `handleSlashCommand()` before any backend
send, returning `(handled bool, cmd tea.Cmd)`; handled input SHALL NOT take the message send
path. Space-free input SHALL match the built-in `switch` case-insensitively; argument-bearing
commands SHALL match by prefix after it. A loaded skill SHALL return `(false, nil)`. Otherwise
a backend command SHALL be forwarded, and any other token SHALL show an error.

#### Scenario: Non-built-in slash input checked against skills
- **GIVEN** slash input that is not a built-in
- **WHEN** `handleSlashCommand` checks it
- **THEN** the first token (`/foo` from `/foo bar`) is compared against the loaded skill names (see the `skills` spec)
- **AND** `handleSlashCommand()` lives in `internal/tui/commands.go`

#### Scenario: Built-in command consumed locally
- **WHEN** the user submits a built-in slash command such as `/clear`
- **THEN** `handleSlashCommand()` returns `handled = true` and the input is consumed locally
- **AND** it is never forwarded to the gateway

#### Scenario: Command with an argument matched by prefix
- **WHEN** the user submits `/model sonnet`
- **THEN** the case-insensitive switch does not match the whole token, so the argument-bearing prefix check matches `/model ` and handles it
- **AND** the same prefix matching applies to other argument-bearing commands such as `/agent foo` and `/think high`

#### Scenario: Slash input matching a loaded skill
- **GIVEN** a loaded skill named `foo`
- **WHEN** the user submits `/foo bar`
- **THEN** `handleSlashCommand` returns `(false, nil)`
- **AND** the regular send path expands it via `expandSkillReferences`

#### Scenario: Slash input matching neither built-in nor skill
- **WHEN** the user submits a slash token that matches no built-in, no skill and no backend command
- **THEN** an error system message is shown
- **AND** the input is not sent to the model

### Requirement: Built-in slash command catalogue

The system SHALL provide the built-in slash commands listed in the catalogue scenario below.
Backend-only commands (marked **OpenClaw only** or **Hermes only**) SHALL render a "not available
on this connection" system message on connections that do not support them (see the `connections`
spec — capability negotiation).

#### Scenario: Built-in command catalogue
- **WHEN** the user submits any command in the table below
- **THEN** it behaves as described

| Command | What it does |
|---|---|
| `/agent` | Return to the agent picker (alias for `/agents`) |
| `/agent <name>` | Switch to a named agent without going through the picker |
| `/agents` | Return to the agent picker by emitting `goBackMsg{}` |
| `/cancel` | Cancel the in-progress response (also triggered by Escape) — see the `chat-ux` spec |
| `/clear` | Wipe `m.messages` from the local display (does not affect gateway history) |
| `/compact` | Compact the session context — see the `sessions` spec |
| `/config` | Backward-compatible alias for `/settings` |
| `/connections` | Open the connections picker mid-session, tearing down the active backend — see the `connections` spec |
| `/crons` | Open the cron browser filtered to the current agent — see the `crons` spec — **OpenClaw only** |
| `/crons all` | Open the cron browser unfiltered (jobs across all agents) — **OpenClaw only** |
| `/cron <name>` | Resolve a named cron job and run it immediately after a y/n confirmation — **OpenClaw only** |
| `/exit`, `/quit` | Exit via `tea.Quit` |
| `/export` | Write the current session's canonical history to a transcript file |
| `/export all` | Same as `/export` |
| `/export routine` | Convert the session's user prompts into routine steps and open the form prepopulated |
| `/header` | Show the chat header background colour for the current agent |
| `/header <hex>` | Set the chat header background for the current agent to a hex colour (e.g. `#4FC3F7`, `#F0C`); persisted per agent across runs |
| `/header reset` | Restore the default header colour for the current agent (also accepts `default` or `off`) |
| `/help`, `/commands` | Print static help text; appends skill count if any are loaded |
| `/model` | Open the model picker (filter as you type) |
| `/model <name>` | Switch model |
| `/models` | Alias for /model — opens the model picker |
| `/mouse` | Report the current mouse-capture state |
| `/mouse on` | Enable mouse capture (the default): wheel scrolls history, click-drag selects and copies — see the `chat-ux` spec |
| `/mouse off` | Disable capture, handing click-drag back to the terminal's native selection (wheel scrolling stops) |
| `/mouse toggle` | Flip the capture state |
| `/record` | Show whether transcript capture is on, and where it's writing |
| `/record on` | Begin streaming canonical conversation messages to a transcript file |
| `/record off` | Stop the active recording and report the file path |
| `/reset` | Delete the session and start fresh — see the `sessions` spec |
| `/routine <name>` | Activate a stored routine in the current session — see the `routines` spec |
| `/rooms` | Open the rooms view, a backend's hosted group chats — see the `rooms` spec — **Hermes only** |
| `/routines` | Open the routines manager (list/view/edit/delete) — see the `routines` spec |
| `/sessions` | Open the session browser — see the `sessions` spec |
| `/settings` | Open the settings view by emitting `showConfigMsg{}` (alias: `/config`) |
| `/skills` | List discovered skills — see the `skills` spec |
| `/stats` | Show a token usage and cost table for the current session — **OpenClaw only** |
| `/status` | Show backend status — common header (type, endpoint, auth, default model) plus backend-specific blocks: OpenClaw gateway health / versions / agents / channels, OpenAI agent count + current `history.jsonl` stats, Hermes thread state |
| `/think` | Show the current thinking level — **OpenClaw only** |
| `/think <level>` | Set the thinking level — see the `chat-ux` spec — **OpenClaw only** |

#### Scenario: Backend-only command on an unsupported connection
- **GIVEN** a connection that does not support cron jobs
- **WHEN** the user submits `/crons`, `/cron <name>`, `/stats`, or `/think`
- **THEN** a "not available on this connection" system message is rendered

#### Scenario: /rooms on a connection without rooms
- **GIVEN** a connection whose backend does not host rooms
- **WHEN** the user submits `/rooms`
- **THEN** a "not available on this connection" system message is rendered
- **AND** no rooms connection is opened

#### Scenario: Alias resolves to canonical command
- **WHEN** the user submits `/config`
- **THEN** it behaves identically to `/settings`, emitting `showConfigMsg{}`

### Requirement: /agent switches to or returns from a named agent

`handleAgentCommand()` SHALL cover both `/agent` shapes. With no argument it SHALL emit
`goBackMsg{}`, like `/agents`. With a name it SHALL call `client.ListAgents()`, fuzzy-match
case-insensitively against agent names and IDs (exact first, then substring), call
`client.CreateSession(agentID, "main")`, and emit the picker's `sessionCreatedMsg`. Lookup
failures (no match, or backend error) SHALL render inline as a system message via
`agentSwitchFailedMsg`, not bounce the user to the picker.

#### Scenario: Bare /agent returns to the picker
- **WHEN** the user submits `/agent` with no argument
- **THEN** `goBackMsg{}` is emitted and the agent picker is shown, identical to `/agents`

#### Scenario: /agent with a name switches agent in place
- **WHEN** the user submits `/agent <name>`
- **THEN** `client.ListAgents()` is called, the name is fuzzy-matched (exact first, then substring) against agent names and IDs, `client.CreateSession(agentID, "main")` runs, and `sessionCreatedMsg` rebuilds the chat view identically to a picker selection

#### Scenario: /agent lookup fails
- **WHEN** `/agent <name>` finds no match or the backend errors
- **THEN** `agentSwitchFailedMsg` renders the failure inline as a system message
- **AND** the user is not bounced back to the picker

### Requirement: /model opens the picker and switches the session model

With no argument `handleModelCommand()` SHALL open the model picker exactly as `/models` does
and SHALL NOT emit a textual report of the model in use; `/models` SHALL remain an alias. With
a name it SHALL call `client.ModelsList()`, fuzzy-match model IDs and names, call `client.SessionPatchModel(sessionKey, modelRef)` and update `m.modelID`. Both
switch paths SHALL patch with the qualified `<provider>/<id>` from `qualifiedModelRef()`;
backends that leave `provider` empty SHALL keep the bare id.

#### Scenario: Picker seeded identically to /models
- **WHEN** bare `/model` opens the picker
- **THEN** it sends the same `showModelPickerMsg` as `/models`, carrying the active session key and the current model reference
- **AND** the picker is the answer to "which model am I on?" (see the `chat-ux` spec — the picker marks the model in use)

#### Scenario: Gateway rejects a bare provider-local id
- **GIVEN** `models.list` reports a provider-local id (e.g. `deepseek/deepseek-v4-pro`) with a separate `provider` field (e.g. `openrouter`)
- **WHEN** a model switch is patched via `sessions.patch`
- **THEN** the qualified reference `openrouter/deepseek/deepseek-v4-pro` from `qualifiedModelRef()` (`internal/tui/models.go`) is sent, for both `/model <name>` and the picker

> **Detail:** `sessions.patch` — like the agent's configured `model.primary` — validates
> against the fully-qualified form. Sending the bare id makes the gateway reject the switch
> with `INVALID_REQUEST: model not allowed: <id>`.

#### Scenario: Bare /model opens the picker
- **WHEN** the user submits `/model` with no argument
- **THEN** the model picker opens, seeded with the active session key and the current model reference
- **AND** no `Model: <id>` system message is appended to the chat

#### Scenario: /model and /models are equivalent with no argument
- **WHEN** the user submits `/model` and, separately, `/models`
- **THEN** both open the model picker with the same session key and current model reference

#### Scenario: Trailing whitespace still counts as no argument
- **WHEN** the user submits `/model` followed only by spaces
- **THEN** the picker opens, exactly as for bare `/model`

#### Scenario: /model switches with a qualified reference
- **WHEN** the user submits `/model <name>`
- **THEN** `client.ModelsList()` is called, the name is fuzzy-matched (exact first, then substring) against model IDs and names, and `client.SessionPatchModel` is called with the qualified `<provider>/<id>` reference from `qualifiedModelRef()`
- **AND** `m.modelID` in the header is updated

#### Scenario: Provider-empty backend keeps the bare id
- **GIVEN** an openai or hermes backend that leaves `provider` empty
- **WHEN** the model reference is qualified
- **THEN** the bare id is kept unchanged

### Requirement: /cron resolves and runs a named cron job

`handleCronCommand()` SHALL be gated on `backend.CronBackend` (OpenClaw only), reporting "not
available" elsewhere, and SHALL require a name: bare `/cron` SHALL error and point at `/crons`.
Resolution SHALL be asynchronous. `matchCronJobs()`
SHALL be tiered and SHALL return every job in the winning tier. `chatModel.Update` SHALL
show an error row, an ambiguity row, or a lone match's `pendingConfirmation`; on `y` it SHALL
call `CronRun(id, force=true)` and report the result via `chatCronRanMsg`.

#### Scenario: /crons not swallowed by the /cron prefix
- **WHEN** the user submits `/crons`
- **THEN** the plural browser is matched by the switch first, so the `/cron ` prefix check never swallows it

#### Scenario: Asynchronous resolution
- **WHEN** the user submits `/cron <name>`
- **THEN** the handler returns a command that calls `CronsList` and dispatches a `cronResolveMsg` carrying the query and the matched jobs

#### Scenario: Tiered matching returns the whole winning tier
- **WHEN** `matchCronJobs()` resolves a query
- **THEN** it tries exact (case-insensitive) `Name`, then exact `ID`, then substring on either, and returns every job in the first tier that matches

> **Detail:** Names live on the gateway, so resolution cannot be synchronous. The whole tier
> is returned because cron job names are **not unique**.

#### Scenario: Cron resolution fails
- **WHEN** `CronsList` fails or no job matches
- **THEN** `chatModel.Update` renders an error row

#### Scenario: Bare /cron errors
- **WHEN** the user submits `/cron` with no argument
- **THEN** it errors and points at `/crons`

#### Scenario: Ambiguous cron name
- **GIVEN** multiple cron jobs match the query in the winning tier
- **WHEN** `matchCronJobs()` returns more than one job
- **THEN** an ambiguity row lists each candidate's name, `id`, and schedule, advising the user to re-run `/cron <id>` (IDs are unique) to disambiguate

#### Scenario: Single cron match confirmed and run
- **GIVEN** exactly one cron job matches
- **WHEN** the user answers `y` to the `(y/n)` confirmation showing the schedule and next run
- **THEN** `CronRun(id, force=true)` runs the job now regardless of schedule and reports the outcome via `chatCronRanMsg` → `replacePendingSystem`

### Requirement: /stats renders a usage and cost table

Stats SHALL be loaded asynchronously via `client.SessionUsage()` on chat init and after each
message exchange. `/stats` SHALL format `m.stats` through `formatStatsTable()` in
`internal/tui/render.go`, which produces a text table of input/output/cache tokens and cost
breakdown.

#### Scenario: /stats formats loaded usage
- **GIVEN** `m.stats` has been populated via `client.SessionUsage()`
- **WHEN** the user submits `/stats`
- **THEN** `formatStatsTable()` renders a text table of input/output/cache tokens and cost breakdown

### Requirement: /header sets a per-agent chat header colour

`handleHeaderCommand()` SHALL normalise input via `config.NormalizeHexColor()`, save
canonical `#RRGGBB` via `prefs.SetHeaderColor(agentID, hex)` and
`config.SavePreferences()`, and emit `prefsUpdatedMsg`. `View()` SHALL apply
`m.prefs.HeaderColorFor(m.agentID)`. Bare `/header` SHALL report the value;
`/header reset` SHALL clear it. Colours SHALL be per agent, under a nested `agents` object in
`config.json` keyed by agent ID. With no agent ID `/header` SHALL error, with no
global fallback.

#### Scenario: Accepted colour formats
- **WHEN** the user submits `/header #F0C`, `/header F0C`, `/header #4FC3F7` or `/header 4FC3F7`
- **THEN** `config.NormalizeHexColor()` accepts `#RRGGBB` and `#RGB`, with or without the leading `#`, and the canonical `#RRGGBB` value is stored

#### Scenario: Header colour applied on render
- **GIVEN** a header colour is set for the current agent
- **WHEN** the chat view renders
- **THEN** `View()` calls `m.prefs.HeaderColorFor(m.agentID)` and overrides `headerStyle.Background()` and the update-available warn-badge background, which sits inside the header
- **AND** `prefsUpdatedMsg` keeps `AppModel.prefs` and `chatModel.prefs` in sync

#### Scenario: Bare /header reports the current value
- **WHEN** the user submits `/header` with no argument
- **THEN** the current agent's header colour is reported

> **Detail:** Per-agent overrides sit under the nested `agents` sub-object so future per-agent
> settings can sit alongside `headerColor` without growing the file horizontally.

#### Scenario: Setting a header colour
- **WHEN** the user submits `/header #4FC3F7`
- **THEN** the value is normalised via `config.NormalizeHexColor()`, written via `prefs.SetHeaderColor(agentID, hex)`, persisted with `config.SavePreferences()`, and `prefsUpdatedMsg` keeps the models in sync

#### Scenario: Per-agent scoping
- **GIVEN** a header colour set for agent A
- **WHEN** the user switches to agent B
- **THEN** agent B shows its own colour or the built-in default, and agent A's stored colour is untouched

#### Scenario: Reset clears the override
- **WHEN** the user submits `/header reset` (or `default` or `off`)
- **THEN** the current agent's header colour override is cleared

#### Scenario: Header on an agent with no ID
- **GIVEN** an unbound chat where the active agent has no ID
- **WHEN** the user submits `/header`
- **THEN** an error is reported rather than falling back to a global setting

### Requirement: /record and /export persist canonical chat history

Both `/record` and `/export` SHALL persist the session's canonical chat history to a Markdown
file under `<dataDir>/transcripts/`. `/record on` SHALL stream new turns as they finalise;
`/export [all]` SHALL dump the current state in one shot; `/export routine` SHALL skip the
file write and open the routines manager prefilled with the session's user prompts. The
canonical-history tap, dedup signature, file layout, and lifecycle are documented in the
`export-and-recording` spec.

#### Scenario: Recording streams finalised turns
- **WHEN** the user submits `/record on`
- **THEN** new turns are streamed to a Markdown transcript under `<dataDir>/transcripts/` as they finalise
- **AND** `/record off` stops the active recording and reports the file path

#### Scenario: Export dumps current state
- **WHEN** the user submits `/export` or `/export all`
- **THEN** the current canonical history is written in one shot to a Markdown file under `<dataDir>/transcripts/`

#### Scenario: Export routine skips the file write
- **WHEN** the user submits `/export routine`
- **THEN** no transcript file is written and the routines manager opens prefilled with the session's user prompts

### Requirement: Tab completion menu

A live menu, rendered between the conversation viewport and the input, SHALL appear once the
cursor sits at the end of a completable token with at least one matching candidate. Three
sources — slash commands and skills, `/agent <name>` agent names, and `/cron <name>` cron names
— SHALL feed the same menu and the same Tab/Shift+Tab semantics. `completionAtCursor()` SHALL
resolve the active source, slash commands first, and return a
`completionContext{start, cursorByte, prefix, candidates}`.

#### Scenario: Slash command and skill source
- **GIVEN** the cursor is at the end of a slash token detected by `findSlashTokenAt(value, cursorByte)`
- **WHEN** candidates are computed
- **THEN** `matchingSlashCommands(prefix)` (`completion.go`) returns built-ins from the static `slashCommands` slice in their curated order, followed by skill names

#### Scenario: Agent name source
- **GIVEN** the cursor is in the argument of `/agent <name>`, detected by `findAgentArgAt(value, cursorByte)`
- **WHEN** candidates are computed
- **THEN** `matchingAgentNames(prefix)` returns every loaded agent whose lowercased form has the prefix as a prefix, preserving each agent's original casing
- **AND** the entire tail of the line after `/agent ` is treated as the token, so names with spaces complete in one shot

#### Scenario: Cron name source
- **GIVEN** the line begins with `/cron ` (the trailing space excludes `/crons`), detected by `findCronArgAt(value, cursorByte)`
- **WHEN** candidates are computed
- **THEN** `matchingCronNames(prefix)` mirrors the agent source over `m.cronNames`, which `loadCronNames()` populates on init from `CronsList` (a no-op on non-OpenClaw connections)

> **Detail:** The cron-name snapshot may go slightly stale mid-session; `/cron <name>` always
> re-lists to resolve the actual run.

### Requirement: Tab menu-complete semantics

The Tab handler SHALL dispatch one `handleCompletionTab(ctx)` over the resolved context with
bash-style menu-complete semantics: one match SHALL complete in place; multiple matches
SHALL extend the input to their case-insensitive longest common prefix (LCP); matches already
at the LCP SHALL enter cycle mode, where Tab SHALL advance and Shift+Tab SHALL step back, both
with wraparound. `setTextareaToValueWithCursor` SHALL replace in place and put the cursor
after the inserted text.

#### Scenario: Single candidate completes in place
- **GIVEN** the cursor is at the end of a completable token with exactly one matching candidate
- **WHEN** the user presses Tab
- **THEN** the token is fully completed in place

#### Scenario: Multiple candidates extend to the LCP
- **GIVEN** multiple matches with a longest common prefix beyond what the user typed
- **WHEN** the user presses Tab
- **THEN** the input is extended up to the case-insensitive LCP computed by `longestCommonPrefixFold`
- **AND** `longestCommonPrefixFold(strs)` uses the first candidate's casing, so agent names like `Main` and `Mail` collapse to `Mai`, while slash candidates (already lowercase) behave identically to the byte-wise variant

#### Scenario: Cycling at the LCP
- **GIVEN** multiple matches already at the LCP
- **WHEN** the user presses Tab repeatedly
- **THEN** the candidate list is snapshotted and each Tab advances the index modulo the snapshot length, with Shift+Tab decrementing under the same wraparound
- **AND** the first Tab snapshots the candidates into `m.completion.cycleCandidates`, sets `cycleIndex = 0`, and replaces the input with the first candidate
- **AND** the snapshot persists across presses because Tab returns early before `refreshCompletionMenu` runs

> **Detail:** The curated order in `slashCommands` (e.g. `/agents` before `/agent`, `/model`
> before `/models`) now only breaks ties for the inline ghost-hint and the legacy
> `completeSlashCommand` callers — Tab uses LCP, so the order no longer steers it.

### Requirement: Completion menu refresh

Any non-Tab keystroke SHALL route through `refreshCompletionMenu`, which SHALL clear `cycling`
and recompute `candidates` from the current textarea contents via `completionAtCursor()`. The
menu SHALL auto-hide when no source applies.

#### Scenario: Menu auto-hides when no source applies
- **WHEN** whitespace breaks a slash token, the cursor leaves end-of-line in the agent-arg context, the input is cleared, or the message is sent
- **THEN** `refreshCompletionMenu` recomputes candidates and the menu hides
- **AND** the `Reset()` calls in the Enter handler explicitly invoke `refreshCompletionMenu` so the menu doesn't outlive the input

### Requirement: Inline ghost-hint fallback

`slashCommandHint` and `agentNameHint` SHALL drive a single-line greyed-out hint in the help
bar as a fallback for short terminals where the menu cannot render. With the menu visible,
the help line SHALL switch to `Tab: extend · Shift+Tab: back · N matches`.

#### Scenario: Ghost hint on a short terminal
- **GIVEN** a terminal too short for the completion menu to render
- **WHEN** a completable token is typed
- **THEN** `slashCommandHint` / `agentNameHint` render a single-line greyed-out hint in the help bar

#### Scenario: Help line with menu visible
- **WHEN** the completion menu is visible
- **THEN** the help line shows `Tab: extend · Shift+Tab: back · N matches`

### Requirement: Completion menu layout

`chatModel.baseViewportHeight` SHALL record the viewport height with the menu hidden;
`applyLayout()` SHALL shrink the viewport by `menuRowsToRender()` whenever menu state changes.
The menu SHALL suppress itself entirely when the baseline cannot leave at least
`completionMenuViewportFloor` rows for the conversation. Candidate counts above
`completionMenuMaxRows` SHALL collapse the tail into a `+N more` line.

#### Scenario: Viewport reflows around the menu
- **WHEN** menu state changes
- **THEN** `applyLayout()` shrinks the viewport by `menuRowsToRender()` so the conversation pane reflows cleanly

#### Scenario: Menu suppressed when the conversation would be starved
- **GIVEN** the baseline cannot leave at least `completionMenuViewportFloor` rows for the conversation
- **WHEN** completion is triggered
- **THEN** the menu suppresses itself entirely while Tab still performs LCP extension on the underlying state

#### Scenario: Long candidate list collapses
- **GIVEN** more candidates than `completionMenuMaxRows`
- **WHEN** the menu renders
- **THEN** the tail collapses into a `+N more` line

### Requirement: Agent name completion source

The chat model SHALL fetch the agent list once on init via `loadAgentNames()` and store
display names in `m.agentNames`; completion SHALL silently degrade to a no-op when the list
has not loaded yet or the backend errored. `findAgentArgAt` SHALL recognise the argument
context only when the cursor sits at end-of-line and the line begins with `/agent ` (single
space). An empty prefix SHALL match every agent.

#### Scenario: Agent list not loaded
- **GIVEN** the agent list has not loaded or the backend errored
- **WHEN** the user attempts agent-name completion
- **THEN** `matchingAgentNames` returns nil, the candidate list is empty, and the menu stays hidden

#### Scenario: Empty prefix lists the full roster
- **WHEN** the user presses Tab on `/agent ` (single trailing space, cursor at end-of-line)
- **THEN** the menu lists every loaded agent and the LCP/cycle flow takes over

### Requirement: Yes/no confirmation pattern

Commands that need a yes/no (`/compact`, `/reset`, `/cron <name>`) SHALL use a two-step
confirmation. First invocation SHALL store a `pendingConfirmation` holding the prompt, an
optional `runningStatus` line, and an action closure, and SHALL append the prompt as a system
row tagged `confirmPrompt: true`. On the next Enter, `y` or `yes` SHALL execute the closure and
anything else SHALL cancel; either way `removeConfirmPrompt()` SHALL drop the prompt row.

#### Scenario: Confirmation accepted
- **GIVEN** a `pendingConfirmation` is showing its `confirmPrompt`-tagged row
- **WHEN** the user's next Enter input is `y` or `yes`
- **THEN** the action closure executes, `removeConfirmPrompt()` drops the prompt row, and a brief `Confirmed.` notification is shown

#### Scenario: Confirmation cancelled
- **WHEN** the user's next Enter input is anything other than `y`/`yes`
- **THEN** the action is not executed, `removeConfirmPrompt()` drops the prompt row, and a brief `Cancelled.` notification is shown

> **Detail:** The two-step confirmation prevents accidental data loss. The brief
> `Confirmed.`/`Cancelled.` notification reports which way it went, so the `(y/n)` question
> does not linger once answered.

### Requirement: Confirmation running status

When `runningStatus` is set, the confirmation handler SHALL append a pending system row
(`pending: true`) carrying that status text. The renderer SHALL animate the braille spinner
used for in-flight assistant turns next to the row, and `hasStreamingMessage` SHALL keep
`spinnerTickCmd` firing until the action returns. The result handler (`sessionCompactedMsg`,
`sessionClearedMsg`, `chatCronRanMsg`) SHALL call `replacePendingSystem` to swap the placeholder
for the outcome line in place.

#### Scenario: Running status spinner
- **GIVEN** a confirmation with `runningStatus` set is accepted
- **WHEN** the action runs
- **THEN** a `pending: true` system row shows the braille spinner until the result handler calls `replacePendingSystem` to swap in the outcome line
- **AND** no stale "Compacting session…" row is left stuck above the result

### Requirement: Routine-active navigation gate

Slash commands that leave the current chat SHALL route through `gateNavigation()`, which
SHALL confirm with a y/n prompt before an active routine or queued messages are discarded. Every navigation that strands or replaces the chat
model SHALL cancel an active routine. Only navigations that replace the chat model
(`replacesChat=true`) SHALL guard the send queue; overlay navigations SHALL NOT warn about it.
When nothing is at risk, the navigation SHALL run immediately with no prompt.

#### Scenario: Navigations that cancel an active routine
- **GIVEN** a routine is active
- **WHEN** the user submits `/agents`, `/agent`, `/agent <name>`, `/sessions`, `/crons`, `/crons all`, `/connections`, `/routine <name>`, or `/routines`
- **THEN** the navigation is gated and, if confirmed, cancels the routine

> **Detail:** `gateNavigation()` lives in `internal/tui/routines_chat.go`. The routine controller cannot survive a chat-view reset, and silently dropping it
> would leak the open log file. The gate guards two kinds of loss — a cancelled routine and a
> discarded send queue — so it can fire whether or not a routine is active.

#### Scenario: Navigations that guard the send queue
- **GIVEN** the send queue holds messages typed while the agent was busy and not yet delivered
- **WHEN** the user submits a chat-replacing navigation — `/agents`, `/agent`, `/agent <name>`, or `/connections`
- **THEN** the queue is guarded, because it is dropped when the chat model is rebuilt wholesale
- **AND** the overlay navigations `/sessions`, `/crons`, `/crons all`, `/routines`, `/routine <name>`, and `/export routine` return to the same chat model, keep the queue, and do not warn about it

#### Scenario: Nothing at risk
- **GIVEN** no routine is active and the send queue is empty
- **WHEN** the user submits any navigation command
- **THEN** the navigation runs immediately with no prompt

#### Scenario: Navigation gated while a routine is active
- **GIVEN** a routine is active
- **WHEN** the user submits a chat-stranding command such as `/agents`, `/sessions`, or `/connections`
- **THEN** `gateNavigation()` sets a `pendingNavConfirm` and renders the prompt as a band directly above the input

#### Scenario: Navigation gated when queued messages would be discarded
- **GIVEN** no routine is active and the send queue is non-empty
- **WHEN** the user submits a chat-replacing command (`/agents`, `/agent`, `/agent <name>`, or `/connections`)
- **THEN** `gateNavigation()` sets a `pendingNavConfirm` whose prompt states how many queued messages would be discarded

#### Scenario: Overlay navigation does not warn about queued messages
- **GIVEN** no routine is active and the send queue is non-empty
- **WHEN** the user submits an overlay command that returns to the same chat model (`/crons`, `/sessions`, `/routines`, or `/export routine`)
- **THEN** no `pendingNavConfirm` is set and the navigation runs immediately, leaving the queue intact

### Requirement: Navigation confirmation prompt

When a navigation is gated, a `pendingNavConfirm` SHALL be set and its prompt SHALL be
assembled from whichever effects apply — cancelling the active routine, discarding N queued
messages, or both joined with "and". The prompt SHALL be rendered as a band pinned directly
above the input (`renderNavConfirm`), reserving conversation-viewport height like the other
view regions, rather than as a top-of-screen notification.

#### Scenario: Prompt assembled from the applicable effects
- **GIVEN** no routine is active and two messages are queued
- **WHEN** the user submits `/agents`
- **THEN** the band above the input reads `Switching agents will discard 2 queued messages. Continue? (y/n)`

### Requirement: Navigation confirmation resolution

The Enter handler SHALL resolve a `pendingNavConfirm`: `y` SHALL cancel any in-flight turn and
clear the queue (`cancelTurn`), end the routine cleanly if one is active (`endRoutine`, closing
the log file), and dispatch the navigation; `n` or Esc SHALL dismiss the prompt, keeping the
routine and the queue. `pendingNavConfirm` SHALL be independent of the generic
`pendingConfirmation` so the two flows do not compete. See the `routines` spec (slash commands
and gating) for the full rationale.

#### Scenario: Confirming navigation ends the routine
- **GIVEN** a `pendingNavConfirm` is showing
- **WHEN** the user answers `y`
- **THEN** any in-flight turn is cancelled and the queue cleared, the routine ends cleanly if one was active (closing the log file), and the navigation is dispatched

#### Scenario: Declining navigation continues the routine
- **GIVEN** a `pendingNavConfirm` is showing
- **WHEN** the user answers `n` or presses Esc
- **THEN** the prompt is dismissed, and any active routine and queued messages are kept

### Requirement: /stats always answers

A `/stats` the user typed SHALL always end in an answer: the usage table, the load error, or
"/stats is not available on this connection" for a backend without `UsageBackend` or one that
returns no usage. The usage load SHALL send the chat's own session key, and a chat without a
session SHALL say so instead of asking the backend.

#### Scenario: /stats on a backend without usage
- **GIVEN** a backend that does not implement `UsageBackend`
- **WHEN** the user submits `/stats`
- **THEN** a system message says `/stats` is not available on this connection

#### Scenario: /stats reports a load failure
- **GIVEN** a usage load that fails
- **WHEN** the user has submitted `/stats`
- **THEN** a system message reports the error instead of a loading placeholder

### Requirement: Backend commands are forwarded

A slash token that names a command the backend advertises, by its name or an alias and in any
letter case, SHALL be run through `backend.CommandBackend`. The line SHALL be forwarded exactly
as typed. Built-in names SHALL NOT be forwarded in any form, and local skills SHALL take
precedence over a backend command of the same name.

#### Scenario: Arguments are forwarded verbatim
- **GIVEN** the backend advertises `/policy`
- **WHEN** the user submits `/Policy s /Some/Dir`
- **THEN** the backend receives exactly `/Policy s /Some/Dir`

#### Scenario: Built-in name with an unexpected argument
- **GIVEN** the backend advertises `/reset`
- **WHEN** the user submits `/reset now`
- **THEN** nothing is forwarded and the unknown-command error is shown

#### Scenario: Backend without commands
- **GIVEN** a backend that does not implement `CommandBackend`
- **WHEN** the user submits a slash token that matches no built-in and no skill
- **THEN** the unknown-command error is shown immediately

### Requirement: The catalogue is re-read before a command is reported unknown

The chat view SHALL load the backend's commands on init and again after a reconnect. A slash
token absent from the loaded catalogue SHALL cause the catalogue to be read again before the
unknown-command error is shown.

#### Scenario: Command added after the catalogue loaded
- **GIVEN** a command the backend gained after the chat opened
- **WHEN** the user submits it
- **THEN** the catalogue is read again and the command is forwarded

#### Scenario: Catalogue cannot be read
- **WHEN** reading the catalogue fails while resolving a slash token
- **THEN** the error shows the unknown-command message and the reason the catalogue could not be read

### Requirement: Backend commands appear in help and completion

`/help` SHALL list the backend's commands with their descriptions after the built-in list.
Tab completion SHALL offer their names when the slash token starts the input. Names that a
built-in or local skill owns SHALL be left out of both.

#### Scenario: Help lists backend commands
- **GIVEN** the backend advertises `/policy`
- **WHEN** the user submits `/help`
- **THEN** the output lists `/policy` with its description

#### Scenario: Completion at the start of the input
- **GIVEN** the backend advertises `/policy`
- **WHEN** the input is `/pol` and the user presses Tab
- **THEN** the input becomes `/policy`

#### Scenario: No backend completion mid-message
- **GIVEN** the backend advertises `/policy`
- **WHEN** the input is `run /pol`
- **THEN** `/policy` is not offered

### Requirement: A forwarded command always settles

A forwarded command SHALL show the typed line and a pending reply, and the pending state SHALL
end when the reply arrives in any of its forms: a streamed turn, a `final` chat event with no
preceding delta, an inline RPC result, a side result, or an error.

#### Scenario: Reply without an agent run
- **GIVEN** a forwarded command awaiting its reply
- **WHEN** a `final` chat event for its run arrives with a message and no delta preceded it
- **THEN** the message is shown as the reply and the view is no longer sending
- **AND** history is not refreshed for that turn

#### Scenario: Command with no reply
- **WHEN** the `final` event for a forwarded command carries no message and no delta preceded it
- **THEN** the pending reply is replaced by a `(no reply)` system row

#### Scenario: Command that starts a run
- **WHEN** a forwarded command streams deltas before its `final`
- **THEN** the turn finalises as an ordinary message turn does

#### Scenario: Reply returned inline
- **WHEN** the backend answers the command with output
- **THEN** the output is shown as a system row and the view is no longer sending

#### Scenario: Reply asks for a prompt to be submitted
- **WHEN** the backend answers with a prompt to submit
- **THEN** the prompt is sent as a turn while the transcript keeps the typed line

#### Scenario: Reply pre-fills the composer
- **WHEN** the backend answers with text to edit
- **THEN** the text is placed in the empty composer and nothing is submitted

#### Scenario: Cancelled before the backend answers
- **GIVEN** a forwarded command whose run id is not yet confirmed and whose backend returns replies inline
- **WHEN** the user presses Esc
- **THEN** the client stops waiting and says the gateway may still complete the command

#### Scenario: Connection lost
- **WHEN** the connection drops while a command is pending
- **THEN** the pending reply is removed and the input is usable

### Requirement: Backend commands wait for the running turn

A backend command submitted while a turn is running SHALL be queued with other messages and run
as a command when the queue reaches it.

#### Scenario: Command queued behind a turn
- **GIVEN** a turn is streaming
- **WHEN** the user submits `/policy status`
- **THEN** it appears in the queued-message footer
- **AND** it is forwarded as a command after the turn ends
