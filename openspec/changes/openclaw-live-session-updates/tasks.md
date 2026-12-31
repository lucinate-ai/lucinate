## 1. Backend

- [ ] 1.1 Add `LiveSessionBackend` and implement it for OpenClaw with
      `sessions.subscribe`

## 2. Chat view

- [ ] 2.1 Subscribe on chat open and after reconnect
- [ ] 2.2 Coalesce session events into a history read and merge it, keeping
      local rows
- [ ] 2.3 Keep runs started elsewhere out of the streaming turn
- [ ] 2.4 Follow model changes made elsewhere
- [ ] 2.5 Deliver live updates to the chat while another view is open

## 3. Tests and docs

- [ ] 3.1 Unit tests for the event handling, merge and run ownership
- [ ] 3.2 Record the rationale in `docs/chat-ux.md`
