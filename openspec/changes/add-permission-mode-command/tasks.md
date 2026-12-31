# Tasks

## 1. Backend

- [ ] 1.1 Add the `PermissionModeBackend` interface and the list of modes to `internal/backend`.
- [ ] 1.2 Add the two RPCs to `internal/client` and forward them from the OpenClaw adapter, with
  tests against a fake gateway for the wire shape, clearing and refusals.

## 2. TUI

- [ ] 2.1 Add `/permissions`, its confirmation and its messages.
- [ ] 2.2 Add Tab completion and the inline hint for the mode argument.
- [ ] 2.3 Load the mode on chat start, after each turn and after `/reset`, and show it in the header.
- [ ] 2.4 Add tests for each of the above, and for connections without permission modes.

## 3. Docs and verification

- [ ] 3.1 Update `/help`, `README.md` and `docs/commands.md`.
- [ ] 3.2 Run `make test`, `go vet`, `gofmt` and `openspec validate`.
- [ ] 3.3 Check the RPCs against a scratch gateway.
