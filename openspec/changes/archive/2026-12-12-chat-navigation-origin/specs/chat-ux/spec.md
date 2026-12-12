# Spec Delta

## ADDED Requirements

### Requirement: Esc steps back to the view the chat was opened from

In a live chat, with nothing in flight and no active routine, Esc SHALL return to the view the
chat was opened from: the sessions browser when the user picked a session there, otherwise the
agent picker. Esc SHALL NOT return to the agent picker in every case.

#### Scenario: Chat opened from the agent picker
- **GIVEN** a chat opened by picking an agent in the agent picker
- **WHEN** the user presses Esc with nothing in flight and no active routine
- **THEN** the agent picker is shown

#### Scenario: Chat opened from the sessions browser
- **GIVEN** a chat opened by selecting a session in the sessions browser
- **WHEN** the user presses Esc with nothing in flight and no active routine
- **THEN** the sessions browser is shown instead of the agent picker

### Requirement: The back confirmation names the destination

When leaving the chat with Esc would discard queued messages or cancel the active routine, the
confirmation prompt SHALL name the view the user is returning to, not always "Switching agents".

#### Scenario: Confirmation from a sessions-origin chat
- **GIVEN** a chat opened from the sessions browser with queued messages at risk
- **WHEN** the user presses Esc
- **THEN** the prompt states that returning to sessions will discard the queued messages

#### Scenario: Confirmation from a picker-origin chat
- **GIVEN** a chat opened from the agent picker with queued messages at risk
- **WHEN** the user presses Esc
- **THEN** the prompt states that switching agents will discard the queued messages
