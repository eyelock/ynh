package vendor

import (
	"os"
	"testing"
)

// TestMain points YNH_HOME at a scratch folder, so a test that has CodexMCP
// keep secrets (under the cache) never writes into the real home.
//
// A helper child process (the supervisor tests re-run this binary) inherits
// YNH_HOME from its parent and ends with os.Exit, so it makes no folder of its
// own: it would never get to remove it.
func TestMain(m *testing.M) {
	if os.Getenv(supervisorEnv) != "" {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "ynh-vendor-test-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("YNH_HOME", dir); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
