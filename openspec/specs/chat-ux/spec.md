# Chat UX Specification

## Purpose

Define the interactive chat surface of lucinate: how the input box interprets key bindings, how sent messages stream back with animated feedback, how the header bar reports agent, model, context usage, connection and update state, how the view regions are stacked and how ephemeral notifications, routine status, and tool activity are surfaced. It also covers message recall, extended-thinking levels, history depth and mid-turn resync, connect timeout, and the mouse-driven scrolling and selection model. This is a faithful reformat of the chat-ux maintainer doc.

## Requirements

### Requirement: Input key bindings

The chat input box SHALL interpret the key bindings listed in the scenario below (send, newline, word delete, message recall, slash-menu completion, history scrolling, transcript selection, and cancel).

Alt+Enter SHALL be configured via `ta.KeyMap.InsertNewline.SetKeys("alt+enter")` in `chat.go`. Shift+Enter SHALL NOT be supported — `ReportAllKeysAsEscapeCodes` is disabled to preserve shifted punctuation input.

#### Scenario: Key binding table
- **GIVEN** the chat input box is focused
- **WHEN** the user presses one of the keys below
- **THEN** the corresponding action is taken:

| Key | Action |
|---|---|
| Enter | Send message — or, on empty input with an active routine, advance the routine (see the `routines` spec) |
| Alt+Enter | Insert newline |
| Ctrl+W | Delete word backward |
| Up arrow (empty input) | Recall the last queued message for editing, or start a bash-style walk back through previously sent messages |
| Down arrow (while walking) | Walk forward again; at the newest entry, clear the input |
| Tab | Open slash menu, extend to longest common prefix, then cycle |
| Shift+Tab | While slash-menu is cycling: cycle backward through candidates. Otherwise, with an active routine: cycle the routine's mode (auto ↔ manual) |
| Page Up / Page Down | Scroll message history |
| Mouse wheel | Scroll message history — see the "Scrolling, selection, and the mouse" requirement |
| Mouse click-drag | Select transcript text; copies to the clipboard on release |
| Esc | Cancel in-progress response — or, with an active routine, end the routine and (if streaming) cancel the turn |

#### Scenario: Newline binding uses Alt+Enter, not Shift+Enter
- **GIVEN** the chat input box is focused
- **WHEN** the user presses Alt+Enter
- **THEN** a newline is inserted via `ta.KeyMap.InsertNewline.SetKeys("alt+enter")`
- **AND** Shift+Enter is not supported because `ReportAllKeysAsEscapeCodes` is disabled to preserve shifted punctuation input

#### Scenario: Esc cancels the in-progress response
- **GIVEN** a response is in progress
- **WHEN** the user presses Esc
- **THEN** the in-progress response is cancelled
- **AND** with an active routine, Esc instead ends the routine and (if streaming) cancels the turn

### Requirement: Esc steps back to the view the chat was opened from

In a live chat, with nothing in flight and no active routine, Esc SHALL return to the view the
chat was opened from: the sessions browser when the user picked a session there, otherwise the
agent picker. Esc SHALL NOT return to the agent picker in every case.

#### Scenario: Chat opened from the agent picker
- **GIVEN** a chat opened by picking an agent in the agent picker
- **WHEN** the user presses Esc with nothing in flight and no active routine
- **THEN** the agent picker is shown

#### Scenario: Chat opened from the sessions browser
- **GIVEN** a chat opened by selecting a session in the sessions browser
- **WHEN** the user presses Esc with nothing in flight and no active routine
- **THEN** the sessions browser is shown instead of the agent picker

### Requirement: The back confirmation names the destination

When leaving the chat with Esc would discard queued messages or cancel the active routine, the
confirmation prompt SHALL name the view the user is returning to, not always "Switching agents".

#### Scenario: Confirmation from a sessions-origin chat
- **GIVEN** a chat opened from the sessions browser with queued messages at risk
- **WHEN** the user presses Esc
- **THEN** the prompt states that returning to sessions will discard the queued messages

#### Scenario: Confirmation from a picker-origin chat
- **GIVEN** a chat opened from the agent picker with queued messages at risk
- **WHEN** the user presses Esc
- **THEN** the prompt states that switching agents will discard the queued messages

### Requirement: Message recall

When the textarea is empty and the user presses Up arrow, the system SHALL pop the last entry in `m.pendingMessages` into the textarea with the cursor at the end, so a queued message can be edited and resent.

With no queued messages, Up SHALL start a bash-style walk back through previously submitted user messages (`historyBrowseIndex` / `historyBrowseValue` in `chat.go`). The walk SHALL end as soon as the recalled text is edited.

#### Scenario: Recall the last queued message
- **GIVEN** the textarea is empty and `m.pendingMessages` has at least one entry
- **WHEN** the user presses Up arrow
- **THEN** the last entry in `m.pendingMessages` is popped and inserted into the textarea with the cursor at the end

#### Scenario: Bash-style walk through submitted messages
- **GIVEN** the textarea is empty and there are no queued messages
- **WHEN** the user presses Up arrow
- **THEN** a walk back through previously submitted user messages begins using `historyBrowseIndex` / `historyBrowseValue`
- **AND** repeated Up steps older, Down steps newer, and reaching the newest entry clears the input

#### Scenario: Editing ends the walk
- **GIVEN** the user is walking through previously submitted messages
- **WHEN** the recalled text is edited
- **THEN** the walk ends and Up/Down revert to ordinary cursor movement within multi-line content

#### Scenario: Wheel scrolling cannot trigger a walk
- **GIVEN** mouse capture is on by default
- **WHEN** the user scrolls with the wheel
- **THEN** the terminal never synthesises arrow keys, so no walk starts (see the "Scrolling, selection, and the mouse" requirement)

### Requirement: Streaming animation

