## Context

lucinate may run on a different machine from the gateway, so only bytes can be sent, never a local path. Both wire contracts were read from the servers' source and exercised against scratch instances (OpenClaw 2026.12.23, Hermes 1.1.2).

## Goals / Non-Goals

**Goals:** send local files with a typed message on OpenClaw and Hermes.

**Non-Goals:** clipboard paste, drag-and-drop, attaching to routine steps or one-shot sends, and rendering file contents.

## Decisions

- **Read at `/attach` time.** The staged entry holds the bytes, so what is sent is what was chosen, and later edits or deletion of the file cannot change or fail a queued message. The read is synchronous: an asynchronous one would let the message be submitted before its file arrived.
- **Optional `AttachmentBackend`.** It reports per-file and per-turn limits; `ChatSendParams.Attachments` carries the files.
- **OpenClaw limits are the gateway defaults** (6 MiB image, 20 MiB file) capped by the hello's `maxPayload`, since every file of a turn shares one base64 `chat.send` frame. The advertised `policy.attachments` is not decoded by the pinned SDK. A gateway configured lower rejects the send with its own error.
- **Hermes limits are the gateway's** (25 MiB image, 256 MiB file), one frame per file. PNG, JPEG, GIF, WebP and BMP names use `image.attach_bytes`; everything else, PDFs included, uses `file.attach`, which needs no extra tooling on the gateway.
- **Upload at send time on Hermes.** `image.attach_bytes` queues on the session until the next `prompt.submit`, so uploading at `/attach` time would tie a file to whichever turn came next. A failed upload or submit detaches the queued images.
- **Both histories report names in one shape.** OpenClaw returns clean text and `__openclaw.media[].fileName`. Hermes stores `@file:` references, their expanded contents and image lines inside the message text; the adapter strips what an attachment added and emits the OpenClaw shape.

## Risks / Trade-offs

- Hermes renames uploaded images, so after a restart history shows the gateway's name for an image.
- Hermes history parsing depends on the stored text format. An unrecognised format leaves the text as stored.
- A failed send does not restage its files, which would attach them to an unrelated message; the error names them instead.
- Leaving the chat view drops staged files, as it drops a typed draft.
