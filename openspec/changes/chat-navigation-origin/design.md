# Design

## Context

See `proposal.md` — Why. Current state that shapes the approach:

- Navigation lives in `AppModel.state` (`viewState` in `internal/tui/app.go`). Esc from chat with
  nothing in flight emits `goBackMsg`, handled by unconditionally setting `state = viewSelect`.
- Sub-views have dedicated return messages (`goBackFromSessionsMsg`, `goBackFromRoutinesMsg`,
  `goBackFromRoomsMsg`, `goBackFromModelPickerMsg`, `goBackFromCronsMsg`).
- The cron browser already records its origin in `cronsReturn` and preserves the chat model in
  `cronsReturnChat` when a transcript replaced it. This is the existing precedent for
  origin-aware back navigation.
- The sessions browser is reachable only from chat (`/sessions` → `showSessionsMsg`). Selecting a
  session returns `sessionSelectedMsg`, which replaces the chat model and discards the previous
  one. The browser's Esc currently returns to `viewChat` — the current chat model.
- `viewState`'s zero value is `viewConnections`, so an uninitialised origin field would strand
  the user on the connections screen.

## Goals / Non-Goals

**Goals**

- Idle Esc from chat returns to the picker or the sessions browser, according to where the chat
  was opened from.
- No chat ↔ sessions two-view loop: every Esc press moves strictly backwards.
- The confirm prompt names the real destination when queued messages or a routine are at risk.

**Non-Goals**

- A general navigation stack for every view. Rooms, routines, the model picker and the crons
  browser keep their dedicated return messages and existing behaviour.
- Restoring a chat model that was replaced by a session selection. The picker is the fallback
  ancestor below the discarded chat.
- Changing the transcript path (`cronTranscriptMsg` / `goBackFromCronTranscriptMsg`).

## Decisions

1. **Origin on the app model.** Add `chatOrigin viewState` to `AppModel`, initialised to
   `viewSelect` in the constructor. Set it whenever a chat is created:
   `sessionCreatedMsg` → `viewSelect`; `sessionSelectedMsg` and `newSessionCreatedMsg` →
   `viewSessions`; `cronTranscriptMsg` → `viewCrons` (defensive — the transcript's Esc is handled
   before `goBackMsg`). Rationale: mirrors `cronsReturn`, survives excursions because it is not
   stored in the chat model, and the field name states its meaning. Alternative considered: a
   stack of view states — rejected as over-engineering for three origins and a source of dead
   entries when a chat model is replaced.

2. **A dedicated `goBackFromChatMsg` navigates to the origin.** `goBackMsg` is shared with
   `/agents`, which must always reach the picker, so the chat's Esc emits a new
   `goBackFromChatMsg` whose handler sets `state = chatOrigin`. `goBackMsg` is unchanged. The
   gating that warns about queued messages and routines stays in the chat model's Esc handler.

3. **Loop guard in the sessions browser.** `goBackFromSessionsMsg` returns to the picker when
   `chatOrigin == viewSessions`, and to the chat otherwise. Rationale: once the user selects a
   session, the opening chat is gone; returning to the *current* chat from the browser would
   create a chat → browser → chat cycle. The picker is the nearest stable ancestor.

4. **Destination-aware confirm label.** Add `backLabel` to `chatModel`, defaulting to
   "Switching agents" when empty; `AppModel` sets "Returning to sessions" on sessions-origin
   chats. The idle-Esc `gateNavigation` call uses it. Alternative considered: deriving the label
   in `AppModel` — rejected because the prompt is produced by the chat model before the
   navigation command fires.

5. **Tests drive `Update` directly** with the real message types and assert `state`, `chatOrigin`
   and prompt text. No backend involvement.

## Risks / Trade-offs

- [A new chat-creating path forgets to set the origin] → The default stays `viewSelect`, which is
  today's behaviour; navigation degrades rather than breaks.
- [The discarded pre-selection chat cannot be restored] → Accepted: the picker is the fallback
  ancestor, and the spec scopes the browser's return to the still-active chat.
- [Transcript restore interacts with the origin field] → `chatOrigin` lives on the app model and
  is untouched by a crons excursion, so a restored chat keeps its original back destination.

## Migration Plan

Not applicable — in-process UI state only; no persisted data or API changes.

## Open Questions

None.
