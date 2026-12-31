## ADDED Requirements

### Requirement: Gateway approvals are answered from the ask panel

The chat view SHALL show each exec or plugin approval of its session in the ask panel, naming what
is asked: the command, directory and any gateway warning for exec; the title, description, tool,
plugin and severity for a plugin. Approvals carrying no session key SHALL be shown too. The
transcript line recording an answer SHALL name the request answered.

#### Scenario: Exec approval requested

- **WHEN** `exec.approval.requested` arrives for the chat's session
- **THEN** the panel shows the command, its directory and the keys for the allowed decisions

#### Scenario: Answered while the user is on another view

- **GIVEN** the user has opened another view from the chat
- **WHEN** an approval is requested or resolved
- **THEN** the chat reflects it on return

### Requirement: Only the allowed decisions are offered

The panel SHALL offer `y` (allow once), `a` (allow always) and `n`/Esc (deny) only for the
decisions the request allows, and SHALL send no other decision. A key whose decision is not
allowed SHALL NOT fall back to a different one.

#### Scenario: Allow always not allowed

- **GIVEN** an approval allowing `allow-once` and `deny`
- **WHEN** the user presses `a`
- **THEN** nothing is sent and the approval stays on screen

### Requirement: Questions queue instead of replacing each other

A question arriving while another is on screen SHALL wait behind it. Answering or closing the one
on screen SHALL show the next, and the panel SHALL say how many are waiting. No question SHALL be
answered without a key press.

#### Scenario: Two approvals pending

- **GIVEN** an approval on screen
- **WHEN** a second one is requested
- **THEN** the first stays on screen and the panel reports one more waiting

#### Scenario: Hermes asks queue too

- **GIVEN** a Hermes ask on screen
- **WHEN** another Hermes ask arrives
- **THEN** it is shown after the first is answered or withdrawn

### Requirement: Answer keys are held when a question appears under the user's fingers

The panel SHALL swallow its answer keys for a short period after a gateway approval appears and
after any question is promoted from the queue. While a `(y/n)` confirmation is waiting, the panel
SHALL take no keys.

#### Scenario: Double press

- **GIVEN** two queued approvals
- **WHEN** the user presses `y` twice in quick succession
- **THEN** only the first is allowed and the second stays on screen

### Requirement: Approvals of other sessions are announced, not answered

An approval raised by a different session SHALL NOT be answerable in this chat. While any is
pending, the chat SHALL show a line naming that session.

#### Scenario: Another session is waiting

- **WHEN** an approval is requested for a different session
- **THEN** the line names that session and no key answers it

### Requirement: Pending approvals are loaded on opening and after reconnecting

The chat view SHALL list pending approvals when it opens and after the gateway connection is
restored, and SHALL drop those it held that the gateway no longer reports.

#### Scenario: Approval raised while disconnected

- **GIVEN** an approval was requested while the connection was down
- **WHEN** the connection is restored
- **THEN** it appears in the panel

#### Scenario: Resolved while disconnected

- **GIVEN** an approval on screen
- **WHEN** it is resolved while the connection is down and the list no longer reports it
- **THEN** the panel closes it

### Requirement: An approval that ends elsewhere closes

The panel SHALL close an approval when `exec.approval.resolved`, `plugin.approval.resolved` or the
corresponding `removed` event names it, or when it expires, and SHALL record why if it was on
screen. A later event or list entry SHALL NOT revive it.

#### Scenario: Resolved from another client

- **GIVEN** an approval on screen
- **WHEN** another client denies it
- **THEN** the panel closes and the transcript records that it was resolved elsewhere

#### Scenario: Expired

- **GIVEN** an approval on screen
- **WHEN** its expiry passes
- **THEN** the panel closes and the transcript records that it expired

### Requirement: A failed answer is not lost

If resolving fails, the approval SHALL return to the panel with the error shown. If the gateway
reports it no longer pending, the transcript SHALL state that the answer was not applied.

#### Scenario: Gateway unreachable

- **WHEN** resolving fails with a transport error
- **THEN** the approval is on screen again

#### Scenario: Someone else answered first

- **WHEN** resolving reports `backend.ErrApprovalGone`
- **THEN** the transcript states the answer was not applied

### Requirement: A long approval request can be read in full

When the requested command or detail does not fit the panel, the panel SHALL show its beginning
and end with the number of hidden lines, and the whole text SHALL be written to the transcript.

#### Scenario: Very long command

- **WHEN** an approval's command wraps to more lines than the panel shows
- **THEN** the transcript holds the whole command
