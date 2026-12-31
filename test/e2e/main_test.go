//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestMain drops every YNH_* variable the caller's shell carries, so the suite
// gives the same answer inside a ynh session as outside one (ynh #1514): a
// delegate's session, for one, sets YNH_DELEGATION_RECORD, which makes
// `ynh run` add its own hooks. A test that needs a variable sets it itself.
// liveEnv stays: it is how a caller opts in to the network tests.
func TestMain(m *testing.M) {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(name, "YNH_") || name == liveEnv {
			continue
		}
		if err := os.Unsetenv(name); err != nil {
			fmt.Fprintf(os.Stderr, "unsetting %s: %v\n", name, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}
