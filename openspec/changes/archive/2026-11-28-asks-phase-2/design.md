# Design

## Context

The gateway sends asks as **server→client JSON-RPC requests**, and only to a client that
advertised the capability:

```
→ client.capabilities {"server_requests": true}
← {"server_requests": ["approval","clarify","sudo","secret", …]}

← {"jsonrpc":"2.0","id":"srq-…","method":"approval","params":{
     "prompt_id":"…","command":"…","description":"…","choices":["once","session","always","deny"]}}
→ {"jsonrpc":"2.0","id":"srq-…","result":{"choice":"once"}}

← {"jsonrpc":"2.0","id":"srq-…","method":"clarify","params":{
     "questions":[{"qid":"q0","question":"…","choices":[…]|null,"multi_select":false}]}}
→ {"jsonrpc":"2.0","id":"srq-…","result":{"answers":{"q0":"…"},"outcome":"submitted"}}
```

A client that never advertises is treated as unable to answer: the gateway withdraws the request
at once and the agent is told nobody could answer. The first draft of this change assumed
`approval.request` notifications answered by an `approval.respond` RPC; a live run against
`hermes dashboard` v0.22.5 showed neither exists, and this design records the transport that does.

## Goals / Non-Goals

**Goals:**

- A Hermes user can approve, deny or answer an ask from the chat view.
- A turn can still never hang on an ask nobody saw.
- No other backend changes, and the chat view stays backend-neutral.

**Non-Goals:**

- Masked input for sudo and secret requests.
- A multi-question clarify form.

## Decisions

- **The RPC layer routes frames by shape.** A frame with both `id` and `method` is an inbound
  request on `Requests()`; an id without a method is a response to one of our calls. Ids are kept
  as raw JSON, because the gateway uses strings (`"srq-1a2b3c4d5e6f"`) while our call ids are
  numbers, and a numeric-only decoder dropped every ask.
- **The ask travels as an agent event.** `protocol.EventAgent` already carries `{stream, data}` and
  the TUI drops streams it does not know, so `stream: "ask"` needs no change to the shared SDK.
- **An opaque token, not a transport id, crosses the interface.** `backend.AskResponse` is shared
  by every backend, so it carries a `Token` the backend put in the event and gets back unchanged.
  For Hermes the token is the request's raw JSON-RPC id, but the TUI never parses or names it.
- **An optional capability.** The TUI type-asserts `backend.AskBackend`, as it does for
  `ExecBackend` and `CompactBackend`; a backend without it renders no panel.
- **The panel names the agent, not the backend.** "librarian asks to run … in …" reads the same on
  any backend that implements asks; the backend's name is not the user's concern here.
- **The panel is modal only for its own keys, and only on an empty composer.** `y`/`s`/`a`/`n`/`esc`
  for an approval, `1`–`9`/`enter`/`esc` and typed text for a clarify. Keys map onto the payload's
  own vocabulary (`y` → `once`, else `allow-once`, else `approve`), because the gateway forces a
  deny for a choice it did not offer; the backend also replaces any unoffered choice with `deny`.
- **Clarify shows one question.** The gateway can send up to five; the client answers the first
  and sends `null` for the rest, and the spec says so rather than implying a full form.
- **A timeout keeps the old promise.** Each ask arms a timer (`askTimeout`, 10 minutes, settable
  in tests); on expiry the backend denies or skips and writes a notice. An answer after expiry is
  logged and dropped.
- **sudo and secret are declined with a notice.** They are answered `-32601` at once so the gateway
  settles them, and the transcript says the input was declined and why, so the user is not left
  guessing why a step failed.

## Risks / Trade-offs

- A user who walks away for ten minutes gets a denial. That is the same outcome as before this
  change, now only after a wait.
- Multi-question clarifies lose every question after the first. Acceptable until the gateway's
  agents use them in practice.
