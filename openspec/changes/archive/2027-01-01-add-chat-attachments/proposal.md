## Why

lucinate can only send text, although both gateway backends accept files with a turn: OpenClaw through `chat.send`'s `attachments` array, Hermes through its `image.attach_bytes` and `file.attach` methods.

## What Changes

- `/attach <path>` stages a local file for the next message, with path completion; `/detach [n]` removes staged files.
- Staged files are listed above the composer, stay with the message they were staged for (including while it is queued) and are named in the transcript, also after a history refresh.
- Non-regular, empty and oversized files are refused before their contents are read.
- Backends without attachment support report that the command is not available.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `commands`: the `/attach` and `/detach` commands and path completion.
- `chat-ux`: staged, queued and sent files.
- `backend-openclaw`: files on `chat.send`, within the gateway's limits.
- `backend-hermes`: file upload, cleanup on failure, and history normalisation.

## Impact

`internal/backend` gains an optional `AttachmentBackend` capability and `ChatSendParams.Attachments`. No dependency changes. The OpenAI-compatible backend is unaffected. Clipboard and drag-and-drop input are out of scope.
