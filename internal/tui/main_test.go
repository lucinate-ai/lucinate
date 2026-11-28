package tui

import (
	"fmt"
	"os"
	"testing"
)

// TestMain runs the package's tests from a scratch working directory.
//
// A room's shared directory is created under the working directory
// (rooms.RoomsBase), so tests that seat or restart a room would otherwise
// leave .rooms/<id> directories inside the source tree. Running from a temp
// directory keeps every test hermetic without each one remembering to.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lucinate-tui-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "tui tests: temp dir:", err)
		os.Exit(1)
	}
	if err := os.Chdir(dir); err != nil {
		fmt.Fprintln(os.Stderr, "tui tests: chdir:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
