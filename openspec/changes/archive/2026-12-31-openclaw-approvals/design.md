## Context

The behaviour below was read from the OpenClaw 2026.12.23 gateway.

- Approval events reach a connection only if it holds `operator.approvals` (or `operator.admin`)
  **and** advertises a matching capability: `exec-approvals` for exec, `plugin-approvals` for
  plugins (`approvals` covers every family, including ones lucinate cannot render).
- The connection that raised an exec approval is excluded from its `requested` event, but the
  approval is still returned to it by `exec.approval.list`.
- Payloads are `{id, request, createdAtMs, expiresAtMs}`; the session key is inside `request`.
- `resolved` is broadcast on a decision, and on expiry as `deny`. No `removed` event is broadcast
  by the gateway, and a client that was disconnected at the time gets neither.
- The SDK delivers each event on its own goroutine, so order is not guaranteed.

## Decisions

### Opt-in capability

`backend.ApprovalBackend.EnableApprovals()` is called by the TUI before `Connect`. Advertising the
capabilities from every connection would make `lucinate send` and `ask` look like approval routes,
leaving a run waiting on a client that cannot answer.

### Session scoping

The panel answers approvals of the chat's session (including the `agent:<id>:<key>` form) and
approvals carrying no session key, which would otherwise be answerable nowhere. Approvals of other
sessions are held and summarised in one line naming the session. The operator may review them, but
answering unrelated work with a single keystroke from this chat is too easy to get wrong;
OpenClaw's own terminal client scopes the same way. Opening that session lists and shows them.

### One queue

`chatModel.ask` stays the question on screen; `askQueue` holds the rest in arrival order (listed
approvals oldest first). Every source (Hermes asks, gateway approvals, anything added later) goes
through the same enqueue and remove operations.

### Key hold-off

A gateway approval can appear at any moment, and answering one reveals the next. Keys the panel
would consume are swallowed for a short period after a gateway approval appears or any question is
promoted, so a keystroke meant for something else cannot grant it. While a `(y/n)` confirmation is
waiting the panel takes no keys.

### Decisions offered

The request's `allowedDecisions` is used as is. Where an exec request omits it, the gateway's own
rule is applied (`ask: always` or `unavailableDecisions` removes `allow-always`); a plugin request
without it allows all three, and always allows deny. A key whose decision is not allowed does
nothing. There is no fallback from one decision to another.

### Keeping in step

- A resolved ID is remembered, so a late `requested` or list entry cannot revive it.
- After a reconnect the list is authoritative for approvals held when it was requested; ones that
  arrived since are kept.
- Expiry is timed locally: from the request's lifetime for events (immune to clock skew), and from
  `expiresAtMs` for listed entries that are still in the future.
- A failed resolve returns the approval to the panel, unless the gateway says it is no longer
  pending, in which case the transcript says the answer was not applied.

### Long requests

A command is never offered for approval with part of it unreachable. When it does not fit the
panel, the panel shows its head and tail and the full text is written to the transcript.

### `!!`

The client chooses the ID of its `!!` request and leaves it out of list results while it is in
flight. A `resolved` event marks the running `!!` row denied only if its ID was never offered to
this chat as a pending approval.

## Risks

- A run now waits for a decision while a lucinate TUI is connected, even on the agent picker; the
  approval is shown when its chat is opened.
- With `OPENCLAW_OPERATOR_SCOPES` narrowed below `operator.approvals` nothing is listed or sent.
