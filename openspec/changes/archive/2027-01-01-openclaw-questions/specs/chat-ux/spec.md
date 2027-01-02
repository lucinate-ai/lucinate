## ADDED Requirements

### Requirement: Gateway questions are answered from the ask panel

A pending question request of the chat's session SHALL appear in the ask panel, one question at a
time with its position when there are several, showing each option's label and description. The
user SHALL be able to choose one option, or several where the question allows it, or type an
answer where the question has no options or accepts a custom one. All answers SHALL be submitted
together after the last question. Gateway-supplied text SHALL have control and format characters
spelled out.

#### Scenario: Several questions

- **GIVEN** a request with two questions
- **WHEN** the user answers the first
- **THEN** the second is shown and nothing is sent until it too is answered

#### Scenario: Custom answer

- **GIVEN** a question that accepts a custom answer
- **WHEN** the user chooses `Other…`, types text and presses enter
- **THEN** that text is the answer

### Requirement: Question panel keys

The user SHALL be able to return to an earlier question and to skip the whole request with esc.
The panel SHALL take keys and pastes only while the composer is empty and no `(y/n)`
confirmation is waiting, for secret questions too, and SHALL otherwise say what to do first.
Keys and pastes SHALL be held briefly when a question appears and when the composer or a
confirmation hands it the keyboard. While a secret question holds them, each swallowed input
SHALL restart the hold.

#### Scenario: Skip

- **WHEN** the user presses esc on the options
- **THEN** the request is skipped and the transcript says so

#### Scenario: Secret asked while a draft is typed

- **GIVEN** a draft in the composer and a secret question
- **WHEN** the user types, pastes or presses enter
- **THEN** the input goes to the composer and the panel says to send or clear the draft

#### Scenario: Draft sent while a secret is asked

- **GIVEN** a secret question waiting behind a draft
- **WHEN** the user sends the draft and at once presses enter or pastes again
- **THEN** nothing reaches the masked field and nothing is submitted

### Requirement: Secret answers stay out of everything Lucinate keeps

A secret question SHALL be typed into a masked field, naming where the gateway will store the
value. The value SHALL NOT appear in the screen output, transcript, composer, input history,
recordings, exports or debug log, including in error text reported after a failed answer. While
the field has the keyboard, pastes SHALL go to it and never to the composer; a paste made while a
`(y/n)` confirmation waits on an empty composer SHALL go to neither. A multi-line paste SHALL be
refused.

#### Scenario: Typing and pasting a secret

- **GIVEN** a secret question and an empty composer
- **WHEN** the user types or pastes the value and presses enter
- **THEN** the value is sent to the gateway and appears nowhere else

#### Scenario: Failed answer

- **WHEN** submitting a secret fails with an error that quotes the value
- **THEN** the reported error omits it and the question is asked again with an empty field

### Requirement: Question lifecycle follows the gateway

Pending questions SHALL be listed when a chat opens and after a reconnect. A question answered,
skipped, expired or no longer listed SHALL leave the panel, with a transcript line saying why
when it was on screen. An answer refused because the question had ended SHALL be reported as not
applied; any other failure SHALL bring the question back with its answers, except secrets.
Questions of another session SHALL be announced and not answerable.

#### Scenario: Answered elsewhere

- **WHEN** another client answers the question on screen
- **THEN** the panel closes and the transcript says it was answered elsewhere

#### Scenario: Expired

- **WHEN** the gateway reports the question expired
- **THEN** the panel closes and the transcript says it expired

#### Scenario: Restored after reconnect

- **GIVEN** a question raised while the connection was down
- **WHEN** the connection is restored
- **THEN** the question is shown
