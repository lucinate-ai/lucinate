# Proposal

## Why

On the chat screen, Esc with nothing in flight always returns to the agent picker, wherever the
chat was opened from. The app's convention says Esc always steps backwards, but the picker is the
app's home, not necessarily the screen the user came from. A user who picked a session from the
sessions browser, then pressed Esc expecting to step back to the list they were browsing, is
instead dropped on the agent picker.

The cron browser already solves this: it records the view it was opened from and returns there.
Chat does not, and neither does the sessions browser it can be reached from.

## What Changes

- The chat screen remembers the view it was opened from: the agent picker or the sessions browser.
- Esc from chat with nothing in flight returns to that origin view instead of always the picker.
- The navigation-confirm prompt names the real destination ("Switching agents" or "Returning to
  sessions") when a routine or queued messages are at risk.
- The sessions browser's Esc returns to the chat that opened it only when that chat did not itself
  originate from the browser. When it did (the user picked a session from this list), Esc returns
  to the agent picker, so chat and sessions cannot bounce the user between each other.
- Cron transcript and crons-list origin behaviour is unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `chat-ux`: Esc with nothing in flight steps back to the view the chat was opened from, with the
  confirm prompt naming that destination.
- `sessions`: the session browser's back destination, including the bounce-back guard when the
  active chat originated from the browser.

## Impact

- `internal/tui/app.go`: chat-origin state on the app model; back handling for chat and sessions;
  the handlers that create chats set the origin.
- `internal/tui/chat.go`: the navigation-confirm label follows the chat's origin.
- `internal/tui/app_test.go` and `internal/tui/chat_test.go`: state-transition tests for each
  origin and the loop guard.
- No backend, API, or configuration changes.
