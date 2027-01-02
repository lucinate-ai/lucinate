## Why

Tool calls show only a header line (name, argument summary, state). What a tool actually returned,
including the full body behind a one-line error, cannot be read without leaving the chat.

## What Changes

- Add a global **Alt+O** toggle in chat that expands and collapses tool output for the current
  turn's calls. Collapsed, the default, looks as it does today.
- Expanded, a "tool output" section follows the transcript, so long output scrolls with the
  conversation. Partial output is shown while a tool runs and is replaced by the final result.
- Bound what is retained per call and per turn, wrap to the view width, and strip terminal escape
  sequences and control characters from everything a tool sends that reaches the screen.
- Hermes: translate the whole tool result, not only `result.output` or `result.error`, and read
  results sent as JSON strings, which currently hide failures.
- Non-text content such as images is shown as a one-line stub.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `message-rendering`: expandable tool output, its bounds and its sanitising.
- `backend-hermes`: the translated tool result carries the full result body.

## Impact

`internal/tui` (tool events, viewport rendering, one key binding, `/help`),
`internal/backend/hermes/translate.go`, README and docs. No dependency or wire changes.
