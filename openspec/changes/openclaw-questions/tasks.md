## 1. Backend and client

- [ ] 1.1 Add `backend.QuestionBackend`, the question types, event and record decoding.
- [ ] 1.2 List, resolve and skip RPCs.

## 2. TUI

- [ ] 2.1 Backend-neutral question form: single and multi-select, typed and masked input.
- [ ] 2.2 Gateway lifecycle: list, events, submit, failures, other sessions.
- [ ] 2.3 Route pastes to the form and keep secrets out of the log.

## 3. Tests and documentation

- [ ] 3.1 Unit and model tests for the behaviour in the delta specs.
- [ ] 3.2 README and `docs/` updates.

## 4. Verify

- [ ] 4.1 `gofmt`, `go vet`, `go test ./...`.
- [ ] 4.2 `openspec validate openclaw-questions --strict` and `--specs --strict`.
- [ ] 4.3 Live check against a scratch gateway.
