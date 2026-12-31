## Why

When an OpenClaw gateway needs a human decision for a tool call (exec approval policy, or a
plugin returning `requireApproval`), it sends `exec.approval.requested` or
`plugin.approval.requested` to the clients that can answer and waits. Lucinate advertises only
`tool-events`, handles neither event and never lists pending approvals, so the run stalls with
no prompt and the user cannot answer it from the chat.

## What Changes

- The interactive TUI declares the `exec-approvals` and `plugin-approvals` client capabilities on
  OpenClaw connections. One-shot commands do not, because they have nobody to answer.
- Exec and plugin approvals appear in the ask panel, offering exactly the decisions each request
  allows, and are resolved with `exec.approval.resolve` / `plugin.approval.resolve`.
- Pending approvals are listed when a chat opens and after a reconnect.
- The panel closes when an approval is resolved elsewhere or expires, and the transcript says so.
- The single pending ask becomes a queue, so a newer question never replaces the one on screen.
- An approval raised by another session is not answerable here; a line in the panel area names the
  session to switch to.
- Answer keys are held briefly when a question appears unprompted or takes another's place, and
  are left to the composer while a `(y/n)` confirmation is waiting.
- `!!` keeps its auto-approval and never raises a prompt for its own request.

## Capabilities

### Modified Capabilities

- `backend-openclaw`: approval capability negotiation, listing and resolution.
- `chat-ux`: approval panel, ask queue, key hold-off, session scoping.
- `shell-execution`: `!!` in the presence of approval prompts.

### New Capabilities

None.

## Impact

- `internal/backend/approval.go` (new): `ApprovalBackend`, the `Approval` type and event decoding.
- `internal/backend/openclaw/approvals.go`, `internal/client/approvals.go` (new): the RPCs, sent
  through `gw.Send` because the pinned SDK has no typed list or plugin methods.
- `internal/client/client.go`: opt-in capabilities; `!!` requests carry a client-chosen ID.
- `internal/tui`: new `approvals.go`; queueing in `chat.go` / `events.go`; routing in `app.go`.
- `README.md`, `docs/backend_openclaw.md`, `docs/chat-ux.md`, `docs/shell-execution.md`.
- A lucinate TUI now counts as an approval route for the gateway: a run that previously fell back
  to the policy's no-route answer now waits for a decision until the approval expires.
- No new dependencies and no persisted-state change.