On send, the system SHALL immediately append an assistant message with `streaming: true`. A braille spinner SHALL animate at 120 ms intervals via `spinnerTickCmd()`. Deltas SHALL build the content in place; the final event SHALL set `streaming` false and stop the spinner, or remove the placeholder if no delta arrived.

The spinner SHALL also decorate pending system rows: `hasStreamingMessage()` SHALL keep ticking for them and `replacePendingSystem` SHALL swap in the outcome in place.

#### Scenario: Placeholder appears immediately on send
- **WHEN** a message is sent
- **THEN** an assistant message with `streaming: true` is appended immediately, so there is always visible feedback
- **AND** the braille spinner `⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏` animates at 120 ms intervals via `spinnerTickCmd()`, incrementing `m.spinnerFrame` and re-rendering the last message line

#### Scenario: Deltas build content, final stops the spinner
- **GIVEN** a streaming assistant message
- **WHEN** delta events arrive and then the final event arrives
- **THEN** the content is built up in place, `streaming` is set to false, and the spinner stops

#### Scenario: Empty response removes the placeholder
- **GIVEN** a streaming placeholder is shown
- **WHEN** the final event arrives before any delta
- **THEN** the placeholder is removed from the display entirely

#### Scenario: Pending system row keeps the spinner ticking
- **GIVEN** a pending system row from `/compact` or `/reset` (`chatMessage.pending`)
- **WHEN** `hasStreamingMessage()` is evaluated
- **THEN** it treats the pending row as a reason to keep ticking, and `replacePendingSystem` swaps the placeholder for the outcome in place rather than appending after it

> **Detail:** Pending system rows are the in-flight placeholders posted by `/compact` and `/reset` after confirmation. The confirmation-pattern wiring is captured in the `commands` spec, and the rendering side in the `message-rendering` spec.

### Requirement: Thinking levels

The gateway SHALL support extended thinking for supported models. The level SHALL be stored in `m.thinkingLevel` and shown in the header when set and not `"off"`. Valid levels SHALL be `off`, `minimal`, `low`, `medium`, `high`.

`/think` SHALL show the current level; `/think <level>` SHALL validate it and call `client.SessionPatchThinking(sessionKey, level)` (see the `commands` spec). The spinner SHALL also appear while the model thinks before any deltas arrive.

#### Scenario: Show the current thinking level
- **WHEN** the user runs `/think` with no argument
- **THEN** the current level is shown

#### Scenario: Set a valid thinking level
- **WHEN** the user runs `/think <level>` with one of `off`, `minimal`, `low`, `medium`, `high`
- **THEN** the input is validated and `client.SessionPatchThinking(sessionKey, level)` is called
- **AND** the level is displayed in the header bar when set and not `"off"`

#### Scenario: Spinner during thinking
- **GIVEN** a message has been sent and the model is thinking
- **WHEN** no response deltas have yet arrived
- **THEN** the spinner appears to give immediate feedback

### Requirement: Header bar layout

The header line SHALL show agent, model, thinking, connection and update state on the left, and context usage on the right, plus the cumulative cost figure only when the cost-estimate preference is enabled (off by default). The renderer SHALL cap the percentage at 999% so a runaway numerator never widens the header past three digits.

#### Scenario: Left-hand header content
- **WHEN** the header is rendered
- **THEN** the left side shows agent name · model ID (last path component) · thinking level (if set and not `off`) · connection status (only when not connected) · update-available badge (only when `prefs.UpdateChecksEnabled()` and the startup check found a newer release)

#### Scenario: Right-hand context usage shape
- **GIVEN** the gateway has reported a context window for the active session
- **WHEN** the header is rendered
- **THEN** the right side shows `tokens: 65k/1.0m (7%)` followed by `  $0.42` only when the cost-estimate preference is enabled
- **AND** otherwise it shows the legacy `tokens: 125.5K (2.3K cached)` shape, again with the cost figure appended only when the preference is enabled

#### Scenario: Cost figure hidden by default
- **GIVEN** the cost-estimate preference has never been set (or is off)
- **WHEN** the header is rendered
- **THEN** the right side shows the token counts and percentage but no `$` figure

#### Scenario: Percentage capped at 999%
- **WHEN** a runaway numerator would push the percentage past three digits
- **THEN** the renderer caps the displayed percentage at 999%

### Requirement: Header context-usage and cost loading

Two independent loads SHALL feed the header's right side. `loadContextUsage()` SHALL populate `m.promptTokens` and `m.contextWindow` from the current session's `SessionsList` entry, SHALL refresh on chat init, `historyRefreshMsg`, and `modelSwitchedMsg`, and SHALL discard results whose `sessionKey` no longer matches `m.sessionKey`. `loadStats()` SHALL call `client.SessionUsage()` for the cumulative cost. The display SHALL fall back to the token+cache layout until a window is known.

#### Scenario: Session-scoped context usage
- **WHEN** `loadContextUsage()` runs
- **THEN** it calls `SessionsList(agentID)`, matches the entry whose `key` is `m.sessionKey`, and reads `totalTokens` (numerator, `input + cacheRead + cacheWrite`, excluding output) and `contextTokens` (denominator)
- **AND** falls back to `defaults.contextTokens` when the entry omits the window
- **AND** populates `m.promptTokens` and `m.contextWindow`

> **Detail:** `totalTokens` is a per-turn prompt-token snapshot that intentionally excludes output. Matching on the current session's entry is what scopes the percentage to the *current session*; the older approach of calling `SessionUsage("")` returned gateway-wide aggregates and pegged the value at 999%.

#### Scenario: Refresh triggers
- **WHEN** chat init, a `historyRefreshMsg`, or a `modelSwitchedMsg` occurs
- **THEN** `loadContextUsage()` refreshes so the percentage tracks turn-by-turn and picks up a new model's window

#### Scenario: Stale snapshot discarded
- **GIVEN** the user navigated away and back
- **WHEN** a context-usage result arrives whose `sessionKey` no longer matches `m.sessionKey`
- **THEN** the handler discards it

