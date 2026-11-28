# Design

## Context

`runStream` and `summarise` in `internal/backend/openai/backend.go` read the response with
`httpcommon.ScanSSE`, which only understands `data:` lines. `httpcommon.NewDefaultTransport`
bounds dial and TLS with the user's connect timeout but nothing after that. The one-shot path
(`app.Send`) waits on the caller's context with no deadline of its own.

## Goals / Non-Goals

**Goals:**

- A response that is not a reply fails the run with evidence a user can act on.
- No wait inside the OpenAI-compatible backend or the one-shot CLI is unbounded.
- No server that works today stops working.

**Non-Goals:**

- Retrying, a whole-request deadline on streaming runs, or applying `--timeout` to the TUI.

## Decisions

- **Judge the body, not the label.** An earlier draft rejected any `Content-Type` other than
  `text/event-stream` before reading the body. That also rejects compatible servers and proxies
  that send a valid stream under another type. The body is now scanned regardless, and the
  failure condition is "no data frame". A `headReader` keeps the first 512 bytes during the scan,
  so the error can still name a non-stream type and show what the server sent, which is what
  makes a captive portal or wrong base URL recognisable.
- **A header bound sized for cold models.** Ollama and vLLM send no response headers until the
  model has loaded, which can take minutes for a large model on first use. A 60 s bound (the
  earlier draft) would fail those first requests. `ResponseHeaderTimeout` is 5 minutes, matching
  `streamIdleTimeout`, so neither bound is tighter than the other. It applies to every request
  through the shared transport, which is the point: non-streaming calls such as model listing
  could also hang.
- **The idle watchdog wraps the whole request.** `streamIdleTimeout` is armed before the request
  is sent and reset per frame, so it also covers a server that sends headers and then nothing.
  When it fires, its message wins over the read error, which varies by who closed first.
- **The CLI bound is per invocation.** `--timeout` defaults to 10 minutes and is not persisted in
  `AskDefaults`: it is a safety net for scripts, not a preference.

## Risks / Trade-offs

- A server that is genuinely silent for more than 5 minutes before its first byte now fails.
  That is the intended trade: past that point a user cannot tell a slow start from a dead one.
- A non-stream JSON reply (a server ignoring `stream: true`) now fails, naming
  `application/json`, rather than silently producing an empty answer. Supporting non-streamed
  replies is out of scope.
