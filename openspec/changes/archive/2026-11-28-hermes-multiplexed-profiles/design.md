# Design

## Context

The Hermes backend talks JSON-RPC over the gateway's `/api/ws` WebSocket. On `main` it reports
one synthetic agent and calls `session.create` with no profile, which on a multiplexed gateway
always lands in the default profile.

## Goals / Non-Goals

**Goals:**

- Reach every profile the gateway serves from one connection.
- Keep working against pre-multiplexing gateways (the CI matrix still pins `v2026.6.5`).

**Non-Goals:**

- Creating, deleting or configuring profiles from the client.
- Reading profiles from the local filesystem.

## Decisions

- **The gateway is the source of the roster.** Profiles come from `profiles.list` only; a
  profile the gateway does not serve would be rejected by `session.create`, so it must not be
  offered. A `-32601` answer falls back to the synthetic agent, which keeps older gateways
  working unchanged.
- **Profile-qualified session keys.** A stored session id is unique only inside one profile's
  `state.db`, so the client key is `<profile>::<id>`. Resuming with the wrong profile reports
  "session not found", which is why the profile travels with the key rather than being looked
  up later.
- **`/model` goes through `slash.exec`.** There is no dedicated RPC; the dashboard's own chat
  sends `/model <ref>`, so the backend does the same and returns the gateway's message. A
  refusal is an error, never a reported switch.
- **Decode `model.options` entries leniently.** Current gateways send `"provider/model"`
  strings, older ones `{id, name}` objects; each entry is decoded through `json.RawMessage` and
  both shapes are accepted.

## Risks / Trade-offs

- `slash.exec` output is free text. The backend surfaces it verbatim rather than parsing it, so
  a wording change upstream cannot turn a refusal into a success.