#### Scenario: Cost figure and fallback layout
- **WHEN** `loadStats()` runs
- **THEN** it calls `client.SessionUsage()` for the cumulative cost figure (also used by the `/stats` table)
- **AND** the percentage display falls back to its token+cache layout when `loadContextUsage` has not produced a window yet

### Requirement: Cost estimate in the chat header is optional

The `/settings` screen SHALL offer a boolean row that controls whether the chat header shows the cumulative cost estimate, stored in the preferences file. The setting SHALL be off by default, including for config files written before the field existed, and SHALL NOT affect the `/stats` table, which always reports cost when the backend provides it.

#### Scenario: Toggling the setting in /settings
- **GIVEN** the user is on the `/settings` screen
- **WHEN** they toggle the "Show cost estimate in chat header" row
- **THEN** the new value is persisted to the preferences file
- **AND** the chat header immediately shows or hides the `$` figure without reconnecting

#### Scenario: Existing config files read as off
- **GIVEN** a preferences file written before this setting existed (no field present)
- **WHEN** the preferences are loaded
- **THEN** the cost estimate is treated as disabled

#### Scenario: Token counts are unaffected
- **GIVEN** the cost-estimate preference is off
- **WHEN** the header is rendered
- **THEN** the token counts and context percentage still appear exactly as before

### Requirement: Per-agent header colour override

The header background SHALL default to the accent purple but MAY be overridden per agent with `/header <hex>` (see the `commands` spec). The override SHALL be stored against the agent ID under `prefs.Agents[agentID].HeaderColor`; the renderer SHALL call `prefs.HeaderColorFor(m.agentID)` each frame and apply the colour to both `headerStyle` and the warn-badge background. Switching to another agent SHALL pick up that agent's own colour (or the default).

#### Scenario: Override the header colour for an agent
- **WHEN** the user runs `/header <hex>`
- **THEN** the colour is stored under `prefs.Agents[agentID].HeaderColor`
- **AND** the renderer applies `prefs.HeaderColorFor(m.agentID)` each frame to both `headerStyle` and the warn-badge background

#### Scenario: Switching agents picks up per-agent colour
- **WHEN** the user switches to another agent
- **THEN** the header uses that agent's own colour, or the default if none is set

### Requirement: Connection-status badge

The connection-status badge SHALL be rendered in the error colour and SHALL appear only when the gateway connection is degraded (`⚠ disconnected`, `⟳ reconnecting`, or `✖ auth failed`). A one-line system message SHALL also be added to the chat scrollback on disconnect and on recovery, so the event stays visible after the badge clears. The full lifecycle is captured in the `authentication` spec.

#### Scenario: Disconnected badge on WebSocket close
- **WHEN** the supervisor observes the WebSocket close before a reconnect attempt
- **THEN** the header shows `⚠ disconnected` in the error colour

#### Scenario: Reconnecting badge with attempt counter
- **GIVEN** a reconnect attempt is in progress
- **WHEN** the header renders
- **THEN** it shows `⟳ reconnecting` (with `attempt N` from the second attempt onwards)

#### Scenario: Auth-failed badge stops retrying
- **GIVEN** the gateway rejected the device token mid-session
- **WHEN** the header renders
- **THEN** it shows `✖ auth failed` and the supervisor has stopped retrying
- **AND** the user must open `/connections` and re-pick the same connection so the connecting view's auth-recovery modal can prompt for a fix

#### Scenario: Scrollback notes on disconnect and recovery
- **WHEN** the connection drops and later recovers
- **THEN** a one-line system message `Lost gateway connection — attempting to reconnect…` is added on disconnect and `Reconnected to gateway.` on recovery, visible even after the badge clears

### Requirement: Update-available badge

A warn-style `↑ vX.Y.Z` header badge SHALL appear when the daily startup update check, owned by `internal/update`, finds a newer release. On any failure `update.Check` SHALL return `nil, nil` — no badge, no error. The badge SHALL appear only when the manifest version moves *past* `prefs.LatestSeenVersion`. The feature MAY be disabled via `/settings` or `LUCINATE_DISABLE_UPDATE_CHECK=1`, and the manifest URL MAY be overridden via `LUCINATE_UPDATE_MANIFEST_URL`.

#### Scenario: Badge appears for a newer release
- **GIVEN** update checks are enabled
- **WHEN** the daily `GET https://lucinate.ai/latest.json` (5-second timeout, once per day from `AppModel.Init()`) finds a version past `prefs.LatestSeenVersion`
- **THEN** the `↑ vX.Y.Z` badge appears in the same warn style as `⚠ disconnected`

#### Scenario: Badge suppressed once seen
- **GIVEN** a successful check has recorded the manifest version in `prefs.LatestSeenVersion`
- **WHEN** a later check returns the same version
- **THEN** no badge appears

#### Scenario: Check failure is silent
- **WHEN** the check hits an error (offline, captive portal, malformed manifest, non-stable build)
- **THEN** `update.Check` returns `nil, nil` with no badge and no error

#### Scenario: Opting out of the update check
- **WHEN** the `Check for updates on startup` row in `/settings` is off, or `LUCINATE_DISABLE_UPDATE_CHECK=1` is set
- **THEN** the update check is disabled (the env var is an unconditional opt-out, useful in CI)
- **AND** `LUCINATE_UPDATE_MANIFEST_URL` may override the manifest URL for local testing

### Requirement: View region order

`chatModel.View()` (`internal/tui/chat.go`) SHALL assemble the chat view top→bottom in a fixed order. Every region between the header and the input SHALL reserve viewport height via `applyLayout` and SHALL render only when it has content. Info and error notifications SHALL sit at opposite ends, both drawn from `chatModel.notifications` filtered on `isError`. The navigation-confirm prompt SHALL be rendered by `renderNavConfirm` off `pendingNavConfirm` state, not the notification store.

