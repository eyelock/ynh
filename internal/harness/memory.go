package harness

import (
	"fmt"
	"slices"
	"strings"
)

// MemorySizeEnv is the variable a session's hooks and tools read the chosen
// memory size from. It names no memory tool: ynh passes the size and does not
// know what, if anything, reads it.
const MemorySizeEnv = "AGENT_MEMORY_SIZE"

// memorySizes are the values --memory and default_memory take.
var memorySizes = []string{"small", "medium", "large"}

// CheckMemorySize reports a value that is not a memory size. Empty means no
// size was chosen and is accepted.
func CheckMemorySize(v string) error {
	if v == "" || slices.Contains(memorySizes, v) {
		return nil
	}
	return fmt.Errorf("%q is not a memory size; use %s", v, strings.Join(memorySizes, ", "))
}

// ResolveMemorySize is the size a run of h passes on: the run's own memory, else
// the context level chosen for the run, else the harness's default_memory, else
// its default_context, else "" (nothing chosen). Memory follows context, never
// the reverse: the two take the same words. h may be nil.
func ResolveMemorySize(run, chosenContext string, h *Harness) string {
	switch {
	case run != "":
		return run
	case chosenContext != "":
		return chosenContext
	case h == nil:
		return ""
	case h.DefaultMemory != "":
		return h.DefaultMemory
	}
	return h.DefaultContext
}
