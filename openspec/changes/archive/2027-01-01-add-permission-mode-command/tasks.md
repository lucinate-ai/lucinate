# Tasks

## 1. Backend

- [x] 1.1 Add the `PermissionModeBackend` interface and the list of modes to `internal/backend`.
- [x] 1.2 Add the two RPCs to `internal/client` and forward them from the OpenClaw adapter, with
  tests against a fake gateway for the wire shape, clearing and refusals.

## 2. TUI

- [x] 2.1 Add `/permissions`, its confirmation and its messages.
- [x] 2.2 Add Tab completion and the inline hint for the mode argument.
- [x] 2.3 Load the mode on chat start, after each turn and after `/reset`, and show it in the header.
- [x] 2.4 Add tests for each of the above, and for connections without permission modes.

## 3. Docs and verification

- [x] 3.1 Update `/help`, `README.md` and `docs/commands.md`.
- [x] 3.2 Run `make test`, `go vet`, `gofmt` and `openspec validate`.
- [x] 3.3 Check the RPCs against a scratch gateway.