#### Scenario: Fixed top-to-bottom region order
- **WHEN** `chatModel.View()` assembles the chat view
- **THEN** regions render in order: header, info notifications, conversation viewport, completion menu, routine status row, tool-activity strip, queued-message footer, error notifications, navigation-confirm prompt, input box, help line
- **AND** each region between header and input reserves viewport height via `applyLayout` and renders only when it has content

> **Detail:** Region contents: header (status bar: connection, agent, model, token/cost); info notifications (one-shots such as `copied … to clipboard`); conversation viewport (scrollable transcript); completion menu (slash-command / mention candidates, while active); routine status row (when a routine is active); tool-activity strip (collapses to a summary when idle); queued-message footer (messages typed while a turn streams); error notifications; navigation-confirm prompt (the y/n band for a routine cancel and/or queued-message discard, where the answer is typed); input box; help line.

#### Scenario: Notifications split to opposite ends
- **GIVEN** the shared `chatModel.notifications` store filtered on `isError`
- **WHEN** notifications render
- **THEN** informational rows pin to the top just below the header via `renderInfoNotifications` and error rows drop toward the bottom above the input via `renderErrorNotifications`

> **Detail:** An informational confirmation reads naturally beside the status bar, while an error surfaces next to the input, where the user will act on it.

#### Scenario: Navigation-confirm prompt sits directly above the input
- **GIVEN** a `pendingNavConfirm` is pending
- **WHEN** `chatModel.View()` assembles the chat view
- **THEN** `renderNavConfirm` draws the prompt as the bottommost region above the input box, below the error-notification region, and `applyLayout` reserves its height
- **AND** the prompt is present exactly while the question is pending and clears the instant it is answered

### Requirement: Notifications

Ephemeral state messages SHALL render as width-padded rows styled with `statusStyle` (`errorStyle` for errors), info at the top, errors at the bottom. They SHALL live in `chatModel.notifications` (`internal/tui/notifications.go`), outside `m.messages`, and SHALL be cleared by the Enter handler on non-empty submit and on empty-Enter routine advance. `m.notify`, `m.notifyError`, `m.clearNotifications` SHALL be the only entry points, each calling `applyLayout()`; empty text SHALL be dropped.

#### Scenario: Notification rows split by kind
- **GIVEN** a confirmation prompt, cancel ack, or routine state change (see the `routines` spec) is shown
- **WHEN** the chat view renders
- **THEN** informational rows pin to the top just below the header and error rows drop to the bottommost region below the queued-message footer (see the "View region order" requirement)

#### Scenario: Notifications survive history refresh
- **GIVEN** notifications live in `chatModel.notifications` outside `m.messages`
- **WHEN** a `historyRefreshMsg` lands
- **THEN** notifications survive and never reach the gateway

#### Scenario: Notifications cleared on next action
- **WHEN** the user submits a non-empty input, or takes the empty-Enter routine-advance path
- **THEN** notifications are cleared at the top of the Enter handler

> **Detail:** The assumption is that any state worth showing in a notification has been read or no longer applies once the user takes their next action.

#### Scenario: Only entry points, reflow, empty dropped
- **WHEN** `m.notify(text)`, `m.notifyError(text)`, or `m.clearNotifications()` is called
- **THEN** each calls `applyLayout()` so the viewport reflows
- **AND** empty text is dropped silently so callers can `notify(maybeFmt(...))` without a guard

#### Scenario: Persistent rows still use the message list
- **WHEN** an inline `! cmd` / `!! cmd` shell-execution row, a gateway connect/disconnect note, or a `/help` / `/stats` / `/skills` info dump is produced
- **THEN** it goes in `m.messages` because its value is in being scrollable history, not a one-shot read

> **Detail:** The notification store replaced the older pattern of appending `chatMessage{role:"system"}` rows for transient state.

### Requirement: Routine status row

When `m.activeRoutine != nil`, a single styled row SHALL render immediately above the input box. `AUTO`/`MANUAL` SHALL reflect the controller's mode; `(paused)` SHALL be appended when `paused` is set. The row SHALL be sourced by `routineStatusLine()` and styled by `routineStatusStyle` in `routines_chat.go`. `applyLayout()` SHALL subtract one from the viewport height when a routine is active. The controller surface is captured in the `routines` spec.

#### Scenario: Routine status row rendered above the input
- **GIVEN** `m.activeRoutine != nil`
- **WHEN** the chat view renders
- **THEN** a single styled row like `routine: demo — AUTO — sent: 5/10 — next: <40-char preview>` renders immediately above the input box, sourced by `routineStatusLine()` and styled by `routineStatusStyle`
- **AND** `AUTO`/`MANUAL` reflects the controller's mode and `(paused)` is appended when `paused` is set
- **AND** `applyLayout()` subtracts one from the viewport height while a routine is active, mirroring the notification-row accounting

```
routine: demo — AUTO — sent: 5/10 — next: <40-char preview>
```

### Requirement: Tool activity strip

When the agent invokes a tool, it SHALL appear in an ephemeral strip above the input (not in the scrollback) with its name, a one-line argument summary, and a state glyph that animates while running and resolves to ✓ or ✖. Once the turn finishes the strip SHALL collapse to a one-line summary that clears when the next turn begins. Lucinate SHALL opt into the `tool-events` capability on connect.

#### Scenario: Tool invocation shows in the strip
- **WHEN** the agent invokes a tool
- **THEN** an ephemeral strip above the input (not the scrollback) shows the name, a one-line argument summary, and a state glyph that animates while running and resolves to ✓ or ✖

#### Scenario: Strip collapses after the turn
- **WHEN** the turn finishes
- **THEN** the strip collapses to a one-line summary such as `✓ called search ×3, read ×2`
- **AND** the summary clears when the next turn begins

#### Scenario: Backends without tool events
- **GIVEN** a backend without tool events (e.g. the OpenAI-compatible adapter)
- **WHEN** the agent runs
- **THEN** no tool events are emitted even though lucinate opts into the `tool-events` capability on connect

