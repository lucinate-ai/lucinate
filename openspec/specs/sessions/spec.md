# Sessions Specification

## Purpose

A session is the unit of conversation between lucinate and an agent: it is created when a user picks an agent, restored deterministically on restart, browsed and managed from within the TUI, and fed by a queue that keeps fast typing from dropping messages. This spec covers the session lifecycle, the session browser, the compact and reset commands, and message queueing — including deterministic session keys, one-shot and launch-time overrides, and the async history and stats loads.

## Requirements

### Requirement: Session creation and deterministic keys

Picking an agent (see the `agents` spec) SHALL create a session by calling `client.CreateSession(agentID, key)` and passing the returned `sessionKey` to `newChatModel()`. The key SHALL prefer the agent's external-messaging conversation (see `Messaging-conversation default session`), else SHALL fall back to the deterministic default: `MainKey` for the connection's default agent, the literal `"main"` otherwise. One-shot `app.Send` (`lucinate send`) SHALL reuse this default-key rule.

#### Scenario: Picking an agent creates a session
- **WHEN** the user selects an agent in the agent picker
- **THEN** `client.CreateSession(agentID, key)` is called and the returned `sessionKey` is passed to `newChatModel()`

#### Scenario: Opening an agent prefers its messaging conversation
- **GIVEN** an agent with an external-messaging direct conversation
- **WHEN** the user opens the agent from the picker or the in-chat `/agent` switch
- **THEN** the session key is the messaging conversation's key, so the conversation and its history are resumed

#### Scenario: Deterministic restore on restart
- **GIVEN** an agent with no external-messaging conversation
- **WHEN** its session is created
- **THEN** the key falls back to `MainKey` for the default agent, or the literal `"main"` (derived from the agent ID) otherwise
- **AND** the same session is restored on restart

#### Scenario: One-shot dispatch lands on the same conversation
- **WHEN** `app.Send` (`lucinate send`) creates a session
- **THEN** it prefers the same messaging conversation, otherwise uses `MainKey` for the default agent and the literal `"main"` for any other agent
- **AND** the dispatch lands on the same conversation as picking the agent interactively ("open the picker, pick the agent, hit enter")

> **Detail:** See the `one-shot` spec for the full one-shot lifecycle.

### Requirement: Session key override from the chat launcher

`lucinate chat --session <key>` SHALL override the default key at the picker's `CreateSession` site, beating the messaging-conversation default as well as the literal `"main"` and `MainKey`. When the override is present the messaging-conversation lookup SHALL be skipped entirely. The override SHALL be one-shot — cleared once consumed so a follow-up agent pick on the same picker does not keep landing on the original key. See the `chat-launch` spec.

#### Scenario: Explicit session key beats the defaults
- **GIVEN** `lucinate chat --session <key>`
- **WHEN** the `viewSelect` block of `update` consumes `AppModel.initialSession`
- **THEN** the supplied key is used instead of the messaging-conversation default, the literal `"main"`, or `MainKey`

#### Scenario: Override skips the messaging lookup
- **GIVEN** `lucinate chat --session <key>`
- **WHEN** the agent is picked
- **THEN** the messaging-conversation lookup is not performed

#### Scenario: Override is cleared after use
- **GIVEN** a session-key override has been consumed
- **WHEN** the user picks another agent on the same picker
- **THEN** the override is not reused and the normal default (messaging conversation, else `"main"`/`MainKey`) applies

### Requirement: Async history and stats load on chat init

On `chatModel.Init()`, the system SHALL run two async commands in parallel:

- `loadHistory()` — fetches the last N messages from the gateway (`client.SessionHistory()`), strips `System:` lines (see the `message-rendering` spec, history cleanup), and populates the viewport.
- `loadStats()` — fetches token usage and cost via `client.SessionUsage()` for the header bar.

History depth (N) SHALL be configurable; see the `chat-ux` spec (history depth).

#### Scenario: History and stats load in parallel

