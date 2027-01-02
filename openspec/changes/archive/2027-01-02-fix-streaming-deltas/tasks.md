## 1. Ordered delivery

- [x] 1.1 Release gateway events in transport `seq` order per connection, with tests

## 2. Delta handling

- [x] 2.1 Build streaming replies from snapshots, appends and replacements, with tests
- [x] 2.2 Stop appending after a transport `seq` gap, with tests
- [x] 2.3 Apply deltas while another view is open, with tests

## 3. Verification

- [x] 3.1 Run gofmt, vet and tests
- [x] 3.2 Check a slow streaming reply against a scratch gateway
- [x] 3.3 Update `docs/chat-ux.md`
