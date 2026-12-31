package backend

// Attachment is a file read from this machine, sent with one chat turn.
type Attachment struct {
	Name     string
	MIMEType string
	Data     []byte
}

// AttachmentBackend is implemented by backends that can send
// ChatSendParams.Attachments with a turn. Backends without it ignore
// the field, so callers must check for it before staging a file.
type AttachmentBackend interface {
	// AttachmentLimit is the largest size in bytes accepted for one
	// file of this name and MIME type.
	AttachmentLimit(name, mimeType string) int64
	// AttachmentTotalLimit bounds the files of one turn taken
	// together; zero means there is no combined bound.
	AttachmentTotalLimit() int64
}
