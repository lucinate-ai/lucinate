# Design

## Context

See proposal.md — Why. The cost figure lives in `chatModel.headerView()`
(`internal/tui/chat.go`), which builds three right-hand variants (full, compact,
percentage-only) for the narrow-terminal degrade path in `fitHeaderTitle()`. The
figure comes from `m.stats.totalCost`, populated by `loadStats()` via
`client.SessionUsage()`. Settings are `config.Preferences` rows on the
`/settings` screen (`internal/tui/configview.go`); toggles persist through
`config.SavePreferences` and reach the chat model live via `prefsUpdatedMsg`
(`internal/tui/app.go`).

## Goals / Non-Goals

**Goals:**
- One persisted boolean that hides/shows only the `$x.xx` segment of the header's
  right-hand block, in all three degrade variants.
- Off by default, including for existing `config.json` files — no migration step.
- Live application: toggling in `/settings` updates the header without reconnecting.

**Non-Goals:**
- Not touching `/stats`, `/cost` (rooms), or any backend/wire behaviour — those
  keep reporting cost unconditionally.
- Not making the setting per-agent (unlike header colour): it is a display
  preference about ambient chrome, not an agent attribute.
- Not gating the `loadStats()` fetch itself (see Decisions).

## Decisions

1. **Plain `bool`, not `*bool`.** `Preferences.CheckForUpdates` is a `*bool`
   because its safe default is *on* and an old config must keep it on. Here the
   safe default is *off*, which is exactly the zero value: an old `config.json`
   unmarshals `ShowCostEstimate` to `false` with no pointer trickery and no
   normalisation in `LoadPreferences()`.

2. **Keep `loadStats()` unconditional.** The stats snapshot also feeds the
   `/stats` table and the header's token/cache numbers. Gating the fetch on the
   preference would make enabling it show `$0.00` until the next turn, and would
   couple a display toggle to network behaviour. The cost of always fetching is
   unchanged from today.

3. **Row placement: after "Check for updates on startup".** Groups the three
   boolean rows together, ahead of the numeric rows and the "Ask command
   defaults…" action row. Label: "Show cost estimate in chat header".

4. **Degrade variants lose the cost segment too.** When the preference is off,
   the variants become `tokens: 65k/1.0m (7%)` → `65k/1.0m 7%` → `7%` (and the
   token+cache fallback likewise). Building the variant list conditionally keeps
   `fitHeaderTitle()` untouched — it already picks the widest fitting variant.

## Risks / Trade-offs

- [Users who liked the figure see it disappear on upgrade] → The release notes /
  changelog call it out; re-enabling is one toggle in `/settings`. This is the
  requested default, so it is intentional.
- [`$0.00` shown for backends with no pricing already looks broken today] →
  out of scope; the toggle simply lets users hide it.
- [Test churn: existing header tests assert `$0.42`] → those tests set the
  preference explicitly where they assert the figure, and new tests cover the
  hidden-by-default path.