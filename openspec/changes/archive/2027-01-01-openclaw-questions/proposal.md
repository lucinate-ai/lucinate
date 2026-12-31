## Why

An OpenClaw agent can put structured questions to the user with `ask_user`, or ask for a secret
to be stored. The gateway publishes `question.requested` and waits for `question.resolve`.
Lucinate consumes neither, so the question never appears and the run waits until it times out.

## What Changes

- OpenClaw questions appear in the ask panel: several questions per request, option
  descriptions, multi-select, a typed "Other" answer and questions with no options.
- Answers to secret questions are typed into a masked field and never reach the transcript,
  input history, recordings, exports or logs.
- Pending questions are listed when a chat opens and after a reconnect.
- The panel closes when a question is answered, skipped or expires elsewhere, and the transcript
  says so.
- Questions queue with approvals and other asks; those of other sessions are announced.

## Capabilities

### Modified Capabilities

- `backend-openclaw`: listing, answering and skipping questions.
- `chat-ux`: the question panel.

### New Capabilities

None.

## Impact

- `internal/backend/question.go` (new): `QuestionBackend`, the question types and decoding.
- `internal/backend/openclaw/questions.go`, `internal/client/questions.go` (new): the RPCs, sent
  through `gw.Send` because the pinned SDK has no question methods.
- `internal/tui`: new `questionform.go` (backend-neutral panel) and `questions.go` (gateway
  lifecycle); small changes to `chat.go`, `events.go`, `askqueue.go` and `approvals.go`.
- `README.md`, `docs/backend_openclaw.md`, `docs/chat-ux.md`.
- No new dependencies, operator scopes, capabilities or persisted-state change.
