# Tasks

## 1. List screens

- [x] 1.1 App-owned hint line (`renderHintLine`, `renderFilterHint`) on every list screen; lists sized from the measured chrome
- [x] 1.2 `bindListQuit`: `q` only, none under `DisableExitKeys`; `withListQuitHint` shows `q: quit` while live
- [x] 1.3 Tests: hint stays on screen at 80x24, quit keys per host, `v` and `Esc` never quit

## 2. Chat

- [x] 2.1 `Esc` with nothing in flight goes back to the agent picker through the navigation gate
- [x] 2.2 Header cost block degrades instead of disappearing
- [x] 2.3 Real terminal cursor in the composer, pinned to `View()` by a test
- [x] 2.4 `You (queued):` marker; `wordWrap` by display width with hard breaks

## 3. Pickers and commands

- [x] 3.1 Model picker: one row per model, dim qualified ref, dedupe, rows on open, `1/12` paginator, no repeated id
- [x] 3.2 Session browser: `<title> · <age>`, rune-safe preview, key on the selected row, `/` filtering
- [x] 3.3 `/stats` always answers and sends the session key; `/help` lists `/routines` and `/routine`

## 4. Docs and verification

- [x] 4.1 README key tables: `q` quits from the agent picker, chat `Esc` goes back when idle
- [x] 4.2 `make test`, `go vet ./...`, `openspec validate tui-ux-pass --strict`