> **Detail:** Tool output bodies are not yet expandable — the rendering contract and the open follow-up for an expand/collapse affordance are captured in the `message-rendering` spec.

### Requirement: History depth

The number of messages loaded on session init SHALL be configurable, defaulting to 50; it MAY be changed via `/settings` ("History limit") in steps of 10 (range 10–500). The value SHALL be stored in `prefs.HistoryLimit` and passed to `loadHistory()` as the fetch limit.

When restored history is non-empty, a dimmed separator row SHALL render above the new turn, labelled by `formatSeparatorLabel` (`render.go`) with the relative time of the most recent restored message.

#### Scenario: Configurable history limit
- **WHEN** the user changes "History limit" in `/settings`
- **THEN** the value (default 50, range 10–500 in steps of 10) is stored in `prefs.HistoryLimit` and passed to `loadHistory()` as the fetch limit

#### Scenario: Resumed-from separator on non-empty history
- **GIVEN** restored history is non-empty
- **WHEN** the chat view renders
- **THEN** a dimmed separator row appears above the new turn labelled with the relative time of the most recent restored message (e.g. `Resumed from 2h ago`), from `formatSeparatorLabel` driven by the `timestampMs` field on the synthetic separator `chatMessage`

> **Detail:** The separator role is captured in the `message-rendering` spec; how history loading fits into the session lifecycle is captured in the `sessions` spec.

### Requirement: Mid-turn history resync

After a turn finalises, the chat view SHALL fetch `chat.history` and merge it into `m.messages`. The merge SHALL NOT be a wholesale replacement, which would wipe live state. It SHALL use a generation counter (`chatModel.gen`, a monotonic `uint64` starting at 1) stamped onto every appended row. Tests SHALL pin the contract: `TestMergeHistoryRefresh_PreservesLiveTail`, `TestMergeHistoryRefresh_NoLiveTail`, `TestHandleEvent_FinalBumpsGen`, `TestHandleEvent_FinalEmptyAckDoesNotBumpGen`.

#### Scenario: Rows are stamped with the current gen
- **WHEN** `appendMessage(...)` adds a row
- **THEN** the current `m.gen` is stamped onto it

#### Scenario: Final bumps the gen
- **WHEN** a successful `final` (or `error`/`aborted`) arrives
- **THEN** `bumpGen()` captures the current value as the boundary, then advances the counter
- **AND** the just-issued `refreshHistoryAt(boundary)` carries that boundary

#### Scenario: Merge preserves the live tail
- **GIVEN** a successful `final` called `bumpGen()` capturing a boundary and `refreshHistoryAt(boundary)` was issued
- **WHEN** the `historyRefreshMsg` lands
- **THEN** `mergeHistoryRefresh(server, boundary)` keeps every existing row with `gen > boundary` (the live tail — appended by the post-bump `drainQueue` / `maybeAdvanceRoutine` / recovery path) and prepends the server-fetched canonical state, rather than doing a wholesale replacement

#### Scenario: Imported history rows are replaced cleanly
- **GIVEN** rows imported from `chat.history` carry `gen=0` (the chatMessage zero value)
- **WHEN** a subsequent refresh runs
- **THEN** they are treated as history-side and replaced cleanly

#### Scenario: Empty final ack does not bump gen
- **WHEN** an empty `final` ack (the gateway ping before any real content) arrives
- **THEN** the gen is not bumped because no turn has actually completed

#### Scenario: Tool activity untouched by the merge
- **GIVEN** tool activity lives in `chatModel.activeTools`, outside `m.messages`
- **WHEN** the history merge runs
- **THEN** the merge neither preserves nor wipes tool activity; it is reset per turn independently

> **Detail:** Live state that a wholesale replacement would wipe includes the next routine step's placeholder and a system row the user just took an action on. Tool activity is rendered in the tool-activity strip.

### Requirement: Connect timeout

Each (re)connect attempt SHALL have a per-attempt deadline applied to the WebSocket / HTTP handshake. The default SHALL be 15 seconds; the range SHALL be 5–300 seconds via `/settings` ("Connect timeout"). The configured value SHALL be loaded by `app.DefaultBackendFactory` (`app/factory.go`) for every backend dispatch, so the same setting governs the initial connect and the supervisor's reconnect attempts. It SHOULD be bumped when targeting a slow local LLM that cold-starts on first request.

#### Scenario: Per-attempt handshake deadline
- **WHEN** a connect or reconnect attempt runs
- **THEN** a per-attempt deadline (default 15s, range 5–300s via `/settings` "Connect timeout") applies to the WebSocket / HTTP handshake, loaded by `app.DefaultBackendFactory` for every backend dispatch so it governs both the initial connect and the supervisor's reconnect attempts

### Requirement: Scrolling, selection, and the mouse

The message history SHALL be a Bubble Tea viewport with mouse capture (SGR cell-motion tracking) on by default. Wheel events SHALL scroll the viewport without yanking a scrolled-up user back down. Click-drag SHALL select and, on release, copy transcript text (`internal/tui/selection.go`). Up/Down SHALL own input recall exclusively. Page Up/Down SHALL scroll a page at a time. `/mouse off` SHALL opt out of capture; `/mouse on` SHALL restore it.

#### Scenario: Wheel scrolls without hijacking recall
- **GIVEN** mouse capture (SGR cell-motion tracking) is on by default
- **WHEN** the user scrolls with the wheel or trackpad
- **THEN** wheel events are forwarded to the viewport directly and the terminal never translates them into arrow keys, so scrolling cannot collide with input recall

#### Scenario: Scrolled-up view is not yanked down
- **GIVEN** the user has scrolled up
- **WHEN** new streaming output arrives
- **THEN** the view is not yanked to the bottom; new messages re-anchor to the bottom only when already there (`GotoBottom()` after each update)

