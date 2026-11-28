## ADDED Requirements

### Requirement: /stats always answers

A `/stats` the user typed SHALL always end in an answer: the usage table, the load error, or
"/stats is not available on this connection" for a backend without `UsageBackend` or one that
returns no usage. The usage load SHALL send the chat's own session key, and a chat without a
session SHALL say so instead of asking the backend.

#### Scenario: /stats on a backend without usage
- **GIVEN** a backend that does not implement `UsageBackend`
- **WHEN** the user submits `/stats`
- **THEN** a system message says `/stats` is not available on this connection

#### Scenario: /stats reports a load failure
- **GIVEN** a usage load that fails
- **WHEN** the user has submitted `/stats`
- **THEN** a system message reports the error instead of a loading placeholder
