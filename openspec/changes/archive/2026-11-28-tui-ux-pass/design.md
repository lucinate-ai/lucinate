# Design

## Context

Every list screen embeds a bubbles `list.Model`. Its footer renders the widget's own key map, and
its `Quit` binding is `q`/`esc` in bubbles v2.2.2. On `main` the CLI kept that binding, while
embedders that pass `DisableExitKeys` unbound it.

## Goals / Non-Goals

**Goals:**

- Every key a screen advertises does what it says, and every screen fits 80x24.
- No regression for CLI users or embedders: `q` still quits from lists on the CLI, and
  `DisableExitKeys` still removes every quit key.

**Non-Goals:**

- Changing which actions each screen offers.

## Decisions

- **App-owned hint lines.** The widget footer is always off; each view renders
  `renderHintLine(Actions())`, wrapped to the width, and sizes its list from the measured chrome so
  the hint never falls off the bottom row.
- **`q` quits, `Esc` goes back.** An earlier draft of this pass unbound the list `Quit` key
  everywhere, which left CLI users only `Ctrl+C` and made `DisableExitKeys` meaningless on lists.
  `bindListQuit` instead binds `Quit` to `q` alone, so `Esc` is free to mean "back", and calls
  `DisableQuitKeybindings` when the host disables exit keys, which also stops bubbles re-enabling
  the binding after a filter closes. `withListQuitHint` adds `q: quit` to the rendered hint only
  while the key is live; the views' `Actions()` are unchanged, so an embedder still gets its quit
  action from `AppModel`.
- **Chat `Esc` is "back" when idle.** It still cancels an in-flight reply or ends a routine first;
  only with nothing in flight does it navigate, through the existing navigation gate.
- **Wrap by display width.** `wordWrap` measures display columns and hard-breaks a token wider
  than the line, so wide runes and long paths wrap instead of overflowing.
- **The real cursor.** The textarea's virtual cursor is off and `chatModel.Cursor()` positions the
  terminal cursor from the same region order `View()` renders; a test pins the two together.

## Risks / Trade-offs

- `Esc` on the agent picker used to quit on the CLI (bubbles bound it to `Quit`). It no longer
  does; `q` and `Ctrl+C` still quit, and the hint line says so.
