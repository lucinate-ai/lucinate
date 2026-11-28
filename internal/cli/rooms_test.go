package cli

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lucinate-ai/lucinate/internal/rooms"
)

// Go's flag package stops parsing at the first non-flag argument, so
// `rooms log <room> --follow` would silently drop --follow and read as a
// broken flag. Every rooms subcommand takes its positional first and its
// flags after, so the args are reordered before parsing.
func TestReorderFlagsFirst(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantFollow bool
		wantConn   string
		wantTime   time.Duration
		wantPos    []string
	}{
		{
			name:       "trailing bool and value flags",
			args:       []string{"squad-alpha", "--follow", "--timeout", "45s"},
			wantFollow: true,
			wantTime:   45 * time.Second,
			wantPos:    []string{"squad-alpha"},
		},
		{
			name:     "trailing flags with = form",
			args:     []string{"squad-alpha", "--connection=prod", "--timeout=2m"},
			wantConn: "prod",
			wantTime: 2 * time.Minute,
			wantPos:  []string{"squad-alpha"},
		},
		{
			name:       "leading flags still work",
			args:       []string{"--follow", "squad-alpha"},
			wantFollow: true,
			wantPos:    []string{"squad-alpha"},
		},
		{
			name:       "value that looks positional stays with its flag",
			args:       []string{"squad-alpha", "-c", "prod", "--follow"},
			wantFollow: true,
			wantConn:   "prod",
			wantPos:    []string{"squad-alpha"},
		},
		{
			name:    "double dash protects flag-like positionals",
			args:    []string{"squad-alpha", "--", "--not-a-flag", "and more"},
			wantPos: []string{"squad-alpha", "--not-a-flag", "and more"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var follow bool
			var connection string
			var timeout time.Duration
			fs := flag.NewFlagSet("rooms log", flag.ContinueOnError)
			fs.BoolVar(&follow, "follow", false, "")
			fs.StringVar(&connection, "connection", "", "")
			fs.StringVar(&connection, "c", "", "")
			fs.DurationVar(&timeout, "timeout", 0, "")

			if err := fs.Parse(reorderFlagsFirst(fs, tc.args)); err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if follow != tc.wantFollow {
				t.Errorf("follow = %t, want %t", follow, tc.wantFollow)
			}
			if connection != tc.wantConn {
				t.Errorf("connection = %q, want %q", connection, tc.wantConn)
			}
			if timeout != tc.wantTime {
				t.Errorf("timeout = %v, want %v", timeout, tc.wantTime)
			}
			if got := fs.Args(); strings.Join(got, "|") != strings.Join(tc.wantPos, "|") {
				t.Errorf("positionals = %v, want %v", got, tc.wantPos)
			}
		})
	}
}

// A turn row names the roster member the payload refers to, and falls back to
// the actor only when there is no roster to place it.
func TestFormatRoomEvent_NamesTurnMember(t *testing.T) {
	ev := rooms.Event{
		Kind:    "turn.settled",
		Actor:   rooms.Actor{Kind: "gateway", ID: "install:abc"},
		Payload: map[string]any{"member_id": "m1", "member_index": float64(0)},
	}
	roster := rooms.RosterFor([]string{"alojz"})

	got := formatRoomEvent(ev, roster)
	if !strings.Contains(got, "alojz finished") {
		t.Errorf("formatRoomEvent = %q, want alojz finished", got)
	}
	if strings.Contains(got, "install:") {
		t.Errorf("formatRoomEvent named the gateway: %q", got)
	}

	fallback := formatRoomEvent(ev, nil)
	if !strings.Contains(fallback, "install:abc finished") {
		t.Errorf("formatRoomEvent(nil roster) = %q, want the actor fallback", fallback)
	}
}

// A gateway control receipt reads as what happened; the installation id that
// owns the gateway never reaches the transcript.
func TestFormatRoomEvent_ControlRowHasNoInstallationID(t *testing.T) {
	ev := rooms.Event{
		Kind:  "room.stop_requested",
		Actor: rooms.Actor{Kind: "gateway", ID: "install:6361e5ff"},
	}
	got := formatRoomEvent(ev, nil)
	if !strings.Contains(got, "stop requested") {
		t.Errorf("formatRoomEvent = %q, want stop requested", got)
	}
	if strings.Contains(got, "install:") {
		t.Errorf("formatRoomEvent named the gateway: %q", got)
	}
}

// The project context a room's first message carries resolves in a fixed
// order: an explicit --project, then the predefined room's project, then the
// working directory.
func TestResolveOrientation_FlagThenPresetThenWorkingDirectory(t *testing.T) {
	t.Setenv("LUCINATE_DATA_DIR", t.TempDir())
	cwd := t.TempDir()
	t.Chdir(cwd)
	presetDir, flagDir := t.TempDir(), t.TempDir()

	store := rooms.PresetStore{}
	if err := store.Add(rooms.Preset{Name: "Squad", RoomID: "squad", Project: presetDir,
		Members: rooms.RosterFor([]string{"matt", "kowal"})}); err != nil {
		t.Fatal(err)
	}
	path, err := rooms.DefaultPresetsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := rooms.SavePresets(path, store); err != nil {
		t.Fatal(err)
	}

	if got := resolveOrientation("squad", flagDir); got.Path != filepath.Clean(flagDir) {
		t.Errorf("with --project: Path = %q, want %q", got.Path, flagDir)
	}
	if got := resolveOrientation("squad", ""); got.Path != filepath.Clean(presetDir) || got.Project != filepath.Base(presetDir) {
		t.Errorf("from the preset: %+v, want %q", got, presetDir)
	}
	wd, _ := os.Getwd()
	if got := resolveOrientation("unknown-room", ""); got.Path != filepath.Clean(wd) {
		t.Errorf("fallback: Path = %q, want the working directory %q", got.Path, wd)
	}
}
