## Context

Contracts read from Hermes 1.1.2 (`tui_gateway`):

| Request | Params | Response |
| --- | --- | --- |
| `clarify` | `questions[{qid, question, choices?, multi_select}]`, `answers?` (locked) | `{answers: {qid: string\|null}, outcome}`; multi-select is a JSON array in a string |
| `sudo` | `command` (redacted) | `{value}`, `""` skips |
| `secret` | `env_var`, `prompt`, `metadata?` | `{value}`, `""` skips |
| `approval` | `request_id`, `command`, `description`, `choices` | `{choice}` |

- `request.cancel` carries `{id, method, reason}`, `id` being the JSON-RPC request id.
- `session.resume` of a live session returns `open_requests: [{id, method, params}]`. A response
  frame with that id is accepted on the new socket.
- `approval.pending {session_id}` returns `{approvals: [...]}`, the whole queue, possibly without
  `choices`. `approval.respond {session_id, request_id, choice}` returns `{resolved: n}`.
- `approval.received` only acknowledges display and does not affect the approval timeout.

## Goals / Non-Goals

**Goals:** every Hermes ask answerable, secrets kept nowhere, asks surviving a reconnect or restart.

**Non-Goals:** locking clarify answers one at a time (`clarify.lock`); sending `approval.received`;
`vault.*` and desktop-only requests; announcing asks of other sessions.

## Decisions

**Reuse the question form.** Clarify, sudo and secret become `backend.Question`s carried on the
`ask` event; the form submits through `RespondAsk` with `Answers`, nil meaning skipped. Approvals
keep their one-key panel.

**A failed send keeps the ask.** The backend puts the entry back, so the form returns with secrets
cleared, as gateway questions do.

**Restore is pulled by the chat.** The backend adopts `open_requests` when it resumes and drops
what the snapshot no longer lists; the chat then asks for the pending set (`AskRestoreBackend`)
after history loads and after reconnecting, which also covers returning to a session.
`approval.pending` adds approvals the snapshot lacks; those are answered with `approval.respond`.

**Locked clarify answers are not re-asked.** The server merges them into the response.

## Risks / Trade-offs

- Under turn isolation the parent mirrors one open request, so a second non-approval ask of that
  session would be withdrawn on reconnect until the server sends it again.
- Asks of a session other than the one on screen are still neither shown nor announced.
- A secret spanning several lines cannot be entered.
