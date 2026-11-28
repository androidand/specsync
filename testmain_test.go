package specsync

import (
	"os"
	"testing"
)

// TestMain keeps the developer's own user config out of every test: a test that
// wants one sets UserConfigEnv itself.
func TestMain(m *testing.M) {
	os.Setenv(UserConfigEnv, os.DevNull+"-specsync-no-user-config")
	os.Exit(m.Run())
}
