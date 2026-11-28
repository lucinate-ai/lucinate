# Tasks

## 1. A 200 without an event stream is an error

- [ ] 1.1 `internal/backend/openai/backend.go`: reject a non-empty `Content-Type` that is not `text/event-stream`, naming the type and the first 512 bytes
- [ ] 1.2 Count parseable frames; `frames == 0` after the scan fails with "no data frames" instead of emitting an empty `final`
- [ ] 1.3 Same guard on `summarise` (the `/compact` path)
- [ ] 1.4 Tests: a non-stream response errors with no history entry, an empty stream errors, a finish-only chunk succeeds

## 2. Silence is bounded

- [ ] 2.1 `internal/backend/httpcommon/client.go`: `ResponseHeaderTimeout` on `NewDefaultTransport`, with a test
- [ ] 2.2 `internal/backend/openai/backend.go`: `streamIdleTimeout` watchdog, reset per frame; idle cancellation wins over the read error
- [ ] 2.3 Test: an idle stream emits the silence error

## 3. The CLI has an outer bound and a real cancel

- [ ] 3.1 `app.SendOptions.Timeout`; `app.Send` waits on a derived context and reports `send: no reply within <duration>`
- [ ] 3.2 `--timeout` on `send` and `ask` (default 10m, `0` waits forever), with flag tests
- [ ] 3.3 `cli.Run`: `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`
- [ ] 3.4 Test: a timeout returns an error without writing a reply

## 4. Verification

- [ ] 4.1 `go vet ./...`, `gofmt -l .`, `make test`, `go test -race ./...`
- [ ] 4.2 `openspec validate honest-stream-failures --strict`
