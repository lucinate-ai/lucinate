## Context

Tool calls live in `chatModel.activeTools`, a per-turn strip kept off the message list so that a
streaming reply is not split across rows. Both backends already deliver results to the TUI:

- OpenClaw sends `data.result` on `phase: "result"` and `data.partialResult` on `phase: "update"`.
  The gateway truncates each text block (8,000 characters) and replaces image data with a byte
  count. It strips results for node clients below `verbose: full`, not for operator clients.
- Hermes sends the whole `result` on `tool.complete`, uncapped. The installed server (1.1.2) sends
  it as a JSON-encoded string with an `is_error` flag; older ones send an object with no flag. Both
  are read, otherwise failed commands show as successful. `result_text` exists only in
  `verbose` mode and is capped at 1,000 characters, so it is not used. It sends no partial output.
  With `display.tool_progress: off` it sends no tool events apart from failures that need the user.

## Decisions

**Alt+O, not Ctrl+O.** The official TUI uses Ctrl+O and a raw-mode terminal would deliver it, but
the project's keyboard conventions reserve Ctrl+<letter> for the terminal and line editor and
direct app shortcuts to Alt+<letter>. Alt+O keeps the mnemonic and is unused by chat and by the
composer's editing keys.

**One global toggle.** Chat has no card focus, so per-card expansion would need a new selection
mode. The official TUI's toggle is global too.

**Output goes in the viewport, not the strip.** The strip is a fixed region above the input; output
there would squeeze the transcript and could not be scrolled. A section after the last message is
visible at once when the view is at the bottom, and scrolls with PgUp/PgDn and the wheel. It is
rendered from `activeTools`, never appended to the message list.

**No collapsed preview.** The collapsed view stays header-only, so there is no preview length to
pick for narrow terminals. Expanded shows everything retained.

**Retention.** Per call: 16 KiB and 200 lines, keeping the head and the tail with an omission
marker, because file reads matter at the start and command failures at the end. Per turn: output for
the newest 20 calls. The byte bound is applied before any other processing.

**Sanitise on the way in.** Escape sequences are removed, carriage-return overwrites collapse to
the last segment, tabs become spaces, and remaining control and bidirectional-override characters
are dropped. Colour is not preserved. Nothing unsanitised is stored.

## Out of scope

- Output from earlier turns: it is discarded with the strip, as the strip itself is. History refresh
  does not carry tool results into the transcript.
- Output after an error or abort, which already clears the strip.
- Per-card expansion, coloured output, image rendering, and rich per-tool headers.
- Typed tool events in `openclaw-go`; local types are enough here.
