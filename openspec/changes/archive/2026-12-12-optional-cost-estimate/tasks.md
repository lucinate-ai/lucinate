# Tasks

## 1. Preference field

- [x] 1.1 Add `ShowCostEstimate bool` (`json:"showCostEstimate,omitempty"`) to `config.Preferences` in `internal/config/preferences.go`, documented as off-by-default with a plain bool (zero value = disabled, old configs need no migration). Verify: `internal/config/preferences_test.go` gains a case asserting an old-format `config.json` (field absent) loads with the flag false, and `make test ./internal/config/` passes.

## 2. Settings screen row

- [x] 2.1 Add the "Show cost estimate in chat header" boolean row to `newConfigModel` in `internal/tui/configview.go` (after the update-check row) and wire its key in `applyToPrefs`. Verify: `internal/tui/configview_test.go` toggles the row via `cursorToKey` and asserts `prefsUpdatedMsg` carries the new value; `go test ./internal/tui/ -run TestConfigModel` passes.

## 3. Header rendering

- [x] 3.1 In `chatModel.headerView()` (`internal/tui/chat.go`), omit the `$x.xx` segment from the right-hand block and all degrade variants when `m.prefs.ShowCostEstimate` is false; keep token counts and percentage unchanged. Verify: header tests in `internal/tui/render_test.go` — existing `$0.42` assertions run with the preference enabled, plus new cases asserting no `$` appears by default in both the context-window and token+cache layouts (with and without a known window).

## 4. Verification

- [x] 4.1 Run `make fmt` and `make test`; confirm the whole suite is green and `openspec validate optional-cost-estimate` passes.