## 1. Backend call

- [ ] 1.1 Add `Client.ChatMessageGet` and the `FullMessageBackend` capability
- [ ] 1.2 Implement it in the OpenClaw backend, with wire tests

## 2. Chat history

- [ ] 2.1 Parse truncation metadata and fetch capped entries, bounded and cached
- [ ] 2.2 Mark previews that cannot be recovered
- [ ] 2.3 Keep longer on-screen text across the post-turn merge
- [ ] 2.4 Complete the streamed reply from the `final` event
- [ ] 2.5 Tests for load, refresh, export, caching, failure and concurrency

## 3. Docs and verification

- [ ] 3.1 Record the rationale in `docs/message-rendering.md`
- [ ] 3.2 Run tests, vet, gofmt and spec validation; check against a scratch gateway
