# Message Rendering Specification

## Purpose

Define how chat messages are displayed in the TUI: the role each message carries and its visual treatment, the conventions that keep injected content out of restored history, conditional markdown rendering of assistant replies, the ephemeral tool-activity strip that keeps tool calls off the message list, the streaming placeholder, and the queued-message footer. Together these rules keep the transcript readable and its reading order intuitive while the agent streams a turn.

## Requirements

### Requirement: Message roles and their display

Each chat message SHALL carry a role that determines how it is displayed in the TUI. The system SHALL support the roles `user` (shown right-aligned), `assistant` (rendered as markdown via Glamour), `system` (local-only notices in a muted style, never sent to the gateway), and `separator` (a dim divider between restored history and a new turn, labelled with a relative time).

Tool calls SHALL NOT be message rows; see the tool-activity strip requirement.

#### Scenario: User message right-aligned

- **WHEN** a message with role `user`, sent by the local user, is displayed
- **THEN** it is shown right-aligned

#### Scenario: Assistant reply rendered as markdown

- **WHEN** a message with role `assistant`, returned by the agent, is displayed
- **THEN** it is rendered as markdown via Glamour

#### Scenario: System notice is local-only

- **GIVEN** a message with role `system` (an error, status, or command output notice)
- **THEN** it is shown in a muted style
- **AND** it is never sent to the gateway

#### Scenario: Separator labelled with relative time

- **WHEN** a dim `separator` divider row is inserted between restored history and a new turn
- **THEN** it is labelled with the relative time of the most recent restored message (e.g. `Resumed from 2h ago`) via `formatSeparatorLabel`, using the `timestampMs` field on `chatMessage` (which carries the unix-ms)

#### Scenario: Tool calls kept out of the message rows

- **WHEN** the agent invokes a tool
- **THEN** no message row is added; the call is tracked separately and rendered in the ephemeral tool-activity strip above the input

### Requirement: Hiding injected content from restored history

Content sent to the gateway inside a user message MUST NOT be shown in local history when loaded back. Two conventions SHALL be used, and both strippers SHALL be applied to user messages on history reload:

- each `System:` block line SHALL be prefixed `System: ` (or `System (<qualifier>): `);
- `expandSkillReferences()` SHALL produce a `Please use the following skill(s):` preamble plus `<local-agent-skill name="…">` blocks, which `stripLocalAgentSkillBlocks()` SHALL elide (inclusive).

#### Scenario: System-prefixed lines removed on reload

- **GIVEN** a user message whose lines are prefixed `System: ` or `System (<qualifier>): ` (a gateway-rewritten variant, e.g. `System (untrusted):`)
- **WHEN** history is reloaded
- **THEN** `stripSystemLines()` in `internal/tui/history.go` removes the matching lines, recognised by `isSystemLine()` in both forms

#### Scenario: Skill catalog uses the System: prefix

- **WHEN** the **skill catalog** is prepended to the first user message of a session (see the `skills` and `backend-openclaw` specs)
- **THEN** `prefixAllLines()` in `internal/tui/skills.go` prefixes each line with `System: `

```
System: Available agent skills (activate with /skill-name):
System:   - review: Perform a code review
```

#### Scenario: Skill envelope elided on reload

- **GIVEN** a user message containing the `Please use the following skill(s):` preamble followed by one or more `<local-agent-skill name="…">…</local-agent-skill>` blocks, produced by `expandSkillReferences()` in `internal/tui/skills.go`
- **WHEN** history is reloaded
- **THEN** `stripLocalAgentSkillBlocks()` in `internal/tui/history.go` elides the preamble line and every block inclusive

> **Detail:** Both conventions carry content the agent must see but the local transcript should not. The envelope is produced when the user invokes a skill, either as `/review` alone or mid-prose as `use /review on x`. See the `skills` spec for the full payload shape and substitution rules.

### Requirement: Conditional markdown rendering of assistant messages

Assistant messages SHALL be conditionally rendered with Glamour. `looksLikeMarkdown()` in `internal/tui/history.go` SHALL check for code fences, bold markers, pipe tables, list prefixes, headings, and numbered lists; if none are found the text SHALL be shown as plain text. The Glamour renderer SHALL be created in `setSize()` with a wrap width of the terminal width minus 4. `wordWrap()` in `render.go` SHALL be applied after rendering and SHALL preserve lines containing box-drawing characters.

