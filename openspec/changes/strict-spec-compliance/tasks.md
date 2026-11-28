## 1. Fix requirement-length warnings in every spec

- [ ] 1.1 agents (7 warnings)
- [ ] 1.2 authentication (8 warnings)
- [ ] 1.3 backend-hermes (10 warnings)
- [ ] 1.4 backend-openai (6 warnings)
- [ ] 1.5 backend-openclaw (5 warnings)
- [ ] 1.6 chat-launch (5 warnings)
- [ ] 1.7 chat-ux (14 warnings)
- [ ] 1.8 commands (11 warnings)
- [ ] 1.9 connections (9 warnings)
- [ ] 1.10 crons (13 warnings)
- [ ] 1.11 export-and-recording (5 warnings)
- [ ] 1.12 logging (5 warnings)
- [ ] 1.13 message-rendering (6 warnings)
- [ ] 1.14 one-shot (10 warnings)
- [ ] 1.15 openclaw-go-fork (3 warnings)
- [ ] 1.16 routines (16 warnings)
- [ ] 1.17 sessions (7 warnings)
- [ ] 1.18 shell-execution (1 warning)
- [ ] 1.19 skills (4 warnings)

## 2. Verify

- [ ] 2.1 Run `openspec validate --specs --strict` — zero failures
- [ ] 2.2 Run `make test` — all passing
- [ ] 2.3 Run `openspec validate` without `--strict` — 19 passed
