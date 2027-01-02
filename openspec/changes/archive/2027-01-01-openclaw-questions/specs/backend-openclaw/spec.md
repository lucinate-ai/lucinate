## ADDED Requirements

### Requirement: Gateway questions are listed, answered and skipped

The OpenClaw backend SHALL implement `backend.QuestionBackend`, listing pending questions with
`question.list`, answering with `question.resolve` and the selected values keyed by question ID,
and skipping with `question.resolve` and `cancel: true`. A selected option SHALL be sent as its
`value` when it has one and its label otherwise.

#### Scenario: Answering several questions

- **GIVEN** a pending request with two questions, the second allowing several answers
- **WHEN** the user's selections are submitted
- **THEN** one `question.resolve` carries an array of values for each question ID

### Requirement: Question support degrades without new permissions

The backend SHALL NOT request additional operator scopes or capabilities for questions. A
gateway without the question methods SHALL be treated as having no pending questions. A refusal
because the question is unknown or already ended SHALL be reported as
`backend.ErrQuestionGone`.

#### Scenario: Already answered

- **WHEN** the gateway refuses an answer because the question was already answered
- **THEN** the error matches `backend.ErrQuestionGone`

#### Scenario: Older gateway

- **WHEN** `question.list` is refused as an unknown method
- **THEN** no error is shown and no question is listed
