## ADDED Requirements

### Requirement: Files are uploaded as bytes before the prompt
The Hermes backend SHALL upload a turn's files before `prompt.submit`, images through `image.attach_bytes` (up to 25 MiB) and other files through `file.attach` with a data URL (up to 256 MiB), without sending a local path.

#### Scenario: Image and document
- **GIVEN** a message with a PNG and a text file
- **WHEN** it is sent
- **THEN** both are uploaded as bytes and the prompt text carries the text file's `@file:` reference

### Requirement: A failed turn leaves no image queued
If an upload or the prompt submission fails, the Hermes backend SHALL detach the images it queued for that turn.

#### Scenario: Submit rejected
- **GIVEN** an uploaded image
- **WHEN** `prompt.submit` fails
- **THEN** the backend calls `image.detach` for it

### Requirement: History separates attachments from typed text
The Hermes backend SHALL report a stored user message as the typed text plus the attached file names, omitting the attachment references and their expanded contents.

#### Scenario: Expanded file reference
- **GIVEN** a stored message with an attached file's `@file:` reference and its attached-context block
- **WHEN** history is fetched
- **THEN** the message text is what the user typed and the file is named
