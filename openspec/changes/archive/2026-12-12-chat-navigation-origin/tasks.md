# Tasks

## 1. Chat origin state

- [x] 1.1 Add `chatOrigin viewState` to `AppModel`, initialised to `viewSelect`; verify a freshly built app model reports `viewSelect`
- [x] 1.2 Set `chatOrigin` in every chat-creating handler — `sessionCreatedMsg` → `viewSelect`, `sessionSelectedMsg` and `newSessionCreatedMsg` → `viewSessions`, `cronTranscriptMsg` → `viewCrons`; verify with a test per handler asserting the field
- [x] 1.3 Add `goBackFromChatMsg` and make its handler set `state = chatOrigin`, leaving `goBackMsg` (the `/agents` path) unchanged; verify with tests for a picker-origin and a sessions-origin chat

## 2. Sessions loop guard

- [x] 2.1 Make `goBackFromSessionsMsg` return to `viewSelect` when `chatOrigin == viewSessions` and to `viewChat` otherwise; verify with tests for both cases, asserting the sessions-origin case does not re-show the chat

## 3. Destination-aware confirmation

- [x] 3.1 Add `backLabel` to `chatModel` defaulting to "Switching agents" when empty and use it in the idle-Esc `gateNavigation` call; verify with a chat test asserting the pending prompt text carries the default label
- [x] 3.2 Set `backLabel` to "Returning to sessions" on sessions-origin chats in `AppModel`; verify with an app test that the session-selected chat's confirm prompt names sessions

## 4. Documentation

- [x] 4.1 Check `docs/` for chat navigation or key-binding descriptions that contradict origin-aware back and update them; verify by grepping for stale wording that says Esc always returns to the agent picker

## 5. Integration checks

- [x] 5.1 Run `go test ./...` and confirm the full suite passes
- [x] 5.2 Run `openspec validate chat-navigation-origin --strict` and confirm it passes

## Workflow follow-up

- Archive `chat-navigation-origin` after the PR merges, per the project's OpenSpec archive flow.