- **WHEN** `chatModel.Init()` runs
- **THEN** `loadHistory()` and `loadStats()` are dispatched in parallel

#### Scenario: History is fetched, cleaned, and rendered

- **WHEN** `loadHistory()` runs
- **THEN** it fetches the last N messages via `client.SessionHistory()`, strips `System:` lines, and populates the viewport

#### Scenario: Stats load the header bar

- **WHEN** `loadStats()` runs
- **THEN** it fetches token usage and cost via `client.SessionUsage()` for the header bar

### Requirement: Session browser

`/sessions` SHALL emit `showSessionsMsg{}` to navigate to the sessions view (`sessionsModel`). The model SHALL call `client.SessionsList(agentID)` and parse the response into `sessionItem` values grouped into two lists: **Conversations** (regular sessions) and **Scheduled** (sessions whose key contains `:cron:`). Both lists SHALL be sorted by `updatedAt` descending. Selecting a session SHALL return `sessionSelectedMsg` and construct a new `chatModel` with the chosen key, loading its history.

#### Scenario: Opening the session browser

- **WHEN** the user runs `/sessions`
- **THEN** `showSessionsMsg{}` navigates to the sessions view (`sessionsModel` in `internal/tui/sessions.go`), which calls `client.SessionsList(agentID)` and parses the response into `sessionItem` values

#### Scenario: Sessions grouped and sorted

- **WHEN** the sessions list is built
- **THEN** regular sessions appear under Conversations and sessions whose key contains `:cron:` appear under Scheduled
- **AND** both lists are sorted by `updatedAt` descending

> **Detail:** `:cron:` keys are used by scheduled/automated agents.

#### Scenario: Selecting a session opens its chat

- **WHEN** the user selects a session
- **THEN** `sessionSelectedMsg` is returned and a new `chatModel` is constructed with the chosen key, loading its history

### Requirement: Session browser back returns to the opening chat

Pressing Esc in the sessions browser SHALL return to the chat that opened it while that chat is
still the active chat. When the active chat was created by selecting a session in this browser,
Esc SHALL return to the agent picker instead, so Esc in the chat and Esc in the browser cannot
bounce the user between them.

#### Scenario: No session selected
- **GIVEN** the sessions browser was opened from the chat via `/sessions` and no session has been selected
- **WHEN** the user presses Esc in the browser
- **THEN** that chat is shown again

#### Scenario: A session was selected
- **GIVEN** the user selected a session in the browser, opening a new chat, and then used the new chat's back action to return to the browser
- **WHEN** the user presses Esc in the browser
- **THEN** the agent picker is shown
- **AND** the new chat is not shown again

### Requirement: Compact command

`/compact` SHALL use the confirmation pattern (see the `commands` spec) before taking action. It SHALL call `backend.SessionCompact()` to summarise older messages and reduce token usage — server-side on OpenClaw, locally on the OpenAI-compatible backend. While in flight a pending `Compacting session…` row with the streaming spinner SHALL be shown. On success it SHALL be replaced in place with `Session compacted.`; the smaller context SHALL be picked up on the next chat send.

#### Scenario: Compact confirmed and run server-side

- **GIVEN** an OpenClaw backend
- **WHEN** the user confirms `/compact`
- **THEN** `backend.SessionCompact()` runs the pass server-side while a pending `Compacting session…` row with the streaming spinner is shown

#### Scenario: Compact run locally on the OpenAI-compatible backend

- **GIVEN** the OpenAI-compatible backend
- **WHEN** `/compact` runs
- **THEN** the pass runs locally as a streaming `POST /v1/chat/completions` against the agent's configured model

> **Detail:** See the `backend-openai` spec (compaction) for the local pass. The pending row is shown by the confirmation handler.

#### Scenario: Compact succeeds

- **WHEN** the compaction pass completes successfully
- **THEN** the placeholder is replaced in place with `Session compacted.`
- **AND** the smaller context is picked up on the next chat send

