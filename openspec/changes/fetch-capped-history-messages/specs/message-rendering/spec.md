## ADDED Requirements

### Requirement: The finished reply is taken from the final event

When the `final` event of a turn carries text that extends what the deltas streamed, the system
SHALL show the longer text.

#### Scenario: Last delta stops short

- **GIVEN** a streaming reply whose last delta holds only the start of it
- **WHEN** the `final` event carries the whole reply
- **THEN** the whole reply is on screen before any history refresh

#### Scenario: Final text does not extend the stream

- **GIVEN** a streaming reply
- **WHEN** the `final` event carries shorter or unrelated text
- **THEN** the streamed text stays as it is

### Requirement: Capped history messages are fetched whole

When a history load or refresh returns a user or assistant message whose text the backend marks as
capped, and the backend can fetch single entries, the system SHALL show the whole entry in place of
the capped preview.

#### Scenario: Long reply survives the post-turn refresh

- **GIVEN** a reply longer than the gateway's history cap has finished streaming
- **WHEN** the post-turn history refresh returns a capped preview with the entry's id
- **THEN** the entry is fetched and the whole reply stays on screen

#### Scenario: Reopened session shows whole messages

- **GIVEN** a session holding a long user message and a long assistant reply
- **WHEN** its history is loaded
- **THEN** both are shown whole

#### Scenario: Only tool output was capped

- **GIVEN** a history message marked capped only in its tool blocks
- **WHEN** history is loaded
- **THEN** no entry is fetched for it

### Requirement: Whole-entry fetches are bounded

The system SHALL run at most four whole-entry fetches at once, within a total budget of 30 seconds
per history load or refresh.

#### Scenario: Many capped messages

- **GIVEN** a history window with more than four capped messages
- **WHEN** it is loaded
- **THEN** no more than four fetches are in flight at any moment

### Requirement: Fetched entries are not requested again

The system SHALL reuse a fetched entry, or a definitive answer that it is unavailable, for the life
of the chat view.

#### Scenario: Refresh reuses earlier answers

- **GIVEN** a capped message whose entry was fetched
- **WHEN** a later refresh returns the same capped preview
- **THEN** the whole entry is shown without another request

#### Scenario: A failed request is retried

- **GIVEN** a fetch that failed because the request itself failed
- **WHEN** a later refresh returns the same capped preview
- **THEN** the entry is requested again

### Requirement: Unavailable entries keep a marked preview

When the whole entry cannot be obtained, the system SHALL keep the capped preview and MUST NOT
blank, drop or shorten the message.

#### Scenario: Entry too large to return

- **GIVEN** the backend answers that an entry is oversized
- **WHEN** history is shown
- **THEN** the preview is shown, marked as truncated because the full message is too large

#### Scenario: Request fails

- **GIVEN** the fetch for an entry fails
- **WHEN** history is shown
- **THEN** the preview is shown, marked as truncated because the full message could not be loaded

#### Scenario: Nothing visible is left of a user preview

- **GIVEN** a capped user preview whose visible text is entirely removed by envelope stripping
- **WHEN** its entry cannot be fetched
- **THEN** a row carrying the truncation marker is still shown

### Requirement: A refresh never shortens text on screen

When a refresh can offer only a capped preview for a message whose longer text is already on screen,
the system SHALL keep the text on screen.

#### Scenario: Fetch fails after streaming

- **GIVEN** a long reply has streamed in full
- **WHEN** the post-turn refresh returns a capped preview and the fetch fails
- **THEN** the streamed reply stays on screen
- **AND** the recording, if any, receives the streamed reply rather than the preview

#### Scenario: Streamed turn split into several entries

- **GIVEN** a turn streamed as one reply that history returns as several messages
- **WHEN** one of them can only be shown capped
- **THEN** the screen is left as it is, without repeating any part of the reply

#### Scenario: Placeholder for a streamed reply

- **GIVEN** a reply has streamed
- **WHEN** the refresh returns only the too-large placeholder for it
- **THEN** the screen is left as it is

### Requirement: A late older refresh is ignored

The system SHALL NOT merge a history refresh issued before one that has already been merged.

#### Scenario: Slow refresh finishes last

- **GIVEN** two refreshes, the older one still fetching whole entries
- **WHEN** the newer one is merged first and the older one finishes afterwards
- **THEN** the newer turn stays on screen
