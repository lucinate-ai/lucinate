## 1. Backend and client

- [x] 1.1 Add `backend.ApprovalBackend`, the `Approval` type, event and record decoding.
- [x] 1.2 Opt-in approval capabilities; list and resolve RPCs.
- [x] 1.3 Client-chosen `!!` request ID, excluded from list results while in flight.

## 2. TUI

- [x] 2.1 Turn the single ask slot into a queue.
- [x] 2.2 Approval panel, allowed decisions, resolve and failure handling.
- [x] 2.3 Session scoping, other-session line, expiry, resolved elsewhere.
- [x] 2.4 List on open and reconnect; route approval events from any view.

## 3. Tests and documentation

- [x] 3.1 Unit and model tests for the behaviour in the delta specs.
- [x] 3.2 README and `docs/` updates.

## 4. Verify

- [x] 4.1 `gofmt`, `go vet`, `go test ./...`.
- [x] 4.2 `openspec validate openclaw-approvals --strict` and `--specs --strict`.
- [x] 4.3 Live check against a scratch gateway.
