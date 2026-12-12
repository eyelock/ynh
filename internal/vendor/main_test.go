package vendor

import (
	"os"
	"testing"
)

// TestMain points YNH_HOME at a scratch folder, so a test that has CodexMCP
// keep secrets (under the cache) never writes into the real home.
func TestMain(m *testing.M) {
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
