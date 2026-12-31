# Tasks

## 1. Backend capability

- [x] 1.1 Add `CommandBackend`, `Command` and `CommandResult` to `internal/backend`. Verify: `go build ./...`.
- [x] 1.2 OpenClaw adapter: list with `commands.list`, run with `chat.send` without the skill preamble, settle a reply with no run id. Verify: `go test ./internal/backend/openclaw/`.
- [x] 1.3 Hermes adapter: catalogue from `commands.catalog`, execution with `slash.exec`, the `command.dispatch` fallback and each directive, refusal detail. Verify: `go test ./internal/backend/hermes/...`.

## 2. Chat view

- [x] 2.1 Load the catalogue on chat init and after a reconnect; forward advertised commands; re-list before reporting an unknown command. Verify: dispatch tests in `internal/tui`.
- [x] 2.2 Settle every reply shape (delta-less final, empty final, streamed, inline, prompt, prefill, side result, error, abort, cancel, disconnect). Verify: event tests in `internal/tui`.
- [x] 2.3 Queue a command typed during a turn and run it on drain; keep the auto-submitted message literal. Verify: queue tests.
- [x] 2.4 List backend commands in `/help` and Tab completion. Verify: help and completion tests.

## 3. Documentation and verification

- [x] 3.1 Update `README.md`, `docs/commands.md`, `docs/backend_openclaw.md`, `docs/backend_hermes.md`.
- [x] 3.2 Run `gofmt -l`, `go vet ./...`, `go test ./...` and `openspec validate --specs --strict`.
