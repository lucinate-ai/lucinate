# Chat UX delta

## ADDED Requirements

### Requirement: Header permission mode loading

On connections with permission modes, the chat view SHALL read the current session's mode on chat
start, after each completed turn and after `/reset`, and SHALL discard results for a session that
is no longer current.

#### Scenario: Mode changed from another client
- **GIVEN** an open chat whose session mode is changed from another client
- **WHEN** the next turn completes
- **THEN** the header shows the new mode

## MODIFIED Requirements

### Requirement: Header bar layout

The header line SHALL show agent, model, thinking, permission mode, connection and update state on the left, and context usage on the right, plus the cumulative cost figure only when the cost-estimate preference is enabled (off by default). The renderer SHALL cap the percentage at 999% so a runaway numerator never widens the header past three digits.

#### Scenario: Left-hand header content
- **WHEN** the header is rendered
- **THEN** the left side shows agent name · model ID (last path component) · thinking level (if set and not `off`) · permission mode as `perm:<mode>` (only when the session overrides the default) · connection status (only when not connected) · update-available badge (only when `prefs.UpdateChecksEnabled()` and the startup check found a newer release)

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
