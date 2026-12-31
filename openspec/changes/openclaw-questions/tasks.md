## 1. Backend and client

- [x] 1.1 Add `backend.QuestionBackend`, the question types, event and record decoding.
- [x] 1.2 List, resolve and skip RPCs.

## 2. TUI

- [x] 2.1 Backend-neutral question form: single and multi-select, typed and masked input.
- [x] 2.2 Gateway lifecycle: list, events, submit, failures, other sessions.
- [x] 2.3 Route pastes to the form and keep secrets out of the log.

## 3. Tests and documentation

- [x] 3.1 Unit and model tests for the behaviour in the delta specs.
- [x] 3.2 README and `docs/` updates.

## 4. Verify

- [x] 4.1 `gofmt`, `go vet`, `go test ./...`.
- [x] 4.2 `openspec validate openclaw-questions --strict` and `--specs --strict`.
- [x] 4.3 Live check of choices, multi-select and typed answers against a scratch gateway; secret
      questions are covered by tests only.
