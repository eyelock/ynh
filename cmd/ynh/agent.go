package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/agent"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/telemetry"
	"github.com/eyelock/ynh/internal/warn"
)

func cmdAgent(args []string) error {
	return cmdAgentTo(args, os.Stdout, os.Stderr, os.Stdin)
}

func cmdAgentTo(args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	structured := detectJSONFormat(args)
	if len(args) < 1 {
		return cliError(stderr, structured, errCodeInvalidInput,
			"usage: ynh agent <run> [args]")
	}
	switch args[0] {
	case "run":
		return cmdAgentRun(args[1:], stdout, stderr, stdin)
	default:
		return cliError(stderr, structured, errCodeInvalidInput,
			fmt.Sprintf("unknown agent subcommand: %s", args[0]))
	}
}

func cmdAgentRun(args []string, stdout, stderr io.Writer, stdin io.Reader) error {
	// Detect --format json before parsing, so an argument error ahead of it is
	// still reported in the structured error envelope (#513).
	structured := detectJSONFormat(args)
	resultFormat := "text"
	relayFlag := false
	trustFlag := false
	// --vendor (-v) and --backend are one choice in two spellings.
	var vendorFlag, backendFlag string
	var profileValues []string // --profile repeats, one per harness
	var labelFlags []string    // --label repeats; key: removes a label
	opts := agent.RunOptions{
		Stdout: stdout,
		Stderr: stderr,
		Stdin:  stdin,
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--harness":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--harness requires a value")
			}
			opts.HarnessName = args[i]

		case "--task":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--task requires a value")
			}
			task, err := readTaskArg(args[i])
			if err != nil {
				return cliError(stderr, structured, errCodeIOError, err.Error())
			}
			opts.Task = task

		case "--instructions":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--instructions requires a value")
			}
			opts.Instructions = args[i]

		case "--vendor", "-v":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, arg+" requires a value")
			}
			vendorFlag = args[i]

		case "--backend":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--backend requires a value")
			}
			backendFlag = args[i]

		case "--profile":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--profile requires a value")
			}
			profileValues = append(profileValues, args[i])

		case "--focus":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--focus requires a value")
			}
			opts.Focus = args[i]

		case "--sandbox":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--sandbox requires a value")
			}
			opts.Sandbox = args[i]

		case "--auto-approve":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--auto-approve requires a value (none, edits or all)")
			}
			opts.AutoApprove = args[i]

		case "--model":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--model requires a value")
			}
			opts.Model = args[i]

		case "--effort":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--effort requires a value (low, medium or high)")
			}
			opts.Effort = args[i]

		case "--context":
			i++
			if i >= len(args) || args[i] == "" {
				return cliError(stderr, structured, errCodeInvalidInput, "--context requires a value (small, medium or large)")
			}
			if err := delegation.CheckContext(args[i]); err != nil {
				return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("--context: %v", err))
			}
			opts.Context = args[i]

		case "--memory":
			i++
			if i >= len(args) || args[i] == "" {
				return cliError(stderr, structured, errCodeInvalidInput, "--memory requires a value (small, medium or large)")
			}
			if err := harness.CheckMemorySize(args[i]); err != nil {
				return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf("--memory: %v", err))
			}
			opts.Memory = args[i]

		case "--max-turns":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--max-turns requires a value")
			}
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				return cliError(stderr, structured, errCodeInvalidInput, "--max-turns must be a non-negative integer")
			}
			opts.MaxTurns = n

		case "--max-tokens":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--max-tokens requires a value")
			}
			n, err := strconv.ParseInt(args[i], 10, 64)
			if err != nil || n < 0 {
				return cliError(stderr, structured, errCodeInvalidInput, "--max-tokens must be a non-negative integer")
			}
			opts.MaxTokens = n

		case "--max-wall":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--max-wall requires a value")
			}
			d, err := time.ParseDuration(args[i])
			if err != nil {
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("--max-wall: %v", err))
			}
			opts.MaxWall = d

		case "--max-plan-iterations":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--max-plan-iterations requires a value")
			}
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				return cliError(stderr, structured, errCodeInvalidInput, "--max-plan-iterations must be a non-negative integer")
			}
			opts.MaxPlanIterations = n

		case "--convergence-sensor":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--convergence-sensor requires a value")
			}
			opts.ConvergenceSensor = args[i]

		case "--trust":
			trustFlag = true

		case "--auto-commit":
			opts.AutoCommit = true

		case "--telemetry-relay":
			relayFlag = true

		case "--label":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--label requires a value (key:value, or key: to remove)")
			}
			labelFlags = append(labelFlags, args[i])

		case "--interactive":
			opts.Interactive = true

		case "--no-plan":
			opts.NoPlan = true

		case "--worktree":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--worktree requires a value")
			}
			opts.WorktreeDir = args[i]

		case "--format":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--format requires a value")
			}
			switch args[i] {
			case "json", "text":
				resultFormat = args[i]
			default:
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("unknown format: %s (want text or json)", args[i]))
			}

		case "--emit-jsonl":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--emit-jsonl requires a value")
			}
			opts.EmitJSONL = args[i]

		case "--resume":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--resume requires a value")
			}
			opts.Resume = args[i]

		case "--sensor-overlay":
			i++
			if i >= len(args) {
				return cliError(stderr, structured, errCodeInvalidInput, "--sensor-overlay requires a value")
			}
			var overlay map[string]json.RawMessage
			if err := json.Unmarshal([]byte(args[i]), &overlay); err != nil {
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("--sensor-overlay: invalid JSON: %v", err))
			}
			opts.SensorOverlay = overlay

		default:
			if strings.HasPrefix(arg, "-") {
				return cliError(stderr, structured, errCodeInvalidInput,
					fmt.Sprintf("unknown flag: %s", arg))
			}
			return cliError(stderr, structured, errCodeInvalidInput,
				fmt.Sprintf("unexpected argument: %s", arg))
		}
	}

	if vendorFlag != "" && backendFlag != "" && vendorFlag != backendFlag {
		return cliError(stderr, structured, errCodeInvalidInput, fmt.Sprintf(
			"--vendor %s and --backend %s name different vendors; --backend is the older spelling of --vendor, so give one",
			vendorFlag, backendFlag))
	}
	opts.Backend = vendorFlag
	if opts.Backend == "" {
		opts.Backend = backendFlag
	}

	// YNH_PROFILE is a fallback only for a run that names its harness and is
	// not a resume: with no harness there is nothing to apply a profile to,
	// and a resumed run keeps the profile its checkpoint recorded.
	resolve := harness.ResolveFlagSelection
	if opts.HarnessName != "" && opts.Resume == "" {
		resolve = harness.ResolveSelection
	}
	sel, selErr := resolve(profileValues, opts.Focus)
	if selErr != nil {
		return cliError(stderr, structured, errCodeInvalidInput, selErr.Error())
	}
	opts.Profile, opts.IncludedProfiles = sel.Profile, sel.Included

	// Mutual exclusion guards mirror `ynh run`:
	// focus already provides both prompt and bound profile.
	if opts.Focus != "" && opts.Task != "" {
		return cliError(stderr, structured, errCodeInvalidInput,
			"cannot use --focus and --task together (focus includes a prompt)")
	}

	// On --resume the task is restored from the checkpoint, so it need not be
	// supplied again.
	if opts.Resume == "" && opts.Task == "" && opts.Focus == "" {
		return cliError(stderr, structured, errCodeInvalidInput,
			"--task or --focus is required")
	}

	// The run's labels, from the root harness's manifest among other
	// sources. The harness may be one a checkpoint restores; if it cannot be
	// loaded here RunLoop refuses the run with its own error.
	var root *harness.Harness
	if name := agent.ResumedIdentity(opts).HarnessName; name != "" {
		root, _ = harness.LoadIDOrPath(name)
	}
	runLabels, err := resolveRunLabels(labelFlags, root)
	if err != nil {
		return cliError(stderr, structured, errCodeInvalidInput, err.Error())
	}
	opts.Labels = runLabels
	// With no flag the vendor is chosen as `ynh run` chooses it. A resume is
	// left alone: it keeps its checkpoint's. A named harness that did not load
	// is left too, for RunLoop to refuse.
	if opts.Backend == "" && opts.Resume == "" && (root != nil || opts.HarnessName == "") {
		if opts.Backend, err = agentDefaultVendor(root); err != nil {
			return cliError(stderr, structured, errCodeInvalidInput, err.Error())
		}
	}
	telemetryOpts := telemetryOptions
	telemetryOpts.Labels = runLabels
	// An agent run is not a launch: its resource keeps the ynh.session.id it
	// inherited from the launch it ran under, if any.
	telemetryOpts.NotLaunch = true

	// With --format json the result repeats every warning the run printed, so
	// a consumer reading stdout does not have to scrape stderr for them.
	// Recording starts before telemetry, whose notices are warnings too.
	if resultFormat == "json" {
		defer warn.Record()()
	}

	// Telemetry starts only once the arguments are good: an argument error is
	// not a run. With no destination this is a no-op and changes nothing.
	tel := telemetry.Setup(config.Version, telemetryOpts, stderr)
	defer tel.Shutdown()
	// On --resume the run is described by the identity its checkpoint
	// restores, not only by the flags given.
	run := tel.StartRun(runStartAttributes(agent.ResumedIdentity(opts))...)
	rt := runTelemetry{run: run}
	if telemetryRelaySetting(relayFlag, stderr) {
		rt.relay = &runRelay{tel: tel, stderr: stderr, sandbox: opts.Sandbox}
		// Also on a panic: a relay is never left running.
		defer rt.relay.stop()
	}
	opts.Telemetry = rt

	// The one trust decision of this run, made by Admit below and read by the
	// grants that follow trust (workspace folders, Codex hook trust).
	var adm Admission
	opts.WorkspaceGrant = func(h *harness.Harness, id, backend, worktree string) []string {
		return workspaceGrant(h, adm, backend, worktree, false, stderr)
	}

	// --trust accepts a folder harness's full-SHA-pinned remote includes
	// before the gate runs; an installed harness never takes it (ynh #951).
	if trustFlag {
		if opts.HarnessName == "" {
			return cliError(stderr, structured, errCodeInvalidInput, "--trust needs --harness <folder>")
		}
		if err := acceptFolderRunFor(opts.HarnessName, stderr); err != nil {
			return cliError(stderr, structured, errCodeUntrusted, err.Error())
		}
	}

	purpose := purposeRun
	if opts.Resume != "" {
		purpose = purposeResume
	}
	// The grants are decided for the backend RunLoop resolved, which it hands
	// to Admit: on --resume opts.Backend here is only the flag, not the
	// checkpoint's.
	opts.Admit = func(h *harness.Harness, id, backend string) agent.Admission {
		adm = decideTrust(id, h, purpose, stderr)
		return agentAdmission(adm, backend, h.MCPManualApproval, opts.AutoApprove, trustFlag)
	}

	opts.HookTrust = func(h *harness.Harness, id, backend, configDir string) bool {
		return codexHooksTrusted(h, adm, backend, configDir, stderr)
	}

	result, err := agent.RunLoop(opts)
	if resultFormat == "json" {
		result.Warnings = warn.Recorded()
	}
	// The vendor has exited: let the relay drain what it sent, then stop it.
	rt.relay.stop()
	run.Finish(runOutcome(result.ExitCode), result.ExitCode == agent.ExitConverged, runEndAttributes(result)...)

	// The result is emitted on every path, converged or not. A pipeline needs
	// to know what a run consumed and what it touched precisely when it did
	// not converge — that is the case worth investigating.
	//
	// It goes to stderr when the trajectory is streaming to stdout, so a
	// consumer piping `--emit-jsonl -` still gets clean NDJSON.
	if resultFormat == "json" {
		sink := stdout
		if opts.EmitJSONL == "-" {
			sink = stderr
		}
		data, encErr := json.MarshalIndent(result, "", "  ")
		if encErr != nil {
			return fmt.Errorf("encoding run result: %w", encErr)
		}
		if _, wErr := fmt.Fprintln(sink, string(data)); wErr != nil {
			return wErr
		}
	}

	if err != nil {
		// The process exits with the code the result reports, so a consumer
		// reading exit_code and one branching on $? never disagree (#509).
		// With --format json the result already carries the reason.
		if resultFormat != "json" {
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		}
		return &exitCodeError{code: result.ExitCode, err: err}
	}
	return nil
}

