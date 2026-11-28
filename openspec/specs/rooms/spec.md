# rooms Specification

## Purpose

Rooms are Hermes hosted "Bot Mode" group chats: a durable, append-only transcript hosted
by one gateway, with a frozen roster of 2–6 Hermes profiles local to that gateway. Each
member is a bot that answers when the room receives a user message. `internal/rooms` is the
transport-thin client (JSON-RPC over the gateway WebSocket, `groups.*` methods) and
`internal/tui/rooms.go` + `internal/tui/rooms_ux.go` are the TUI over it.

Mention routing is **server-side**: the gateway parses `@handle`, `@all`/`@everyone` and
"no mention" itself, so every client-side routing decision this spec describes is expressed
by the client adding a mention to the text it sends.

This spec covers the room menu's transcript surface: message routing, streaming replies,
reconnect/resume, transcript export, long-conversation compaction, per-member colours, cost
statistics and search.

## Requirements

### Requirement: Mention routing

The system SHALL parse `@handle` mentions out of an outgoing message using the gateway's own
mention grammar (`@([A-Za-z0-9][A-Za-z0-9._:-]*)`) and SHALL resolve them against the room's
roster, matching either the member's handle or its profile name.

An `@` preceded by a handle character SHALL NOT start a mention, so an email address in a
message is not mistaken for one. A mention that matches no roster member SHALL NOT stop the
message: it SHALL be sent as written and reported to the user, because the gateway remains
the authority on which profiles a room contains.

`@all` and `@everyone` SHALL address the whole roster and SHALL NOT be rewritten.

#### Scenario: A mention addresses one member

- **GIVEN** a room whose roster is `matt`, `kowal`
- **WHEN** the user posts `@kowal status?`
- **THEN** the message is sent unchanged
- **AND** the decision names `@kowal` as the only recipient
- **AND** the routing mode is not applied

#### Scenario: An email address is not a mention

- **GIVEN** a room with a member whose handle is `example.com`
- **WHEN** the user posts `write to kowal@example.com`
- **THEN** no mention is parsed
- **AND** the message is routed by the room's mode as if it had no mention

#### Scenario: An unknown handle is reported, not swallowed

- **GIVEN** a room whose roster has no `ghost` member
- **WHEN** the user posts `@ghost hey`
- **THEN** the message is sent as written
- **AND** the status line names `@ghost` as an unknown handle

#### Scenario: Two handles address both members

- **GIVEN** a room whose roster is `matt`, `kowal`, `olesno`
- **WHEN** the user posts `@matt @kowal report?`
- **THEN** both members are the recipients, in the order written
- **AND** the message is sent unchanged
- **AND** the routing mode is not applied
- **AND** the round-robin cursor does not advance

Two handles in one message are a deliberate "both of you" rather than an
ambiguity to resolve: the gateway routes to every member mentioned.

#### Scenario: A handle glued to a longer word is not that member

- **GIVEN** a room with a member whose handle is `matt`
- **WHEN** the user posts `@mattxyz hey`
- **THEN** the parsed handle is `mattxyz`
- **AND** the message is reported as carrying an unknown handle
- **AND** it is not routed to `matt`

#### Scenario: A typo never broadens the message

- **GIVEN** a room whose roster is `matt`, `kowal`
- **WHEN** the user posts `@mat hey`
- **THEN** nothing is resolved to a member
- **AND** the room's routing mode is NOT applied
- **AND** the message is sent as written with the unknown handle reported

#### Scenario: A unicode handle is truncated by the grammar

- **GIVEN** a room with a member whose profile is `björn`
- **WHEN** the user posts `@björn hey`
- **THEN** the parsed handle is `bj`
- **AND** no member is resolved, because `HandleFor` never derives a bare ASCII
  prefix as a handle
- **AND** the truncation is reported as an unknown handle rather than silently
  addressing another member

The gateway's mention grammar is ASCII (`@([A-Za-z0-9][A-Za-z0-9._:-]*)`), so a
non-ASCII character ends the handle. The client cannot fix that — the same
grammar decides routing on the gateway — so it mirrors it and makes the
consequence visible.

### Requirement: Routing modes

The system SHALL support three routing modes per room: `broadcast` (the default — the whole
roster answers), `moderator` (one nominated member answers) and `round-robin` (the roster
takes turns). The mode SHALL be selectable with `/mode broadcast|moderator|round-robin`, and
the moderator with `/moderator [@handle]`.

