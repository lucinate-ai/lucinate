## 1. Backend and client

- [ ] 1.1 Add `backend.ApprovalBackend`, the `Approval` type, event and record decoding.
- [ ] 1.2 Opt-in approval capabilities; list and resolve RPCs.
- [ ] 1.3 Client-chosen `!!` request ID, excluded from list results while in flight.

## 2. TUI

- [ ] 2.1 Turn the single ask slot into a queue.
- [ ] 2.2 Approval panel, allowed decisions, resolve and failure handling.
- [ ] 2.3 Session scoping, other-session line, expiry, resolved elsewhere.
- [ ] 2.4 List on open and reconnect; route approval events from any view.

## 3. Tests and documentation

- [ ] 3.1 Unit and model tests for the behaviour in the delta specs.
- [ ] 3.2 README and `docs/` updates.

## 4. Verify

- [ ] 4.1 `gofmt`, `go vet`, `go test ./...`.
- [ ] 4.2 `openspec validate openclaw-approvals --strict` and `--specs --strict`.
- [ ] 4.3 Live check against a scratch gateway.
