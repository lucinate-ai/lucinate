# Proposal

## Why

The chat header's right-hand block always shows a cumulative cost figure (`$0.42`) next to the
token count. Some users find the estimate noise — it is an approximation, it is meaningless for
self-hosted backends that report no pricing, and it eats header width on narrow terminals. The
figure should be opt-in rather than always-on.

## What Changes

- The chat header's cost figure (`$x.xx`) becomes optional: hidden by default, shown only when
  the user enables a new setting.
- A new boolean row "Show cost estimate in chat header" is added to the `/settings` (a.k.a.
  `/config`) screen, persisted in `config.json` and applied live via the existing
  `prefsUpdatedMsg` path.
- Token counts and the context-window percentage are unaffected — only the dollar figure is
  conditional. The `/stats` table continues to show cost regardless of this setting (it is an
  explicit on-demand view, not ambient chrome).
- `loadStats()` keeps populating `sessionStats` unconditionally, so enabling the setting shows
  the figure immediately without waiting for a reload.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `chat-ux`: the "Header bar layout" requirement changes — the right-hand block shows the cost
  figure only when the new preference is enabled (off by default). A new requirement covers the
  `/settings` toggle: its persistence, default-off behaviour for existing config files, and live
  application to the header.

## Impact

- `internal/config/preferences.go` — new `ShowCostEstimate bool` field on `Preferences`
  (plain `bool`, not `*bool`: the zero value `false` is the desired default, so older
  `config.json` files unmarshal to "off" with no migration).
- `internal/tui/configview.go` — new boolean row, `applyToPrefs` case.
- `internal/tui/chat.go` — `headerView()` omits the cost segment (and its degrade variants) when
  the preference is off.
- Tests: header rendering tests updated (cost hidden by default, shown when enabled); settings
  view toggle test.
- No backend, gateway, or wire-protocol changes. No breaking changes: users who want the figure
  re-enable it in `/settings`; existing config files simply read as "off".