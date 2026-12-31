## Context

The chat view already has one canonical path for transcript content:
`chat.history`. It consumes `chat` events for streaming and discards events for
other sessions.

Checked against gateway 2026.12.23:

- `sessions.subscribe` (scope `operator.read`) delivers `sessions.changed` for
  every visible session and `session.message` for each transcript append.
  Events carry the canonical `agent:<agent>:<session>` key.
- The subscription belongs to the WebSocket connection and is lost with it.
- `chat` events for a session reach every operator client, whoever started the
  run. A run started by `chat.send` uses the idempotency key as its run ID.
- A message sent while another run is active can be folded into that run: the
  sender's own run ends with an empty `final` and the reply arrives under the
  other run ID.

## Goals / Non-Goals

**Goals:** messages and session changes from elsewhere appear in the open chat;
the client's own streaming turn is never duplicated or overwritten.

**Non-Goals:** streaming a reply to someone else's run token by token; showing
tool activity or approval prompts for such runs.

## Decisions

- **Events are triggers, not content.** Any relevant event schedules a coalesced
  `chat.history` read. A second pipeline building rows from event payloads would
  have to repeat the filtering and rendering history already does, and could
  drift from it.
- **One roster subscription.** `sessions.messages.subscribe` covers a single
  session and does not deliver `sessions.changed`, so `sessions.subscribe` is
  needed anyway and already includes `session.message`. There is nothing to
  unsubscribe when the user changes session.
- **Refresh only while idle.** History read during a turn can contain parts of
  the reply that is still streaming. While a turn is in flight the refresh waits
  and retries.
- **A live merge keeps local rows.** The turn-boundary merge drops older system
  rows, which is acceptable after the user's own turn but not for a refresh the
  user did not cause. The live merge keeps system rows, failed replies and
  separators, each after the conversation row it followed.
- **`sessions.changed` refreshes only a quiet session.** While a run is active
  the gateway emits many of these; `session.message` already covers new content.
  Model changes are read from the payload either way.
- **Run ownership.** A `chat` or tool event is foreign when its run ID is not
  this client's, unless a placeholder is still waiting after the client's own
  run ended empty, in which case it adopts the run that carries the reply.

## Risks / Trade-offs

- A reply to someone else's run appears when the gateway commits each message
  rather than as it streams.
- The roster subscription also delivers events for other sessions, which are
  discarded on arrival.
- Each turn of the client's own is followed by one extra history read, which
  changes nothing on screen.
