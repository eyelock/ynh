//go:build windows

package presence

import "time"

// stopGroupOf has no process groups to signal here.
func stopGroupOf(Record, time.Duration) bool { return false }
