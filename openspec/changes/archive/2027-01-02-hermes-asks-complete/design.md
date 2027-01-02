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

A dashboard that relays to a separate session owner behaves differently for approval and clarify,
observed against 1.1.2:

- The prompt is an `approval.request` / `clarify.request` event
  (`prompt_id`, `execution_generation`, one question each), withdrawn by `*.settled`, listed in a
  resume's `prompts`, and answered by `approval.respond` / `clarify.respond` with
  `{session_id, prompt_id, execution_generation, choice|answer}` → `{status}`.
- The relay rewrites these into the server requests above (`relay-prompt-<prompt_id>`) only once
  the socket has sent an older request shape, which `prompt.submit` is. A new socket that has only
  resumed therefore receives events, and a response frame for a prompt it was never sent is
  dropped.
- `sudo` and `secret` stay server requests and appear in `open_requests`.

## Goals / Non-Goals

**Goals:** every Hermes ask answerable, secrets kept nowhere, asks surviving a reconnect or restart.

**Non-Goals:** locking clarify answers one at a time (`clarify.lock`); sending `approval.received`;
`vault.*` and desktop-only requests; announcing asks of other sessions.

## Decisions

**Reuse the question form.** Clarify, sudo and secret become `backend.Question`s carried on the
`ask` event; the form submits through `RespondAsk` with `Answers`, nil meaning skipped. Approvals
keep their one-key panel.

**Both wires name one ask.** Asks are identified by prompt id, whichever form raised them, and the
most recent form decides how the answer is sent.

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
- A batched schedule approval needs the jobs to keep (`include`), which the panel does not offer;
  allowing one by prompt is refused by the server.
- `sudo`, `secret` and the direct (non-relayed) request path were read from the source and tested
  against a stand-in, not run against Hermes.
