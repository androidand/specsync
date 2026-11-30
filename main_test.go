package specsync

import (
	"os"
	"testing"
)

// TestMain points the user config at an empty directory, so a developer's own
// ~/.config/specsync never changes what the tests see.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "specsync-test-config")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
