# Proposal

## Why

Two ways a one-to-one run could look finished, or never finish, while it had actually failed:

1. **A `200` with no event stream was reported as a successful empty answer.** A proxy, a captive
   portal, or a base URL pointing at a web page all reply `200` with HTML. The parser only
   understands `data:` lines, so the run ended on a clean EOF, emitted `final` with empty text,
   persisted no assistant turn and logged nothing. The user saw a blank success.
2. **A silent endpoint could hold a caller forever.** The transport bounded dial and TLS but not
   the wait for response headers, and the stream had no idle bound, so `lucinate send` against a
   backend that accepted the connection and said nothing never returned. `SIGINT` killed the
   process rather than cancelling the run.

A row should state what really happened; a blank success and a hang both break that.

## What Changes

- **A non-stream `200` fails with evidence.** A body that yields no parseable data frame fails
  the run. When its `Content-Type` is not `text/event-stream` the error names the type and the
  first bytes; otherwise it says no data frames arrived. A valid stream under an unusual
  `Content-Type` still succeeds. `/compact`'s summarisation call gets the same guard.
- **Silence is bounded.** `ResponseHeaderTimeout` (5 minutes) bounds the wait for headers, and
  `streamIdleTimeout` (5 minutes, reset per frame) cancels a run that goes quiet and says so.
  Both apply to every OpenAI-compatible connection.
- **The CLI has an outer bound and a real cancel.** `send` and `ask` take `--timeout` (default
  10m, `0` waits forever), and `cli.Run` installs `signal.NotifyContext`, so Ctrl+C cancels the
  run instead of killing the process.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `backend-openai`: a non-stream response and an empty stream fail the run; the header wait and
  stream silence are bounded.
- `one-shot`: the reply wait is bounded by `--timeout`, and signals cancel the run.

## Impact

- `internal/backend/openai/backend.go` (`runStream`, `summarise`)
- `internal/backend/httpcommon/client.go` (`NewDefaultTransport`)
- `app/send.go` (`SendOptions.Timeout`), `internal/cli/{cli,send,ask}.go`
- Out of scope: retrying a non-stream response or an idle stream (a retry would hide the
  misconfiguration), applying `--timeout` to the TUI (it has its own abort path), and a
  total-duration cap on server-side runs (`--detach` is unchanged).
