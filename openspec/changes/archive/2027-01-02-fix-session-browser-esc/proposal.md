## Why

A global Esc handler takes the key before the session browser sees it and always shows the chat.
After a session has been opened from the browser, Esc therefore alternates between chat and
browser, and Esc cannot clear the browser's list filter. With a filter applied, the browser's own
Back action also claims Esc.

## What Changes

- The session browser handles its own Esc, so Back follows the view that opened the chat.
- While the list is filtered, Esc clears the filter; the next Esc goes back.

## Capabilities

### New Capabilities

### Modified Capabilities

- `sessions`: Esc in a filtered session browser.

## Impact

`internal/tui` only.
