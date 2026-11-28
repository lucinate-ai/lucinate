## ADDED Requirements

### Requirement: Session rows show a title and an age

Each session browser row SHALL show the session's title and how long ago it was updated
(`<title> · 2h ago`), with a dim preview line cut on rune boundaries. The raw session key SHALL
appear only on the selected row.

#### Scenario: A row shows title and age
- **GIVEN** a session titled "Plan the release" updated two hours ago
- **WHEN** the browser renders its row
- **THEN** the row reads `Plan the release · 2h ago` with the preview beneath it
- **AND** the session key is shown only when the row is selected

### Requirement: The session browser filters over title and preview

`/` SHALL open a filter over each session's title and preview, and `enter` SHALL pick the
highlighted session in one keystroke while the filter is open.

#### Scenario: Filtering by preview
- **GIVEN** the session browser
- **WHEN** the user presses `/` and types a word from a session's preview
- **THEN** that session is listed
