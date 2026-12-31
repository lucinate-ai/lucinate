## 1. Backend call

- [x] 1.1 Add `Client.ChatMessageGet` and the `FullMessageBackend` capability
- [x] 1.2 Implement it in the OpenClaw backend, with wire tests

## 2. Chat history

- [x] 2.1 Parse truncation metadata and fetch capped entries, bounded and cached
- [x] 2.2 Mark previews that cannot be recovered
- [x] 2.3 Keep longer on-screen text across the post-turn merge
- [x] 2.4 Complete the streamed reply from the `final` event
- [x] 2.5 Tests for load, refresh, export, caching, failure and concurrency

## 3. Docs and verification

- [x] 3.1 Record the rationale in `docs/message-rendering.md`
- [x] 3.2 Run tests, vet, gofmt and spec validation; check against a scratch gateway