#### Scenario: Short plain reply not rendered as markdown

- **GIVEN** an assistant message with none of code fences, bold markers, pipe tables, list prefixes, headings, or numbered lists
- **WHEN** `looksLikeMarkdown()` evaluates it
- **THEN** it is shown as plain text, avoiding unwanted paragraph indentation on short replies

#### Scenario: Table borders preserved on wrap

- **WHEN** `wordWrap()` runs after rendering, with the Glamour wrap width set to the terminal width minus 4
- **THEN** lines containing box-drawing characters (table borders) are preserved and not split

### Requirement: Tool-activity strip

When the agent invokes a tool, the system SHALL show it in an ephemeral **activity strip** rendered directly above the input, not inline in the scrollback. The strip SHALL be driven by gateway `agent` events with `stream == "tool"` (the `tool-events` capability). Tool calls SHALL be kept **off** the message list (in `chatModel.activeTools`). The strip SHALL be cleared at the start of each turn and on error/aborted. Its height SHALL be subtracted from the viewport in `applyLayout`.

#### Scenario: Tool call rendered in the strip, not the scrollback

- **GIVEN** the agent invokes a tool, surfaced as an `agent` event with `stream == "tool"` (enabled via the `tool-events` capability declared on connect in `internal/client/client.go`)
- **WHEN** `handleAgentEvent` (`internal/tui/events.go`) receives `phase: "start"`
- **THEN** a `toolActivity{state: "running"}` is appended to `chatModel.activeTools` (a `[]toolActivity`) and shown in the strip above the input
- **AND** the `tool-events` capability is declared on connect
- **AND** the streaming assistant row is left untouched, keeping the whole turn on one row so the cumulative full-replace stays correct

#### Scenario: Tool update is a no-op

- **WHEN** `handleAgentEvent` receives `phase: "update"`
- **THEN** nothing changes; partial result streaming is deferred (see issue for expand/collapse output)

#### Scenario: Tool result flips its state

- **WHEN** `handleAgentEvent` receives `phase: "result"`
- **THEN** it finds the matching entry by `callID` and flips its state to `"success"` or `"error"`

#### Scenario: Strip cleared to avoid a stranded spinner

- **WHEN** a new turn starts (`resetToolActivity`), or the turn errors or is aborted
- **THEN** the strip is cleared so a tool left mid-run cannot strand a spinning glyph

#### Scenario: Strip height reserved in the layout

- **WHEN** `applyLayout` runs while the strip is visible
- **THEN** the strip's height (via `toolStripHeight`) is subtracted from the viewport, the same way the completion menu and notification rows reserve space

> **Detail:** An earlier design appended a `role: "tool"` message per call, which froze the streaming assistant row so each subsequent tool split the reply onto a fresh row. Because the gateway streams the whole turn's text *cumulatively* (every delta carries all text so far), that split made each post-tool row re-render everything before it — the "delta accumulation / repeated content" bug. Keeping tools out of the message list leaves the streaming assistant row intact, so the whole turn lands on one row and the cumulative full-replace is correct. The full output of a tool call is not currently rendered; only the header line is. An expand/collapse affordance similar to the official OpenClaw TUI's Ctrl+O is tracked separately.

### Requirement: Tool-activity strip line format

While a turn is in flight (or any tool is still running), the strip SHALL list each tool on its own line — a state glyph, the tool name, and a one-line argument summary. The running glyph SHALL cycle through the streaming cursor's braille spinner, then flip to `✓` on success or `✖` on error. `summariseArgs` SHALL pick a human-readable key from the args object or fall back to compact JSON, truncated to 80 runes.

#### Scenario: One line per tool while the turn is in flight

- **WHEN** a turn is in flight or any tool is still running
- **THEN** each tool is listed on its own line with a state glyph, the tool name, and a one-line argument summary

```
✓ search (query="hello world")
⠋ read (path="/big/file")
```

#### Scenario: Tool result flips its glyph

- **GIVEN** a running tool whose glyph cycles through the braille spinner shared with the streaming cursor (`⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏`)
- **WHEN** its result arrives
- **THEN** the glyph flips to `✓` on success or `✖` on error, appending a one-line message extracted from the tool result on error

#### Scenario: Argument summary key selection

