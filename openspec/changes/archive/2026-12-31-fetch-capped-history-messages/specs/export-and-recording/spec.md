## ADDED Requirements

### Requirement: Transcripts carry capped messages whole

`/export` and `/record` SHALL write the whole text of a message the gateway capped in history
whenever the chat view has it.

#### Scenario: Export after a long reply

- **GIVEN** a reply longer than the gateway's history cap
- **WHEN** `/export` is run after the post-turn refresh
- **THEN** the transcript holds the whole reply
