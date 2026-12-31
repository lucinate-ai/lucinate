# OpenClaw backend — lessons and rationale

The behavioural contract for the OpenClaw backend lives in
[`openspec/specs/backend-openclaw/spec.md`](../openspec/specs/backend-openclaw/spec.md) — the
declared capabilities, connect and auth pass-throughs, agent and session model, skill-catalogue
injection, the pass-through method surface, and the status payload are all captured there as
requirements and scenarios. This file keeps the lessons, pitfalls, and design rationale behind
that adapter: the "why it works this odd way" that the spec's requirements don't dwell on.

## The adapter stays thin, with explicit translations

`internal/backend/openclaw` is a thin adapter over `*client.Client` from the OpenClaw SDK. Every
TUI call site that used to hold a `*client.Client` now holds a `backend.Backend`; the OpenClaw
concrete type is recovered via type assertion at the few sites that still need gateway-only
affordances. Most methods forward straight through unchanged. The handful below translate specific
SDK or gateway details where the shared backend contract needs to distinguish them.

## Skill catalogue is injected once, and the mutex matters

The catalogue block — `Available agent skills (activate with /skill-name): …` — is prepended only
to the first turn of each session via `takePendingCatalog(sessionKey, skills)`, after which
`catalogSent[sessionKey] = true` and later sends omit it.

The check-and-mark is mutex-guarded for a reason: two concurrent sends on the same session could
otherwise both see the flag unset and both emit the catalogue. The guard is what makes "once per
session" actually hold under concurrency, not just on the happy path.

Every line of the block is prefixed with `System:` so it does double duty: the gateway's prompt
assembler recognises it as a session-level system block (retained server-side across turns), and
`stripSystemLines` on the client side hides it from the visible transcript on history refresh.
Drop the prefix and it would either be treated as user input or leak into the visible transcript.

## `DeleteFiles: &flag` is always populated — the implicit default must never apply

`DeleteAgent` forwards to `Client.DeleteAgent(ctx, agentID, deleteFiles)`, which sends
`protocol.AgentsDeleteParams{AgentID, DeleteFiles: &flag}` over the wire. The `*bool` is a pointer
precisely so the gateway can distinguish "not set" from "set to false" — and lucinate always
populates it explicitly from the picker's keep-vs-delete-files toggle (see the `agents` spec,
deleting-an-agent) so the gateway's implicit "preserve files" default never applies. If we ever
passed a nil pointer here, a user who chose "delete files" could silently get them preserved.

## Pending cleanup is a distinct delete outcome

The pinned SDK flattens RPC errors into text. `DeleteAgent` therefore recognises only refusals
containing `deletion cleanup is still pending` together with either `removed from configuration`
or `no longer configured`. It wraps those in `backend.ErrAgentDeletionCleanupPending` while
preserving the original error chain; every other error passes through unchanged. This keeps the
gateway's "agent removed but session cleanup failed" response distinct from an ordinary refusal,
allowing the picker to offer an outcome-first finish-cleanup view. Classification lives in the
adapter rather than the view so callers share one `errors.Is` contract.

## Approvals: scope is not enough, the capability gates delivery

The gateway sends approval events only to a connection that holds `operator.approvals` (or
`operator.admin`) *and* advertises `exec-approvals` / `plugin-approvals`. The broader `approvals`
capability is left alone because it also claims families lucinate cannot render.

Advertising the capability makes the connection an approval route: a run that would otherwise get
the policy's no-route answer at once now waits until someone decides or the request expires. That
is why it is opt-in (`EnableApprovals`, called by the TUI before `Connect`) and never set for
`lucinate send` or `ask`, which share the backend factory but have nobody to answer.

Other things learnt from the gateway that the code relies on:

- The requesting connection is excluded from its own `requested` event, but the same request is
  still returned by `exec.approval.list`. The client therefore picks the ID of a `!!` request and
  filters it from list results while it is in flight.
- The SDK hands each event to its own goroutine, so `resolved` can overtake `requested`. Ended IDs
  are remembered for that reason.
- Expiry is reported as `resolved` with `deny`, and a client that was disconnected at the time
  hears nothing, so the TUI also runs its own timer and reconciles against the list.
- A connection without `operator.admin` may be shown fewer approvals: visibility also depends on
  which device raised the request.
- The list and plugin RPCs have no typed methods in the pinned SDK and go through `gw.Send`.

## Questions: a scope, no capability

`question.requested` / `question.resolved` reach a connection holding `operator.questions`, which
`operator.admin` implies; one with only `operator.write` sees just the questions of its own
session-scoped runs. No client capability is involved, so there is nothing to opt into and no
scope is added to the default set.

- A request is answered as a whole (`question.resolve` with every question ID) or cancelled. A
  second answer is refused, which the adapter reports as `backend.ErrQuestionGone`.
- The only secret questions the gateway accepts are bound to its secret store (`secretStore`);
  raising one needs `operator.admin`.
- Expiry arrives as `resolved` with `expired`, so there is no local timer: unlike an approval, a
  lapsed question cannot be mistaken for a decision.
- There are no typed question methods in the pinned SDK; they go through `gw.Send`.

## Health-fetch failure surfaces, it doesn't swallow

If the `/health` fetch fails, `Status` still returns a populated payload with `Gateway.Health =
nil` and passes the error back to the caller. The TUI then renders the body and the error as
separate system messages rather than swallowing either — a partial status plus a visible error is
more useful than a blank screen or a lost error.

## `agentID` and `sessionKey` are ignored deliberately

`Status(ctx, agentID, sessionKey)` takes those arguments to match the cross-backend signature but
ignores them: OpenClaw's per-session state lives on the gateway and is already reflected in the
health snapshot, so there is nothing local to look up. They are kept in the signature only so the
backend satisfies the shared interface.
