# Tasks

## 1. A 200 without an event stream is an error

- [x] 1.1 `internal/backend/openai/backend.go`: keep the first 512 bytes of the body while scanning; a body with no data frame fails, naming a non-stream `Content-Type` and those bytes
- [x] 1.2 Count parseable frames; `frames == 0` after the scan fails with "no data frames" instead of emitting an empty `final`
- [x] 1.3 Same guard on `summarise` (the `/compact` path)
- [x] 1.4 Tests: a non-stream response errors with no history entry, an empty stream errors, a finish-only chunk succeeds, a mislabelled valid stream succeeds, `/compact` names a non-stream type

## 2. Silence is bounded

- [x] 2.1 `internal/backend/httpcommon/client.go`: `ResponseHeaderTimeout` (5 minutes) on `NewDefaultTransport`, with a test
- [x] 2.2 `internal/backend/openai/backend.go`: `streamIdleTimeout` watchdog, reset per frame; idle cancellation wins over the read error
- [x] 2.3 Test: an idle stream emits the silence error

## 3. The CLI has an outer bound and a real cancel

- [x] 3.1 `app.SendOptions.Timeout`; `app.Send` waits on a derived context and reports `send: no reply within <duration>`
- [x] 3.2 `--timeout` on `send` and `ask` (default 10m, `0` waits forever), with flag tests
- [x] 3.3 `cli.Run`: `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`
- [x] 3.4 Test: a timeout returns an error without writing a reply

## 4. Verification

- [x] 4.1 `go vet ./...`, `gofmt -l .`, `make test`, `go test -race ./...`
- [x] 4.2 `openspec validate honest-stream-failures --strict`
