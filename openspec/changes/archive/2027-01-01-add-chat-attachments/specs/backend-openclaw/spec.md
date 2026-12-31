## ADDED Requirements

### Requirement: Files travel on chat.send
The OpenClaw backend SHALL send a turn's files as base64 entries with `fileName` and `mimeType` in the `chat.send` `attachments` array.

#### Scenario: Message with a text file
- **GIVEN** a staged `notes.txt`
- **WHEN** the message is sent
- **THEN** `chat.send` carries the message and one attachment holding the file's bytes

### Requirement: Attachment limits fit one frame
The OpenClaw backend SHALL limit images to 6 MiB, other files to 20 MiB, and the files of one message together to what fits base64-encoded within the gateway's `maxPayload`.

#### Scenario: Default frame size
- **GIVEN** a `maxPayload` of 25 MiB
- **WHEN** a 19 MiB file is attached
- **THEN** it is refused before being read
