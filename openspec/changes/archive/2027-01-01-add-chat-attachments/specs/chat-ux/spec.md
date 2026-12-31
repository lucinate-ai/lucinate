## ADDED Requirements

### Requirement: Staged files are listed above the composer
While files are staged, the chat view SHALL list their positions, names and sizes above the input.

#### Scenario: Two files staged
- **GIVEN** two staged files
- **WHEN** the view renders
- **THEN** both are listed with numbers usable by `/detach`

### Requirement: Staged files go with the next typed message
The next typed chat message SHALL carry the staged files and clear the list; shell commands and routine steps SHALL NOT take them.

#### Scenario: Shell command in between
- **GIVEN** a staged file
- **WHEN** the user runs `!ls` and then sends a message
- **THEN** the file is sent with the message

### Requirement: Queued messages keep their files
A queued message SHALL keep the files it was submitted with until it is sent, recalled or discarded.

#### Scenario: Another file staged while queued
- **GIVEN** a queued message with file A
- **WHEN** the user stages file B before the queue drains
- **THEN** the queued message is sent with A alone and B stays staged

#### Scenario: Recall
- **GIVEN** a queued message with a file
- **WHEN** the user presses Up in an empty input
- **THEN** its text returns to the input and its file is staged again

### Requirement: The transcript names attached files
A user turn SHALL show the names of the files sent with it, both live and after history is reloaded from the server.

#### Scenario: History refresh
- **GIVEN** a sent message with a file
- **WHEN** the turn completes and history is refreshed
- **THEN** the user turn still names the file

### Requirement: A failed send names the files not sent
When a send carrying files fails, the chat view SHALL show the backend's error and the names of those files.

#### Scenario: Gateway rejects an image
- **GIVEN** a message with an image
- **WHEN** the gateway rejects the send
- **THEN** the error includes the gateway's message and the image's name
