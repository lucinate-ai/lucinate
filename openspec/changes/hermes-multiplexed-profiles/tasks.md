# Tasks

## 1. Profiles as agents

- [ ] 1.1 `profiles.list` → `ListAgents` (profile name as agent id, model per profile); synthetic fallback on `-32601`
- [ ] 1.2 `session.create` / `session.resume` / `session.list` / `session.delete` carry `profile`; session keys are profile-qualified
- [ ] 1.3 Tests in `profiles_test.go` for the roster, the fallback and profile routing

## 2. Model switching and wire shapes

- [ ] 2.1 `SessionPatchModel` dispatches `/model <ref>` through `slash.exec` and surfaces the gateway's answer
- [ ] 2.2 `model.options` entries decode as strings or objects
- [ ] 2.3 `session.list` rows map to the session browser's field names (`derivedTitle`, `lastMessagePreview`)

## 3. Docs and verification

- [ ] 3.1 `docs/backend_hermes.md` records the multiplexed gateway and the wire shapes; `README.md` describes profiles in the picker
- [ ] 3.2 `make test`, `go vet ./...`, `openspec validate hermes-multiplexed-profiles --strict`
