# Proposal

## Why

Two reviews of the running app at 86x25 and 80x24, one for product design and one for terminal
craft, found the shared screens hard to read and in places misleading:

- list screens showed the bubbles widget's own key footer, which advertised widget keys rather
  than the view's actions, and at 80x24 the hint line fell off the last row;
- the chat's `Esc` did nothing when no reply was in flight, although the README said it went
  back to the agent list;
- the model picker opened empty until a character was typed, showed two rows per model and
  printed the id twice when a gateway reports the id as the name;
- session rows showed the raw key twice instead of a title and an age;
- `/stats` could print "Stats not yet loaded..." forever and sent an empty session key;
- long lines were wrapped by bytes, so wrapped lines glued together and words were lost;
- the app drew a virtual cursor while the terminal drew its own, so two cursors blinked.

## What Changes

- **One hint line per list screen.** Each list screen renders its own hint from its actions,
  wrapped to the width and kept on screen at 80x24. While `q` can quit, the hint says so.
- **Quit stays on `q`; `Esc` means back.** List screens quit with `q` only (not `Esc`), and not
  at all when the host disables exit keys. In the chat, `Esc` with nothing in flight goes back
  to the agent picker.
- **Model picker rows.** One row per model with the qualified reference dimmed, duplicates
  removed, rows present on open, a `1/12` page counter, and no repeated id.
- **Session rows.** `<title> · 2h ago` with a rune-safe preview; the key appears on the selected
  row only; `/` filters over title and preview.
- **`/stats` always answers** with the table, the error, or "not available on this connection",
  and sends the chat's session key.
- **Display-width wrapping**, a textual `You (queued):` marker, a header whose cost block
  degrades instead of disappearing, higher-contrast dim text, and the terminal's real cursor in
  the composer.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `chat-ux`: `Esc` in the chat, list-screen hints and quit key, the model picker rows, the header
  cost block, and the composer cursor.
- `sessions`: session browser rows and filtering.
- `commands`: `/stats` always answers.
- `message-rendering`: the queued marker and display-width wrapping.

## Impact

- `internal/tui`: `actions.go`, `chat.go`, `commands.go`, `render.go`, `models.go`,
  `sessions.go`, `select.go`, `connections.go`, `crons.go`, `routines.go`, `styles.go`, `app.go`.
- No backend changes.