### Requirement: Reset command

`/reset` SHALL use the confirmation pattern (see the `commands` spec) before taking action. It SHALL permanently remove the session via `backend.SessionDelete()`, then immediately create a replacement via `backend.CreateSession()`, showing a pending `Clearing session…` row with the spinner meanwhile. On success `sessionClearedMsg{newSessionKey}` SHALL be returned and the chat model SHALL reinitialise with empty history; on error the placeholder SHALL be replaced in place with the error.

#### Scenario: Reset deletes and replaces the session

- **WHEN** the user confirms `/reset`
- **THEN** `backend.SessionDelete()` permanently removes the session and `backend.CreateSession()` immediately creates a replacement while a pending `Clearing session…` row with the spinner is shown

#### Scenario: Reset succeeds

- **WHEN** the reset round-trip completes successfully
- **THEN** `sessionClearedMsg{newSessionKey}` is returned and the chat model reinitialises with an empty history

#### Scenario: Reset fails

- **WHEN** the reset round-trip errors
- **THEN** the placeholder is replaced in place with the error

### Requirement: Message queueing while a response is in flight

While `m.sending == true` (a response is in flight), new user input SHALL be appended to `m.pendingMessages []string` rather than sent immediately. After each response, `drainQueue()` (in `chat.go`) SHALL dequeue the first pending message, if any, and send it as if freshly typed, and SHALL refresh history once the queue is fully drained. Local (`!`) and remote (`!!`) exec results SHALL also trigger queue draining. See the `shell-execution` spec.

#### Scenario: Input queued during a response

- **GIVEN** `m.sending == true`
- **WHEN** the user submits new input
- **THEN** it is appended to `m.pendingMessages` rather than sent immediately

> **Detail:** Queueing prevents messages from being dropped when the user types quickly.

#### Scenario: Queue drained after a response

- **WHEN** a response completes and `drainQueue()` runs
- **THEN** the first pending message is dequeued and sent as if freshly typed (including command detection, skill prepend, etc.)
- **AND** history is refreshed once the queue is fully drained

#### Scenario: Exec results trigger draining

- **WHEN** a local (`!`) or remote (`!!`) exec result arrives
- **THEN** it triggers queue draining

### Requirement: Pre-seeded queue from the chat launcher

`lucinate chat <message>` SHALL pre-seed the same queue: `newChatModel` appends the supplied text to `pendingMessages` at construction time, and the `historyLoadedMsg` handler SHALL return `m.drainQueue()` once the scrollback has rendered — so the user turn appears after the loaded history, matching what a human typing the same message would see. See the `chat-launch` spec.

#### Scenario: Launch message appears after loaded history

- **GIVEN** `lucinate chat <message>`
- **WHEN** `newChatModel` is constructed
- **THEN** the supplied text is appended to `pendingMessages`
- **AND** the `historyLoadedMsg` handler returns `m.drainQueue()` once the scrollback has rendered, so the user turn appears after the loaded history

### Requirement: Messaging-conversation default session

When opening an agent, the system SHALL prefer the user's external-messaging conversation with it (e.g. a Telegram DM) over the `"main"`/`MainKey` default, chosen by `backend.PickMessagingSessionKey` from `sessions.list` structured fields, never by parsing the opaque key. Only `direct` conversations with a channel and peer qualify; the newest SHALL win. This SHALL apply at the picker, `/agent`, and `lucinate send`. On error or no match it SHALL fall back to `MainKey`/`"main"` without blocking.

#### Scenario: Telegram DM preferred over a blank main session
- **GIVEN** an agent whose activity is a Telegram direct conversation
- **WHEN** the user opens the agent
- **THEN** `CreateSession` is called with the messaging conversation's key and that conversation is resumed

