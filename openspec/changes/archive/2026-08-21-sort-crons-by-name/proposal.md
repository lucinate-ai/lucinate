## Why

The cron job list screen sorts jobs by `nextRunAtMs` (ascending), which places the next-due job at the top. This is a temporal sort that serves a monitoring use case, but it makes finding a specific job by name harder — the user must scan through the whole list or read each row's name chip. Sorting by name alphabetically is the more natural default for a management list — the same intent the connections and agents managers use. (Those managers do not sort client-side; the ordering comes from the backend, but alphabetical-by-name is the convention.)

## What Changes

- Sort the cron job list by `name` (ascending) instead of `nextRunAtMs` (ascending) in all three call sites: `crons.go` (list substate), `commands.go` (slash-command handler), and `chat.go` (`/cron <TAB>` completion / cron-name resolver).
- The server-side sort parameter is a free-form `SortBy` string; the gateway accepts `"name"` as a valid value, so no protocol changes are needed.
- The `SortDir` stays `"asc"` (A–Z alphabetical order).

## Capabilities

### New Capabilities

_None._

### Modified Capabilities

- `crons`: the list-view default sort changes from temporal to alphabetical.

## Impact

- Code: three `SortBy: "nextRunAtMs"` → `SortBy: "name"` changes across `internal/tui/crons.go`, `internal/tui/commands.go`, and `internal/tui/chat.go`.
- Tests: a new test pins the alphabetical ordering and the fake backend honours `SortBy: "name"` so the test exercises the real code path. No existing test asserted on the sort order, so no assertions needed updating.
- Docs: `docs/crons.md` does not mention the default sort, so no doc changes are needed.
- No protocol, backend, or wire-contract changes.
- No breaking changes — the list is reloaded on every refresh anyway.