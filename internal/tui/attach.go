package tui

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/lucinate-ai/lucinate/internal/backend"
)

const attachCommandPrefix = "/attach "

// handleAttachmentCommand runs /attach and /detach. text keeps its
// original case because paths are case-sensitive.
func (m *chatModel) handleAttachmentCommand(text string) bool {
	command, arg, _ := strings.Cut(strings.TrimSpace(text), " ")
	command = strings.ToLower(command)
	if command != "/attach" && command != "/detach" {
		return false
	}
	arg = strings.TrimSpace(arg)

	var err error
	ab, ok := m.backend.(backend.AttachmentBackend)
	switch {
	case !ok:
		err = fmt.Errorf("%s is not available on this connection", command)
	case command == "/detach":
		err = m.detach(arg)
	case arg == "":
		err = errors.New("usage: /attach <path>")
	default:
		err = m.stageAttachment(ab, arg)
	}
	if err != nil {
		m.appendMessage(chatMessage{role: "system", errMsg: err.Error()})
	}
	m.applyLayout()
	m.updateViewport()
	m.viewport.GotoBottom()
	return true
}

func (m *chatModel) stageAttachment(ab backend.AttachmentBackend, arg string) error {
	if len(arg) > 1 && (arg[0] == '"' || arg[0] == '\'') && arg[len(arg)-1] == arg[0] {
		arg = arg[1 : len(arg)-1]
	}
	file, err := readAttachment(expandHomePath(arg), ab, attachmentBytes(m.attachments))
	if err != nil {
		return fmt.Errorf("cannot attach %s: %w", arg, err)
	}
	m.attachments = append(m.attachments, file)
	return nil
}

func (m *chatModel) detach(arg string) error {
	if len(m.attachments) == 0 {
		return errors.New("no files are attached")
	}
	if arg == "" {
		m.attachments = nil
		return nil
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 1 || n > len(m.attachments) {
		return fmt.Errorf("usage: /detach [1-%d]", len(m.attachments))
	}
	m.attachments = slices.Delete(slices.Clone(m.attachments), n-1, n)
	return nil
}

// readAttachment loads a file for the next message. Anything but a
// non-empty regular file within the backend's limits is refused before
// its contents are read. stagedBytes counts against the combined limit.
func readAttachment(path string, ab backend.AttachmentBackend, stagedBytes int64) (backend.Attachment, error) {
	var none backend.Attachment
	name := filepath.Base(path)
	mimeType := mimeTypeByName(name)

	check := func(info fs.FileInfo, mimeType string) error {
		switch {
		case !info.Mode().IsRegular():
			return errors.New("not a regular file")
		case info.Size() == 0:
			return errors.New("file is empty")
		}
		return checkAttachmentSize(info.Size(), stagedBytes, ab, name, mimeType)
	}

	info, err := os.Stat(path)
	if err != nil {
		return none, pathErrorCause(err)
	}
	if err := check(info, mimeType); err != nil {
		return none, err
	}
	// Non-blocking so that a path swapped for a FIFO cannot hang the UI
	// before the second check rejects it.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return none, pathErrorCause(err)
	}
	defer f.Close()
	if info, err = f.Stat(); err != nil {
		return none, pathErrorCause(err)
	}
	if err := check(info, mimeType); err != nil {
		return none, err
	}
	// The file can grow after the check, so bound the read itself.
	data, err := io.ReadAll(io.LimitReader(f, ab.AttachmentLimit(name, mimeType)+1))
	if err != nil {
		return none, pathErrorCause(err)
	}
	// Content can reveal an image the name did not, with a lower limit.
	if sniffed := baseMIMEType(http.DetectContentType(data)); mimeType == "" || strings.HasPrefix(sniffed, "image/") {
		mimeType = sniffed
	}
	if err := checkAttachmentSize(int64(len(data)), stagedBytes, ab, name, mimeType); err != nil {
		return none, err
	}
	return backend.Attachment{Name: name, MIMEType: mimeType, Data: data}, nil
}

func checkAttachmentSize(size, stagedBytes int64, ab backend.AttachmentBackend, name, mimeType string) error {
	if limit := ab.AttachmentLimit(name, mimeType); size > limit {
		return fmt.Errorf("file is too large (%s, limit %s)", formatByteSize(size), formatByteSize(limit))
	}
	if total := ab.AttachmentTotalLimit(); total > 0 && stagedBytes+size > total {
		return fmt.Errorf("attached files would exceed %s for one message", formatByteSize(total))
	}
	return nil
}

