package openclaw

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

var _ backend.AttachmentBackend = (*Backend)(nil)

// The gateway advertises its own ceilings in the hello's
// policy.attachments, which the pinned SDK does not decode, so these are
// the gateway's defaults. A gateway configured lower rejects the send
// with its own error.
const (
	maxAttachmentBytes      = 20 << 20
	maxImageAttachmentBytes = 6 << 20

	defaultMaxPayload = 25 << 20
	// frameEnvelopeSlack is what the gateway reserves in a WebSocket
	// frame for the request around the base64 attachment data.
	frameEnvelopeSlack = 256 << 10
)

// AttachmentLimit implements backend.AttachmentBackend.
func (b *Backend) AttachmentLimit(_, mimeType string) int64 {
	limit := int64(maxAttachmentBytes)
	if strings.HasPrefix(mimeType, "image/") {
		limit = maxImageAttachmentBytes
	}
	return min(limit, b.AttachmentTotalLimit())
}

// AttachmentTotalLimit implements backend.AttachmentBackend. All files of
// a turn travel base64-encoded in one chat.send frame.
func (b *Backend) AttachmentTotalLimit() int64 {
	maxPayload := 0
	if b.client != nil {
		maxPayload = b.client.HelloMaxPayload()
	}
	if maxPayload <= 0 {
		maxPayload = defaultMaxPayload
	}
	return max(0, int64(maxPayload-frameEnvelopeSlack)*3/4)
}

type wireAttachment struct {
	MIMEType string `json:"mimeType"`
	FileName string `json:"fileName"`
	Content  string `json:"content"`
}

func encodeAttachments(files []backend.Attachment) (json.RawMessage, error) {
	out := make([]wireAttachment, len(files))
	for i, f := range files {
		out[i] = wireAttachment{
			MIMEType: f.MIMEType,
			FileName: f.Name,
			Content:  base64.StdEncoding.EncodeToString(f.Data),
		}
	}
	return json.Marshal(out)
}
