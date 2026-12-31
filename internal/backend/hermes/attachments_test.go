package hermes

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

var attachmentTestFiles = []backend.Attachment{
	{Name: "shot.png", MIMEType: "image/png", Data: []byte("png")},
	{Name: "notes.txt", MIMEType: "text/plain", Data: []byte("hi")},
}

func rejectAttachmentCall(g *fakeGateway, id uint64, message string) {
	g.write(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": 5028, "message": message}})
}

func serveAttachments(g *fakeGateway) {
	g.on("image.attach_bytes", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"attached": true, "path": "/srv/images/upload_x1.png"})
	})
	g.on("file.attach", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"attached": true, "path": "/srv/attachments/notes.txt",
			"ref_text": "@file:/srv/attachments/notes.txt"})
	})
}

func newAttachmentSession(t *testing.T, g *fakeGateway) (*Backend, string) {
	t.Helper()
	onCreateSession(g)
	b := newTestBackend(t, g, "tok")
	connectBackend(t, b)
	key, err := b.CreateSession(context.Background(), syntheticAgentID, "")
	if err != nil {
		t.Fatal(err)
	}
	return b, key
}

func TestChatSend_UploadsAttachmentBytes(t *testing.T) {
	g := newFakeGateway(t, "tok")
	serveAttachments(g)
	params := map[string]chan map[string]string{}
	for _, method := range []string{"image.attach_bytes", "file.attach", "prompt.submit"} {
		params[method] = make(chan map[string]string, 1)
	}
	b, key := newAttachmentSession(t, g)
	for method, ch := range params {
		g.handlersMu.Lock()
		next := g.handlers[method]
		g.handlersMu.Unlock()
		g.on(method, func(id uint64, raw json.RawMessage) {
			p := map[string]string{}
			_ = json.Unmarshal(raw, &p)
			ch <- p
			if next != nil {
				next(id, raw)
				return
			}
			g.respond(id, map[string]any{"status": "streaming"})
		})
	}

	if _, err := b.ChatSend(context.Background(), key, backend.ChatSendParams{Message: "look", Attachments: attachmentTestFiles}); err != nil {
		t.Fatal(err)
	}
	image, file, submit := <-params["image.attach_bytes"], <-params["file.attach"], <-params["prompt.submit"]
	if image["content_base64"] != "cG5n" || image["filename"] != "shot.png" {
		t.Errorf("image params = %v", image)
	}
	if file["data_url"] != "data:text/plain;base64,aGk=" || file["name"] != "notes.txt" || file["path"] != "" {
		t.Errorf("file params = %v; no local path may be sent", file)
	}
	if submit["text"] != "look\n\n@file:/srv/attachments/notes.txt" {
		t.Errorf("text = %q", submit["text"])
	}
}

// Images queue on the gateway session until a submit consumes them, so a
// failed send must take them back off.
func TestChatSend_FailureDetachesImages(t *testing.T) {
	for _, failing := range []string{"file.attach", "prompt.submit"} {
		t.Run(failing, func(t *testing.T) {
			g := newFakeGateway(t, "tok")
			serveAttachments(g)
			g.on(failing, func(id uint64, _ json.RawMessage) { rejectAttachmentCall(g, id, "refused") })
			detached := make(chan string, 1)
			g.on("image.detach", func(id uint64, raw json.RawMessage) {
				var p struct {
					Path string `json:"path"`
				}
				_ = json.Unmarshal(raw, &p)
				detached <- p.Path
				g.respond(id, map[string]any{"detached": true})
			})
			b, key := newAttachmentSession(t, g)

			_, err := b.ChatSend(context.Background(), key, backend.ChatSendParams{Message: "look", Attachments: attachmentTestFiles})
			if err == nil || !strings.Contains(err.Error(), "refused") {
				t.Fatalf("err = %v", err)
			}
			select {
			case path := <-detached:
				if path != "/srv/images/upload_x1.png" {
					t.Errorf("detached %q", path)
				}
			default:
				t.Error("image left queued on the session")
			}
			if failing == "file.attach" && g.countCall("prompt.submit") != 0 {
				t.Error("prompt submitted without all of its files")
			}
		})
	}
}

func TestSplitAttachments(t *testing.T) {
	const ref = "@file:/h/attachments/a.txt"
	const context = "\n\n--- Attached Context ---\n\n📄 " + ref + " (1 tokens)\n```\nbody\n```"
	cases := []struct{ name, in, text, paths string }{
		{"plain", "hello", "hello", ""},
		{"file with expansion", "look\n\n" + ref + context, "look", "/h/attachments/a.txt"},
		{"quoted workspace ref", "look\n\n@file:`.hermes/attachments/a b.txt`", "look", ".hermes/attachments/a b.txt"},
		{"warnings", "look\n\n" + ref + "\n\n--- Context Warnings ---\n- big" + context, "look", "/h/attachments/a.txt"},
		{"image ref after expansion", "look\n\n" + ref + context + "\n@image:/h/images/u.png", "look", "/h/attachments/a.txt /h/images/u.png"},
		{"native image hint", "look\n\n[Image attached at: /h/n/u.png]\n[screenshot]", "look", "/h/n/u.png"},
		{"typed reference left alone", "see @file:main.go\n\n--- Attached Context ---\n\nx", "see @file:main.go\n\n--- Attached Context ---\n\nx", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text, paths := splitAttachments(tc.in)
			if text != tc.text || strings.Join(paths, " ") != tc.paths {
				t.Errorf("got %q %q, want %q %q", text, paths, tc.text, tc.paths)
			}
		})
	}
}

func TestChatHistory_NamesAttachedFiles(t *testing.T) {
	g := newFakeGateway(t, "tok")
	g.on("session.history", func(id uint64, _ json.RawMessage) {
		g.respond(id, map[string]any{"messages": []map[string]any{
			{"role": "user", "text": "look\n\n@file:/srv/attachments/a.txt\n@image:/srv/images/upload_x1.png"},
		}})
	})
	b, key := newAttachmentSession(t, g)
	b.rememberAttachmentNames(map[string]string{"upload_x1.png": "shot.png"})

	raw, err := b.ChatHistory(context.Background(), key, 10)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"messages":[{"role":"user","content":[{"type":"text","text":"look"}],"__openclaw":{"media":[{"fileName":"a.txt"},{"fileName":"shot.png"}]}}]}`
	if string(raw) != want {
		t.Errorf("history = %s", raw)
	}
}