- **WHEN** `summariseArgs` builds the one-line argument summary
- **THEN** it picks the first present key in priority order `command`, `path`, `file`, `filePath`, `query`, `url`, `name`, `message`, `text`, or falls back to compact JSON, truncated to 80 runes

### Requirement: Tool-activity strip overflow and idle summary

When more than `maxToolStripRows` tools have run, the oldest SHALL fold into a leading `…N earlier` line. Once the turn is idle and every tool has resolved, the strip SHALL collapse to a single summary line grouping calls by name.

#### Scenario: Oldest tools folded when the strip overflows

- **WHEN** more than `maxToolStripRows` tools have run
- **THEN** the oldest fold into a leading `…N earlier` line so the newest stay visible

#### Scenario: Strip collapses to a summary when idle

- **WHEN** the turn is idle and every tool has resolved
- **THEN** the strip collapses to a single summary line grouping calls by name, which persists until the next turn begins

```
✓ called search ×3, read ×2
✖ called fetch ×2 (1 failed)
```

### Requirement: Streaming placeholder and pending-row spinner

When the user sends a message, the system SHALL immediately append an empty assistant message with `streaming: true`. As delta events arrive, the message content SHALL be built up incrementally. If the final event arrives before any delta, the placeholder message SHALL be removed from the display.

The same spinner glyph SHALL decorate *pending system rows* (`chatMessage.pending`); the result handler SHALL clear `pending` (or replace the row entirely) once the outcome lands.

#### Scenario: Placeholder appended on send

- **WHEN** the user sends a message
- **THEN** an empty assistant message with `streaming: true` is appended immediately
- **AND** its content is built up incrementally as delta events arrive

> **Detail:** Appending the placeholder immediately ensures there is always something to animate; see the `chat-ux` spec for the streaming animation.

#### Scenario: Error before any delta removes the placeholder

- **GIVEN** an assistant placeholder is streaming
- **WHEN** the final event arrives before any delta (e.g. an error)
- **THEN** the placeholder message is removed from the display

#### Scenario: Pending system row shows a spinner

- **GIVEN** a system message with `chatMessage.pending` set (e.g. from `/compact` or `/reset`)
- **WHEN** it is rendered
- **THEN** the current spinner frame is appended after the body
- **AND** once the outcome lands the result handler clears `pending` or replaces the row entirely

> **Detail:** `/compact` and `/reset` use pending rows to give visible feedback while their actions run.

### Requirement: Queued-message footer

Messages submitted while a turn streams SHALL be held in `chatModel.pendingMessages` and rendered by `renderPendingMessages` as dim/italic `You (queued):` shadows in a fixed footer **below** the tool-activity strip, not in the transcript. `applyLayout` SHALL reserve the footer's height via `pendingHeight` and re-run whenever the queue changes. `drainQueue` SHALL dispatch queued messages in FIFO order once the in-flight turn finalises.

#### Scenario: Queued message shown as a footer shadow

- **GIVEN** a turn is streaming
- **WHEN** the user submits another message
- **THEN** it is held in `chatModel.pendingMessages` and rendered by `renderPendingMessages` as a dim/italic `You (queued):` shadow in the fixed footer below the tool-activity strip, not in the scrollable transcript

#### Scenario: Viewport reclaims rows as the queue drains

- **WHEN** the queue changes (enqueue, `drainQueue`, up-arrow recall, or cancel)
- **THEN** `applyLayout` re-runs, reserving the footer height via `pendingHeight` so the viewport reclaims the rows as the queue drains

#### Scenario: Queued messages dispatched in FIFO order

- **WHEN** the in-flight turn finalises
- **THEN** `drainQueue` dispatches each queued message in FIFO order

> **Detail:** The footer placement keeps the reading order intuitive: transcript (what happened) → tool strip (what's running) → queued shadows (what's next). Only an error notification sits lower, between the queue and the input; see the `chat-ux` spec (view region order) for the full top-to-bottom layout.

### Requirement: Text wraps by display width

Wrapped transcript and help text SHALL be measured in display columns, not bytes, so lines with
multi-byte or wide characters wrap at the right place and no word is lost or glued onto the
previous line. A single token wider than the line SHALL be broken at the boundary.

#### Scenario: Accented text wraps without losing words
- **GIVEN** a paragraph with multi-byte characters wider than the view
- **WHEN** it is wrapped
- **THEN** every word appears once and no wrapped line exceeds the width

