# Design

## Context

The gateway accepts `permissionMode` on `sessions.patch`: one of `read-only`, `guarded`,
`workspace`, `full`, or `null` to remove the override. `full` needs `operator.admin`; the others
need `operator.write`. Session rows carry `permissionMode` only while an override is set.

## Goals / Non-Goals

**Goals:** see and change the mode of the current session.

**Non-Goals:** per-agent defaults, sandbox mode, and resolving what the gateway's configured
default amounts to.

## Decisions

- **Optional sub-interface.** `PermissionModeBackend` follows `ThinkingBackend`: the TUI
  type-asserts and reports "not available" otherwise. No `Capabilities` flag is needed.
- **Raw `Send`.** The pinned SDK types neither the field nor `sessions.describe`. Sending the
  parameters directly also lets a `nil` mode reach the wire as `null`, which a `string` field with
  `omitempty` could not express.
- **Read with `sessions.describe`.** It returns exactly one row. The mode can be changed from other
  clients, so bare `/permissions` reads it afresh, and the header reloads it on chat start and after
  each turn.
- **`default` as the clearing argument.** An unset mode is not one of the four modes, so it needs a
  name of its own.
- **Always confirm `full`.** Skipping the prompt when the cached mode is already `full` would rely
  on a value another client may have changed.
- **The client does not pre-judge refusals.** Who may loosen a session depends on scope, session
  ownership and sharing role, which only the gateway knows.

## Risks / Trade-offs

- [`default` can be looser than the override it replaces, and is not confirmed] → the gateway's
  configured policy is the operator's own choice, and the client cannot tell what it resolves to.
- [One more RPC per turn on OpenClaw] → a single-row read.
- [A gateway without `sessions.describe`] → the header shows nothing and `/permissions` shows the
  gateway's error.
