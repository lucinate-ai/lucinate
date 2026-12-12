# Spec Delta

## MODIFIED Requirements

### Requirement: Header bar layout

The header line SHALL show agent, model, thinking, connection and update state on the left, and context usage on the right, plus the cumulative cost figure only when the cost-estimate preference is enabled (off by default). The renderer SHALL cap the percentage at 999% so a runaway numerator never widens the header past three digits.

#### Scenario: Left-hand header content
- **WHEN** the header is rendered
- **THEN** the left side shows agent name · model ID (last path component) · thinking level (if set and not `off`) · connection status (only when not connected) · update-available badge (only when `prefs.UpdateChecksEnabled()` and the startup check found a newer release)

#### Scenario: Right-hand context usage shape
- **GIVEN** the gateway has reported a context window for the active session
- **WHEN** the header is rendered
- **THEN** the right side shows `tokens: 65k/1.0m (7%)` followed by `  $0.42` only when the cost-estimate preference is enabled
- **AND** otherwise it shows the legacy `tokens: 125.5K (2.3K cached)` shape, again with the cost figure appended only when the preference is enabled

#### Scenario: Cost figure hidden by default
- **GIVEN** the cost-estimate preference has never been set (or is off)
- **WHEN** the header is rendered
- **THEN** the right side shows the token counts and percentage but no `$` figure

#### Scenario: Percentage capped at 999%
- **WHEN** a runaway numerator would push the percentage past three digits
- **THEN** the renderer caps the displayed percentage at 999%

## ADDED Requirements

### Requirement: Cost estimate in the chat header is optional

The `/settings` screen SHALL offer a boolean row that controls whether the chat header shows the cumulative cost estimate, stored in the preferences file. The setting SHALL be off by default, including for config files written before the field existed, and SHALL NOT affect the `/stats` table, which always reports cost when the backend provides it.

#### Scenario: Toggling the setting in /settings
- **GIVEN** the user is on the `/settings` screen
- **WHEN** they toggle the "Show cost estimate in chat header" row
- **THEN** the new value is persisted to the preferences file
- **AND** the chat header immediately shows or hides the `$` figure without reconnecting

#### Scenario: Existing config files read as off
- **GIVEN** a preferences file written before this setting existed (no field present)
- **WHEN** the preferences are loaded
- **THEN** the cost estimate is treated as disabled

#### Scenario: Token counts are unaffected
- **GIVEN** the cost-estimate preference is off
- **WHEN** the header is rendered
- **THEN** the token counts and context percentage still appear exactly as before