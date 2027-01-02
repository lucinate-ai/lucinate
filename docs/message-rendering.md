# Message rendering — lessons and rationale

The behavioural contract for message rendering lives in
[`openspec/specs/message-rendering/spec.md`](../openspec/specs/message-rendering/spec.md) — the
message roles and their display, injected-content hiding, conditional markdown rendering, the
tool-activity strip, the streaming placeholder, and the queued-message footer are all captured
there as requirements and scenarios. This file keeps the hard-won lessons, pitfalls, and design
rationale behind that contract: the "why it works this odd way" that the spec's requirements
don't dwell on.

## Why injected content must be hidden from restored history

Some content needs to be sent to the gateway as part of a user message (so the agent sees it) but
must not be shown in the local chat history when it is loaded back. If it isn't stripped on
reload, the skill catalog and skill envelopes reappear as raw noise in the transcript. Two
complementary conventions keep them out, and both strippers are applied to user messages on
history reload.

The **`System:` line prefix** is used for the skill catalog prepended to the first user message of
each session. Each line carries `System: ` so `stripSystemLines()` can match and remove it:

```
System: Available agent skills (activate with /skill-name):
System:   - review: Perform a code review
```

The `System (<qualifier>): ` form (e.g. `System (untrusted):`) exists for gateway-rewritten
variants — the gateway re-labels injected content it doesn't fully trust, and `isSystemLine()`
has to recognise both forms or the qualified lines leak through on reload.

The **`<local-agent-skill>` envelope** covers explicit skill invocations. `stripLocalAgentSkillBlocks()`
elides the `Please use the following skill(s):` preamble and every block inclusive; the preamble
line matters because without it the orphaned lead-in would survive the block strip.

## Markdown-detection heuristic and the box-drawing wrap gotcha

Assistant messages are only rendered through Glamour when `looksLikeMarkdown()` finds markdown
signals (code fences, bold markers, pipe tables, list prefixes, headings, numbered lists). The
point of the heuristic is to avoid Glamour's unwanted paragraph indentation on short plain
replies — running everything through the renderer looks wrong for a one-line answer.

The Glamour renderer is created with a wrap width of the terminal width **minus 4**, and
`wordWrap()` in `render.go` runs afterwards. The gotcha: `wordWrap()` must preserve lines
containing box-drawing characters (table borders), otherwise it splits table borders mid-row and
the rendered table falls apart.

## Why tool calls stay off the message list (the delta-accumulation bug)

Tool calls are deliberately kept **off** the message list (`chatModel.activeTools`) and shown in
the ephemeral strip instead. An earlier design appended a `role: "tool"` message per call, which
froze the streaming assistant row so each subsequent tool split the reply onto a fresh row.
Because the gateway streams the whole turn's text *cumulatively* (every delta carries all text so
far), that split made each post-tool row re-render everything before it — the "delta accumulation
/ repeated content" bug. Keeping tools out of the message list leaves the streaming assistant row
intact, so the whole turn lands on one row and the cumulative full-replace is correct.

The strip is also cleared on error/aborted, not just at the start of a turn, so a tool left
mid-run can't strand a spinning glyph.

## Why `summariseArgs` truncates to 80 runes

`summariseArgs` picks a human-readable key from the args object (priority order: `command`,
`path`, `file`, `filePath`, `query`, `url`, `name`, `message`, `text`) or falls back to compact
JSON. It truncates to 80 runes because the summary is a single line in the strip: an untruncated
`command` or JSON blob would blow past the terminal width and wreck the strip layout.

## Expanded tool output

Alt+O, not the official TUI's Ctrl+O: Ctrl+<letter> belongs to the terminal and line editor here.

The output is rendered after the last message rather than inside the strip, because the strip is a
fixed region: output there would squeeze the transcript and could not be scrolled. It is never
appended to the message list, for the reason given above, so it goes when the strip goes.

Tool output is untrusted and, on Hermes, uncapped. It is bounded before it is processed, and
stripped of escape sequences before it is stored, so nothing later has to remember to do it. A
result containing a clipboard or title sequence must never reach the terminal.

What the servers send differs:

- OpenClaw truncates each text block and strips results for node clients below `verbose: full`;
  operator clients such as lucinate receive them at any verbosity. Partial output arrives as a
  cumulative `partialResult`, so each update replaces the last.
- Hermes sends `result` on completion only, so there is no partial output. Installed servers encode
  it as a JSON string with `is_error` beside it, unlike the object in the captured fixtures; both
  are read. With `display.tool_progress: off` it sends no tool events apart from failures that need
  the user.