A mode SHALL steer only messages that carry no mention of their own: an explicit `@handle`
SHALL always win, because the user typed it.

Moderator and round-robin routing SHALL append the chosen member's mention to the outgoing
text, since mention routing is server-side.

The round-robin cursor SHALL advance once per routed message and SHALL be persisted, so the
rotation survives a restart.

A moderator that matches no roster member SHALL fall back to the roster's first member and
SHALL say so.

#### Scenario: Round-robin walks the roster in order

- **GIVEN** a room in `round-robin` mode with roster `matt`, `kowal`, `olesno-lead-ops`
- **WHEN** three messages are posted
- **THEN** they are sent as `@matt …`, `@kowal …`, `@olesno-lead-ops …`
- **AND** the fourth message is sent as `@matt …` again

#### Scenario: The mode cannot swallow an explicit mention

- **GIVEN** a room in `moderator` mode with moderator `matt`
- **WHEN** the user posts `@kowal only you`
- **THEN** the message reaches the gateway as `@kowal only you`

#### Scenario: A room reports its routing

- **GIVEN** a room in `moderator` mode with moderator `kowal`
- **WHEN** the transcript is rendered
- **THEN** the header states `moderator: @kowal`

#### Scenario: An unknown mode is refused

- **GIVEN** the transcript composer
- **WHEN** the user types `/mode dictator`
- **THEN** the command is refused with the accepted modes named
- **AND** nothing is sent to the room

### Requirement: Live member activity

While a member is answering, the system SHALL render that member's live row from the gateway's
own activity surface: the room's state poll reports `member_activity` (member id and task
status) and the renderer SHALL show one working row per active member, prefixed by a braille
spinner that advances every 120 ms. Text deltas SHALL be used when a gateway emits them, and
its absence SHALL NOT be presented as a fault or as an empty answer.

The spinner SHALL run only while a member is active, and the row SHALL be removed the moment
the state poll no longer reports that member — including when the turn ends with no text,
because an empty answer is a real outcome and a spinner left against a silent member reads as a
hung room.

#### Scenario: An answering member shows a working row
- **GIVEN** a state poll reporting `member_activity` for `@matt`
- **WHEN** the transcript is rendered
- **THEN** a row names `@matt`
- **AND** it carries a braille spinner glyph

#### Scenario: The spinner advances between frames
- **GIVEN** a member mid-answer
- **WHEN** the spinner ticks
- **THEN** the rendered glyph differs from the previous frame
- **AND** a further tick is scheduled

#### Scenario: A member that stops answering loses its row
- **GIVEN** a member whose `member_activity` entry is gone from the next state poll
- **WHEN** the transcript is rendered
- **THEN** no working row for that member is shown

#### Scenario: A gateway that emits no deltas still shows the finished answer
- **GIVEN** a gateway that writes only `message.member` to the room log
- **WHEN** the turn settles
- **THEN** the finished text is rendered in the transcript
- **AND** the missing deltas are not reported as an error

#### Scenario: A reply is rendered as it is written
- **GIVEN** a member whose turn has started and whose first delta is `Working on it`
- **WHEN** the transcript is rendered
- **THEN** the row shows `@matt` and `Working on it`
- **AND** it carries a braille spinner glyph

#### Scenario: An empty answer removes the placeholder
- **GIVEN** a member whose `turn.started` was followed by `turn.settled` with no text
- **WHEN** the transcript is rendered
- **THEN** no row for that member is shown

#### Scenario: The finished message replaces the live row
- **GIVEN** a member whose reply was streaming
- **WHEN** the final `message.member` event arrives
- **THEN** the streaming row disappears
- **AND** the finished text is rendered in the transcript

### Requirement: Reconnect and resume

When the gateway socket is lost, the system SHALL NOT discard the transcript on screen. It
SHALL drop the dead connection, report the loss, and redial on an exponential backoff (500 ms
doubling to a 30 s ceiling), then resume by refetching the log from the cursor the view already
holds, so no event is lost or repeated.

A failure the socket cannot fix — a JSON-RPC error, or a deliberate local close — SHALL NOT be
treated as a disconnect.

The backoff SHALL reset after a successful redial, and a scheduled redial SHALL be ignored if
a later attempt has superseded it.

#### Scenario: A dropped socket arms the backoff and keeps the transcript

- **GIVEN** a room transcript with events loaded and a live gateway connection
- **WHEN** the socket drops and the next poll fails
- **THEN** the events already loaded stay on screen
- **AND** the status line reports the redial and its delay
- **AND** the first backoff delay is used