#### Scenario: A long path is hard-broken
- **GIVEN** an absolute path longer than the view width
- **WHEN** it is wrapped
- **THEN** it is broken at the width instead of overflowing

### Requirement: The finished reply is taken from the final event

When the `final` event of a turn carries text that extends what the deltas streamed, the system
SHALL show the longer text.

#### Scenario: Last delta stops short

- **GIVEN** a streaming reply whose last delta holds only the start of it
- **WHEN** the `final` event carries the whole reply
- **THEN** the whole reply is on screen before any history refresh

#### Scenario: Final text does not extend the stream

- **GIVEN** a streaming reply
- **WHEN** the `final` event carries shorter or unrelated text
- **THEN** the streamed text stays as it is

### Requirement: Capped history messages are fetched whole

When a history load or refresh returns a user or assistant message whose text the backend marks as
capped, and the backend can fetch single entries, the system SHALL show the whole entry in place of
the capped preview.

#### Scenario: Long reply survives the post-turn refresh

- **GIVEN** a reply longer than the gateway's history cap has finished streaming
- **WHEN** the post-turn history refresh returns a capped preview with the entry's id
- **THEN** the entry is fetched and the whole reply stays on screen

#### Scenario: Reopened session shows whole messages

- **GIVEN** a session holding a long user message and a long assistant reply
- **WHEN** its history is loaded
- **THEN** both are shown whole

#### Scenario: Only tool output was capped

- **GIVEN** a history message marked capped only in its tool blocks
- **WHEN** history is loaded
- **THEN** no entry is fetched for it

### Requirement: Whole-entry fetches are bounded

The system SHALL run at most four whole-entry fetches at once, within a total budget of 30 seconds
per history load or refresh.

#### Scenario: Many capped messages

- **GIVEN** a history window with more than four capped messages
- **WHEN** it is loaded
- **THEN** no more than four fetches are in flight at any moment

### Requirement: Fetched entries are not requested again

The system SHALL reuse a fetched entry, or a definitive answer that it is unavailable, for the life
of the chat view.

#### Scenario: Refresh reuses earlier answers

- **GIVEN** a capped message whose entry was fetched
- **WHEN** a later refresh returns the same capped preview
- **THEN** the whole entry is shown without another request

#### Scenario: A failed request is retried

- **GIVEN** a fetch that failed because the request itself failed
- **WHEN** a later refresh returns the same capped preview
- **THEN** the entry is requested again

### Requirement: Unavailable entries keep a marked preview

When the whole entry cannot be obtained, the system SHALL keep the capped preview and MUST NOT
blank, drop or shorten the message.

#### Scenario: Entry too large to return

- **GIVEN** the backend answers that an entry is oversized
- **WHEN** history is shown
- **THEN** the preview is shown, marked as truncated because the full message is too large

#### Scenario: Request fails

- **GIVEN** the fetch for an entry fails
- **WHEN** history is shown
- **THEN** the preview is shown, marked as truncated because the full message could not be loaded

#### Scenario: Nothing visible is left of a user preview

- **GIVEN** a capped user preview whose visible text is entirely removed by envelope stripping
- **WHEN** its entry cannot be fetched
- **THEN** a row carrying the truncation marker is still shown

### Requirement: A refresh never shortens text on screen

When a refresh can offer only a capped preview for a message whose longer text is already on screen,
the system SHALL keep the text on screen.

#### Scenario: Fetch fails after streaming

- **GIVEN** a long reply has streamed in full
- **WHEN** the post-turn refresh returns a capped preview and the fetch fails
- **THEN** the streamed reply stays on screen
- **AND** the recording, if any, receives the streamed reply rather than the preview

#### Scenario: Streamed turn split into several entries

- **GIVEN** a turn streamed as one reply that history returns as several messages
- **WHEN** one of them can only be shown capped
- **THEN** the screen is left as it is, without repeating any part of the reply

#### Scenario: Placeholder for a streamed reply

- **GIVEN** a reply has streamed
- **WHEN** the refresh returns only the too-large placeholder for it
- **THEN** the screen is left as it is

### Requirement: A late older refresh is ignored

The system SHALL NOT merge a history refresh issued before one that has already been merged.

#### Scenario: Slow refresh finishes last

- **GIVEN** two refreshes, the older one still fetching whole entries
- **WHEN** the newer one is merged first and the older one finishes afterwards
- **THEN** the newer turn stays on screen
