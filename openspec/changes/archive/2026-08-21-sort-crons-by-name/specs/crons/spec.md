## MODIFIED Requirements

### Requirement: List substate loads and renders jobs with local filtering

The list SHALL load on `Init()` via `loadJobs()`, which calls `CronsList(Enabled: "all", SortBy: "name", SortDir: "asc")`. The full slice SHALL be cached so the agent-filter toggle (`a`) re-applies locally without a round-trip. Each row SHALL render a name line and a chip line. The list SHALL bind: `enter` opens detail; `r` refreshes; `n` opens the create form; `d` starts the duplicate flow; `esc` emits `goBackFromCronsMsg{}` to return to the opening view (chat or the agent picker).

#### Scenario: Initial load and sort

- **WHEN** the list substate initialises via `Init()`
- **THEN** `loadJobs()` calls `CronsList(Enabled: "all", SortBy: "name", SortDir: "asc")` and caches the full slice on the model

#### Scenario: Agent-filter toggle applies locally

- **GIVEN** the full job slice is cached on the model
- **WHEN** the user presses `a` to toggle the agent filter
- **THEN** the filter is re-applied locally without a round-trip, because server-side filtering is not exposed in `CronListParams`

#### Scenario: Row rendering

- **WHEN** a job row is rendered
- **THEN** line 1 shows the bold name plus a dim relative-time chip (`in 8h`, `due`, `—`)
- **AND** line 2 shows chips for session target (`main`/`isolated`), wake mode (`now`/`heartbeat`), agent ID, and a status badge (`ok`/`error`/`disabled`/`idle`)

#### Scenario: List key bindings

- **WHEN** the user presses `enter`, `r`, `n`, `d`, or `esc` in the list
- **THEN** respectively detail opens, the list refreshes, the create form opens, the create form opens pre-populated from the highlighted job, or `goBackFromCronsMsg{}` returns to the opening view