#### Scenario: The backoff grows and resets

- **GIVEN** consecutive failed redials
- **WHEN** each redial fails
- **THEN** the delay doubles each attempt up to the ceiling
- **AND** after a successful redial the next failure starts from the base delay again

#### Scenario: History is resumed, not restarted

- **GIVEN** a room whose socket was dropped and redialed successfully
- **WHEN** the refetched page is applied
- **THEN** the transcript contains every event it showed before the drop, once
- **AND** the cursor is unchanged by the failure

#### Scenario: A gateway rejection is not a disconnect

- **GIVEN** a poll that fails with a JSON-RPC error
- **WHEN** the failure is classified
- **THEN** it is reported as an error
- **AND** no redial is scheduled

#### Scenario: A gateway that never comes back is not a silent spin

- **GIVEN** a gateway that refuses every redial
- **WHEN** the redials keep failing
- **THEN** the delay grows to its ceiling and stays there, never past it
- **AND** the status line reports the attempt number and the next delay, so a
  permanently unreachable room is visible rather than indistinguishable from a
  working one

#### Scenario: A dead client fails fast instead of hanging

- **GIVEN** a client whose socket was dropped
- **WHEN** a call is made on it
- **THEN** the call returns an error
- **AND** `Client.Err()` reports why the socket died
- **AND** a deliberate `Close()` leaves `Err()` nil, so teardown is not mistaken
  for a fault

### Requirement: Interrupted replies

When the connection drops while a member is answering, the system SHALL keep
what already arrived and mark that reply as interrupted, because the gateway log
never records the failure: no `turn.settled` event is coming, so the transcript
alone would show a reply that is still being written forever.

The interrupted row SHALL show the partial text that did arrive, or state that
no output arrived. The room SHALL return to a ready state — the composer usable,
queued messages drained — and the spinner SHALL stop.

The marker SHALL be cleared once that member answers again, where "answers
again" means an event newer than the interruption. A reconnect's replay of
history the client had already seen SHALL NOT clear it.

#### Scenario: A half-written reply stays visible and marked

- **GIVEN** a member mid-answer with partial text on screen
- **WHEN** the socket drops
- **THEN** the partial text remains on screen
- **AND** the row is marked as interrupted and names the connection loss
- **AND** the spinner stops and the room is ready for input

#### Scenario: An interruption before any output says so

- **GIVEN** a member whose turn started but produced no text
- **WHEN** the socket drops
- **THEN** the marker states that no output arrived before the connection dropped

#### Scenario: A member answering again clears the marker

- **GIVEN** an interrupted reply
- **WHEN** that member posts a new message or starts a new turn
- **THEN** the interrupted marker is cleared

#### Scenario: The reconnect's own replay does not clear the marker

- **GIVEN** an interrupted reply recorded after the newest event the client held
- **WHEN** a successful reconnect refetches that same history
- **THEN** the marker stays, because nothing new was proven about the turn

### Requirement: Transcript export

The system SHALL export the room transcript on `/export [md|json|both]`, writing into
`<lucinate data dir>/exports`. The markdown document SHALL name the room, its roster, the
generation time and every event in order with its speaker and time; the JSON document SHALL
carry the room, the roster and the raw events. Exports SHALL be written 0600 inside a 0700
directory.

#### Scenario: Export writes markdown and JSON

- **GIVEN** a room transcript with at least one user message and one member reply
- **WHEN** the user runs `/export both`
- **THEN** two files exist under `<lucinate data dir>/exports`
- **AND** the status line names both paths

#### Scenario: An export format that does not exist is refused

- **GIVEN** the transcript composer
- **WHEN** the user types `/export csv`
- **THEN** the command is refused with the supported formats named
- **AND** no file is written

#### Scenario: An empty room has nothing to export

- **GIVEN** a room with no events loaded
- **WHEN** the user runs `/export`
- **THEN** the command is refused with an explanation

### Requirement: Long-conversation compaction

`/compact [N]` SHALL summarise the older part of the transcript — everything except the last
`N` message events, which stay verbatim — and SHALL leave that summary in place of the
summarised messages. `N` SHALL default to 6 and SHALL be bounded at 100.