func pathErrorCause(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func mimeTypeByName(name string) string {
	return baseMIMEType(mime.TypeByExtension(strings.ToLower(filepath.Ext(name))))
}

func baseMIMEType(v string) string {
	base, _, _ := strings.Cut(v, ";")
	return strings.TrimSpace(base)
}

func expandHomePath(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return home + path[1:]
}

func formatByteSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func attachmentBytes(files []backend.Attachment) (n int64) {
	for _, f := range files {
		n += int64(len(f.Data))
	}
	return n
}

func attachmentNames(files []backend.Attachment) []string {
	if len(files) == 0 {
		return nil
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Name
	}
	return names
}

// attachmentLine is the transcript's record of the files sent with a
// message.
func attachmentLine(names []string) string {
	return "attached: " + strings.Join(names, ", ")
}

// renderStagedFiles lists, above the input, the files waiting for the
// next message.
func (m *chatModel) renderStagedFiles() string {
	if len(m.attachments) == 0 || m.hideInput {
		return ""
	}
	items := make([]string, len(m.attachments))
	for i, f := range m.attachments {
		items[i] = fmt.Sprintf("[%d] %s (%s)", i+1, f.Name, formatByteSize(int64(len(f.Data))))
	}
	text := "attached to next message: " + strings.Join(items, "  ") + "  · /detach [n] removes"
	return helpStyle.Render(wordWrap(text, max(20, m.width-4)))
}

func (m *chatModel) stagedFilesHeight() int {
	return renderedLines(m.renderStagedFiles())
}

// takeAttachments hands the staged files to the message being submitted.
// Shell commands are not messages, so they leave the files staged.
func (m *chatModel) takeAttachments(text string) []backend.Attachment {
	if strings.HasPrefix(text, "!") {
		return nil
	}
	files := m.attachments
	m.attachments = nil
	return files
}

// The queue keeps each message's files in pendingFiles, at the same index
// as its text in pendingMessages. These helpers keep the two in step.

func (m *chatModel) queueMessage(text string, files []backend.Attachment) {
	m.pendingFiles = append(m.queuedFiles(), files)
	m.pendingMessages = append(m.pendingMessages, text)
}

func (m *chatModel) dequeueMessage() (string, []backend.Attachment) {
	queued := m.queuedFiles()
	text := m.pendingMessages[0]
	m.pendingMessages = m.pendingMessages[1:]
	m.pendingFiles = queued[1:]
	return text, queued[0]
}

func (m *chatModel) unqueueLastMessage() (string, []backend.Attachment) {
	queued := m.queuedFiles()
	last := len(m.pendingMessages) - 1
	text := m.pendingMessages[last]
	m.pendingMessages = m.pendingMessages[:last]
	m.pendingFiles = queued[:last]
	return text, queued[last]
}

func (m *chatModel) clearQueue() {
	m.pendingMessages = nil
	m.pendingFiles = nil
}

// queuedFiles is pendingFiles padded or cut to the length of the queue.
func (m *chatModel) queuedFiles() [][]backend.Attachment {
	out := make([][]backend.Attachment, len(m.pendingMessages))
	copy(out, m.pendingFiles)
	return out
}

// findAttachArgAt recognises a cursor at the end of the path argument of
// /attach. The argument is the rest of the line, spaces included.
func findAttachArgAt(value string, byteOffset int) (start int, prefix string, ok bool) {
	if byteOffset != len(value) || byteOffset < len(attachCommandPrefix) || strings.Contains(value, "\n") {
		return 0, "", false
	}
	if !strings.EqualFold(value[:len(attachCommandPrefix)], attachCommandPrefix) {
		return 0, "", false
	}
	start = len(attachCommandPrefix)
	for start < byteOffset && value[start] == ' ' {
		start++
	}
	return start, value[start:byteOffset], true
}

// matchingPaths lists the directories and regular files that extend
// prefix, written the way the user typed it. It only reads directory
// entries, never file contents.
func (m *chatModel) matchingPaths(prefix string) []string {
	if _, ok := m.backend.(backend.AttachmentBackend); !ok {
		return nil
	}
	if prefix == "~" {
		return []string{"~/"}
	}
	dir, base := filepath.Split(prefix)
	readDir := expandHomePath(dir)
	if readDir == "" {
		readDir = "."
	}
	entries, err := os.ReadDir(readDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, base) || (strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		mode := e.Type()
		if mode&fs.ModeSymlink != 0 {
			info, err := os.Stat(filepath.Join(readDir, name))
			if err != nil {
				continue
			}
			mode = info.Mode()
		}
		switch {
		case mode.IsDir():
			out = append(out, dir+name+string(filepath.Separator))
		case mode.IsRegular():
			out = append(out, dir+name)
		}
	}
	return out
}

// longestCommonPathPrefix is the case-sensitive common prefix of paths,
// cut back to a whole rune.
func longestCommonPathPrefix(paths []string) string {
	prefix := longestCommonPrefix(paths)
	for prefix != "" && !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}
	return prefix
}
