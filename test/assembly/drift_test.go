//go:build unix

package assembly

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

// drift is one way an assembly path differs from `ynh run`. Pair is the path
// compared with it ("agent" for `ynh agent run`, "preview" for `ynd preview`),
// Kind is run-only (the file is in the run's folder alone), other-only or
// differs, and Why says what the difference is.
//
// The table is the differences left after ynh #918 moved all three commands
// onto assembler.Build, each with its reason. A difference that is not in it
// fails the test, and so does an entry whose difference has gone, so each
// change to the three commands has to say what it did to the table. The line
// numbers in the reasons are at develop 96f9bd53.
type drift struct {
	Pair, Kind, Path, Why string
}

func (d drift) key() string { return d.Pair + " " + d.Kind + " " + d.Path }

// both is the same difference for the agent and for the preview.
func both(kind, path, why string) []drift {
	return []drift{{"agent", kind, path, why}, {"preview", kind, path, why}}
}

func rows(groups ...[]drift) []drift {
	var out []drift
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

const (
	whyA2ASkill = "ynh run writes the a2a CLI skill and its companion for an A2A delegate (writeA2ACLISkills, run.go:554); agent run and preview never do"
	whyDelegate = "ynh run opens the A2A endpoints and adds the ynh-delegates server (run.go:611); agent run and preview open none"
	whyParent   = "ynh run adds ask_parent to a delegate session (parentMCPEntry, run.go:628); agent run and preview never do"
	whyInbox    = "ynh run adds ynh-inbox to an interactive session of an installed harness (inboxMCPEntry, run.go:648); agent run and preview never do"
	whyInboxHk  = "ynh run adds the inbox's before_prompt and on_stop hooks (withInboxHooks, run.go:569); agent run and preview do not"
	whyStopHk   = "ynh run adds the delegate stop hooks (withStopHooks, run.go:571) to a delegate session, so a stop message reaches the run; agent run and preview do not"
	whySession  = "preview writes the plugin manifest but not the session one the vendor loads (assembler.BuildOptions.SkipSessionPlugin); ynh run writes both"
	whyRuntime  = "ynh run appends --instructions into the tree (ApplyRuntimeInstructions, run.go:738) and agent run does the same through assembler.Build; preview is given no --instructions"
	whyNoLaunch = "preview assembles delegates without Launch (assembler.BuildOptions.SkipDelegateLaunch): the native delegate's MCP servers are inline in its agent file, and no launch file or env file is written"
	whyPassthru = "preview writes no Codex env_passthrough names (assembler.BuildOptions.SkipCodexEnvPassthrough); ynh run (run.go:674) and agent run (assembler.Build, internal/assembler/build.go) do"
	whyRunStart = "ynh run adds YNH_SESSION_ID to Codex's env_passthrough names for the inbox (inboxEnvNames, run.go:674)"
	whyGrant    = "OpenCode's workspace grant is a rule in each agent file that has a permissions block: ynh run and agent run both write it through assembler.Build; preview decides no grant and never writes it. Agent run and ynh run agree, so only preview has an entry"
	whyPlugin   = "ynh run builds a Cursor plugin for a session in the project (ynh #1295): its manifest, hooks and hook scripts are under .cursor/; agent run and preview write the project layout"
	whyContext  = "ynh run moves an always-applied rule into its sessionStart context, since Cursor does not deliver a plugin's rule body (ynh #1295); agent run and preview keep the .mdc file"
	whyCursorRT = "ynh run appends --instructions into .cursorrules, from which the plugin's context is made; agent run refuses --instructions on Cursor and preview is given none"
	whySessCtx  = "OpenCode's launch files (PrepareLaunch: the composed AGENTS.md and the session context) are written by assembler.Build, for ynh run before the seal and for agent run into its own folder; preview never writes them"
)

// expected is today's drift for each scene, which is a backend and, for the
// installed ones, an interactive run of an installed harness.
var expected = map[string][]drift{
	"claude": rows(
		both("differs", ".claude/hooks/hooks.json", whyStopHk),
		both("run-only", ".claude/.mcp.json#ynh-delegates", whyDelegate),
		both("run-only", ".claude/.mcp.json#ynh-parent", whyParent),
		both("run-only", ".claude/skills/a2a-cli/LICENSE", whyA2ASkill),
		both("run-only", ".claude/skills/a2a-cli/SKILL.md", whyA2ASkill),
		both("run-only", ".claude/skills/ynh-a2a-delegates/SKILL.md", whyA2ASkill),
		[]drift{
			{"preview", "run-only", ".claude/.claude-plugin/plugin.json", whySession},
			{"preview", "run-only", ".ynh-delegate-agents.json", whyNoLaunch},
			{"preview", "run-only", "delegates/ndel/.env.ynh", whyNoLaunch},
			{"preview", "other-only", ".claude/agents/ndel.md", whyNoLaunch},
		},
	),
	"claude/installed": rows(
		both("run-only", ".claude/.mcp.json#ynh-delegates", whyDelegate),
		both("run-only", ".claude/.mcp.json#ynh-inbox", whyInbox),
		both("run-only", ".claude/.mcp.json#ynh-parent", whyParent),
		both("differs", ".claude/hooks/hooks.json", whyInboxHk),
		both("run-only", ".claude/skills/a2a-cli/LICENSE", whyA2ASkill),
		both("run-only", ".claude/skills/a2a-cli/SKILL.md", whyA2ASkill),
		both("run-only", ".claude/skills/ynh-a2a-delegates/SKILL.md", whyA2ASkill),
		[]drift{
			{"preview", "run-only", ".claude/.claude-plugin/plugin.json", whySession},
			{"preview", "run-only", ".ynh-delegate-agents.json", whyNoLaunch},
			{"preview", "run-only", "delegates/ndel/.env.ynh", whyNoLaunch},
			{"preview", "other-only", ".claude/agents/ndel.md", whyNoLaunch},
		},
	),
	"codex": rows(
		both("differs", ".codex/hooks.json", whyStopHk),
		both("run-only", ".mcp.json#ynh-delegates", whyDelegate),
		both("run-only", ".mcp.json#ynh-parent", whyParent),
		both("run-only", ".codex/skills/a2a-cli/LICENSE", whyA2ASkill),
		both("run-only", ".codex/skills/a2a-cli/SKILL.md", whyA2ASkill),
		both("run-only", ".codex/skills/ynh-a2a-delegates/SKILL.md", whyA2ASkill),
		[]drift{
			{"preview", "run-only", ".ynh-env-passthrough.json", whyPassthru},
		},
	),
	"codex/installed": rows(
		both("run-only", ".mcp.json#ynh-delegates", whyDelegate),
		both("run-only", ".mcp.json#ynh-inbox", whyInbox),
		both("run-only", ".mcp.json#ynh-parent", whyParent),
		both("differs", ".codex/hooks.json", whyInboxHk),
		both("run-only", ".codex/skills/a2a-cli/LICENSE", whyA2ASkill),
		both("run-only", ".codex/skills/a2a-cli/SKILL.md", whyA2ASkill),
		both("run-only", ".codex/skills/ynh-a2a-delegates/SKILL.md", whyA2ASkill),
		[]drift{
			{"agent", "differs", ".ynh-env-passthrough.json", whyRunStart},
			{"preview", "run-only", ".ynh-env-passthrough.json", whyPassthru},
		},
	),
	// Cursor's own `ynh run` starts in the project with the harness as a
	// plugin (ynh #1295); it declares only an A2A delegate, since Cursor has no
	// native subagents.
	"cursor": rows(
		both("differs", ".cursorrules", whyCursorRT),
		both("other-only", ".cursor/hooks.json", whyPlugin),
		both("other-only", ".cursor/rules/style.mdc", whyContext),
		both("other-only", "hooks/ynh-session-context.sh", whyPlugin),
		both("other-only", "scripts/guard.sh", whyPlugin),
		both("other-only", "scripts/start.sh", whyPlugin),
		both("run-only", ".cursor/.cursor-plugin/plugin.json", whyPlugin),
		both("run-only", ".cursor/hooks/cursor.json", whyPlugin),
		both("run-only", ".cursor/hooks/ynh-session-context.json", whyContext),
		both("run-only", ".cursor/hooks/ynh-session-context.sh", whyPlugin),
		both("run-only", ".cursor/scripts/guard.sh", whyPlugin),
		both("run-only", ".cursor/scripts/start.sh", whyPlugin),
		both("run-only", ".cursor/mcp.json#ynh-delegates", whyDelegate),
		both("run-only", ".cursor/mcp.json#ynh-parent", whyParent),
		both("run-only", ".cursor/skills/a2a-cli/LICENSE", whyA2ASkill),
		both("run-only", ".cursor/skills/a2a-cli/SKILL.md", whyA2ASkill),
		both("run-only", ".cursor/skills/ynh-a2a-delegates/SKILL.md", whyA2ASkill),
	),
	"opencode": rows(
		both("differs", ".opencode/plugins/ynh-hooks.ts", whyStopHk),
		both("run-only", ".opencode/opencode.json#ynh-delegates", whyDelegate),
		both("run-only", ".opencode/opencode.json#ynh-parent", whyParent),
		both("run-only", ".opencode/skills/a2a-cli/LICENSE", whyA2ASkill),
		both("run-only", ".opencode/skills/a2a-cli/SKILL.md", whyA2ASkill),
		both("run-only", ".opencode/skills/ynh-a2a-delegates/SKILL.md", whyA2ASkill),
		[]drift{
			{"preview", "run-only", ".opencode/ynh-runtime.md", whyRuntime},
			{"preview", "differs", ".opencode/agents/reviewer.md", whyGrant},
			{"preview", "run-only", ".opencode/AGENTS.md", whySessCtx},
			{"preview", "run-only", ".opencode/ynh-session-context.md", whySessCtx},
		},
	),
}

// actualDrift diffs the folders of the agent and the preview against the run's.
func actualDrift(a assembled) map[string]bool {
	got := map[string]bool{}
	for _, pair := range []struct {
		name  string
		other tree
	}{{"agent", a.agent}, {"preview", a.preview}} {
		for _, d := range diffTrees(a.run, pair.other) {
			got[drift{Pair: pair.name, Kind: d.Kind, Path: d.Path}.key()] = true
		}
	}
	return got
}

// runtimeInstructions is where `ynh run --instructions` puts the text: on the
// vendor's command line or in the assembled folder. Agent run puts it in the
// same place, except for Codex, whose worker runs in the worktree and takes it
// inline (see agentRuntime), and Cursor, whose worker takes none.
var runtimeInstructions = map[string][]string{
	"claude":           {"args"},
	"claude/installed": {"args"},
	"codex":            {"args"},
	"codex/installed":  {"args"},
	"cursor":           {"tree"},
	"opencode":         {"tree"},
}

// agentRuntime is where `ynh agent run --instructions` puts the text. Codex's
// worker is handed it as the one -c developer_instructions override, the same
// route ynh run takes for a session in a folder that is not its run directory;
// Cursor's worker, which runs in the worktree, reads none from the tree: agent
// run refuses --instructions on cursor before assembling
// (validateInstructions), so the entry is nil only for the assembler.
var agentRuntime = map[string][]string{
	"claude":           {"args"},
	"claude/installed": {"args"},
	"codex":            {"args"},
	"codex/installed":  {"args"},
	"cursor":           nil,
	"opencode":         {"tree"},
}

const marker = "RUNTIME-INSTRUCTIONS"

func contains(t tree, text string) bool {
	for _, c := range t {
		if strings.Contains(c, text) {
			return true
		}
	}
	return false
}

func TestAssemblyDriftToday(t *testing.T) {
	for _, b := range backends {
		t.Run(strings.ReplaceAll(b.key(), "/", "_"), func(t *testing.T) {
			t.Parallel()
			a := assembleAll(t, b)

			t.Run("folders", func(t *testing.T) {
				got := actualDrift(a)
				want := map[string]bool{}
				for _, d := range expected[b.key()] {
					want[d.key()] = true
				}
				var unexpected, gone, seen []string
				for k := range got {
					seen = append(seen, k)
					if !want[k] {
						unexpected = append(unexpected, k)
					}
				}
				for k := range want {
					if !got[k] {
						gone = append(gone, k)
					}
				}
				if len(unexpected) > 0 || len(gone) > 0 {
					sort.Strings(unexpected)
					sort.Strings(gone)
					sort.Strings(seen)
					t.Errorf("the folders differ from the table.\nnot in the table:\n  %s\nin the table but not seen:\n  %s\nseen:\n  %s",
						strings.Join(unexpected, "\n  "), strings.Join(gone, "\n  "), strings.Join(seen, "\n  "))
				}
			})

			t.Run("runtime instructions", func(t *testing.T) {
				var where []string
				if strings.Contains(a.runArgs, marker) {
					where = append(where, "args")
				}
				if contains(a.run, marker) {
					where = append(where, "tree")
				}
				if fmt.Sprint(where) != fmt.Sprint(runtimeInstructions[b.key()]) {
					t.Errorf("--instructions reached ynh run's %v, want %v", where, runtimeInstructions[b.key()])
				}
				var agentWhere []string
				if strings.Contains(a.agentArgs, marker) {
					agentWhere = append(agentWhere, "args")
				}
				if contains(a.agent, marker) {
					agentWhere = append(agentWhere, "tree")
				}
				if fmt.Sprint(agentWhere) != fmt.Sprint(agentRuntime[b.key()]) {
					t.Errorf("--instructions reached agent run's %v, want %v", agentWhere, agentRuntime[b.key()])
				}
				if contains(a.preview, marker) {
					t.Error("preview carries the runtime instructions, which it is never given")
				}
			})

			// The worker's environment is the process minimum plus the composed
			// env_passthrough list (RunLoop in internal/agent/loop.go,
			// workerEnvFor in internal/agent/env.go): the root's names and every
			// include's, the list the Codex file carries too.
			t.Run("worker environment", func(t *testing.T) {
				if a.workerEnv["ROOT_TOKEN"] != rootToken {
					t.Errorf("the worker has no ROOT_TOKEN, which the root names: %q", a.workerEnv["ROOT_TOKEN"])
				}
				if a.workerEnv["INC_TOKEN"] != incToken {
					t.Errorf("the worker has no INC_TOKEN, which an include names: %q", a.workerEnv["INC_TOKEN"])
				}
				// The trajectory's worker_env record names the include's variable
				// too: declared and passed (the unset case is TestRunLoop_WorkerEnvNamesIncludeVariable).
				has := func(l []string, n string) bool {
					for _, x := range l {
						if x == n {
							return true
						}
					}
					return false
				}
				if !has(a.envDeclared, "INC_TOKEN") || !has(a.envPassed, "INC_TOKEN") || has(a.envMissing, "INC_TOKEN") {
					t.Errorf("worker_env with INC_TOKEN set: declared %v, passed %v, missing %v", a.envDeclared, a.envPassed, a.envMissing)
				}
				if b.name == "codex" {
					for _, p := range []string{".ynh-env-passthrough.json"} {
						if !strings.Contains(a.agent[p], "INC_TOKEN") {
							t.Errorf("Codex's %s in the agent folder should hold the composed list, including INC_TOKEN:\n%s", p, a.agent[p])
						}
					}
				}
			})

			if b.name == "opencode" {
				// Build writes OpenCode's launch files into the folder agent run
				// assembles, as it does into ynh run's staged tree before the seal;
				// Start only checks OpenCode's version.
				t.Run("opencode launch files", func(t *testing.T) {
					for _, p := range []string{".opencode/AGENTS.md"} {
						if _, ok := a.probe[p]; !ok {
							t.Errorf("agent run's folder lacked %s when Start checked OpenCode's version: Build writes it", p)
						}
						if _, ok := a.agent[p]; !ok {
							t.Errorf("agent run's worker was started without %s", p)
						}
						if _, ok := a.run[p]; !ok {
							t.Errorf("ynh run's snapshot lacks %s", p)
						}
					}
				})

				// The harness requests ../shared and the scene's allow-list grants
				// it. A granted folder is a rule in each agent file: ynh run and agent
				// run both write it through Build before the seal or Start, and
				// preview never does.
				t.Run("opencode workspace grant", func(t *testing.T) {
					const rule = "<FIXTURES>/shared/**"
					granted := func(tr tree) (with, without []string) {
						for p, c := range tr {
							if strings.HasPrefix(p, ".opencode/agents/") && strings.HasSuffix(p, ".md") {
								if strings.Contains(c, rule) {
									with = append(with, p)
								} else {
									without = append(without, p)
								}
							}
						}
						sort.Strings(with)
						sort.Strings(without)
						return
					}
					for name, tr := range map[string]tree{"ynh run": a.run, "agent run": a.agent} {
						out := map[string]string{"ynh run": a.runOut, "agent run": a.agentOut}[name]
						with, without := granted(tr)
						// The delegate's agent file has no permissions block and inherits
						// allow-all, so a grant leaves it alone; the root's agent has one.
						if fmt.Sprint(with) != "[.opencode/agents/reviewer.md]" || fmt.Sprint(without) != "[.opencode/agents/ndel.md]" {
							t.Errorf("%s: the folder is granted in %v and not in %v, want only the agent with permissions\n%s printed:\n%s", name, with, without, name, out)
						}
					}
					if with, _ := granted(a.preview); len(with) > 0 {
						t.Errorf("preview granted the folder in %v, which it never did at develop 96f9bd53", with)
					}
					if with, _ := granted(a.probe); fmt.Sprint(with) != "[.opencode/agents/reviewer.md]" {
						t.Errorf("agent run's folder held the grant in %v when Start checked OpenCode's version, want [.opencode/agents/reviewer.md]: Build writes it", with)
					}
				})
			}
		})
	}
}

// ynh run refuses a native delegate on a vendor with no native subagents
// (CheckDelegateTransports). Agent run refuses it too, before it assembles
// anything; ynd preview does not check, and assembles the folder anyway.
func TestAssemblyNativeDelegateOnCursor(t *testing.T) {
	s := newScene(t, backend{"cursor", "agent", false, false})
	project := s.base + "/project"
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := runCmd(project, s.env, ynhBin, "run", s.harness, "-v", "cursor", "--trust", "--", "hi"); err == nil {
		t.Errorf("ynh run accepted a native delegate on Cursor:\n%s", out)
	} else if !strings.Contains(out, "native") {
		t.Errorf("ynh run refused, but not for the native delegate: %v\n%s", err, out)
	}
	if _, out, err := s.assembleAgentFolder(t); err == nil {
		t.Error("agent run accepted a native delegate on Cursor")
	} else if !strings.Contains(out, "native") {
		t.Errorf("agent run refused, but not for the native delegate: %v", err)
	}
	// Preview does not check either: the bead for this test listed only agent
	// run, so this is a difference found, not one assumed.
	if out, err := runCmd(s.base, s.env, yndBin, "preview", s.harness, "-v", "cursor", "-o", s.base+"/preview"); err != nil {
		t.Errorf("preview now refuses a native delegate on Cursor, which it did not at develop 96f9bd53: %v\n%s", err, out)
	}
}
