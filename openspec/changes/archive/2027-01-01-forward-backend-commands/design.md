# Design

## Context

See proposal.md — Why. The two gateways answer a command in different ways.

- **OpenClaw** runs a command sent as ordinary `chat.send` text. The acknowledgement carries the
  run id (the idempotency key). A command that starts no agent run produces a single `chat`
  `final` with the reply, or with no message, and no delta. A command that does start a run
  streams like any turn. `/stop` is answered in the acknowledgement itself, with no run id.
  `/btw` delivers its answer as a `chat.side_result` event.
- **Hermes** answers `slash.exec` with the output, or with a directive: submit a prompt
  (`send`, `skill`), put text in the composer (`prefill`), or follow an alias. A standalone
  dashboard refuses skills in `slash.exec` and names `command.dispatch` instead.

## Goals / Non-Goals

**Goals:**
- One optional capability that hides the difference between the two replies from the chat view.
- Every forwarded command ends: with a reply, an error, or a cancel.

**Non-Goals:**
- Argument completion for backend commands.
- Running a command while a turn is streaming.
- Changing how routine steps or the auto-submitted message are sent.

## Decisions

1. **`CommandBackend` sub-interface.** `Commands` lists what the backend advertises for a
   session; `RunCommand` runs one line. The result carries either a run id (the reply arrives as
   chat events) or an inline reply. OpenAI-compatible backends do not implement it.

2. **Reuse the streaming placeholder.** A forwarded command appends the same user row and
   assistant placeholder as a message, so deltas, errors, aborts and disconnects need no second
   code path. Only settlement is new.

3. **Correlate by the idempotency key, not the acknowledgement.** The terminal event can be
   processed before the acknowledgement reaches the update loop, so the run id is recorded
   before the command is sent.

4. **No history refresh after a delta-less reply.** OpenClaw can send the requester private text
   in the live event and a redacted copy to history. Refreshing at once would replace the reply
   the user has not read yet. The next turn's refresh reconciles as usual.

5. **Re-list before reporting `unknown command`.** A command that is not in the loaded catalogue
   is looked up again first. This covers a catalogue still loading, a failed load and a plugin
   added mid-session, at the cost of one request per mistyped command.

6. **No skill preamble on a command.** The OpenClaw adapter prefixes `System:` lines to a
   session's first message, which would stop the text being a command.

7. **Built-in names stay local in every form.** `/reset now` is not forwarded merely because the
   built-in takes no argument; forwarding it would skip the local confirmation.

## Risks / Trade-offs

- [A command queued behind a long turn waits] → the queued-message footer shows it, and it can be
  recalled with the up arrow like any queued message.
- [Cancelling a Hermes command that is still running only stops the client waiting] → the
  transcript says the gateway may still complete it.
- [The gateway refuses to run a listed command] → the refusal is shown; Hermes entries marked as
  client-only are left out of the catalogue.