// agentDefaultVendor is the vendor a new run with no --vendor drives:
// resolveVendor's order (YNH_VENDOR, the harness's default_vendor, the user's
// configured default), then claude. h is nil for a run with no harness. A
// vendor the loop cannot drive is refused, never swapped for another.
func agentDefaultVendor(h *harness.Harness) (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", fmt.Errorf("loading config: %w", err)
	}
	if h == nil {
		h = &harness.Harness{}
	}
	spec, err := resolveVendor("", h, cfg)
	if err != nil {
		return "claude", nil // nothing names one
	}
	if agent.SupportsBackend(spec) {
		return spec, nil
	}
	source := "the configured default_vendor"
	switch {
	case os.Getenv("YNH_VENDOR") != "":
		source = "YNH_VENDOR"
	case h.DefaultVendor != "":
		source = "the harness's default_vendor"
	}
	return "", fmt.Errorf("%s is %q, which ynh agent run cannot drive (supported: %s); pass --vendor",
		source, spec, strings.Join(agent.Backends(), ", "))
}

// exitCodeError ends the process with code. Its message has already been
// reported, so main prints nothing more.
type exitCodeError struct {
	code int
	err  error
}

func (e *exitCodeError) Error() string { return e.err.Error() }
func (e *exitCodeError) Unwrap() error { return e.err }

// readTaskArg reads the task text from a flag value:
//   - "-" reads from stdin
//   - "@path" reads from the named file
//   - anything else is used as-is (inline text)
func readTaskArg(val string) (string, error) {
	if val == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return "", fmt.Errorf("reading task from stdin: %w", err)
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	if strings.HasPrefix(val, "@") {
		data, err := os.ReadFile(val[1:])
		if err != nil {
			return "", fmt.Errorf("reading task file %q: %w", val[1:], err)
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	return val, nil
}
