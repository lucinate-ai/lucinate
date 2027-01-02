## Context

A question record holds one to three questions, each with up to four options (more for MCP
forms), and is answered as a whole: `question.resolve {id, answers: {answers: {<questionId>:
[values]}}}`, or `{id, cancel: true}` to skip it. `question.resolved` reports `answered`,
`cancelled` or `expired`. The gateway rejects a second answer and an answer missing any question.

Delivery needs `operator.questions`, which `operator.admin` implies. A connection with neither
but with `operator.write` sees only questions from its own session-scoped runs. No client
capability is involved.

The only secret questions the gateway accepts are bound to its secret store
(`secretStore: {name, allowedHosts}`); they are single, free-text and need `operator.admin` to
raise.

## Goals / Non-Goals

**Goals:** answer every `ask_user` shape and secret-store questions; a panel that another
backend can drive with its own questions.

**Non-Goals:** file and resource pickers of MCP forms, pre-filled form defaults, editing the
allowed hosts of a stored secret, opening a desktop for a manual step.

## Decisions

**The panel knows nothing about the gateway.** It takes `[]backend.Question` plus a submit and a
skip function, and returns answers keyed by question ID. The gateway lifecycle (listing, events,
resolve errors) stays in `questions.go`.

**The panel has its own input field.** The composer cannot mask, feeds input history and keeps
its contents as a draft. While the panel has the keyboard and a typed answer is wanted, keys and
pastes go to the panel's field only. Key presses are not debug-logged while the field is in use,
and gateway error text is scrubbed of the values sent.

**A draft keeps the keyboard, secrets included.** This is the rule every other ask follows, so
nothing typed for the composer is redirected mid-message; the panel says to send or clear the
draft. Emptying the composer re-arms the key hold, and pastes are held with the keys, so a second
enter or a paste on the heels of a sent draft is dropped. A secret restarts the hold for each
input it swallows, so typing that carries on does not spill into the masked field.

**No scope is added.** The default scope set includes `operator.admin`. Requesting
`operator.questions` as well would force paired devices through a scope upgrade for nothing.

**No local expiry timer.** The gateway publishes `question.resolved` with `expired`, a
reconnect reconciles against `question.list`, and a late answer is refused and reported. Unlike
approvals, a lapsed question cannot be mistaken for a decision.

**Esc skips the whole request**, matching the existing clarify prompt. From the typed "Other"
field it only returns to the options.

## Risks / Trade-offs

- A secret pasted while a draft is in the composer joins the draft, visibly. The panel hint is
  the only guard.
- The hold is timed. After a pause the masked field has the keyboard, and what is typed or pasted
  then is taken as the secret; it is still not sent without a further enter.
- A secret spanning several lines cannot be typed into a one-line field; such a paste is refused
  rather than silently flattened.
- `lucinate send` and `lucinate ask` still cannot answer; a question raised by their run waits
  and can be answered later from a chat on that session.
