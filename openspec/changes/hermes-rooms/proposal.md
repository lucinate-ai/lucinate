# Proposal

## Why

A Hermes gateway hosts rooms: durable group chats whose roster is two to six of the gateway's
profiles, each answering when the room receives a message (`groups.*` over the same WebSocket as
chat). lucinate could not open one, so the one surface where several profiles talk at once was
out of reach from the terminal.

## What Changes

- **A rooms view and `lucinate rooms` CLI.** `/rooms` lists the gateway's rooms, seats a new one
  from the gateway's profiles, and opens its transcript; `lucinate rooms list|create|send|log|
  state|approve|retry|rename|stop|disband` scripts the same surface.
- **Routing.** `@mention` follows the gateway's grammar; per-room `moderator` and `round-robin`
  modes add the mention themselves, because routing is server-side.
- **Live state.** Member rows come from `groups.state` `member_activity` (the durable log carries
  no deltas); a cancelled turn settles its row.
- **Resilience.** A dropped socket redials on exponential backoff and resumes from the transcript
  cursor.
- **Transcript tools.** `/export`, `/compact`, `/find`, `/cost`, `/header` colours, `/restart`.
- **Approvals.** A room blocked on a member's approval is resolved with `/approve`, `/retry` and
  `/stop`.
- **The rules made visible.** `/rules` quotes the gateway's discussion policy, the header shows
  the budget (`round 2/3 · 7/10 messages`) and the end reason, and a peer pull is annotated where
  it happened.
- **Truthful rows.** Turn rows name the member, control rows name the action, and the write
  evidence row appears only when a reply claims a write.
- **Project context from a directory.** A room is seated for a project directory — `--project
  <dir>` on the CLI, else the predefined room's project, else the working directory — and its
  first message names the project and directory.
- **A shared directory per room** under the project, with a hand-off contract in the room's first
  message.
- **`/rooms` is Hermes-only** and says so on other connections.

## Capabilities

### New Capabilities

- `rooms`: Hermes hosted rooms in the TUI and CLI.

### Modified Capabilities

- `commands`: `/rooms` joins the built-in catalogue with its Hermes-only guard.

## Impact

- New: `internal/rooms`, `internal/tui/rooms*.go`, `internal/cli/rooms.go`,
  `internal/testgateway`, `docs/rooms.md`, `docs/room-rules.md`, `scripts/live-hermes.sh`.
- Changed: `internal/tui/app.go`, `select.go`, `commands.go`, `messages.go`; `internal/cli`
  dispatch and help; `internal/backend` capabilities; `README.md`.
- Out of scope: unread notifications for rooms the user is not viewing, and per-member model
  seats (the gateway has no `groups.member_model`; a member runs its profile's model).
