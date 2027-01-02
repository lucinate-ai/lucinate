## 1. Ordered delivery

- [ ] 1.1 Release gateway events in transport `seq` order per connection, with tests

## 2. Delta handling

- [ ] 2.1 Build streaming replies from snapshots, appends and replacements, with tests
- [ ] 2.2 Stop appending after a transport `seq` gap, with tests
- [ ] 2.3 Apply deltas while another view is open, with tests

## 3. Verification

- [ ] 3.1 Run gofmt, vet and tests
- [ ] 3.2 Check a slow streaming reply against a scratch gateway
- [ ] 3.3 Update `docs/chat-ux.md`
