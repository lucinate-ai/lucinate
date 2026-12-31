package openclaw

import (
	"testing"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

func TestAttachmentLimitsFitTheGatewayFrame(t *testing.T) {
	b := &Backend{}
	total := b.AttachmentTotalLimit()
	if want := int64((25<<20 - 256<<10) * 3 / 4); total != want {
		t.Fatalf("total = %d, want %d", total, want)
	}
	if got := b.AttachmentLimit("a.png", "image/png"); got != 6<<20 {
		t.Errorf("image limit = %d", got)
	}
	if got := b.AttachmentLimit("a.bin", "application/octet-stream"); got != total {
		t.Errorf("file limit = %d, want the frame budget %d", got, total)
	}
}

func TestEncodeAttachments(t *testing.T) {
	raw, err := encodeAttachments([]backend.Attachment{{Name: "a.txt", MIMEType: "text/plain", Data: []byte("hi")}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `[{"mimeType":"text/plain","fileName":"a.txt","content":"aGk="}]`; string(raw) != want {
		t.Errorf("wire = %s, want %s", raw, want)
	}
}
