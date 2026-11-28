package rooms

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Orientation is what a room's members need to know about the project they
// were seated for. A member agent runs inside the gateway process, not in
// the terminal that seated the room, so it cannot discover the project on
// its own — it has to be told.
//
// The gateway's room payload carries exactly {text, thread_id}
// (hosted_room_discussion.validate_user_payload), so there is no system
// channel: the context rides the room's first user message, which also
// keeps it visible to the human reading the transcript.
type Orientation struct {
	// Path is the project's absolute directory, when known.
	Path string
	// Project is a human label (the directory's base name).
	Project string
	// RoomDir is the room's shared directory (see WithRoomDir). It travels
	// with the orientation because it is the same kind of fact: something
	// the members cannot discover on their own and must be told.
	RoomDir string
}

// Empty reports whether there is nothing to say.
func (o Orientation) Empty() bool {
	return strings.TrimSpace(o.Path) == "" && strings.TrimSpace(o.Project) == "" &&
		strings.TrimSpace(o.RoomDir) == ""
}

// OrientationMarker opens the block. It is deliberately loud: a member that
// answers the header instead of the message wastes a turn.
const OrientationMarker = "[project context — this is not a question, do not reply to this line]"

// Block renders the context header prepended to a room's first message: the
// project label and directory, then the room's hand-off contract.
func (o Orientation) Block() string {
	if o.Empty() {
		return ""
	}
	var b strings.Builder
	b.WriteString(OrientationMarker + "\n")
	label := strings.TrimSpace(o.Project)
	if label == "" && o.Path != "" {
		label = o.Path
	}
	if label != "" {
		fmt.Fprintf(&b, "project: %s\n", label)
	}
	if p := strings.TrimSpace(o.Path); p != "" {
		fmt.Fprintf(&b, "directory: %s\n", p)
	}
	if block := HandoffBlock(o.RoomDir); block != "" {
		b.WriteString(block)
	}
	return b.String()
}

// WithRoomDir returns a copy of the orientation carrying this room's shared
// directory, creating it on disk: base is the orientation's project path when
// it has one, else RoomsBase(). A project path that is present but unusable
// (a file, a missing directory) is an error rather than a silent fallback —
// the caller meant that base. The error is returned rather than swallowed: a
// members' contract naming a directory that could not be created is a broken
// contract, not a cosmetic loss.
func (o Orientation) WithRoomDir(roomID string) (Orientation, error) {
	base, err := o.roomBase()
	if err != nil {
		return o, err
	}
	dir, err := EnsureRoomDir(base, roomID)
	if err != nil {
		return o, err
	}
	o.RoomDir = dir
	return o, nil
}

// roomBase resolves the directory a room's shared folder lives under.
func (o Orientation) roomBase() (string, error) {
	if p := strings.TrimSpace(o.Path); p != "" {
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", fmt.Errorf("room base %s: %w", p, err)
		}
		if !isDir(abs) {
			return "", fmt.Errorf("room base %s is not a directory", p)
		}
		return abs, nil
	}
	return RoomsBase()
}

// OrientationFromDir derives the project context from a project directory:
// the absolute path and its base name as the label. An empty dir gives an
// empty orientation; a relative one is made absolute against the working
// directory.
func OrientationFromDir(dir string) Orientation {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return Orientation{}
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	dir = filepath.Clean(dir)
	return Orientation{Path: dir, Project: filepath.Base(dir)}
}

// DefaultOrientation is the project context of the process working
// directory — the default project a room is seated for.
func DefaultOrientation() Orientation {
	base, err := RoomsBase()
	if err != nil {
		return Orientation{}
	}
	return OrientationFromDir(base)
}
