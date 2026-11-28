## MODIFIED Requirements

### Requirement: Queued-message footer

Messages submitted while a turn streams SHALL be held in `chatModel.pendingMessages` and rendered by `renderPendingMessages` as dim/italic `You (queued):` shadows in a fixed footer **below** the tool-activity strip, not in the transcript. `applyLayout` SHALL reserve the footer's height via `pendingHeight` and re-run whenever the queue changes. `drainQueue` SHALL dispatch queued messages in FIFO order once the in-flight turn finalises.

#### Scenario: Queued message shown as a footer shadow

- **GIVEN** a turn is streaming
- **WHEN** the user submits another message
- **THEN** it is held in `chatModel.pendingMessages` and rendered by `renderPendingMessages` as a dim/italic `You (queued):` shadow in the fixed footer below the tool-activity strip, not in the scrollable transcript

#### Scenario: Viewport reclaims rows as the queue drains

- **WHEN** the queue changes (enqueue, `drainQueue`, up-arrow recall, or cancel)
- **THEN** `applyLayout` re-runs, reserving the footer height via `pendingHeight` so the viewport reclaims the rows as the queue drains

#### Scenario: Queued messages dispatched in FIFO order

- **WHEN** the in-flight turn finalises
- **THEN** `drainQueue` dispatches each queued message in FIFO order

> **Detail:** The footer placement keeps the reading order intuitive: transcript (what happened) → tool strip (what's running) → queued shadows (what's next). Only an error notification sits lower, between the queue and the input; see the `chat-ux` spec (view region order) for the full top-to-bottom layout.

## ADDED Requirements

### Requirement: Text wraps by display width

Wrapped transcript and help text SHALL be measured in display columns, not bytes, so lines with
multi-byte or wide characters wrap at the right place and no word is lost or glued onto the
previous line. A single token wider than the line SHALL be broken at the boundary.

#### Scenario: Accented text wraps without losing words
- **GIVEN** a paragraph with multi-byte characters wider than the view
- **WHEN** it is wrapped
- **THEN** every word appears once and no wrapped line exceeds the width

#### Scenario: A long path is hard-broken
- **GIVEN** an absolute path longer than the view width
- **WHEN** it is wrapped
- **THEN** it is broken at the width instead of overflowing
