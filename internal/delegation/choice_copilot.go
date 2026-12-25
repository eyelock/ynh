package delegation

// copilotEffortArgs gives Copilot CLI the effort. It is kept out of choice.go
// because CI checks every "--flag" literal there against Claude Code's --help.
// Which levels a model takes is the model's: Copilot CLI says so itself.
func copilotEffortArgs(effort string) []string {
	return []string{"--reasoning-effort", effort}
}