The brief SHALL be produced by the room: the system SHALL post a summarisation request to the
room (routed by the room's mode) and store the first member reply that follows it as the brief.
`/compact local [N]` SHALL instead build a deterministic local brief, so compaction still works
with no reachable roster.

The request that produced a brief SHALL be hidden with the messages it summarises, and the
compaction SHALL be persisted per room.

The gateway transcript is append-only and shared, so compaction SHALL be a client-side view: it
SHALL never modify the room's log.

#### Scenario: The head is replaced and the tail kept

- **GIVEN** a transcript of 24 messages and a compaction that keeps 4
- **WHEN** the transcript is rendered
- **THEN** the brief is rendered where the summarised messages were
- **AND** the last four messages are rendered in full
- **AND** the summarised messages are not rendered

#### Scenario: The brief comes from the room

- **GIVEN** a `/compact` request that reached the room at sequence 12
- **WHEN** a member replies at sequence 13
- **THEN** that reply is stored as the room's brief
- **AND** sequences 1–12 are replaced by it

#### Scenario: Compaction works without a roster

- **GIVEN** a room whose gateway cannot answer
- **WHEN** the user runs `/compact local 4`
- **THEN** a brief is stored immediately
- **AND** the last four messages stay verbatim

#### Scenario: Nothing to compact is reported

- **GIVEN** a transcript with fewer messages than the keep window
- **WHEN** the user runs `/compact`
- **THEN** the status line says there is nothing to compact
- **AND** no brief is requested from the room

#### Scenario: A window equal to the transcript compacts nothing

- **GIVEN** a transcript of exactly N messages
- **WHEN** the user runs `/compact N`
- **THEN** every message stays verbatim
- **AND** the status line says there is nothing to compact

#### Scenario: A negative window is refused

- **GIVEN** the transcript composer
- **WHEN** the user types `/compact -1`
- **THEN** the command is refused with an error naming the command
- **AND** the room's stored window is unchanged
- **AND** nothing is compacted

`N` is validated rather than clamped: a stored preference is bounded silently
because a hand-edited file must not lock `/compact` out, but a window the user
typed is either honoured or refused — compacting with a different `N` than
asked would discard history the user meant to keep.

### Requirement: Per-member header colours

The system SHALL colour each member's transcript label from a palette, chosen deterministically
from the member's handle so colours do not change between sessions. `/header @handle #RRGGBB`
SHALL override the colour for one member and `/header @handle default` SHALL clear the override.
Colours SHALL be validated and normalised, persisted per room, and an invalid colour SHALL be
refused.

#### Scenario: A colour is validated, normalised and persisted

- **GIVEN** the transcript composer
- **WHEN** the user types `/header @matt #ff8800`
- **THEN** the member's colour is stored as `#FF8800`
- **AND** it survives a restart

#### Scenario: The default colour is deterministic

- **GIVEN** a room with no colour overrides
- **WHEN** the same roster is rendered twice
- **THEN** each member gets the same colour both times

#### Scenario: An invalid colour is refused

- **GIVEN** the transcript composer
- **WHEN** the user types `/header @matt not-a-colour`
- **THEN** the command is refused
- **AND** the stored colour is unchanged

### Requirement: Member model follows the profile

A room member SHALL run the model its Hermes profile is configured with. The system SHALL NOT
offer a per-member model seat unless the gateway advertises the method that implements it; a
gateway without it SHALL be reported plainly, and nothing SHALL be sent.

When the gateway does advertise the method, `/model @handle <name>` SHALL behave as before:
session-scoped, capability-probed, never persisted by the client and never written to the
profile.

#### Scenario: A gateway without the seat says so
- **GIVEN** a gateway whose `groups.capabilities` do not list `groups.member_model`
- **WHEN** the user runs `/model @matt`
- **THEN** the view states that the gateway cannot switch a member's model
- **AND** it names the profile as the place the model comes from
- **AND** no request is sent

#### Scenario: The roster shows the profile's model
- **GIVEN** a room whose member `@matt` runs the profile model `deepseek/deepseek-v4.1-flash`
- **WHEN** the roster line renders
- **THEN** it shows that model

#### Scenario: A member's model is switched for the session
- **GIVEN** a gateway that advertises the member-model method
- **WHEN** the user runs `/model @matt gpt-5-mini`
- **THEN** the gateway is asked to run that member's turns with `gpt-5-mini`
- **AND** the seat it reports is recorded: which session the pick landed on, and whether that
  session was minted for the pick

#### Scenario: Nothing about the model is persisted
- **GIVEN** a successful model switch
- **WHEN** lucinate's stored room preferences are read
- **THEN** they contain no model

#### Scenario: A gateway without the method is told so
- **GIVEN** a gateway whose capabilities do not list the member-model method
- **WHEN** the user confirms a model in the picker
- **THEN** no request is sent
- **AND** the view states that the gateway cannot switch a member's model
- **AND** it names the missing method and the alternative

#### Scenario: A rejected model rolls back
- **GIVEN** a gateway that refuses the requested model
- **WHEN** the switch is attempted
- **THEN** the gateway's message is shown
- **AND** the member's previous model stays in place
- **AND** the roster does not display the refused model

#### Scenario: A reconnect drops the local overlay
- **GIVEN** a switch recorded for the session
- **WHEN** the socket is re-established
- **THEN** the local overlay is discarded
- **AND** what the view shows next is the gateway's roster
- **AND** the seat itself is unaffected, because it lives on the member's room

#### Scenario: The picker stays inside the terminal
- **GIVEN** a catalogue longer than the terminal
- **WHEN** the picker is open
- **THEN** the list is windowed with the hidden rows counted
- **AND** the filter line and the key hints stay on screen

### Requirement: Cost and token statistics

`/cost` SHALL report, per member, the turns answered, the messages posted and the input,
output and total tokens the gateway reported, plus cost when the gateway provides it. Payload
shapes that carry usage in different keys SHALL be accepted. A gateway that reports no tokens
SHALL produce an explicit "nothing reported yet" notice rather than a table of zeroes, and a
gateway that reports tokens but no cost SHALL say so.

#### Scenario: Usage is attributed to the member that produced it

- **GIVEN** a member reply whose payload carries `{input_tokens, output_tokens, total_tokens, cost_usd}`
- **WHEN** the user runs `/cost`
- **THEN** the report names that member
- **AND** it shows the token totals and the cost

#### Scenario: The report names the model each member is on

- **GIVEN** a member whose model is known to the session
- **WHEN** the user runs `/cost`
- **THEN** the table carries a MODEL column
- **AND** a member with no model set reads `profile default`

#### Scenario: No usage data is reported honestly

- **GIVEN** a room whose transcripts carry no usage numbers
- **WHEN** the user runs `/cost`
- **THEN** the notice says no usage has been reported yet

### Requirement: Transcript search

`/find <phrase>` SHALL search the rendered transcript, case-insensitively, and SHALL list the
hits with their time, speaker and a snippet around the match. Matching lines SHALL be highlighted
in the transcript. `/find` with no phrase SHALL clear the search.

#### Scenario: Hits are listed and highlighted

- **GIVEN** a transcript containing `report` in two messages
- **WHEN** the user runs `/find report`
- **THEN** the notice reports two matches
- **AND** each hit is listed with a snippet
- **AND** the matching lines are highlighted

#### Scenario: No match is reported

- **GIVEN** a transcript that does not contain the phrase
- **WHEN** the user runs `/find no-such-thing`
- **THEN** the notice says there were no matches

#### Scenario: The search is cleared

- **GIVEN** an active search
- **WHEN** the user runs `/find`
- **THEN** the query and the highlight are cleared

### Requirement: Room transcript command surface

The transcript SHALL intercept `/`-prefixed input and SHALL refuse an unrecognised command
rather than posting it to the room, because an unrecognised command posted as a message starts
the whole roster answering. `\`-prefixed input SHALL be posted as a literal message.

`/help` SHALL list the room command surface.

#### Scenario: An unknown command is refused
- **GIVEN** the transcript composer
- **WHEN** the user types `/dreadful-command`
- **THEN** nothing is sent to the room
- **AND** the error names `/help`

#### Scenario: Help lists the surface
- **GIVEN** the transcript composer
- **WHEN** the user types `/help`
- **THEN** the notice lists `/mode`, `/moderator`, `/export`, `/compact`, `/find`, `/cost`,
  `/header`, `/model`, `/restart`, `/approve`, `/retry` and `/stop`

#### Scenario: An escaped slash is a message
- **GIVEN** the transcript composer
- **WHEN** the user submits `\/mode is a command`
- **THEN** `//mode is a command` is posted to the room

### Requirement: A cancelled turn is terminal

A `turn.cancelled` event SHALL end the member's stream the same way
`turn.failed` and `turn.deferred` do: the row stops counting as an active answer,
and the discussion budget stops counting it as an open turn. A cancellation the
user requested with `/stop` is not a pending answer, and the spinner SHALL NOT
keep animating for it.

#### Scenario: `/stop` after the member started answering

- **GIVEN** an open room whose member is answering
- **WHEN** the gateway emits `turn.started` and then `turn.cancelled` for a member
- **THEN** that member's row is no longer an active stream
- **AND** the partial text that did arrive stays on screen
- **AND** the spinner stops

#### Scenario: `/stop` before any text

- **WHEN** the gateway emits `turn.started` and then `turn.cancelled` with no
  text in between
- **THEN** the row settles as an empty reply rather than spinning forever

### Requirement: Member approvals, retries, and cancellation

The system SHALL render the gateway's `pending_actions` and `blocked` state, and SHALL let the
user resolve them without leaving the transcript:

- `/approve @handle once|deny` SHALL resolve the single pending approval for that member,
  sending the exact `member_id`, `task_id`, `execution_generation`, and `request_id` the state
  reported.
- `/retry` SHALL retry the room's indeterminate task when the state offers one.
- `/stop` SHALL cancel queued and running member turns.

An approval with no pending action, an ambiguous one (more than one pending action for the
member), or a stale one SHALL be refused with the reason named, and nothing SHALL be sent.
The CLI SHALL expose the same three verbs as `rooms approve`, `rooms retry`, and `rooms rename`.

#### Scenario: A blocked member is visible
- **GIVEN** a room whose state reports one pending approval for `@kowal`
- **WHEN** the transcript renders
- **THEN** a blocked banner names `@kowal`
- **AND** the hint names `/approve @kowal once|deny`

#### Scenario: An approval is resolved exactly
- **GIVEN** a pending approval with `task_id` and `execution_generation`
- **WHEN** the user runs `/approve @kowal once`
- **THEN** `groups.approve` is called with those coordinates and `choice: "once"`
- **AND** the banner clears once the next state poll reports no pending action

#### Scenario: An approval with nothing pending is refused
- **GIVEN** a room with no pending actions
- **WHEN** the user runs `/approve @kowal once`
- **THEN** the command is refused with an explanation
- **AND** nothing is sent to the gateway

#### Scenario: A turn set is cancelled from the transcript
- **GIVEN** a room with member turns in flight
- **WHEN** the user runs `/stop`
- **THEN** `groups.stop` is called
- **AND** the status line reports how many turns were cancelled
- **AND** the composer is usable again

### Requirement: Project context comes from the project directory

A room's project context SHALL be a project directory: its absolute path and, as the project
label, the directory's base name. The CLI SHALL take it from `--project <dir>` on
`rooms create` and `rooms send`; without the flag, `rooms send` SHALL use the project stored on
the predefined room the room was seated from, and otherwise the process working directory. The
TUI SHALL use the predefined room's project, else the working directory. A predefined room SHALL
store its project directory under the JSON key `project`. A relative directory SHALL be made
absolute. The room's shared directory SHALL be created under the project directory as
`<project>/.rooms/<room-id>`; a project path that is not a directory SHALL be an error, not a
silent fallback.

The orientation block on a room's first message SHALL state the project label and directory, in
English, followed by the room's hand-off contract, and SHALL NOT instruct members to use any
tool-specific commands.

#### Scenario: The working directory is the default project

- **GIVEN** the user runs `lucinate rooms create --name Squad --profiles matt,kowal` from
  `/home/dev/app`
- **WHEN** the room is created and its first message is sent with `lucinate rooms send squad "hello"`
- **THEN** the shared directory is `/home/dev/app/.rooms/squad`
- **AND** the first message names `project: app` and `directory: /home/dev/app`, then the hand-off
  contract

#### Scenario: An explicit project directory wins

- **GIVEN** a predefined room whose project is `/srv/other`
- **WHEN** the user runs `lucinate rooms send squad "hello" --project /home/dev/app`
- **THEN** the first message names `directory: /home/dev/app`

#### Scenario: A project that is not a directory is refused

- **GIVEN** `--project` names a regular file
- **WHEN** the room is created
- **THEN** the command fails with an error naming the path
- **AND** no room directory is created elsewhere

### Requirement: The room's discussion policy is visible in the app

A room SHALL expose the policy the gateway enforces — who may speak, when, and under which
budgets — from inside the room, without leaving it.

#### Scenario: `/rules` in a room

- **GIVEN** an open room
- **WHEN** the user types `/rules`
- **THEN** the transcript shows the four member rules (reply only with something new, `(pass)`
  when there is nothing new, mention a peer to pull them into the next round, never reveal
  private content), the roster bound (2–6), the round cap (3), the message cap (10), and the
  pass token
- **AND** the overlay is capped to the pane height with `… N more`, the composer stays visible,
  and `esc` closes it without leaving the room

#### Scenario: `/help` points at the rules

- **WHEN** the user types `/help` in a room
- **THEN** `/rules` appears in the command list

### Requirement: The room reports its position against the budget

The room header SHALL show the live discussion position derived from the gateway's own turn
coordinates, and the reason a discussion ended.

#### Scenario: A discussion in progress

- **GIVEN** an open room on a gateway with a round cap of 3 and a message cap of 10
- **WHEN** the room log holds two rounds and seven member messages for the open discussion
- **THEN** the header shows `round 2/3 · 7/10 messages`
- **AND** the text degrades to `2/3 · 7/10` rather than overflowing at 80 columns

#### Scenario: A long roster yields to the budget

- **WHEN** a six-member room is open in a 100-column pane and the discussion holds one round and
  two member messages
- **THEN** the roster line drops each member's model and keeps the handles
- **AND** the header still shows the round and message position (`1/3 · 2/10`) on that row
- **AND** when the handles plus the budget still do not fit, the budget takes a row of its own
  instead of being clipped, the title wraps rather than overflowing, and the composer stays on
  screen

#### Scenario: A discussion that ended without a new round

- **WHEN** the gateway settles the discussion because no member had anything new to say
- **THEN** the header states `settled — waiting for you` — the ball is with the owner, not closed

#### Scenario: A discussion that hit a cap

- **WHEN** the gateway bounds the discussion at three rounds or ten messages
- **THEN** the header states `bounded — max rounds` or `bounded — max messages`

### Requirement: A peer pull is shown where it happened

When a member's reply cites a peer and that citation opens the next round, the transcript SHALL
mark it at the citing message.

#### Scenario: A member pulls a peer in

- **GIVEN** a room whose roster holds `@a` and `@b`
- **WHEN** `@a`'s reply contains `@b` and the gateway schedules `@b` for round 2
- **THEN** the transcript annotates `@a`'s message with `@a pulled @b into round 2`

#### Scenario: A mention that pulls nobody

- **WHEN** a reply cites a handle that is not on the roster, or cites a peer already heard from
  in this discussion
- **THEN** no annotation is rendered

### Requirement: Routing modes describe what they do to the engine

The mode line SHALL state the effect of the active mode on the gateway's turn selection, and
SHALL NOT imply that the client decides who runs.

#### Scenario: Broadcast mode

- **GIVEN** an open room
- **WHEN** the room is in broadcast mode
- **THEN** the mode line reads that everyone on the roster answers the user's message, and that
  later rounds happen only when a member cites a peer

#### Scenario: Moderator mode

- **WHEN** the room is in moderator mode with `@mod` set
- **THEN** the mode line names `@mod` as the member every un-mentioned message goes to

#### Scenario: Round-robin mode

- **WHEN** the room is in round-robin mode
- **THEN** the mode line states that the client addresses the next member, and that later rounds
  still follow peer mentions and the gateway's rotation

### Requirement: The first room message tells members the owner is the audience

The client SHALL append a talk contract to the first message of every room, once, whether or not
the room carries a project orientation. The contract SHALL state that the owner is a participant
and the source of decisions and missing numbers; that one concrete question to the owner ends the
turn with no files and no `HANDOFF`; that citing a peer opens the next round and needs the owner's
blessing; that a request for a conversation, brainstorming or a plan is a conversation, not an
order for a document; and that waiting on the owner must be said out loud. The contract is an
instruction the client injects into text; the client does not claim to enforce who runs.

#### Scenario: The first message carries the contract

- **GIVEN** a room with no user message yet
- **WHEN** a room's first message is sent, with or without a project orientation
- **THEN** the message carries the talk contract exactly once, after the project orientation and
  before the brief pointer

#### Scenario: Later messages stay clean

- **WHEN** the room already has a user message and the next one is sent
- **THEN** no project orientation and no talk contract are prepended; the text is sent unchanged

#### Scenario: A member that never asks the owner is wrong

- **WHEN** a member lacks a decision, a number or an access and answers its peers without asking
  the owner one concrete question
- **THEN** that reply violates the contract — a question to the owner ends the turn and is the
  expected answer, not a document or a peer mention

### Requirement: A discourse that ends silently returns the ball to the owner

When no member opens another round, the client SHALL report the discussion as
`settled — waiting for you` rather than implying the room is closed.

#### Scenario: The end reason is shown in words

- **GIVEN** an open room whose discussion has started
- **WHEN** the discussion ends because a round produced no new member message
- **THEN** the header states `settled — waiting for you`

### Requirement: A turn row names the member, not the gateway

Every transcript row that reports what a member did SHALL name that member by handle, resolving
the member from the event payload against the room's roster. A row SHALL NOT show the gateway's
own installation identifier as if it were a member.

#### Scenario: A settled turn

- **GIVEN** a room whose roster places `m1` as `alojz`
- **WHEN** the gateway emits `turn.settled` with `actor {kind: gateway, id: "install:…"}` and
  `payload {member_id: "m1"}`
- **THEN** the transcript row reads `@alojz finished`
- **AND** no row in the transcript shows `install:<hash>` as a member name

#### Scenario: A cancelled turn

- **WHEN** the user runs `/stop` and the gateway emits `turn.cancelled` for `m1` with the reason
  `member turn cancelled`
- **THEN** the transcript reads `@alojz — interrupted: member turn cancelled`

#### Scenario: A member the roster cannot place

- **WHEN** a turn event names a `member_id` and `member_index` that the current roster does not
  contain
- **THEN** the row falls back to the actor's own label rather than inventing a handle

### Requirement: A gateway control row says what happened, not who owns the installation

Every transcript row for a gateway-owned control event SHALL read as what happened, in the
client's own wording for that kind. A control row SHALL NOT append the gateway's installation
identifier, because that row reports an action, not a member.

#### Scenario: A stop receipt

- **GIVEN** an open room with member turns in flight
- **WHEN** the user runs `/stop` and the gateway records `room.stop_requested` with
  `actor {kind: gateway, id: "install:<hash>"}`
- **THEN** the transcript row reads `stop requested`
- **AND** the row contains no `install:` identifier

#### Scenario: A control kind the client has no wording for

- **WHEN** a control event arrives whose kind the client does not know
- **THEN** the row shows that kind's own name
- **AND** an installation-id speaker is still omitted, while a member or person speaker is kept

### Requirement: The evidence row appears only when a write was claimed

The client SHALL mark a member reply as a write claim without a receipt only when that reply both
uses a write marker and names a deliverable — a file with a deliverable extension, or an explicit
first-person delivery. A reply that merely mentions a path SHALL be treated as discussion, with no
evidence row. A reply that denies writing SHALL NOT be marked. The markers SHALL cover English
(claim words such as `wrote`, `written`, `saved`, `created`, `deployed`, `generated`; first-person
deliveries such as `I wrote`, `I saved`, `I created`; denials such as `did not write`,
`didn't write`, `haven't written`, `not saved`, `no file written`), and SHALL match only at the
start of a word. Polish markers SHALL be kept as an additional language set. Every detail string
the row shows SHALL be English.

#### Scenario: A reply that only quotes a path

- **GIVEN** a room with a shared directory
- **WHEN** a member answers `… I can see it at head 9e534c81ba1a with one untracked file,
  docs/rooms-live-check.md` and no `HANDOFF` receipt
- **THEN** the reply carries no evidence row

#### Scenario: A real claim with no receipt

- **WHEN** a member writes `I wrote the report in report.md` and provides no `HANDOFF` receipt
- **THEN** the reply is marked `write declared without confirmation — no HANDOFF`

#### Scenario: A denial is not a claim

- **WHEN** a member writes `I did not write report.md` (or `didn't write`, `haven't written`,
  `not saved`, `no file written`) and provides no receipt
- **THEN** the reply carries no evidence row

#### Scenario: A readiness adjective is not a write claim

- **WHEN** a member writes `the document is then a single edit on the finished material
  docs/rooms-live-check.md` and provides no receipt
- **THEN** the reply carries no evidence row

#### Scenario: A Polish claim is still detected

- **WHEN** a member writes `zapisałem raport w report.md` and provides no `HANDOFF` receipt
- **THEN** the reply is marked `write declared without confirmation — no HANDOFF`

#### Scenario: Receipts keep their verdicts

- **WHEN** a reply carries `HANDOFF <path> bytes=<n>` and the file on disk matches
- **THEN** the reply is marked verified (unchanged), and a wrong byte count stays failed (unchanged)
