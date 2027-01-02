## MODIFIED Requirements

### Requirement: Event translation to protocol events

Translating Hermes notifications to `protocol.Event` SHALL be a pure function. `tool.start` SHALL map to `EventAgent` stream=`tool` phase=`start` and `tool.complete` to phase=`result`, paired by the server's `tool_id`. Card success/error state SHALL derive from `result.error` (and `result.exit_code`), not an `isError` field. The translated result SHALL carry the text of the whole `result`: any error first, then its textual fields, falling back to the result as JSON. `thinking.delta` and `reasoning.delta` SHALL map to `EventAgent` stream=`thinking`. `error` events SHALL surface as `protocol.ChatEvent` state=`error`.

#### Scenario: Tool events render tool cards with the server-supplied id
- **GIVEN** a `tool.start` followed by a `tool.complete` sharing a `tool_id`
- **WHEN** the events are translated
- **THEN** they produce an `EventAgent` start + result pair keyed on that `tool_id`
- **AND** a `tool.complete` whose `result.error` is non-null (or `exit_code` non-zero) marks the card as an error result

> **Detail:** Payload shapes: `tool.start` carries `{tool_id, name, context}`; `tool.complete` carries `{tool_id, name, args, duration_s, result}`; `error` carries `{message}`. Hermes supplies `tool_id` on both tool events, so no id is synthesised.

#### Scenario: Translation is a pure, testable function
- **WHEN** the translation function is called with a notification
- **THEN** it returns the mapped `protocol.Event` values without requiring a live socket, so it can be table-tested exhaustively against the Phase 0 golden fixtures

#### Scenario: Thinking and error events
- **WHEN** a `thinking.delta` or `reasoning.delta` notification is translated
- **THEN** it maps to `EventAgent` stream=`thinking`
- **AND** an `error` notification maps to `protocol.ChatEvent` state=`error`

#### Scenario: A failed command keeps its output
- **GIVEN** a `tool.complete` whose result has both `error` and `output`
- **WHEN** the event is translated
- **THEN** the translated result contains the error followed by the output

#### Scenario: A result with no recognised text field
- **WHEN** a result is a structured object without `output`, `content`, `stdout`, `stderr` or `diff` text
- **THEN** the translated result contains it as JSON
