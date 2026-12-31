## Context

`chat.history` caps each text field (8,000 characters by default) and replaces a message that is
still too large with a placeholder. Both carry `__openclaw.truncated: true` and, for real transcript
entries, `__openclaw.id`. `chat.message.get` takes `sessionKey`, `messageId` and optionally
`sessionId` (params are a closed object) and answers `{ok: true, message}` or `{ok: false,
unavailableReason}` with `not_found`, `oversized` or `not_visible`.

`fetchHistory` is the single producer of history rows. Both the initial load and every post-turn
refresh use it, and `/export` and `/record` read the rows it produces.

## Goals / Non-Goals

**Goals:** whole text for capped user and assistant messages; no refresh ever shortens the screen;
no repeated requests for the same entry.

**Non-Goals:** recovering tool call payloads (not shown from history); paging older history;
changing the gateway's cap.

## Decisions

**Resolve inside the history fetch, before any filtering.** Replacing the entry's content first
means envelope stripping and markdown detection see the whole message, and every consumer of the
rows gets the fix at once. The alternative, patching rows afterwards or at export time, would need
the same logic in three places. The official TUI takes the same approach.

**An optional `FullMessageBackend` interface.** Only the OpenClaw gateway caps history, so the call
is not part of `Backend`.

**Fetch `display-cap` and `oversized` entries, skip tool-only caps.** `truncatedField` of `details`
or `activity` means only tool blocks were cut, which history rows do not show.

**Four requests at a time under one 30-second budget.** Four matches the official TUI. The budget
stops a silent transport from holding history back for one request timeout per batch.

**Cache answers, not failures.** Whole entries and definitive `unavailableReason` answers are cached
by session key, session id and message id. Transport errors are not, so the next refresh retries.

**Keep longer on-screen text by prefix, or skip the merge.** A preview takes the on-screen row of
the same role that starts with it and is longer. Where the screen holds more but not as such a row,
the refresh is not merged at all: a streamed turn is one row while history can split it into several
entries, and a placeholder has no text to pair by. Matching turns or cutting the streamed row apart
would be a lot of machinery for a path that only runs after a failed fetch.

**Complete the streamed row from the `final` event.** Deltas are throttled, and a live check showed
the last one holding 2,000 of 20,000 characters. Without this, the screen has nothing whole to keep
if the fetch then fails. The text is taken only when it starts with what already streamed.

## Risks / Trade-offs

- [A first load with many capped messages is slower] → bounded concurrency and total budget, and
  the fetch already runs off the UI loop.
- [A row kept from the screen stays as streamed, without markdown rendering] → the next successful
  refresh replaces it with the gateway's row.
- [A skipped merge leaves the screen without that refresh's rows] → nothing on screen is lost, and a
  failed request is retried on the next refresh. An entry the gateway reports as unavailable keeps
  later merges skipped while it is in the history window. `/record` still receives the history rows,
  marked previews included.
- [`/record` can write a preview and later the whole text if the first fetch failed] → both are
  appended; losing the recovered text would be worse.
- [An entry longer than 1,000,000 characters per field] → `chat.message.get` returns it capped at
  that size, still marked.
