# Proposal

## Why

Since the multiplexing release (first shipped in stable `v0.22.5`), one machine-level
`hermes dashboard` gateway serves every profile on the machine: `profiles.list` reports the
roster over the same WebSocket, and `session.create`, `session.list` and `session.resume` take
a `profile`. lucinate still assumed one connection per profile, so a user could only reach the
default profile, and `/model` failed outright because the gateway has no model-patch RPC and
now sends `model.options` entries as plain strings.

## What Changes

- **Profiles are agents.** `ListAgents` reports the gateway's own profiles from
  `profiles.list`; a gateway without that method keeps the single synthetic agent.
- **Sessions run as the selected profile.** `session.create`, `session.resume`, `session.list`
  and `session.delete` carry the profile, and session keys are profile-qualified so stored ids
  from different profiles cannot collide.
- **Model switching works.** `SessionPatchModel` dispatches `/model <ref>` through
  `slash.exec` and surfaces the gateway's own answer; `model.options` entries are accepted as
  strings or objects.
- **Session rows carry their titles.** `session.list` rows are mapped to the field names the
  session browser reads, so rows show a title and preview instead of the bare key.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `backend-hermes`: profiles listed as agents, profile-scoped sessions, model switching via
  `slash.exec`, and the capability set wording.

## Impact

- `internal/backend/hermes/backend.go` and its tests; `docs/backend_hermes.md`; `README.md`.
- No TUI changes: the agent picker and session browser already render what the backend reports.
