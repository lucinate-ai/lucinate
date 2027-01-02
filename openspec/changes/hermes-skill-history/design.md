## Context

Hermes keeps the transcript server-side, so whatever the client prepends to a prompt comes back in
`session.history`. History rendering drops lines that start with `System:`.

## Goals / Non-Goals

**Goals:** send the catalogue once per conversation and never show it as user text.

**Non-Goals:** rewriting stored transcripts, or changing other backends.

## Decisions

- A session reached through `session.resume` counts as already briefed. The client cannot tell
  from the resume reply whether an earlier turn carried the catalogue, and an existing
  conversation has normally had one.
- Stored transcripts with unmarked entries are handled at render time: after the exact catalogue
  header, `- ` lines up to the first blank line are dropped.

## Risks / Trade-offs

- A stored conversation that never received the catalogue does not get it when resumed.
- In transcripts stored before this change, the later lines of a multi-line description may still
  show.
