## ADDED Requirements

### Requirement: Esc clears the session filter before going back

Pressing Esc while the session browser list is filtered SHALL clear the filter and keep the
browser open.

#### Scenario: A filter is being typed
- **GIVEN** the filter input is focused in the sessions browser
- **WHEN** the user presses Esc
- **THEN** the filter is cleared and the browser stays open

#### Scenario: A filter has been applied
- **GIVEN** the list is narrowed by an applied filter
- **WHEN** the user presses Esc
- **THEN** the full list is shown again
- **AND** the next Esc leaves the browser
