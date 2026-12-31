# Slash Commands delta

## ADDED Requirements

### Requirement: /permissions shows the session permission mode

`/permissions` with no argument SHALL read the current session's permission mode from the backend
and report it with the accepted arguments. A session without an override SHALL be reported as
`default`.

#### Scenario: Session with an override
- **GIVEN** a session whose permission mode is `guarded`
- **WHEN** the user submits `/permissions`
- **THEN** a system message reports `Permission mode: guarded`
- **AND** it lists `read-only`, `guarded`, `workspace`, `full` and `default`

#### Scenario: Session without an override
- **GIVEN** a session with no permission mode set
- **WHEN** the user submits `/permissions`
- **THEN** a system message reports `Permission mode: default`

### Requirement: /permissions changes the session permission mode

`/permissions <mode>` SHALL set the current session's permission mode to `read-only`, `guarded`,
`workspace` or `full`, and `/permissions default` SHALL remove the override. Any other argument
SHALL be rejected without a backend call.

#### Scenario: Setting a mode
- **WHEN** the user submits `/permissions read-only`
- **THEN** the session is patched to `read-only`
- **AND** a system message confirms the new mode

#### Scenario: Returning to the default
- **WHEN** the user submits `/permissions default`
- **THEN** the session's override is removed

#### Scenario: Unknown mode
- **WHEN** the user submits `/permissions everything`
- **THEN** an error system message lists the accepted arguments
- **AND** nothing is sent to the backend

### Requirement: Raising a session to full access requires confirmation

`/permissions full` SHALL prompt for y/n and SHALL patch the session only on `y` or `yes`.

#### Scenario: Confirmed
- **WHEN** the user submits `/permissions full` and answers `y`
- **THEN** the session is patched to `full`

#### Scenario: Declined
- **WHEN** the user submits `/permissions full` and answers anything else
- **THEN** nothing is sent to the backend

### Requirement: Permission mode refusals are shown as returned

The system SHALL show the gateway's own error when it refuses to read or change the permission
mode, and SHALL leave the displayed mode unchanged.

#### Scenario: Missing scope
- **GIVEN** a connection without `operator.admin`
- **WHEN** the user confirms `/permissions full`
- **THEN** an error system message contains the gateway's `missing scope: operator.admin`
- **AND** the header keeps the previous mode

### Requirement: /permissions arguments tab-complete

The argument of `/permissions` SHALL tab-complete over the accepted arguments on connections that
support permission modes.

#### Scenario: Completing a mode
- **GIVEN** an OpenClaw connection
- **WHEN** the user types `/permissions w` and presses Tab
- **THEN** the input reads `/permissions workspace`

## MODIFIED Requirements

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
| `/permissions` | Show the session permission mode — **OpenClaw only** |
| `/permissions <mode>` | Set the session permission mode, or `default` to remove the override — **OpenClaw only** |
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
- **WHEN** the user submits `/crons`, `/cron <name>`, `/permissions`, `/stats`, or `/think`
- **THEN** a "not available on this connection" system message is rendered

#### Scenario: /rooms on a connection without rooms
- **GIVEN** a connection whose backend does not host rooms
- **WHEN** the user submits `/rooms`
- **THEN** a "not available on this connection" system message is rendered
- **AND** no rooms connection is opened

#### Scenario: Alias resolves to canonical command
- **WHEN** the user submits `/config`
- **THEN** it behaves identically to `/settings`, emitting `showConfigMsg{}`
