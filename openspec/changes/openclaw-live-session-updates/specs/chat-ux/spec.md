## ADDED Requirements

### Requirement: Live updates to the open session

On a backend that reports session events, the chat view SHALL show content added
to the open session from elsewhere without the session being reopened. Events for
other sessions MUST NOT change the transcript.

#### Scenario: Message from another source

- **GIVEN** an open chat that is idle
- **WHEN** another client, a scheduled job or a channel adds a message to the session
- **THEN** the message appears in the transcript

#### Scenario: Session reset elsewhere

- **GIVEN** an open chat with earlier messages
- **WHEN** the session is reset from elsewhere
- **THEN** the earlier messages are removed
- **AND** a note says the session was reset

#### Scenario: Another view is open

- **GIVEN** the user has moved from the chat to another view
- **WHEN** a message is added to the session
- **THEN** it is shown on returning to the chat

### Requirement: Live refresh keeps local rows

A refresh caused by a session event MUST keep the rows that exist only in this
client, such as command output and error notices, after the conversation row they
followed.

#### Scenario: Help output survives

- **GIVEN** the transcript shows the output of `/help`
- **WHEN** a message is added to the session from elsewhere
- **THEN** the `/help` output remains
- **AND** the new message appears after it

### Requirement: Live refresh waits for the turn in flight

While a turn started by this client is in flight, the chat view MUST NOT apply a
refresh caused by a session event.

#### Scenario: Event during a streaming reply

- **GIVEN** a reply to this client's message is streaming
- **WHEN** a session event arrives
- **THEN** the transcript is not reloaded until the turn has ended

### Requirement: Runs started elsewhere leave the streaming turn alone

Streaming, completion and tool events from a run this client did not start MUST
NOT alter the reply this client is waiting for.

#### Scenario: Overlapping run

- **GIVEN** a reply to this client's message is streaming
- **WHEN** events arrive for a different run in the same session
- **THEN** the streaming reply is unchanged

#### Scenario: Message folded into a run already in progress

- **GIVEN** this client's run ends without a reply because its message joined another run
- **WHEN** that run produces the reply
- **THEN** the reply fills the waiting turn

### Requirement: Model changes made elsewhere

The chat view SHALL update the model shown for the session when it is changed
from elsewhere.

#### Scenario: Another client switches model

- **GIVEN** an open chat
- **WHEN** another client changes the session's model
- **THEN** the header shows the new model
