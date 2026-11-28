# Tasks

## 1. Room client and domain

- [x] 1.1 `internal/rooms`: room, member and event types, `groups.*` client, roster bounds (2–6)
- [x] 1.2 Routing, discussion budget, evidence, export, compaction, search, presets and preferences
- [x] 1.3 Reconnect on exponential backoff; resume from the transcript cursor
- [x] 1.4 Project context from the project directory, shared room directory and the hand-off contract in the first message

## 2. TUI and CLI

- [x] 2.1 Rooms view: list, seat form, transcript, in-room commands, `/rules`, budget header
- [x] 2.2 Agent-picker rooms row; `/rooms` gated to Hermes
- [x] 2.3 `lucinate rooms` subcommands

## 3. Tests and docs

- [x] 3.1 Fake room gateway for unit tests; live harness `make test-live-hermes`
- [x] 3.2 `docs/rooms.md`, `docs/room-rules.md`, README
- [x] 3.3 `make test`, `go vet ./...`, `openspec validate hermes-rooms --strict`