#### Scenario: Click-drag selects and copies
- **WHEN** the user drags over the transcript and releases
- **THEN** a reverse-video highlight is drawn while dragging, and on release the selected text is copied to the clipboard via OSC 52 and the OS clipboard directly, with a "Copied …" confirmation row
- **AND** selections are char-precise, span multiple lines, auto-scroll past the viewport edge, and strip styling from the copied text, as implemented in `internal/tui/selection.go`

#### Scenario: Arrow keys remain input recall
- **GIVEN** mouse capture is on
- **WHEN** the user presses Up/Down
- **THEN** the bash-style walk through previously submitted messages (and queued-message editing) handles them exclusively; scrolling never reaches them

#### Scenario: Toggling mouse capture
- **WHEN** the user runs `/mouse off`
- **THEN** capture is opted out, handing click-drag back to the terminal's native selection at the cost of wheel scrolling (the previous default behaviour)
- **AND** `/mouse on` restores the default; Page Up/Down still scroll a page at a time

### Requirement: Model picker marks the model in use

The model picker SHALL mark the row of the model in use for the active session with `(current)`, derived from the same reference used to pre-select that row (`<provider>/<id>`, or the bare id when `provider` is empty). The marker SHALL stay visible while filtered and while the cursor is elsewhere, in both highlighted and non-highlighted row styles. With no model set, or a model absent from the gateway's list, no row SHALL be marked and the picker SHALL NOT synthesise an entry.

#### Scenario: Current model is marked
- **GIVEN** the session is using a model that appears in the picker's list
- **WHEN** the picker is opened
- **THEN** that model's row shows a `(current)` marker

#### Scenario: Marker matches the pre-selection reference
- **GIVEN** a backend that reports models as `<provider>/<id>`, or one that leaves `provider` empty
- **WHEN** the picker is opened
- **THEN** the `(current)` marker is rendered alongside the display name of the row whose qualified `<provider>/<id>` (or bare id) matches the current-model reference
- **AND** a model carries the marker exactly when it matches the pre-selection

#### Scenario: Marker survives filtering and cursor movement
- **GIVEN** the picker is open with the current model marked
- **WHEN** the user types a filter that still matches the current model, or moves the cursor to another row
- **THEN** the current model's row still shows the `(current)` marker

> **Detail:** The marker is the picker's answer to "which model am I on?", the question bare `/model` previously answered with a system message. Pre-selection alone is insufficient: it conveys the answer only while the cursor has not moved and no filter has been typed, and the picker opens straight into filter-typing mode.

#### Scenario: No model set
- **GIVEN** the session has no model set (an empty current-model reference)
- **WHEN** the picker is opened
- **THEN** no row shows a `(current)` marker

#### Scenario: Current model absent from the list
- **GIVEN** the session's model is not among the models the gateway returned
- **WHEN** the picker is opened
- **THEN** no row shows a `(current)` marker and no entry is synthesised for it

### Requirement: A pending ask is visible above the composer

While a turn is blocked on an ask, the chat view SHALL show what is being asked — the kind, the
question, and for an approval the command and directory — in a panel above the composer, without
removing the transcript, the composer or a typed draft. The panel SHALL name the agent that asks,
not the backend, because any backend implementing `AskBackend` uses the same panel.

#### Scenario: An approval is pending

- **WHEN** an `ask` event of kind `approval` arrives
- **THEN** the panel names the agent, the command and the working directory and lists the keys
  that answer it
- **AND** the composer is still visible with whatever the user had typed

#### Scenario: A clarify is pending

- **WHEN** an `ask` event of kind `clarify` arrives
- **THEN** its questions are answered in the question panel, with the same keys, steps and
  multi-selection as gateway questions
- **AND** a question with choices also offers a typed answer

#### Scenario: A password or secret is requested

- **WHEN** an `ask` event of kind `sudo` or `secret` arrives
- **THEN** the panel shows a masked field with the command, or the prompt and where the value is
  stored
- **AND** the field takes keys only while the composer is empty and after the key hold

### Requirement: The ask is answered with one key, and the draft survives

The panel SHALL own only its own keys, and only while the composer is empty, so a typed message is
never consumed by an answer.

#### Scenario: Allowing an approval

- **WHEN** the panel shows an approval and the composer is empty and the user presses `y`
- **THEN** the answer `allow-once` is sent, the panel closes, and the transcript records
  `answered: allow once`
- **AND** pressing `a` is available only when the payload offers an always option

#### Scenario: Denying

- **WHEN** the user presses `n` or `esc` on an approval
- **THEN** the answer `deny` is sent and the panel closes

#### Scenario: A draft is not eaten

- **WHEN** the composer holds text and the user presses `y`, `n` or `a`
- **THEN** the draft is unchanged and no answer is sent until the composer is empty

#### Scenario: Answering a clarify

- **WHEN** the panel shows a clarify with choices and the user presses `2`
- **THEN** the second choice is sent as the answer
- **AND** with no choices, typed text plus `enter` is the answer, and `esc` sends an empty answer

### Requirement: The transcript records what was answered

Every answered ask SHALL leave a single line in the transcript naming the answer, so a reader can
tell what the agent was allowed to do without replaying the panel.

#### Scenario: After the answer

- **WHEN** the user answers an ask
- **THEN** one line records it (`answered: allow once`, `answered: deny`, or the clarify answer)
- **AND** the panel is gone and the spinner state is unchanged

### Requirement: Esc in an idle chat goes back

When the chat has no response in progress, no active routine and no cron transcript open, `Esc`
SHALL return to the agent picker through the navigation gate. With a response in progress or a
routine active, `Esc` SHALL keep its existing meaning (see "Input key bindings").

#### Scenario: Esc with nothing in flight goes back
- **GIVEN** the chat has no response in progress and no active routine
- **WHEN** the user presses Esc
- **THEN** the view returns to the agent picker through the navigation gate

