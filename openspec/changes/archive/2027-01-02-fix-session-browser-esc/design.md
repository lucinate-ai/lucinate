## Context

`AppModel` intercepted Esc for the session browser and set the chat view directly, which bypassed
`goBackFromSessionsMsg` and the `sessions` requirement about returning to the opening chat.

## Decisions

- Remove the interception rather than copy the browser's rules into `AppModel`.
- With an applied filter, `Actions()` offers "Clear filter" on Esc in place of "Back", so the help
  line, action menu and key dispatch stay in step.