#### Scenario: Structured fields, not the opaque key
- **WHEN** a candidate session is evaluated for the messaging default
- **THEN** its channel, direct/group kind, and peer identity are read from the `channel`/`kind`/`origin`/`deliveryContext` fields
- **AND** the opaque session key is not parsed

#### Scenario: Only one-to-one messaging conversations qualify
- **WHEN** a candidate session is evaluated for the messaging default
- **THEN** it qualifies only if it is a one-to-one (`direct`) conversation carrying both a messaging channel and a peer identity

#### Scenario: Rule applies at every open-agent site
- **WHEN** an agent is opened from the agent picker, the in-chat `/agent` switch, or one-shot `lucinate send`
- **THEN** the messaging-conversation default applies

#### Scenario: Most recent messaging conversation wins
- **GIVEN** an agent with more than one messaging direct conversation
- **WHEN** the default session is chosen
- **THEN** the most-recently-updated conversation is used

#### Scenario: Fall back when there is no messaging conversation
- **GIVEN** an agent with no qualifying messaging conversation, or a failing `sessions.list`
- **WHEN** the default session is chosen
- **THEN** the system falls back to `MainKey` for the default agent or the literal `"main"` otherwise
- **AND** opening the agent is not blocked

### Requirement: Session rows show a title and an age

Each session browser row SHALL show the session's title and how long ago it was updated
(`<title> · 2h ago`), with a dim preview line cut on rune boundaries. The raw session key SHALL
appear only on the selected row.

#### Scenario: A row shows title and age
- **GIVEN** a session titled "Plan the release" updated two hours ago
- **WHEN** the browser renders its row
- **THEN** the row reads `Plan the release · 2h ago` with the preview beneath it
- **AND** the session key is shown only when the row is selected

### Requirement: The session browser filters over title and preview

`/` SHALL open a filter over each session's title and preview, and `enter` SHALL pick the
highlighted session in one keystroke while the filter is open.

#### Scenario: Filtering by preview
- **GIVEN** the session browser
- **WHEN** the user presses `/` and types a word from a session's preview
- **THEN** that session is listed

### Requirement: A session row says where the session came from

The session browser SHALL show the source the gateway reports for a session, without inventing one
when the gateway reports none.

#### Scenario: A row with a source

- **WHEN** the gateway lists a session with `source: "bot_room"`
- **THEN** the session's row shows `bot_room · 2h ago` (the source as a dim tag before the relative
  time)

#### Scenario: A row with no source

- **WHEN** the gateway lists a session whose `source` is absent or empty
- **THEN** the row shows only the relative time, with no separator or placeholder tag

#### Scenario: The source survives the mapping

- **WHEN** `session.list` returns rows carrying `source`
- **THEN** `SessionsList` returns that value unchanged in the session-browser row

### Requirement: The session filter matches a source

The session browser's `/` filter SHALL match a session's source as well as its title, preview and
model, so a user can narrow the list to one kind of session without a new key binding. The match is
the browser's existing fuzzy match, not an exclusive filter: a query naming a source surfaces that
source's sessions at the top of the list.

#### Scenario: Filtering by source

- **WHEN** the user types `/cli` in the session browser
- **THEN** sessions whose source is `cli` are matched and rank at the top of the list
- **AND** the query is matched the same fuzzy way as a title, so a row whose other text happens to
  contain the letters is not dropped from the list

#### Scenario: Filtering by title still works

- **WHEN** the user types a fragment of a session's title
- **THEN** that session is listed, whether or not its source matches the query

### Requirement: Esc clears the session filter before going back

Pressing Esc while the session browser list is filtered SHALL clear the filter and keep the
browser open.

#### Scenario: A filter is being typed
- **GIVEN** the filter input is focused in the sessions browser
- **WHEN** the user presses Esc
- **THEN** the filter is cleared and the browser stays open

#### Scenario: A filter has been applied
- **GIVEN** the list is narrowed by an applied filter
- **WHEN** the user presses Esc
- **THEN** the full list is shown again
- **AND** the next Esc leaves the browser
