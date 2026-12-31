package hermes

import (
	"context"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/lucinate-ai/lucinate/internal/backend"
	"github.com/lucinate-ai/lucinate/internal/backend/hermes/rpc"
)

var _ backend.AttachmentBackend = (*Backend)(nil)

// The gateway's own caps on inline bytes for image.attach_bytes and
// file.attach.
const (
	maxImageAttachmentBytes = 25 << 20
	maxFileAttachmentBytes  = 256 << 20
)

const detachTimeout = 10 * time.Second

// isHermesImage reports whether a file goes through image.attach_bytes.
// The gateway picks the extension from the filename, so the name decides.
func isHermesImage(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	}
	return false
}

// AttachmentLimit implements backend.AttachmentBackend.
func (b *Backend) AttachmentLimit(name, _ string) int64 {
	if isHermesImage(name) {
		return maxImageAttachmentBytes
	}
	return maxFileAttachmentBytes
}

// AttachmentTotalLimit implements backend.AttachmentBackend. Each file is
// uploaded in its own frame, so there is no combined bound.
func (b *Backend) AttachmentTotalLimit() int64 { return 0 }

// stagedUploads is what the files of one turn left on the gateway.
type stagedUploads struct {
	refs   []string          // "@file:" references to add to the prompt text
	images []string          // queued on the session until the next prompt.submit
	names  map[string]string // gateway basename → local name
}

// discard unqueues the images of a turn that was never submitted, so they
// do not travel with a later message. file.attach queues nothing.
func (s stagedUploads) discard(cli *rpc.Client, sessionID string) {
	ctx, cancel := context.WithTimeout(context.Background(), detachTimeout)
	defer cancel()
	for _, path := range s.images {
		_ = cli.Call(ctx, "image.detach", map[string]string{"session_id": sessionID, "path": path}, nil)
	}
}

// uploadAttachments sends each file's bytes to the gateway, which may be
// on another machine, so no local path is ever passed. On error it
// discards what it had already queued.
func uploadAttachments(ctx context.Context, cli *rpc.Client, sessionID string, files []backend.Attachment) (stagedUploads, error) {
	staged := stagedUploads{names: map[string]string{}}
	for _, f := range files {
		encoded := base64.StdEncoding.EncodeToString(f.Data)
		var res struct {
			Path    string `json:"path"`
			RefText string `json:"ref_text"`
		}
		var err error
		if isHermesImage(f.Name) {
			err = cli.Call(ctx, "image.attach_bytes", map[string]string{
				"session_id":     sessionID,
				"filename":       f.Name,
				"content_base64": encoded,
			}, &res)
			if err == nil {
				staged.images = append(staged.images, res.Path)
			}
		} else {
			err = cli.Call(ctx, "file.attach", map[string]string{
				"session_id": sessionID,
				"name":       f.Name,
				"data_url":   "data:" + f.MIMEType + ";base64," + encoded,
			}, &res)
			if err == nil {
				staged.refs = append(staged.refs, res.RefText)
			}
		}
		if err != nil {
			staged.discard(cli, sessionID)
			return stagedUploads{}, fmt.Errorf("attach %s: %w", f.Name, err)
		}
		staged.names[remoteBase(res.Path)] = f.Name
	}
	return staged, nil
}

// rememberAttachmentNames keeps the local names of uploaded files: the
// gateway renames images, and history only reports its own paths.
func (b *Backend) rememberAttachmentNames(names map[string]string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.attachmentNames == nil {
		b.attachmentNames = map[string]string{}
	}
	for remote, local := range names {
		b.attachmentNames[remote] = local
	}
}

func (b *Backend) attachmentName(remotePath string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	base := remoteBase(remotePath)
	if name := b.attachmentNames[base]; name != "" {
		return name
	}
	return base
}

// remoteBase is the last element of a path on the gateway, whose
// separator need not be this machine's.
func remoteBase(path string) string {
	return path[strings.LastIndexAny(path, `/\`)+1:]
}

var (
	attachmentRefRe = regexp.MustCompile("^@(file|image):(`[^`]+`|\"[^\"]+\"|'[^']+'|\\S+)$")
	stagedDirRe     = regexp.MustCompile(`[/\\]attachments[/\\]`)
	contextMarkerRe = regexp.MustCompile(`\n\n--- (?:Context Warnings|Attached Context) ---\n`)
	// imageHintRe is how a turn whose images went to the model natively
	// records them, in place of "@image:".
	imageHintRe = regexp.MustCompile(`^\[Image attached at: (.+)\]$`)
)

func parseAttachmentRef(line, kind string) (path string, ok bool) {
	if m := imageHintRe.FindStringSubmatch(line); m != nil && kind == "image" {
		return m[1], true
	}
	m := attachmentRefRe.FindStringSubmatch(line)
	if m == nil || m[1] != kind {
		return "", false
	}
	return strings.Trim(m[2], "`\"'"), true
}

// cutTrailingRefs removes the reference lines of one kind that end text.
func cutTrailingRefs(text, kind string, keep func(path string) bool) (string, []string) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	var paths []string
	for len(lines) > 0 {
		last := strings.TrimSpace(lines[len(lines)-1])
		if path, ok := parseAttachmentRef(last, kind); ok && keep(path) {
			paths = append([]string{path}, paths...)
		} else if last != "" && last != "[screenshot]" {
			break
		}
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n"), paths
}

// splitAttachments separates a stored user message into what was typed
// and the gateway paths of the files sent with it. The gateway stores the
// "@file:" references and their expanded contents, then one line per
// image, all as part of the message text.
func splitAttachments(text string) (string, []string) {
	body, images := cutTrailingRefs(text, "image", func(string) bool { return true })
	var files []string
	// Only an expansion that directly follows a staged reference is ours
	// to drop; references the user typed stay as the gateway stored them.
	ends := []int{}
	for _, loc := range contextMarkerRe.FindAllStringIndex(body, -1) {
		ends = append(ends, loc[0])
	}
	for _, end := range append(ends, len(body)) {
		if head, paths := cutTrailingRefs(body[:end], "file", stagedDirRe.MatchString); len(paths) > 0 {
			body, files = head, paths
			break
		}
	}
	if len(files) == 0 && len(images) == 0 {
		return text, nil
	}
	return strings.TrimRight(body, "\n"), append(files, images...)
}
