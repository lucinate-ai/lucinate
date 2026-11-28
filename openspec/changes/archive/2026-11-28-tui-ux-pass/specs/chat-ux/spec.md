## ADDED Requirements

### Requirement: Esc in an idle chat goes back

When the chat has no response in progress, no active routine and no cron transcript open, `Esc`
SHALL return to the agent picker through the navigation gate. With a response in progress or a
routine active, `Esc` SHALL keep its existing meaning (see "Input key bindings").

#### Scenario: Esc with nothing in flight goes back
- **GIVEN** the chat has no response in progress and no active routine
- **WHEN** the user presses Esc
- **THEN** the view returns to the agent picker through the navigation gate

#### Scenario: Esc still cancels a reply first
- **GIVEN** a response is in progress
- **WHEN** the user presses Esc
- **THEN** the response is cancelled and the chat stays open

### Requirement: The header's usage block degrades on a narrow terminal

When the header is too narrow for the full right-hand usage block, the renderer SHALL fall back
to a compact form, then to the percentage alone, before truncating the left-hand title, and SHALL
omit the block only when not even the percentage fits.

#### Scenario: A narrow header keeps a shorter usage block
- **GIVEN** a header too narrow for the full context-usage block
- **WHEN** the header is rendered
- **THEN** a compact form or the percentage alone is shown instead of dropping the block

### Requirement: List screens render one hint line of their own

Each list screen (agent picker, sessions, model picker, connections, crons, routines) SHALL render
a single hint line built from its own actions, word-wrapped to the view width, instead of the list
widget's key footer. The list SHALL be sized from the rows the screen's banner and hint occupy, so
the hint line stays on screen at 80x24. While a list's filter input has the keys, the hint SHALL
describe the filter (type, `enter` picks, `esc` clears) instead of the screen's actions.

#### Scenario: The hint fits an 80x24 terminal
- **GIVEN** the agent picker at 80x24 with more agents than rows
- **WHEN** the view renders
- **THEN** the hint line is the last visible block and is not cut off

#### Scenario: Filtering changes the hint
- **GIVEN** the session browser
- **WHEN** the user presses `/`
- **THEN** the hint describes typing, `enter` and `esc` for the filter

### Requirement: List screens quit with q only

On a list screen, `q` SHALL quit when the host allows exit keys, and the hint line SHALL show
`q: quit` while it does. `Esc` SHALL NOT quit from a list screen, so it can mean "back". When the
host passes `DisableExitKeys`, no list key SHALL quit and the hint SHALL NOT offer one. While a
filter has the keys, `q` SHALL be filter text.

#### Scenario: q quits from the agent picker on the CLI
- **GIVEN** the CLI on the agent picker
- **WHEN** the user presses `q`
- **THEN** the program quits

#### Scenario: Esc does not quit
- **GIVEN** the CLI on the agent picker
- **WHEN** the user presses Esc
- **THEN** the program does not quit

#### Scenario: A host that disables exit keys
- **GIVEN** a host running with `DisableExitKeys`
- **WHEN** the agent picker renders and the user presses `q`
- **THEN** the hint line offers no quit and the program does not quit

### Requirement: Model picker rows

The model picker SHALL render one row per model, with the qualified `<provider>/<id>` reference
dimmed beside the display name and omitted when it repeats the name. Duplicate models SHALL be
listed once. The picker SHALL show its rows as soon as it opens, before anything is typed, and its
page indicator SHALL read as a count (`1/12`).

#### Scenario: Rows on open
- **GIVEN** a backend that returns models
- **WHEN** the picker opens
- **THEN** the model rows are visible without typing a filter

#### Scenario: A model whose id is its name
- **GIVEN** a model whose display name equals its id
- **WHEN** the picker renders it
- **THEN** the id is printed once

### Requirement: The composer uses the terminal's cursor

The chat composer SHALL place the terminal's own cursor on the input instead of drawing a virtual
one, so exactly one cursor is visible. The cursor position SHALL be computed from the same region
order the chat view renders.

#### Scenario: One cursor in the input box
- **GIVEN** the chat view with a focused composer
- **WHEN** it renders
- **THEN** the textarea draws no virtual cursor
- **AND** the terminal cursor is on the first row inside the input box
