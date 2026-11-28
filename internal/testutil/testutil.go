// Package testutil holds helpers shared by the test suites of several
// packages. It is imported only from _test.go files.
package testutil

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// SetHome points the process home at dir (a fresh temp dir when none is
// given) and returns it.
//
// It sets HOME and the variables os.UserHomeDir reads on Windows
// (USERPROFILE, then HOMEDRIVE+HOMEPATH), so a test never resolves to the
// developer's real home. It also blanks LUCINATE_DATA_DIR, which
// config.DataDir checks before the home directory: an ambient value would
// otherwise redirect every write and make the suite non-hermetic.
func SetHome(t testing.TB, dirs ...string) string {
	t.Helper()
	home := ""
	if len(dirs) > 0 {
		home = dirs[0]
	}
	if home == "" {
		home = t.TempDir()
	}
	t.Setenv("LUCINATE_DATA_DIR", "") // config.DataDirEnvVar
	t.Setenv("HOME", home)
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", home)
		vol := filepath.VolumeName(home)
		t.Setenv("HOMEDRIVE", vol)
		t.Setenv("HOMEPATH", strings.TrimPrefix(home, vol))
	}
	return home
}

// RequirePOSIXFileModes skips a test that asserts a POSIX permission mode.
// Windows has no POSIX modes: os.Chmod only toggles the read-only bit, so a
// file written with 0600 stats as 0666 for reasons unrelated to the code
// under test.
func RequirePOSIXFileModes(t testing.TB) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX file modes; os.Chmod only toggles the read-only bit")
	}
}
