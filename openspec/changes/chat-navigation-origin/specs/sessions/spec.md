# Spec Delta

## ADDED Requirements

### Requirement: Session browser back returns to the opening chat

Pressing Esc in the sessions browser SHALL return to the chat that opened it while that chat is
still the active chat. When the active chat was created by selecting a session in this browser,
Esc SHALL return to the agent picker instead, so Esc in the chat and Esc in the browser cannot
bounce the user between them.

#### Scenario: No session selected
- **GIVEN** the sessions browser was opened from the chat via `/sessions` and no session has been selected
- **WHEN** the user presses Esc in the browser
- **THEN** that chat is shown again

#### Scenario: A session was selected
- **GIVEN** the user selected a session in the browser, opening a new chat, and then used the new chat's back action to return to the browser
- **WHEN** the user presses Esc in the browser
- **THEN** the agent picker is shown
- **AND** the new chat is not shown again