#### Scenario: Esc still cancels a reply first
- **GIVEN** a response is in progress
- **WHEN** the user presses Esc
- **THEN** the response is cancelled and the chat stays open

### Requirement: The header's usage block degrades on a narrow terminal

When the header is too narrow for the full right-hand usage block, the renderer SHALL fall back
to a compact form, then to the percentage alone, before truncating the left-hand title, and SHALL
omit the block only when not even the percentage fits.

#### Scenario: A narrow header keeps a shorter usage block
- **GIVEN** a header too narrow for the full context-usage block
- **WHEN** the header is rendered
- **THEN** a compact form or the percentage alone is shown instead of dropping the block

### Requirement: List screens render one hint line of their own

Each list screen (agent picker, sessions, model picker, connections, crons, routines) SHALL render
a single hint line built from its own actions, word-wrapped to the view width, instead of the list
widget's key footer. The list SHALL be sized from the rows the screen's banner and hint occupy, so
the hint line stays on screen at 80x24. While a list's filter input has the keys, the hint SHALL
describe the filter (type, `enter` picks, `esc` clears) instead of the screen's actions.

#### Scenario: The hint fits an 80x24 terminal
- **GIVEN** the agent picker at 80x24 with more agents than rows
- **WHEN** the view renders
- **THEN** the hint line is the last visible block and is not cut off

#### Scenario: Filtering changes the hint
- **GIVEN** the session browser
- **WHEN** the user presses `/`
- **THEN** the hint describes typing, `enter` and `esc` for the filter

### Requirement: List screens quit with q only

On a list screen, `q` SHALL quit when the host allows exit keys, and the hint line SHALL show
`q: quit` while it does. `Esc` SHALL NOT quit from a list screen, so it can mean "back". When the
host passes `DisableExitKeys`, no list key SHALL quit and the hint SHALL NOT offer one. While a
filter has the keys, `q` SHALL be filter text.

#### Scenario: q quits from the agent picker on the CLI
- **GIVEN** the CLI on the agent picker
- **WHEN** the user presses `q`
- **THEN** the program quits

#### Scenario: Esc does not quit
- **GIVEN** the CLI on the agent picker
- **WHEN** the user presses Esc
- **THEN** the program does not quit

#### Scenario: A host that disables exit keys
- **GIVEN** a host running with `DisableExitKeys`
- **WHEN** the agent picker renders and the user presses `q`
- **THEN** the hint line offers no quit and the program does not quit

### Requirement: Model picker rows

The model picker SHALL render one row per model, with the qualified `<provider>/<id>` reference
dimmed beside the display name and omitted when it repeats the name. Duplicate models SHALL be
listed once. The picker SHALL show its rows as soon as it opens, before anything is typed, and its
page indicator SHALL read as a count (`1/12`).

#### Scenario: Rows on open
- **GIVEN** a backend that returns models
- **WHEN** the picker opens
- **THEN** the model rows are visible without typing a filter

#### Scenario: A model whose id is its name
- **GIVEN** a model whose display name equals its id
- **WHEN** the picker renders it
- **THEN** the id is printed once

### Requirement: The composer uses the terminal's cursor

The chat composer SHALL place the terminal's own cursor on the input instead of drawing a virtual
one, so exactly one cursor is visible. The cursor position SHALL be computed from the same region
order the chat view renders.

#### Scenario: One cursor in the input box
- **GIVEN** the chat view with a focused composer
- **WHEN** it renders
- **THEN** the textarea draws no virtual cursor
- **AND** the terminal cursor is on the first row inside the input box

### Requirement: Gateway approvals are answered from the ask panel

The chat view SHALL show each exec or plugin approval of its session in the ask panel, naming what
is asked: the command, directory and any gateway warning for exec; the title, description, tool,
plugin and severity for a plugin. Approvals carrying no session key SHALL be shown too. The
transcript line recording an answer SHALL name the request answered.

#### Scenario: Exec approval requested

- **WHEN** `exec.approval.requested` arrives for the chat's session
- **THEN** the panel shows the command, its directory and the keys for the allowed decisions

#### Scenario: Answered while the user is on another view

- **GIVEN** the user has opened another view from the chat
- **WHEN** an approval is requested or resolved
- **THEN** the chat reflects it on return

### Requirement: Only the allowed decisions are offered

The panel SHALL offer `y` (allow once), `a` (allow always) and `n`/Esc (deny) only for the
decisions the request allows, and SHALL send no other decision. A key whose decision is not
allowed SHALL NOT fall back to a different one.

#### Scenario: Allow always not allowed

- **GIVEN** an approval allowing `allow-once` and `deny`
- **WHEN** the user presses `a`
- **THEN** nothing is sent and the approval stays on screen

### Requirement: Questions queue instead of replacing each other

A question arriving while another is on screen SHALL wait behind it. Answering or closing the one
on screen SHALL show the next, and the panel SHALL say how many are waiting. No question SHALL be
answered without a key press.

#### Scenario: Two approvals pending

- **GIVEN** an approval on screen
- **WHEN** a second one is requested
- **THEN** the first stays on screen and the panel reports one more waiting

#### Scenario: Hermes asks queue too

- **GIVEN** a Hermes ask on screen
- **WHEN** another Hermes ask arrives
- **THEN** it is shown after the first is answered or withdrawn

### Requirement: Answer keys are held when a question appears under the user's fingers

The panel SHALL swallow its answer keys for a short period after a gateway approval appears and
after any question is promoted from the queue. While a `(y/n)` confirmation is waiting, the panel
SHALL take no keys.

#### Scenario: Double press

- **GIVEN** two queued approvals
- **WHEN** the user presses `y` twice in quick succession
- **THEN** only the first is allowed and the second stays on screen

### Requirement: Approvals of other sessions are announced, not answered

An approval raised by a different session SHALL NOT be answerable in this chat. While any is
pending, the chat SHALL show a line naming that session.

#### Scenario: Another session is waiting

- **WHEN** an approval is requested for a different session
- **THEN** the line names that session and no key answers it

