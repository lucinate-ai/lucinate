## ADDED Requirements

### Requirement: /attach stages a local file
`/attach <path>` SHALL read the file and stage it for the next message, expanding a leading `~` and accepting a quoted or unquoted path containing spaces.

#### Scenario: Stage a file
- **GIVEN** a connection that supports attachments
- **WHEN** the user submits `/attach ~/notes.txt`
- **THEN** `notes.txt` is staged and nothing is sent

### Requirement: /attach refuses unsuitable files before reading them
`/attach` SHALL refuse, without reading contents, a path that is not a regular file, is empty, or exceeds the backend's per-file or per-message limit.

#### Scenario: Oversized file
- **GIVEN** a file larger than the backend's limit
- **WHEN** the user attaches it
- **THEN** an error names the size and the limit, and nothing is staged

### Requirement: /detach removes staged files
`/detach <n>` SHALL remove the nth staged file and a bare `/detach` SHALL remove all of them.

#### Scenario: Remove one
- **GIVEN** two staged files
- **WHEN** the user submits `/detach 1`
- **THEN** only the second remains staged

### Requirement: Attachment commands need backend support
On a connection without attachment support, `/attach` and `/detach` SHALL report that the command is not available.

#### Scenario: OpenAI-compatible connection
- **GIVEN** an OpenAI-compatible connection
- **WHEN** the user submits `/attach notes.txt`
- **THEN** a system error says `/attach` is not available on this connection

### Requirement: /attach completes file paths
Tab after `/attach ` SHALL complete the argument against local directories and regular files, case-sensitively, listing hidden entries only when the typed name starts with a dot.

#### Scenario: Absolute path
- **GIVEN** the input `/attach /tmp/Rep` and a file `/tmp/Report.pdf`
- **WHEN** the user presses Tab
- **THEN** the input becomes `/attach /tmp/Report.pdf`