### Requirement: Pending approvals are loaded on opening and after reconnecting

The chat view SHALL list pending approvals when it opens and after the gateway connection is
restored, and SHALL drop those it held that the gateway no longer reports.

#### Scenario: Approval raised while disconnected

- **GIVEN** an approval was requested while the connection was down
- **WHEN** the connection is restored
- **THEN** it appears in the panel

#### Scenario: Resolved while disconnected

- **GIVEN** an approval on screen
- **WHEN** it is resolved while the connection is down and the list no longer reports it
- **THEN** the panel closes it

### Requirement: An approval that ends elsewhere closes

The panel SHALL close an approval when `exec.approval.resolved`, `plugin.approval.resolved` or the
corresponding `removed` event names it, or when it expires, and SHALL record why if it was on
screen. A later event or list entry SHALL NOT revive it.

#### Scenario: Resolved from another client

- **GIVEN** an approval on screen
- **WHEN** another client denies it
- **THEN** the panel closes and the transcript records that it was resolved elsewhere

#### Scenario: Expired

- **GIVEN** an approval on screen
- **WHEN** its expiry passes
- **THEN** the panel closes and the transcript records that it expired

### Requirement: A failed answer is not lost

If resolving fails, the approval SHALL return to the panel with the error shown. If the gateway
reports it no longer pending, the transcript SHALL state that the answer was not applied.

#### Scenario: Gateway unreachable

- **WHEN** resolving fails with a transport error
- **THEN** the approval is on screen again

#### Scenario: Someone else answered first

- **WHEN** resolving reports `backend.ErrApprovalGone`
- **THEN** the transcript states the answer was not applied

### Requirement: A long approval request can be read in full

When the requested command or detail does not fit the panel, the panel SHALL show its beginning
and end with the number of hidden lines, and the whole text SHALL be written to the transcript.

#### Scenario: Very long command

- **WHEN** an approval's command wraps to more lines than the panel shows
- **THEN** the transcript holds the whole command

### Requirement: Gateway questions are answered from the ask panel

A pending question request of the chat's session SHALL appear in the ask panel, one question at a
time with its position when there are several, showing each option's label and description. The
user SHALL be able to choose one option, or several where the question allows it, or type an
answer where the question has no options or accepts a custom one. All answers SHALL be submitted
together after the last question. Gateway-supplied text SHALL have control and format characters
spelled out.

#### Scenario: Several questions

- **GIVEN** a request with two questions
- **WHEN** the user answers the first
- **THEN** the second is shown and nothing is sent until it too is answered

#### Scenario: Custom answer

- **GIVEN** a question that accepts a custom answer
- **WHEN** the user chooses `Other…`, types text and presses enter
- **THEN** that text is the answer

### Requirement: Question panel keys

The user SHALL be able to return to an earlier question and to skip the whole request with esc.
The panel SHALL take keys and pastes only while the composer is empty and no `(y/n)`
confirmation is waiting, for secret questions too, and SHALL otherwise say what to do first.
Keys and pastes SHALL be held briefly when a question appears and when the composer or a
confirmation hands it the keyboard. While a secret question holds them, each swallowed input
SHALL restart the hold.

#### Scenario: Skip

- **WHEN** the user presses esc on the options
- **THEN** the request is skipped and the transcript says so

#### Scenario: Secret asked while a draft is typed

- **GIVEN** a draft in the composer and a secret question
- **WHEN** the user types, pastes or presses enter
- **THEN** the input goes to the composer and the panel says to send or clear the draft

#### Scenario: Draft sent while a secret is asked

- **GIVEN** a secret question waiting behind a draft
- **WHEN** the user sends the draft and at once presses enter or pastes again
- **THEN** nothing reaches the masked field and nothing is submitted

### Requirement: Secret answers stay out of everything Lucinate keeps

A secret question SHALL be typed into a masked field, naming where the gateway will store the
value. The value SHALL NOT appear in the screen output, transcript, composer, input history,
recordings, exports or debug log, including in error text reported after a failed answer. While
the field has the keyboard, pastes SHALL go to it and never to the composer; a paste made while a
`(y/n)` confirmation waits on an empty composer SHALL go to neither. A multi-line paste SHALL be
refused.

#### Scenario: Typing and pasting a secret

- **GIVEN** a secret question and an empty composer
- **WHEN** the user types or pastes the value and presses enter
- **THEN** the value is sent to the gateway and appears nowhere else

#### Scenario: Failed answer

- **WHEN** submitting a secret fails with an error that quotes the value
- **THEN** the reported error omits it and the question is asked again with an empty field

### Requirement: Question lifecycle follows the gateway

Pending questions SHALL be listed when a chat opens and after a reconnect. A question answered,
skipped, expired or no longer listed SHALL leave the panel, with a transcript line saying why
when it was on screen. An answer refused because the question had ended SHALL be reported as not
applied; any other failure SHALL bring the question back with its answers, except secrets.
Questions of another session SHALL be announced and not answerable.

#### Scenario: Answered elsewhere

- **WHEN** another client answers the question on screen
- **THEN** the panel closes and the transcript says it was answered elsewhere

#### Scenario: Expired

- **WHEN** the gateway reports the question expired
- **THEN** the panel closes and the transcript says it expired

#### Scenario: Restored after reconnect

- **GIVEN** a question raised while the connection was down
- **WHEN** the connection is restored
- **THEN** the question is shown

### Requirement: Pending Hermes asks are shown again

The chat SHALL load the session's pending asks after its history and after reconnecting, and SHALL
hold answer keys when a restored ask appears.

#### Scenario: Reconnect

- **GIVEN** an ask already on screen
- **WHEN** the connection is restored and the ask is still pending
- **THEN** it is shown once, keeping what had been answered

#### Scenario: Restored approval

- **WHEN** a restored approval appears
- **THEN** a `y` pressed during the key hold sends nothing
