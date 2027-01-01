// `ynh run` — assemble a harness and launch the vendor CLI.

package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/modeltier"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/backend"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/delegatemcp"
	"github.com/eyelock/ynh/internal/delegation"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/inboxmcp"
	"github.com/eyelock/ynh/internal/labels"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/namespace"
	"github.com/eyelock/ynh/internal/parentmcp"
	"github.com/eyelock/ynh/internal/permission"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/runsnap"
	"github.com/eyelock/ynh/internal/sessions"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

func cmdRun(args []string) (runErr error) {
	if err := config.EnsureDirs(); err != nil {
		return fmt.Errorf("ensuring directories: %w", err)
	}

	if err := dropInheritedContext(); err != nil {
		return err
	}
	ra := parseRunArgs(args)
	// A delegate is told where its --context came from: the delegate's own
	// default_context stays a default here, so it never refuses the run.
	defaultContext := ""
	if os.Getenv(delegationHandleEnv) != "" && os.Getenv(delegation.ContextFromEnv) == delegation.FromDelegateDefault {
		defaultContext, ra.Context = ra.Context, ""
	}
	if err := os.Unsetenv(delegation.ContextFromEnv); err != nil {
		return err
	}
	if ra.MemoryFlag && ra.Memory == "" {
		return fmt.Errorf("--memory requires a value (small, medium or large)")
	}
	if err := harness.CheckMemorySize(ra.Memory); err != nil {
		return fmt.Errorf("--memory: %w", err)
	}

	// Every warning the setup raises waits, and prints together, numbered, as
	// the last thing before the vendor starts: the child-start hook below
	// releases them, so the warnings a vendor adapter raises in its own launch
	// call are in the batch too. The release also prints any still held when
	// the run ends early or the launch fails before a child starts.
	releaseWarnings := warn.Hold()
	defer releaseWarnings()

	// Mutual exclusivity: --harness-file + harness name
	if ra.HarnessFile != "" && ra.HarnessName != "" {
		return fmt.Errorf("cannot specify both a harness name and --harness-file")
	}

	// --profile may repeat, one per harness; YNH_PROFILE is the single-value
	// fallback; --focus and --profile exclude each other (harness.ResolveSelection).
	sel, selErr := harness.ResolveSelection(ra.ProfileFlags, ra.FocusFlag)
	if selErr != nil {
		return selErr
	}

	// Mutual exclusivity: --focus + trailing prompt
	if ra.FocusFlag != "" && ra.Prompt != "" {
		return fmt.Errorf("cannot use --focus and a trailing prompt together (focus includes a prompt)")
	}

	// Resolve harness source: id or path > --harness-file > manifest in cwd > error
	var p *harness.Harness
	var harnessDir string // directory containing harness content (for local artifacts)
	var harnessID string  // canonical id when the positional ref is one; "" for a path
	var err error

	switch {
	case ra.HarnessName != "":
		// An installed id or a local harness directory, resolved exactly as
		// `ynh check` resolves its argument (#448).
		p, err = harness.LoadIDOrPath(ra.HarnessName)
		if err != nil {
			return err
		}
		harnessDir = p.Dir
		if namespace.Classify(ra.HarnessName) == namespace.RefID {
			harnessID = ra.HarnessName
		}

	case ra.HarnessFile != "":
		p, err = harness.LoadFile(ra.HarnessFile)
		if err != nil {
			return err
		}
		// A plugin.json inside its manifest directory belongs to the tree
		// above it, which is where the harness's own artifacts live.
		harnessDir = filepath.Dir(ra.HarnessFile)
		if root := plugin.HarnessRoot(ra.HarnessFile); root != "" {
			harnessDir = root
		}

	default:
		// Auto-discover a harness in cwd. The format chain never rewrites
		// cwd; it refuses a manifest ynh no longer reads, with the fix.
		cwd, wdErr := os.Getwd()
		if wdErr != nil {
			return wdErr
		}
		if _, err := migration.FormatChain().Run(cwd); err != nil {
			return err
		}
		if !harness.IsHarnessDir(cwd) {
			return fmt.Errorf("usage: ynh run <harness-id|path> [-v vendor] [--focus name] [--harness-file path] [-- prompt]")
		}
		p, err = harness.LoadDir(cwd)
		if err != nil {
			return err
		}
		harnessDir = cwd
	}

	// The harness as installed, before a focus or profile reshapes it: the
	// trust record covers this form, so the workspace grant must be judged
	// against it.
	loaded := p

	// The trust gate: an installed harness whose commands are not accepted is
	// refused before anything launches, and a folder run says it is not
	// checked (ynh #950).
	// --trust first accepts a folder run's remote includes, if every one is
	// pinned to a full SHA; an installed harness never takes it (ynh #951).
	if ra.Trust {
		if harnessID != "" {
			return fmt.Errorf("--trust is for a run from a folder; an installed harness is accepted with 'ynh trust accept %s', or at install with 'ynh install --trust'", harnessID)
		}
		if err := acceptFolderRunOf(loaded, os.Stderr); err != nil {
			return err
		}
	}
	adm := decideTrust(harnessID, loaded, purposeRun, os.Stderr)
	if err := adm.err(); err != nil {
		return err
	}

	// A resume continues a task, so only a prompt typed on the command line
	// travels with it; a focus prompt starts one. Captured before the focus
	// overwrites ra.Prompt. (--focus and a trailing prompt are exclusive.)
	explicitPrompt := ra.Prompt

	// Resolve focus → profile + prompt
	var focusPrompt, profileName string
	profileName, focusPrompt, err = harness.ResolveFocus(p, sel, ra.FocusFlag)
	if err != nil {
		return err
	}
	if ra.FocusFlag != "" && sel.FocusNS == "" {
		ra.Prompt = focusPrompt
	}

	// A bare launch wakes with the harness's launch_focus. Only this command
	// reads it: delegates and `ynh agent run` never come through here.
	launch, profileName, err := resolveLaunchFocus(p, &ra, profileName)
	if err != nil {
		return err
	}

	// Resolve profile
	if profileName != "" {
		p, err = harness.ResolveProfile(p, profileName)
		if err != nil {
			return err
		}
	}

	vendorArgs := ra.VendorArgs
	action := ra.Action

	// Load config for vendor resolution and remote source checking
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// Determine vendor. The resolved spec may itself be a plain vendor name
	// ("claude") or a backend redirection ("ollama/claude/qwen3") — both
	// travel through the same -v flag / YNH_VENDOR / default_vendor
	// precedence chain, so a local model backend is just another vendor
	// spec, not a separate flag.
	// The run's labels, refused here when they break the rule. They go to
	// every process this run starts as YNH_LABELS, and the launch's own
	// record (docs/telemetry.md) carries them as resource attributes.
	var runLabels labels.Set
	if action == "" {
		var err error
		if runLabels, err = resolveRunLabels(ra.Labels, loaded); err != nil {
			return err
		}
	}

	spec, err := resolveVendor(ra.VendorFlag, p, cfg)
	if err != nil {
		return err
	}
	vs, err := backend.ParseSpec(spec)
	if err != nil {
		return err
	}
	vendorName := vs.Vendor

	adapter, err := vendor.Get(vendorName)
	if err != nil {
		return err
	}
	if err := p.CheckDelegateTransports(vendorName); err != nil {
		return err
	}

	// The launch's own record, for every vendor: ynh.session.started now, and
	// ynh.session.finished however the launch ends. With no destination this
	// writes nothing and only removes an inherited YNR_RESOURCE_ATTRIBUTES. A launch ynh
	// refuses from here on still shows, as refused.
	var launchRec *launchRecord
	if action == "" {
		launchRec = startLaunchRecord(adapter.Name(), loaded, harnessID, ra.FocusFlag, profileName, ra.Resume, runLabels, os.Stderr)
		defer func() { launchRec.end(runErr) }()
	}

	// A vendor that cannot take a first message starts bare, and says so.
	if launch.Bare && !launchFocusPromptSupported(adapter) {
		warn.Print(os.Stderr, warn.Warning{
			Message: fmt.Sprintf("launch_focus %q: %s cannot start a session with a first message, so its prompt is not sent and the session starts bare with the focus's profile only", launch.Name, adapter.Name()),
			Fix:     "run with a vendor that takes a first message, or remove launch_focus from the harness",
		})
		ra.Prompt = ""
	}

	prompt := ra.Prompt

	// The memory size for the session's hooks. With none chosen, a value the
	// caller's environment already holds is left alone.
	memorySize := harness.ResolveMemorySize(ra.Memory, ra.Context, loaded)
	if memorySize != "" && action == "" {
		if err := os.Setenv(harness.MemorySizeEnv, memorySize); err != nil {
			return err
		}
	}

	// A model tier word given as --model (fast, balanced, deep) becomes the
	// vendor's model before anything starts; another value passes unchanged.
	if vendorArgs, err = resolveModelArgs(vendorName, vendorArgs, p, cfg); err != nil {
		return err
	}

	// A restricted OpenCode session reads no project config, from before ynh
	// runs its first OpenCode command (the input limit a context level reads
	// starts a server in this folder).
	if action == "" && adapter.Name() == permission.OpenCode {
		prompted := ra.Prompt != "" || sel.FocusNS != ""
		if err := closeOpenCodeProject(loaded, p.ToolsDeny, adm, ra.AutoApprove, prompted && !ra.Interactive); err != nil {
			return err
		}
	}

	// Where the session compacts: --context, else default_context. Applied
	// before anything starts, so a level the vendor cannot take is refused.
	if action == "" {
		// A resume sends only a typed prompt; -c or -s passed through also
		// continues a session, and a namespaced focus brings its own prompt.
		prompted := ra.Prompt != "" || sel.FocusNS != ""
		interactiveResume := ra.Resume && (explicitPrompt == "" || ra.Interactive) ||
			vendor.ContinuesSession(vendorArgs) && (!prompted || ra.Interactive)
		vendorArgs, err = applyContext(delegation.ContextRequest{
			Vendor: adapter.Name(), Chosen: ra.Context, Default: cmp.Or(defaultContext, loaded.DefaultContext), Args: vendorArgs,
			InteractiveResume: interactiveResume,
		})
		if err != nil {
			return err
		}
	}

	// Redirect the vendor CLI at the backend named in the spec, if any.
	// No-op otherwise — vendor talks to its normal cloud API.
	if vs.Backend != "" {
		conn, err := backend.Lookup(cfg, vs)
		if err != nil {
			return err
		}
		extra, err := backend.Apply(vendorName, vs.Backend, conn, vs.Model)
		if err != nil {
			return err
		}
		vendorArgs = append(extra, vendorArgs...)
	}

	// Resolve Git includes from cache (no network access unless cache miss)
	if len(p.Includes) > 0 {
		fmt.Fprintf(os.Stderr, "Resolving %d include(s)...\n", len(p.Includes))
	}
	resolved, nsFocus, err := resolver.ResolveSelectedFromCache(p, cfg, sel)
	if err != nil {
		return fmt.Errorf("resolving includes: %w", err)
	}
	if nsFocus != nil {
		// A focus of an included harness: its prompt is the run's prompt, and
		// its profile has been applied to that harness during resolution.
		prompt = nsFocus.Prompt
	}

	// Pre-approval follows trust (ynh #952): MCP tools, and Copilot's
	// one-shot approval of every tool, are given only to a harness the gate
	// vouched for. Copilot's one-shot has no narrower grant, so an untrusted
	// harness is refused before anything launches.
	oneShot := prompt != "" && !ra.Interactive
	grant := grantsFor(adm, adapter.Name(), oneShot, p.MCPManualApproval)
	if line := adm.contentLine(oneShot, ra.AutoApprove); line != "" && action == "" {
		fmt.Fprintln(os.Stderr, line)
	}
	// A one-shot run opens at its level with nobody to approve, so it needs
	// more than an interactive one (oneShotRefusal), on every vendor.
	if action == "" && oneShot {
		if err := oneShotRefusal(adm, ra.Trust); err != nil {
			return err
		}
	}
	// Run-dir naming uses the canonical id's fs name ("local/foo" →
	// "local--foo") so same-named installs with distinct canonical ids get
	// distinct run dirs and can't clobber each other's live sessions.
	// A local directory, an inline manifest and a discovered harness have no
	// canonical id and use a hash-based name instead.
	runDirName := namespace.IDToFSName(harnessID)
	if harnessID == "" {
		// Inline/discovered harness: use a hash-based stable dir name
		h := fmt.Sprintf("%x", hashString(harnessDir))
		runDirName = "_inline-" + h[:8]
	}
	// The level this run opens at (D1-D6): a one-shot run is passed the
	// vendor's arguments for it; an interactive one is unchanged, and with
	// --auto-approve only caps its delegates (S4).
	stopFile := "" // set when the opened-mode check is on (see below)
	streamMode, streamLevel := "", ""
	vendorStreamLevel := "" // set when a vendor's refusals are read from its stream
	if action == "" && oneShot {
		wd, wdErr := os.Getwd()
		if wdErr != nil {
			return wdErr
		}
		rp, perr := resolveRunPermission(loaded, adapter.Name(), ra.AutoApprove, wd, os.Getenv(delegationHandleEnv) != "", os.Getenv, os.Geteuid(), adm.contentNarrowed())
		if perr != nil {
			return perr
		}
		for _, l := range rp.Lines {
			fmt.Fprintln(os.Stderr, l)
		}
		if err := rp.applyEnv(); err != nil {
			return err
		}
		vendorArgs = append(append([]string{}, rp.Args...), vendorArgs...)
		// A delegate's record shows the level the session actually opens at,
		// after its own project narrowing (D5). A run from the delegate's shell
		// inherits the record's path and leaves it alone: another harness does
		// not match, and the same one comes after the delegate's own run, which
		// writes first, before its session exists (ynh #1404).
		if path := os.Getenv(delegationRecordEnv); delegationNamesHarness(runDirName) {
			if _, err := delegation.Update(path, func(r *delegation.Record) {
				if r.Opened {
					return
				}
				r.AutoApprove, r.AutoApproveFrom, r.Opened = string(rp.Level), string(rp.From), true
			}); err != nil {
				fmt.Fprintf(os.Stderr, "ynh: could not record the level on the delegation: %v\n", err)
			}
		}
		// Claude Code reports the mode it opened in; a mismatch with the
		// resolved level stops the session (ynw-c5hme). Other vendors report
		// none to check.
		checked, herr := openedModeSettings(adapter.Name(), rp.OpenedMode, vendorArgs)
		if herr != nil {
			return herr
		}
		vendorArgs = checked
		// A session the check stops still ends the vendor with exit 0, so the
		// hook leaves a note here and this run then exits nonzero.
		if adapter.Name() == permission.Claude && rp.OpenedMode != "" {
			id, _ := sessions.NewID()
			stopFile = filepath.Join(os.TempDir(), "ynh-permission-stop-"+id)
			_ = os.Remove(stopFile)
			if err := os.Setenv(permission.StopEnv, stopFile); err != nil {
				return err
			}
			defer func() { _ = os.Remove(stopFile) }()
			// ynh reads the session's stream, so a session whose hooks never
			// ran is refused, and renders the answer itself.
			streamed, serr := withClaudeStream(vendorArgs)
			if serr != nil {
				return serr
			}
			vendorArgs = streamed
			streamMode, streamLevel = rp.OpenedMode, string(rp.Level)
		}
		// Codex, Copilot CLI and OpenCode report a refusal in their JSON
		// stream only; ynh reads it to name the refused action in the result
		// (ynh #1227). At all nothing is refused, so those runs are left as they are.
		if hasVendorStream(adapter.Name()) && rp.Level != permission.All {
			streamed, serr := withVendorStream(adapter.Name(), vendorArgs)
			if serr != nil {
				return serr
			}
			vendorArgs = streamed
			vendorStreamLevel = string(rp.Level)
		}
	} else if action == "" && ra.AutoApprove != "" {
		if err := capInteractive(ra.AutoApprove); err != nil {
			return err
		}
	}

	// Print per-source status
	for _, r := range resolved {
		source := r.Source
		if r.Path != "" {
			source += " → " + r.Path
		}
		if len(r.Content.Paths) > 0 {
			source += " [" + strings.Join(r.Content.Paths, ", ") + "]"
		}
		if r.Cloned {
			fmt.Fprintf(os.Stderr, "  Cloned %s\n", source)
		} else {
			fmt.Fprintf(os.Stderr, "  Cached %s\n", source)
		}
	}

	// Extract ResolvedContent for the assembler
	var content []resolver.ResolvedContent
	for _, r := range resolved {
		content = append(content, r.Content)
	}

	// Also include any local content from the harness directory
	localContent := resolver.ResolvedContent{
		BasePath: harnessDir,
	}
	content = append(content, localContent)

	// Assemble vendor config into a run snapshot behind a stable link, not a
	// temp dir: the config outlives this process for project symlinks and
	// resumed sessions, and snapshots are kept for later runs to reuse.
	//
	// A Codex session works in the folder it was started in, and reads its
	// harness from the sealed snapshot through inline -c overrides
	// (vendor.CodexInlineArgs), writing nothing into the folder: no project
	// symlinks, no composed AGENTS.md, no trusted-project override for the
	// folder. That is how a delegate session works in its parent's folder
	// (ynh #1110) and how a person's own `ynh run` works in the project
	// (ynh #1116).
	codexInFolder := false
	codexMarker := ""
	codexSessionHome := false
	var codexHookState []string
	if adapter.Name() == codexVendor {
		switch {
		case delegationNamesHarness(runDirName):
			codexInFolder = true
		case ra.Action == "":
			codexInFolder = true
			codexMarker = vendor.CodexHarnessMarker(runDirName)
		}
		if codexInFolder {
			// A harness that carries skills runs with a per-session Codex
			// home, since Codex loads skills only from its home and the
			// folder's .codex/skills, and nothing is written into the folder
			// (ynh #1098). Unknown counts as carrying skills.
			skills, skillsErr := delegateSkillNames(p)
			codexSessionHome = skillsErr != nil || len(skills) > 0
		}
	}
	if codexInFolder {
		folder, err := os.Getwd()
		if err != nil {
			return err
		}
		adapter = &vendor.Codex{WorkDir: folder, Marker: codexMarker}
	}
	// A person's own Cursor run starts in the project and never passes --trust
	// (ynh #1116 C, #1149). Interactive, Cursor asks for workspace trust
	// itself. A one-shot run is passed --force, which skips that question, so
	// ynh asks Cursor first, about every --add-dir root too, and refuses a
	// folder it does not trust. The harness reaches it as a plugin in the
	// sealed snapshot, passed with --plugin-dir, so nothing is written into
	// the project (ynh #1295). A baked image's tree is not such a plugin.
	//
	// A delegate session runs the same way, in its parent's folder: it is a
	// one-shot run, so it is refused in a folder Cursor does not trust before
	// cursor-agent gets the task. Its launch is not noted, so a person's
	// --resume never picks up a delegate's chat.
	cursorInProject := false
	if adapter.Name() == cursorVendor && ra.Action == "" {
		folder, err := os.Getwd()
		if err != nil {
			return err
		}
		// oneShot is what put --force on the command line, a resume with a
		// focus prompt included.
		if oneShot {
			if err := checkCursorWorkspaceNames(vendorArgs); err != nil {
				return err
			}
			for _, root := range cursorRoots(folder, vendorArgs) {
				if err := checkCursorTrustFn(root); err != nil {
					return err
				}
			}
		}
		cursorInProject = true
		_, baked := findPreassembledVendorDir(runDirName, p.Name, vendorName)
		cu := &vendor.Cursor{WorkDir: folder, Plugin: !baked}
		if !delegationNamesHarness(runDirName) {
			cu.LaunchLog = filepath.Join(config.CacheDir(), "cursor-launches", runDirName+".json")
		}
		adapter = cu
		if !baked {
			fmt.Fprintln(os.Stderr, vendor.CursorProjectLaunchLine(folder))
		} else {
			fmt.Fprintln(os.Stderr, vendor.CursorImageLaunchLine(folder))
			if memorySize != "" {
				warn.Print(os.Stderr, vendor.CursorMemoryWarning(memorySize))
			}
		}
	}
	// A live session of this harness: warn, refuse or say nothing, as the
	// harness and --on-live decide (docs/presence.md). A delegate's own run is
	// not checked: it is started by a parent for this harness on purpose.
	if ra.Action == "" && !delegationNamesHarness(runDirName) {
		if err := checkOnLive(runDirName, harnessRunRef(harnessID, harnessDir), p.OnLive, ra.OnLive, os.Stderr); err != nil {
			return err
		}
	}
	var runDir string // the snapshot, or a baked image's vendor dir
	// The stable path project symlinks are planted through: for a vendor that
	// needs them, its pin, which resolves to the newest snapshot made for that
	// vendor, so a project shows the newest one, not the first it met. For a
	// baked image it is the image's own dir.
	linkDir := ""
	// Held from the clean of the run dir to the last read or write of it
	// before the vendor takes over (see the launch below); a no-op for a baked
	// image.
	unlockRun := func() {}
	var declaredMCP []string // the MCP servers the harness declares, once composed
	// The composed servers (root's and every include's, nulls applied), kept
	// for their per-server tools filters.
	var composedMCP map[string]plugin.MCPServer
	instructionsApplied := false
	// The workspace folders granted for this launch, decided once. OpenCode
	// reads the grant from rules in its agent files, so on a host assembly
	// it is decided and written before the seal (see below).
	var wsGranted []string
	wsDecided := false
	preassembledDir, preassembled := findPreassembledVendorDir(runDirName, p.Name, vendorName)
	var endpoints *openedEndpoints
	// This run's session id, the key of its presence record. inboxWired is set
	// when an interactive session is given the ynh-inbox server and can take a
	// task delegated to its harness (docs/delegate-sessions.md).
	sessionID, _ := sessions.NewID()
	// YNH_SESSION_ID is this run's own id in every mode and on every vendor,
	// never the id of the run that started it (ynh #1222): the vendor, its
	// hooks and any delegate or nested run launched from its shell see it.
	if sessionID != "" {
		_ = os.Setenv(inboxSessionEnv, sessionID)
	}
	// Never an outer run's: only a session that takes tasks has a delivery
	// command (set below, on OpenCode).
	_ = os.Unsetenv(vendor.OpencodeInboxEnv)
	inboxWired := false
	// Whether this session can take a task, and if not why (shown on the
	// result of a task that went headless instead).
	interactiveSession := !oneShot && !delegationNamesHarness(runDirName)
	inboxWhy := ""
	if interactiveSession {
		inboxWhy = inboxRefusal(adapter.Name(), harnessID != "", p.MCPManualApproval, adapter.Name() != "codex" || grantsFor(adm, adapter.Name(), false, false).Workspace)
	}
	inboxEligible := interactiveSession && inboxWhy == ""
	decideWorkspace := func() error {
		if wsDecided {
			return nil
		}
		wsDecided = true
		g, err := workspaceGrantFor(loaded, adm, adapter.Name(), preassembled, ra.NoWorkspace, os.Stderr)
		wsGranted = g
		return err
	}
	if preassembled {
		// Pre-assembled layout (baked harness image) — use directly.
		// Skip AssembleTo, delegate allow-list check, AND AssembleDelegates —
		// the content, delegates, hooks and manifests were vetted and
		// assembled at image build time.
		runDir = preassembledDir
		linkDir = preassembledDir
		// Not a snapshot: nothing else shares it, and the vendor still needs
		// its launch-time files.
		// MCP is not baked into an image (its servers hold expanded values),
		// so it is composed here, from the container's environment.
		if action != "install" && action != "clean" {
			built, err := assembler.ComposeMCP(assembler.BuildOptions{
				Dir:      runDir,
				Adapter:  adapter,
				Harness:  p,
				Resolved: resolved,
			})
			if err != nil {
				return fmt.Errorf("composing MCP for the baked image: %w", err)
			}
			declaredMCP = built.DeclaredMCP
			composedMCP = built.ComposedMCP
		}
		if prep, ok := adapter.(vendor.LaunchPreparer); ok {
			if err := prep.PrepareLaunch(runDir); err != nil {
				return fmt.Errorf("preparing launch: %w", err)
			}
		}
	} else {
		// Normal host flow — assemble now. Assembly of one run dir is
		// serialised across ynh processes: parallel runs of one harness
		// would otherwise interleave the clean and the writes below.
		unlock, err := assembler.LockRunDir(filepath.Join(config.CacheDir(), "run-locks", runDirName+".lock"))
		if err != nil {
			return fmt.Errorf("assembling config: %w", err)
		}
		unlockRun = unlock
		defer unlockRun()
		// Assemble into a staging folder; the tree is sealed as a
		// content-addressed snapshot below and runDir then names it. A
		// session already running on an earlier snapshot never sees this
		// run's writes (ynh #765).
		stagingDir, err := runsnap.Stage(config.RunDir(), runDirName)
		if err != nil {
			return fmt.Errorf("assembling config: %w", err)
		}
		sealed := false
		defer func() {
			if !sealed {
				_ = os.RemoveAll(stagingDir)
			}
		}()
		runDir = stagingDir
		// The A2A endpoints and ynh's own MCP servers depend on cmd/ynh's
		// helpers and live endpoints, so they are built here and handed to
		// Build as entries.
		hookRoot := p
		if action == "" && inboxEligible {
			exe, exeErr := os.Executable()
			if exeErr != nil {
				return fmt.Errorf("finding the ynh binary: %w", exeErr)
			}
			hookRoot = withInboxHooks(p, exe, runDirName, adapter.Name())
			if adapter.Name() == "opencode" {
				_ = os.Setenv(vendor.OpencodeInboxEnv, inboxHookCommand(exe, runDirName, adapter.Name(), inboxEventDeliver))
			}
		}
		if os.Getenv(delegationRecordEnv) != "" {
			exe, exeErr := os.Executable()
			if exeErr != nil {
				return fmt.Errorf("finding the ynh binary: %w", exeErr)
			}
			hookRoot = withStopHooks(hookRoot, exe, adapter.Name())
		}
		var extraServers []assembler.ExtraServer
		a2aFiles := func(dir string) error { return writeA2ACLISkills(p, adapter, dir) }
		// A parent with A2A delegates gets ynh's own MCP server for them
		// (docs/delegate-sessions.md). It needs the endpoints, which a launch
		// opens, so they open here, before the config that names them is
		// written; the snapshot of such a run is its own, since the token in
		// it is fresh.
		if action != "install" && action != "clean" {
			endpointFolder, _ := os.Getwd()
			opened, epErr := openEndpointsWith(p, harnessID, endpointFolder, nil, os.Stderr)
			if epErr != nil {
				return epErr
			}
			endpoints = opened
			defer opened.close()
			// The companion skill lists each delegate's card address, so the
			// parent's command needs no variable.
			a2aFiles = func(dir string) error {
				if err := writeA2ACLISkills(p, adapter, dir); err != nil {
					return err
				}
				return writeLiveA2ACLICompanion(adapter, dir, opened.eps)
			}
			entry, eErr := delegateMCPEntry(opened.eps, parentIDOf(p, harnessID), endpointFolder, delegateQuestionsFor(p.DelegateQuestions))
			if eErr != nil {
				return eErr
			}
			extraServers = append(extraServers, assembler.ExtraServer{
				Name:      delegateMCPServerName,
				Entry:     entry,
				Collision: fmt.Sprintf("the harness declares an MCP server named %q, which ynh uses for its A2A delegates\n  Fix: rename the server", delegateMCPServerName),
			})
			// A delegate session gets ynh's one tool for asking its parent a
			// question (docs/delegate-sessions.md, "Questions from a delegate").
			pentry, pErr := parentMCPEntry()
			if pErr != nil {
				return pErr
			}
			extraServers = append(extraServers, assembler.ExtraServer{
				Name:      parentmcp.ServerName,
				Entry:     pentry,
				Collision: fmt.Sprintf("the harness declares an MCP server named %q, which ynh uses for a delegate's questions to its parent\n  Fix: rename the server", parentmcp.ServerName),
			})
		}
		// An interactive session of an installed harness gets ynh's inbox
		// server, so a task another session delegates to this harness can be
		// taken here, on the vendors the spike showed honour its launch-time
		// allow rule. A folder or inline run has no installed id to address, so
		// it takes no tasks and records accepts_tasks: false.
		if action == "" && inboxEligible {
			ientry, iErr := inboxMCPEntry(runDirName)
			if iErr != nil {
				return iErr
			}
			extraServers = append(extraServers, assembler.ExtraServer{
				Name:      inboxmcp.ServerName,
				Entry:     ientry,
				Collision: fmt.Sprintf("the harness declares an MCP server named %q, which ynh uses to take a delegated task in an interactive session\n  Fix: rename the server", inboxmcp.ServerName),
			})
			inboxWired = true
		}
		// The per-run instructions go in before the seal, and not for a Codex
		// session that works in its own folder, which takes them inline.
		runtimeInstructions := ra.Instructions
		if codexInFolder {
			runtimeInstructions = ""
		}
		var wsGrant func() ([]string, error)
		if action != "install" && action != "clean" {
			wsGrant = func() ([]string, error) {
				if err := decideWorkspace(); err != nil {
					return nil, err
				}
				return wsGranted, nil
			}
		}
		built, err := assembler.Build(assembler.BuildOptions{
			Dir:                 runDir,
			Adapter:             adapter,
			Harness:             p,
			Resolved:            resolved,
			Content:             content,
			Config:              cfg,
			HookRoot:            hookRoot,
			A2AFiles:            a2aFiles,
			ExtraServers:        extraServers,
			CodexEnvExtra:       inboxEnvNames(inboxWired),
			RuntimeInstructions: runtimeInstructions,
			WorkspaceGrant:      wsGrant,
		})
		if err != nil {
			return err
		}
		declaredMCP = built.DeclaredMCP
		composedMCP = built.ComposedMCP
		vendorArgs = append(vendorArgs, built.InstructionsArgs...)
		instructionsApplied = built.InstructionsApplied

		// Seal the staged tree as a snapshot (or reuse the identical one) and
		// swap <run>/<name> to it. From here the run dir is the snapshot's
		// real path. ynh stays the parent of the vendor process, so the
		// deferred Release holds the shared lock on the snapshot for the
		// child's whole life, and the snapshot is never deleted under it.
		// Project symlinks go through a link of the vendor's own, since a run
		// with another vendor swaps <run>/<name> to a tree without this
		// vendor's files (ynh #1330). Once installed, every later run with
		// this vendor moves it on, so the project still shows the newest.
		var pins []string
		if label := adapter.Name(); adapter.NeedsSymlinks() &&
			(action == "install" || runsnap.Pinned(config.RunDir(), runDirName, label)) {
			pins = []string{label}
		}
		snap, err := runsnap.Seal(config.RunDir(), runDirName, stagingDir, func(hash string) string {
			return filepath.Join(config.CacheDir(), "run-locks", runDirName, hash+".lock")
		}, pins...)
		if err != nil {
			return fmt.Errorf("sealing run snapshot: %w", err)
		}
		sealed = true
		defer snap.Release()
		runDir = snap.Dir
		linkDir = filepath.Join(config.RunDir(), runDirName)
		if len(pins) > 0 {
			linkDir = runsnap.PinPath(config.RunDir(), runDirName, pins[0])
		}

		// Keep the legacy bare-name run path resolving for project symlinks
		// planted before run dirs were keyed by canonical id.
		if harnessID != "" {
			updateLegacyRunAlias(p.Name, runDirName)
		}
	}

	// Inject per-invocation instructions into the vendor's pipeline (a host
	// assembly already did, before sealing).
	if ra.Instructions != "" && !instructionsApplied && !codexInFolder && !cursorInProject {
		extraArgs, err := adapter.ApplyRuntimeInstructions(runDir, ra.Instructions)
		if err != nil {
			return fmt.Errorf("applying runtime instructions: %w", err)
		}
		vendorArgs = append(vendorArgs, extraArgs...)
	}

	// Dispatch based on action.
	switch action {
	case "install":
		if !adapter.NeedsSymlinks() {
			fmt.Printf("%s uses native plugin loading - no symlink installation needed.\n", adapter.Name())
			return nil
		}
		return cmdInstallVendor(adapter, linkDir, p.Name)
	case "clean":
		if !adapter.NeedsSymlinks() {
			fmt.Printf("%s uses native plugin loading - no symlinks to clean.\n", adapter.Name())
			return nil
		}
		return cmdCleanVendor(adapter, p.Name)
	default:
		if codexSessionHome {
			userHome, err := vendor.CodexUserHome()
			if err != nil {
				return err
			}
			home, err := vendor.PrepareCodexSessionHome(filepath.Join(config.HomeDir(), "codex-homes"), runDir, userHome)
			if err != nil {
				return err
			}
			defer home.Remove()
			for _, name := range home.Clashes {
				fmt.Fprintf(os.Stderr, "ynh: the skill %q of %s replaces your own Codex skill of the same name in this session\n", name, p.Name)
			}
			codexHookState = vendor.CodexHomeHookState(userHome, home.Dir)
			// The session home goes to the Codex process only (never os.Setenv:
			// a delegate or a nested run would copy it).
			if cx, ok := adapter.(*vendor.Codex); ok {
				c := *cx
				c.SessionHome, c.UserHome = home.Dir, userHome
				adapter = &c
			} else {
				return fmt.Errorf("internal: Codex session home on a %s adapter", adapter.Name())
			}
		}
		// MCP isolation: the harness's own declaration, or --isolated-mcp,
		// which can only turn it on.
		if p.MCPIsolation || ra.IsolatedMCP {
			vendorArgs = append(vendorArgs, isolationLaunchArgs(adapter, runDir, os.Stderr)...)
		}

		// One-shot runs have no one to approve an MCP tool call: approve the
		// tools of the harness's own servers on the vendors that refuse them,
		// unless the harness opts out (mcp_manual_approval). Only for a
		// trusted harness: a folder run, or one not accepted, gets none, and
		// the run's permission level alone decides. At `all`, the default,
		// the vendor approves every tool, so this matters only below it.
		if a, ok := adapter.(vendor.MCPToolApprover); ok && oneShot && !p.MCPManualApproval {
			if !grant.MCPApprove {
				// Say so only when there is something to approve.
				if len(vendor.CodexMCP(runDir).Servers) > 0 {
					fmt.Fprintf(os.Stderr, "ynh: MCP tools are not pre-approved for %s: a harness is pre-approved only when installed and accepted, and unchanged since (ynh trust accept)\n", p.Name)
				}
			} else {
				vendorArgs = append(a.ApproveMCPTools(runDir, vendorArgs, os.Stderr), vendorArgs...)
			}
		}

		// Claude Code ignores a project allow rule while the workspace is
		// untrusted, so a one-shot session allows the tools of the servers its
		// harness declares (docs/mcp.md, "Claude Code Format"), on the same
		// terms as every vendor (grantsFor): the harness is trusted, the run is
		// one-shot, and it does not set mcp_manual_approval.
		isDelegateSession := delegationNamesHarness(runDirName)
		if adapter.Name() == "claude" && grant.MCPApprove {
			if rule := claudeOwnMCPAllowRule(p.Name, declaredMCP); rule != "" {
				vendorArgs = append([]string{rule}, vendorArgs...)
			}
		}

		// A delegate's one-shot session has no one to approve ask_parent
		// either (docs/delegate-sessions.md, "Questions from a delegate").
		// Codex approves it with the harness's own servers above, Copilot's
		// --allow-all-tools covers it and OpenCode needs no rule; Claude Code
		// needs an allow rule for the server.
		if adapter.Name() == "claude" && isDelegateSession && prompt != "" && !ra.Interactive && !p.MCPManualApproval {
			vendorArgs = append([]string{parentAllowRule(p.Name)}, vendorArgs...)
		}

		// The launch-time allow rule for the ynh-inbox tools, so the session
		// takes a delegated task with no prompt.
		if inboxWired {
			vendorArgs = append(inboxAllowArgs(adapter.Name(), p.Name), vendorArgs...)
			// A delegate's questions and finishes are put in this session's
			// inbox, on the model route only: under client they are dialogs and
			// MCP Tasks.
			var settle func()
			if p.HasA2ADelegates() && delegateQuestionsFor(p.DelegateQuestions) == delegatemcp.QuestionsModel {
				closeNotices, nErr := delegation.OpenNotices(sessionID)
				if nErr != nil {
					fmt.Fprintf(os.Stderr, "ynh: this session is not told when a delegate asks or finishes: %v\n", nErr)
				} else {
					defer closeNotices()
					settle = func() { delegation.SettleOwned(sessionID) }
				}
			}
			// A task or a notice that arrives while the session sits idle at its
			// prompt is told to the person at the terminal (bell, title, OS
			// notification).
			defer startIdleNotice(runDirName, sessionID, settle)()
		}

		// Workspace folders the harness requested and the operator granted,
		// as the vendor's own flags, ahead of the caller's pass-through args.
		if wsErr := decideWorkspace(); wsErr != nil {
			return wsErr
		}
		wsArgs, _, wsErr := vendor.WorkspaceArgs(adapter.Name(), wsGranted)
		if wsErr != nil {
			return wsErr
		}
		vendorArgs = append(wsArgs, vendorArgs...)
		// A granted folder is one more Cursor root under --force: the grant
		// is ynh's, not Cursor's trust of the folder.
		if cursorInProject && oneShot {
			for _, root := range wsGranted {
				if err := checkCursorTrustFn(root); err != nil {
					return err
				}
			}
		}

		// tools.deny: the tools the harness says its session must not have,
		// in each vendor's own form (docs/tool-deny.md). A tool the vendor
		// cannot deny stays available, so each is named on stderr.
		// A per-server tools.deny joins it as mcp__server__tool; a per-server
		// tools.allow is only Copilot's, so elsewhere it is named, not dropped.
		// The servers are the composed ones the run launches, an included
		// harness's among them.
		filtered := composedMCP
		if filtered == nil {
			filtered = p.MCPServers
		}
		// Claude Code names a harness's server tools mcp__plugin_<harness>_<server>__<tool>,
		// so a rule in the plain form would match none of them (seen live).
		var toolName func(server, tool string) string
		if adapter.Name() == "claude" {
			toolName = func(server, tool string) string { return vendor.ClaudePluginMCPTool(p.Name, server, tool) }
		}
		toolDeny := append(slices.Clone(p.ToolsDeny), plugin.MCPToolDenies(filtered, toolName)...)
		if adapter.Name() != "copilot" {
			for _, name := range slices.Sorted(maps.Keys(filtered)) {
				if f := filtered[name].Tools; f != nil && len(f.Allow) > 0 {
					fmt.Fprintf(os.Stderr, "ynh: mcp_servers.%s tools.allow is not enforced on %s: only Copilot CLI has a per-server tool allow list; use tools.deny\n", name, adapter.Name())
				}
			}
		}
		// Under MCP isolation the same servers' tools are mcp__<server>__<tool>.
		if adapter.Name() == "claude" && (p.MCPIsolation || ra.IsolatedMCP) {
			toolDeny = vendor.ClaudeIsolatedDenies(p.Name, slices.Sorted(maps.Keys(filtered)), toolDeny)
		}
		denial, denyErr := vendor.ToolDenyArgs(adapter.Name(), toolDeny)
		if denyErr != nil {
			return denyErr
		}
		if err := setMergedEnv(denial.Env); err != nil {
			return err
		}
		if adapter.Name() == permission.OpenCode {
			granted, err := permission.OpenCodeGrantEdits(os.Environ(), wsGranted)
			if err != nil {
				return err
			}
			if err := setMergedEnv(granted); err != nil {
				return err
			}
			held, err := permission.OpenCodeHoldAgents(os.Environ(), runDir)
			if err != nil {
				return err
			}
			if err := setMergedEnv(held); err != nil {
				return err
			}
		}
		for _, gap := range denial.Unsupported {
			fmt.Fprintf(os.Stderr, "ynh: tools.deny %q is not enforced on %s: %s\n", gap.Tool, adapter.Name(), gap.Why)
		}
		for _, w := range denial.Widened {
			fmt.Fprintf(os.Stderr, "ynh: tools.deny %q is widened on %s: %s is denied\n", w.Tool, adapter.Name(), w.Denied)
		}
		vendorArgs = append(denial.Args, vendorArgs...)

		// Codex hook and project trust, granted only for an accepted harness.
		if codexInFolder {
			// A session in a folder that is not the run directory (a delegate in
			// its parent's folder, or a person's own run in the project): the
			// harness's instructions and
			// hooks go inline, the hooks only for an accepted harness, and the
			// folder is never marked a trusted project (that would load its own
			// .codex/ layer on the strength of this harness's acceptance).
			hooksTrusted := codexHooksTrusted(loaded, adm, adapter.Name(), runDir, os.Stderr)
			vendorArgs = append(vendor.CodexInlineArgsWith(runDir, hooksTrusted, codexInstructionsWithMarker(ra.Instructions, codexMarker), codexHookState), vendorArgs...)
		} else {
			vendorArgs = append(codexHookTrustLaunchArgs(loaded, adm, adapter.Name(), runDir, os.Stderr), vendorArgs...)
		}

		// The A2A endpoints of the delegates whose transport is a2a, open for
		// as long as the session runs (docs/delegate-sessions.md).
		// A host run opened them above, to write the delegates' MCP server
		// into the config; a baked image's run opens them here, and writes no
		// such server.
		if endpoints == nil {
			endpointFolder, _ := os.Getwd()
			closeEndpoints, epErr := openDelegateEndpoints(p, harnessID, endpointFolder, os.Stderr)
			if epErr != nil {
				return epErr
			}
			defer closeEndpoints()
		}

		// Launch
		if launch.Bare {
			fmt.Fprintf(os.Stderr, "Using launch_focus %q (pass --focus or a prompt to run something else)\n", launch.Name)
		}
		// The vendor's own telemetry, through a relay that lives as long as
		// the session (the child ynh supervises).
		stopRelay, relayArgs := startRunRelay(adapter.Name(), ra.Relay, ra.RelayEndpoint, launchRec.relaySessionID(), runLabels, os.Stderr)
		defer stopRelay()
		vendorArgs = append(relayArgs, vendorArgs...)
		vendorArgs = append(delegateQuietArgs(adapter.Name(), vendorArgs, os.Getenv(delegationHandleEnv)), vendorArgs...)

		fmt.Fprintf(os.Stderr, "Launching %s...\n", adapter.CLIName())
		// The launch only reads the run dir: every file a vendor writes at
		// launch went in before the seal (PrepareLaunch), and Copilot projects
		// its instructions into the project, not the run dir. What it still
		// reads (Codex's MCP environment, Claude's session-end environment,
		// Copilot's instructions) is the sealed snapshot, which the snapshot's
		// shared lock protects, so those reads do not need the assembly lock.
		// It is nonetheless held up to the child's start, where the hook below
		// releases it. Every vendor runs as a child of ynh, and the deferred
		// snap.Release holds the shared lock on the snapshot until the child
		// has exited.
		removeHook := vendor.OnChildStart(func() {
			releaseWarnings()
			unlockRun()
			launchRec.markStarted()
		})
		defer removeHook()
		endPresence := startPresence(sessionID, launchRec.relaySessionID(), adapter.Name(), runDirName, prompt != "" && !ra.Interactive, isDelegateSession, inboxWired, inboxWhy, presenceEndpoints(endpoints))
		defer endPresence()
		if streamMode != "" {
			removeStream := vendor.OnChildStdout(claudeStreamFilter(streamMode, streamLevel, os.Stdout))
			defer removeStream()
		}
		if vendorStreamLevel != "" {
			removeStream := vendor.OnChildStdout(vendorStreamFilter(adapter.Name(), vendorStreamLevel, os.Stdout))
			defer removeStream()
		}
		nudgeFolder, _ := os.Getwd()
		nudge, nudgeAsked := p.Nudge()
		nudge = nudgeForVendor(os.Stderr, adapter.Name(), nudge, nudgeAsked, inboxWired)
		defer startNudge(os.Stderr, nudge && interactiveSession, nudgeAsked, inboxWired, inboxWhy, runDirName, sessionID, parentIDOf(p, harnessID), nudgeFolder,
			delegateQuestionsFor(p.DelegateQuestions) == delegatemcp.QuestionsClient)()
		if cu, ok := adapter.(*vendor.Cursor); ok && cu.LaunchLog != "" && !ra.Resume {
			// Note the launch so --resume can tell this run's chat from one the
			// person started in the folder without ynh. A failure to note it
			// costs only a later resume, so it is said, not fatal.
			if err := vendor.NoteCursorLaunch(cu.LaunchLog, cu.WorkDir, time.Now()); err != nil {
				fmt.Fprintf(os.Stderr, "ynh: could not note this Cursor launch (%v); --resume will not find this session\n", err)
			}
		}
		launchErr := launchSessionFn(adapter, runDir, runDirName, ra, prompt, explicitPrompt, vendorArgs, os.Stderr)
		return stoppedByOpenedModeCheck(stopFile, launchErr)
	}
}

// delegationHandleEnv is set by the delegate launcher on the ynh run it
// supervises: its presence means the run's output is a delegate's result.
const delegationHandleEnv = "YNH_DELEGATION_HANDLE"

// delegateQuietArgs returns the vendor arguments that keep a delegate's own
// chrome out of the result its parent receives, which is the tail of the run's
// output. Copilot CLI prints a model-selection banner and a stats block
// around the answer in a -p run; --silent ("Output only the agent response")
// leaves just the answer. It applies only to a delegate's run (handle set), so
// a person running copilot through ynh keeps the stats, and not when the
// vendor arguments already carry the flag.
func delegateQuietArgs(vendorName string, vendorArgs []string, handle string) []string {
	if handle == "" || vendorName != "copilot" {
		return nil
	}
	for _, a := range vendorArgs {
		if a == "-s" || a == "--silent" || strings.HasPrefix(a, "--silent=") {
			return nil
		}
	}
	return []string{"--silent"}
}

// isolationLaunchArgs returns the vendor arguments that isolate the run's MCP
// servers, printing the vendor's warning when it cannot isolate fully.
func isolationLaunchArgs(adapter vendor.Adapter, runDir string, stderr io.Writer) []string {
	if e, ok := adapter.(vendor.MCPEnvIsolator); ok {
		env, warnings := e.IsolateMCPEnv(runDir)
		warn.Print(stderr, warnings...)
		// The vendor inherits ynh's environment when it is launched.
		for _, kv := range env {
			if k, v, ok := strings.Cut(kv, "="); ok {
				_ = os.Setenv(k, v)
			}
		}
		return nil
	}
	args, warnings := adapter.IsolateMCP(runDir)
	warn.Print(stderr, warnings...)
	return args
}

// launchFocus is the outcome of resolveLaunchFocus.
type launchFocus struct {
	// Name is the manifest's launch_focus that applies to this run, or "".
	Name string
	// Bare is true when this is a bare launch: no focus and no prompt, so the
	// launch focus's prompt is sent and the session is interactive.
	Bare bool
}

// resolveLaunchFocus applies the harness's launch_focus to a run that names no
// focus of its own (docs/focus.md, "Launch focus"):
//
//   - an explicit focus (--focus or YNH_FOCUS) is not touched: the launch focus
//     is not involved, and its interactivity does not leak into it;
//   - otherwise the launch focus's profile applies, unless a profile was named
//     explicitly, which wins;
//   - with no prompt either (a bare launch) its prompt becomes the first message
//     and the session is interactive; with a prompt, the prompt stands and
//     interactivity is whatever the caller asked for.
//
// It returns the profile to resolve. ra is changed only for a bare launch.
func resolveLaunchFocus(p *harness.Harness, ra *runArgs, profileName string) (launchFocus, string, error) {
	if ra.FocusFlag != "" || p.LaunchFocus == "" || ra.Action != "" {
		return launchFocus{}, profileName, nil
	}
	f, ok := p.Focuses[p.LaunchFocus]
	if !ok {
		return launchFocus{}, "", fmt.Errorf("launch_focus %q not defined in harness focuses", p.LaunchFocus)
	}
	if profileName == "" {
		profileName = f.Profile
	}
	if ra.Prompt != "" {
		return launchFocus{Name: p.LaunchFocus}, profileName, nil
	}
	if f.Prompt == "" {
		return launchFocus{}, "", fmt.Errorf("launch_focus %q has no prompt", p.LaunchFocus)
	}
	ra.Prompt = f.Prompt
	ra.Interactive = true
	return launchFocus{Name: p.LaunchFocus, Bare: true}, profileName, nil
}

// launchFocusPromptSupported reports whether the vendor can start an
// interactive session with a first message.
func launchFocusPromptSupported(adapter vendor.Adapter) bool {
	ip, ok := adapter.(initialPrompter)
	return ok && ip.SupportsInitialPrompt()
}

// launchSession starts the vendor CLI: a resume when ra.Resume finds a session,
// otherwise a cold launch.
//
// prompt is what a cold launch sends (the trailing prompt or the focus prompt).
// explicitPrompt is only the trailing prompt, and is all a resume sends: a
// focus prompt starts a task, and a caller that re-sends its stored command
// with --resume (TermQ reopening a card) must not repeat it into a continued
// session. Whichever prompt is in play, it is never dropped silently: a vendor
// that cannot resume with one refuses before anything launches.
//
// harnessKey identifies the harness for session binding: with --session-name on
// a vendor that supports it, the session is bound to (harnessKey, directory,
// name) rather than to the newest session in the directory.
// launchSessionFn is launchSession; a variable so tests can stand in for the
// vendor launch and observe the run dir at the moment it would start.
var launchSessionFn = launchSession

func launchSession(adapter vendor.Adapter, runDir, harnessKey string, ra runArgs, prompt, explicitPrompt string, vendorArgs []string, stderr io.Writer) error {
	if binder, ok := adapter.(vendor.SessionBinder); ok && ra.SessionName != "" {
		if flag := conflictingSessionFlag(vendorArgs); flag != "" {
			_, _ = fmt.Fprintf(stderr, "session: %s was passed to %s directly, so --session-name %q does not bind a session\n", flag, adapter.Name(), ra.SessionName)
		} else {
			return launchBound(adapter, binder, runDir, harnessKey, ra, prompt, explicitPrompt, vendorArgs, stderr)
		}
	}
	if ra.Resume {
		if !adapter.SupportsResume() {
			return fmt.Errorf("%s does not support resuming sessions", adapter.Name())
		}
		if cx, ok := adapter.(*vendor.Codex); ok && cx.Marker != "" && ra.ResumeID == "" {
			sessionID, err := resolveProjectCodexSession(cx, harnessKey)
			if err != nil {
				return err
			}
			return launchResume(adapter, runDir, sessionID, explicitPrompt, ra.Interactive, vendorArgs)
		}
		if cu, ok := adapter.(*vendor.Cursor); ok && cu.WorkDir != "" && ra.ResumeID == "" {
			sessionID, err := resolveProjectCursorSession(cu, harnessKey)
			if err != nil {
				return err
			}
			return launchResume(adapter, runDir, sessionID, explicitPrompt, ra.Interactive, vendorArgs)
		}
		if sn, ok := adapter.(vendor.SnapshotSessions); ok && sn.SessionsKeyedBySnapshot() && ra.ResumeID == "" {
			sessionID, err := resolveSnapshotSession(adapter, harnessKey, stderr)
			if err != nil {
				return err
			}
			return launchResume(adapter, runDir, sessionID, explicitPrompt, ra.Interactive, vendorArgs)
		}
		sessionID, resumed := resolveResumeSession(adapter, ra.ResumeID, stderr)
		if resumed {
			return launchResume(adapter, runDir, sessionID, explicitPrompt, ra.Interactive, vendorArgs)
		}
		// Nothing to resume: fall through to a normal cold launch rather
		// than failing. A card relaunching for the first time must still
		// start, and it is a new session, so the focus prompt applies.
	}
	if prompt != "" {
		if ra.Interactive {
			return adapter.LaunchWithInitialPrompt(runDir, prompt, vendorArgs)
		}
		return adapter.LaunchNonInteractive(runDir, prompt, vendorArgs)
	}
	return adapter.LaunchInteractive(runDir, vendorArgs)
}

// launchResume continues sessionID, naming the vendor when it refuses the
// prompt.
func launchResume(adapter vendor.Adapter, runDir, sessionID, prompt string, interactive bool, vendorArgs []string) error {
	err := adapter.LaunchResume(runDir, sessionID, prompt, interactive, vendorArgs)
	if errors.Is(err, vendor.ErrResumePromptNotSupported) {
		mode := ""
		if interactive {
			mode = " interactively"
		}
		return fmt.Errorf("%s cannot resume a session%s with a prompt; drop --resume or the prompt", adapter.Name(), mode)
	}
	return err
}

// newSessionID is a seam so tests can pin the id a cold launch chooses.
var newSessionID = sessions.NewID

// conflictingSessionFlag returns the first session-selecting flag in the
// caller's own vendor args, or "". When one is present ynh adds none of its
// own: two selectors on one command line would contradict each other.
func conflictingSessionFlag(vendorArgs []string) string {
	for _, a := range vendorArgs {
		name, _, _ := strings.Cut(a, "=")
		switch name {
		case "--session-id", "--resume", "-r", "--continue", "-c":
			return name
		}
	}
	return ""
}

// launchBound launches a vendor that can be given a session id, binding the
// session to ra.SessionName (#601). The record is written before the launch
// because the vendor replaces this process.
//
//   - fresh launch: new id, recorded, replacing any earlier record, so a
//     caller that starts over resumes the new session next time;
//   - --resume: the recorded session if the vendor still has it, otherwise a
//     cold start with a new id. Never the newest session in the directory,
//     which may belong to someone else;
//   - --resume=<id>: that session, and the name follows it if the vendor has it.
func launchBound(adapter vendor.Adapter, binder vendor.SessionBinder, runDir, harnessKey string, ra runArgs, prompt, explicitPrompt string, vendorArgs []string, stderr io.Writer) error {
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("session %q: cannot determine working directory: %w", ra.SessionName, err)
	}
	if abs, aerr := filepath.EvalSymlinks(cwd); aerr == nil {
		cwd = abs
	}
	key := sessions.Key(harnessKey, cwd, ra.SessionName)
	bind := func(id string) {
		b := sessions.Binding{SessionID: id, Name: ra.SessionName, Cwd: cwd, Harness: harnessKey}
		if err := sessions.Save(key, b); err != nil {
			_, _ = fmt.Fprintf(stderr, "session: could not record %q (%v); a later --resume will start a new session\n", ra.SessionName, err)
		}
	}

	if ra.Resume {
		if ra.ResumeID != "" {
			if binder.SessionExists(cwd, ra.ResumeID) {
				bind(ra.ResumeID)
			}
			return launchResume(adapter, runDir, ra.ResumeID, explicitPrompt, ra.Interactive, vendorArgs)
		}
		rec, found, err := sessions.Load(key)
		switch {
		case err != nil:
			_, _ = fmt.Fprintf(stderr, "resume: could not read the record for session %q (%v); starting a new session\n", ra.SessionName, err)
		case !found:
			_, _ = fmt.Fprintf(stderr, "resume: no session recorded for %q in %s; starting a new session\n", ra.SessionName, cwd)
		case !binder.SessionExists(cwd, rec.SessionID):
			_, _ = fmt.Fprintf(stderr, "resume: session %s for %q is no longer in the vendor's history; starting a new session\n", rec.SessionID, ra.SessionName)
		default:
			return launchResume(adapter, runDir, rec.SessionID, explicitPrompt, ra.Interactive, vendorArgs)
		}
	}

	id, err := newSessionID()
	if err != nil {
		return err
	}
	bind(id)
	return binder.LaunchWithSessionID(runDir, id, prompt, ra.Interactive, vendorArgs)
}

// resolveSnapshotSession is --resume for Codex and Cursor when they start in
// the snapshot, which key their sessions by the directory they started in, and
// a harness starts in a new snapshot folder whenever it changes. A person's own
// run of either starts in the project and resumes there instead
// (resolveProjectCodexSession, resolveProjectCursorSession). It finds the newest
// session that started in any snapshot of the harness; the caller resumes it in
// the newest snapshot.
//
// There is no fall back: a vendor's own "last session" could be another
// project's, so when no session is found, or the store cannot be read, the run
// stops and says so.
func resolveSnapshotSession(adapter vendor.Adapter, harnessKey string, _ io.Writer) (string, error) {
	root := filepath.Join(config.RunDir(), runsnap.SnapshotsDirName, harnessKey)
	id, err := adapter.ResolveLastSession(root, time.Time{})
	switch {
	case err == nil:
		return id, nil
	case errors.Is(err, vendor.ErrNoResumableSession):
		return "", fmt.Errorf("no %s session to resume for %s: none started in a snapshot of this harness; pass --resume=<session-id> to name one", adapter.Name(), harnessKey)
	default:
		return "", fmt.Errorf("cannot find the %s session to resume for %s (%w); pass --resume=<session-id> to name one", adapter.Name(), harnessKey, err)
	}
}

// resolveResumeSession decides which session `--resume` should continue.
//
// It returns the session id to resume and whether to resume at all. An empty id
// with resume==true means "use the vendor's continue-last form" — which is a
// real, working resume, not a fallback to nothing. Only a vendor that cannot
// look up ids at all (OpenCode) reaches that case: Codex and Cursor are
// resolved by resolveSnapshotSession, which refuses when no snapshot holds a
// session, and never use continue-last.
//
// The three outcomes:
//
//   - explicit id given            → resume that session
//   - vendor cannot look up ids    → resume with an empty id (continue-last;
//     OpenCode only)
//   - store readable, nothing here → do not resume; the caller launches cold
//
// The last case is deliberately not an error. Relaunching a terminal whose
// first session never existed must still start the CLI, and a hard failure
// there would strand the caller. Warn instead.
func resolveResumeSession(adapter vendor.Adapter, explicitID string, stderr io.Writer) (string, bool) {
	if explicitID != "" {
		return explicitID, true
	}

	cwd, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "resume: cannot determine working directory (%v); starting a new session\n", err)
		return "", false
	}

	sessionID, err := adapter.ResolveLastSession(cwd, time.Time{})
	switch {
	case err == nil:
		return sessionID, true
	case errors.Is(err, vendor.ErrSessionLookupUnavailable):
		// The vendor keeps no id we can read, but can still continue its own
		// most recent session.
		return "", true
	case errors.Is(err, vendor.ErrNoResumableSession):
		_, _ = fmt.Fprintf(stderr, "resume: no previous session found for %s; starting a new session\n", cwd)
		return "", false
	default:
		// A malformed or unreadable store is not worth failing a launch over.
		_, _ = fmt.Fprintf(stderr, "resume: could not read session history (%v); starting a new session\n", err)
		return "", false
	}
}

// findPreassembledVendorDir looks for a baked vendor layout (harness image)
// under the id-keyed run dir first, then under the legacy bare-name run dir
// for images assembled by older ynh. Host-assembled run dirs never contain a
// bare vendor-name subdirectory (vendor config dirs are dot-prefixed:
// .claude, .codex, .cursor), so a match is always a baked layout.
func findPreassembledVendorDir(runDirName, bareName, vendorName string) (string, bool) {
	candidates := []string{filepath.Join(config.RunDir(), runDirName, vendorName)}
	if bareName != "" && bareName != runDirName {
		candidates = append(candidates, filepath.Join(config.RunDir(), bareName, vendorName))
	}
	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, true
		}
	}
	return "", false
}

// updateLegacyRunAlias maintains a bare-name symlink run/<name> →
// <id-fsname> beside the id-keyed run dir. Project symlinks planted by
// older ynh point through the bare-name path; the alias keeps them
// resolving after the id-keyed re-key. When several installs claim the
// name the alias is removed instead — a bare-name path can't say which
// install it means, and a dangling project link surfaces loudly where a
// silently re-bound one wouldn't.
// Best-effort: alias failures degrade to the dangling-link path, never
// fail the run.
func updateLegacyRunAlias(bareName, runDirName string) {
	if bareName == "" || bareName == runDirName {
		return
	}
	alias := filepath.Join(config.RunDir(), bareName)
	entries, err := harness.ListAll()
	if err != nil {
		return // can't tell who claims the name — leave the alias alone
	}
	// Count distinct canonical ids, not entries: a stale schema-1 duplicate
	// of the same install (flat tree beside the id-keyed tree) is one
	// logical claimant, not two.
	claimants := map[string]bool{}
	for _, e := range entries {
		if e.Name == bareName {
			claimants[canonicalIDForEntry(e)] = true
		}
	}
	if len(claimants) > 1 {
		// Only remove an alias we own (a symlink); never a real directory.
		if fi, err := os.Lstat(alias); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			_ = os.Remove(alias)
		}
		return
	}
	// Unambiguous: (re)point the alias. A real directory here is a stale
	// pre-re-key assembly — the old flow clobbered it via AssembleTo on
	// every run anyway, so replacing it with the alias loses nothing.
	if err := os.RemoveAll(alias); err != nil {
		// No Fix: the alias is a legacy convenience, and the filesystem error is the cause.
		warn.Print(os.Stderr, warn.Warning{Message: fmt.Sprintf("could not refresh legacy run alias %s: %v", alias, err)})
		return
	}
	if err := os.Symlink(runDirName, alias); err != nil {
		warn.Print(os.Stderr, warn.Warning{Message: fmt.Sprintf("could not create legacy run alias %s: %v", alias, err)})
	}
}

// initialPrompter is an optional capability interface for vendors that support
// starting an interactive session with an initial prompt pre-loaded.
type initialPrompter interface {
	SupportsInitialPrompt() bool
}

// resolveVendor determines the vendor spec string to launch — a plain
// vendor name ("claude") or a backend redirection ("ollama/claude/qwen3");
// see backend.ParseSpec. Both forms flow through the same precedence chain:
// CLI flag (-v) > YNH_VENDOR env > harness default > global config.
func resolveVendor(flag string, p *harness.Harness, cfg *config.Config) (string, error) {
	if flag != "" {
		return flag, nil
	}
	if v := os.Getenv("YNH_VENDOR"); v != "" {
		return v, nil
	}
	if p.DefaultVendor != "" {
		return p.DefaultVendor, nil
	}
	if cfg.DefaultVendor != "" {
		return cfg.DefaultVendor, nil
	}

	return "", fmt.Errorf("no vendor specified (use -v flag, YNH_VENDOR env var, harness default_vendor, or global config)")
}

// parseRunArgs separates ynh's own flags from vendor pass-through args and the prompt.
//
// ynh flags consumed:
//   - -v, --vendor <vendor> : override vendor. Also accepts a backend-redirected
//     spec — "<backend>/<vendor>" or "<backend>/<vendor>/<model>" — to
//     launch that vendor against a local model backend (e.g. Ollama)
//     instead of its normal cloud API. See docs/vendors.md.
//   - --install     : install symlinks for the vendor
//   - --clean       : remove symlinks for the vendor
//
// All other arguments are passed through to the vendor CLI verbatim, in order:
//
//	ynh run david "simple prompt"
//	ynh run david --verbose "simple prompt"
//	ynh run david --model opus --max-turns 1 "fix this bug"
//	ynh run david --model opus -- "fix this bug"
//	ynh run david -v codex -- "deploy it"
//	ynh run david -v cursor --install
//
// ynh does not know which vendor flags take a value, so without -- it reads a
// bare word by where it stands. After the harness name, a bare word that
// directly follows a passed-through flag (one without "=") stays with that
// flag as its value only if a later bare word exists to be the prompt: the
// last bare word is the prompt. Any other bare word is the prompt if there is
// none yet. So "--model opus --max-turns 1 'fix it'" forwards
// "--model opus --max-turns 1" and prompts "fix it", "--verbose 'fix it'
// --model=opus" prompts "fix it", while "--model opus" on its own makes "opus"
// the prompt, and so does "--verbose 'fix it' --model opus": position alone
// cannot tell a boolean flag from one that takes a value.
//
// With --, the prompt is the word after it, so a bare word before -- that
// directly follows a passed-through flag is always that flag's value:
// "--model opus --" forwards "--model opus" with no prompt. Write
// "--model=opus", or put the prompt after --, to be unambiguous.
//
// After --, the first word is the prompt unless it starts with "-", and every
// later word is forwarded to the vendor. A first word that starts with "-" is
// a vendor flag, never the prompt: "'say ok' -- -m gpt-5" prompts "say ok" and
// forwards "-m gpt-5". A bare word before -- that is not the prompt is
// forwarded too: "first -- second" prompts "second" and forwards "first".
// runArgs holds parsed arguments for ynh run.
type runArgs struct {
	HarnessName   string   // positional name, if given
	HarnessFile   string   // --harness-file or YNH_HARNESS_FILE
	VendorFlag    string   // -v or YNH_VENDOR
	ProfileFlags  []string // --profile, repeatable; YNH_PROFILE is read by cmdRun
	FocusFlag     string   // --focus or YNH_FOCUS
	SessionName   string   // --session-name: binds --resume to this name where the vendor allows; not forwarded
	Instructions  string   // --instructions: per-invocation context injected into vendor pipeline
	Prompt        string   // trailing prompt after --
	VendorArgs    []string // passthrough args for vendor CLI
	Action        string   // "install", "clean", or ""
	Interactive   bool     // --interactive: stay in session after initial prompt
	IsolatedMCP   bool     // --isolated-mcp: run with only the harness's MCP servers
	Resume        bool     // --resume: continue a previous session
	ResumeID      string   // --resume=<id>: continue one specific session
	Memory        string   // --memory small|medium|large; not forwarded
	MemoryFlag    bool     // --memory was given, so an empty value is refused
	OnLive        string   // --on-live=refuse|allow: what to do when a session of the harness is live; not forwarded
	NoWorkspace   bool     // --no-workspace: grant none of the harness's workspace folders; not forwarded
	Labels        []string // --label key:value, repeatable; key: removes a label; not forwarded
	AutoApprove   string   // --auto-approve none|edits|all: narrows a one-shot run, caps an interactive one's delegates; not forwarded
	Context       string   // --context small|medium|large: where the session compacts; not forwarded
	Trust         bool     // --trust: accept the folder run's full-SHA-pinned remote includes; not forwarded
	Relay         bool     // --telemetry-relay: collect the vendor's own telemetry into the spool; not forwarded
	RelayEndpoint string   // --telemetry-relay-endpoint: a standing relay's loopback endpoint; not forwarded
}

// ynhValueFlags are ynh's own run flags that take the next argument as their
// value. parseRunArgs handles each one in its switch.
var ynhValueFlags = map[string]bool{
	"-v": true, "--vendor": true, "--profile": true, "--focus": true,
	"--harness-file": true, "--session-name": true, "--instructions": true,
	"--label": true, "--on-live": true, "--telemetry-relay-endpoint": true,
	"--auto-approve": true, "--memory": true,
}

// isContextFlag reports whether args[i] is --context followed by a level.
func isContextFlag(args []string, i int) bool {
	return args[i] == "--context" && i+1 < len(args) && delegation.IsContextLevel(args[i+1])
}

func parseRunArgs(args []string) runArgs {
	var ra runArgs
	flagArgs := args

	// First pass: find -- separator and extract prompt
	separated := false
	var tail []string // everything after --
	for i, arg := range args {
		if arg == "--" {
			separated = true
			flagArgs = args[:i]
			tail = args[i+1:]
			// A first word starting with "-" is a vendor flag, never the
			// prompt. Otherwise it is the prompt, and an earlier bare word
			// is forwarded to the vendor as it always was.
			if len(tail) > 0 && !strings.HasPrefix(tail[0], "-") {
				ra.Prompt = tail[0]
				tail = tail[1:]
			}
			break
		}
	}

	// The last bare word is the prompt, so find it first. A word that one of
	// ynh's own flags takes as its value is not a bare word.
	lastBare := -1
	for j := 0; j < len(flagArgs); j++ {
		if (ynhValueFlags[flagArgs[j]] || isContextFlag(flagArgs, j)) && j+1 < len(flagArgs) {
			j++
			continue
		}
		if !strings.HasPrefix(flagArgs[j], "-") {
			lastBare = j
		}
	}

	// Second pass: process flags
	firstPositional := true
	// afterPassthrough is true while the previous argument was a flag ynh does
	// not know and forwards, written without "=": a bare word now may be its
	// value.
	afterPassthrough := false
	for i := 0; i < len(flagArgs); i++ {
		prevPassthrough := afterPassthrough
		afterPassthrough = false
		switch {
		case (flagArgs[i] == "-v" || flagArgs[i] == "--vendor") && i+1 < len(flagArgs):
			ra.VendorFlag = flagArgs[i+1]
			i++
		case flagArgs[i] == "--profile" && i+1 < len(flagArgs):
			ra.ProfileFlags = append(ra.ProfileFlags, flagArgs[i+1])
			i++
		case flagArgs[i] == "--focus" && i+1 < len(flagArgs):
			ra.FocusFlag = flagArgs[i+1]
			i++
		case flagArgs[i] == "--harness-file" && i+1 < len(flagArgs):
			ra.HarnessFile = flagArgs[i+1]
			i++
		case flagArgs[i] == "--session-name" && i+1 < len(flagArgs):
			ra.SessionName = flagArgs[i+1]
			i++
		case flagArgs[i] == "--instructions" && i+1 < len(flagArgs):
			ra.Instructions = flagArgs[i+1]
			i++
		// Only the "=" form takes an id: `--resume <id>` would be ambiguous with
		// the positional harness name. This also matches how Copilot's own CLI
		// spells it (`copilot --resume=<session-id>`).
		case flagArgs[i] == "--resume":
			ra.Resume = true
		case strings.HasPrefix(flagArgs[i], "--resume="):
			ra.Resume = true
			ra.ResumeID = strings.TrimPrefix(flagArgs[i], "--resume=")
		// Only a context level is ynh's: another value is the vendor's own
		// --context (Copilot has one) and is forwarded.
		case isContextFlag(flagArgs, i):
			ra.Context = flagArgs[i+1]
			i++
		case strings.HasPrefix(flagArgs[i], "--context=") && delegation.IsContextLevel(strings.TrimPrefix(flagArgs[i], "--context=")):
			ra.Context = strings.TrimPrefix(flagArgs[i], "--context=")
		case flagArgs[i] == "--memory":
			ra.MemoryFlag = true
			if i+1 < len(flagArgs) {
				ra.Memory = flagArgs[i+1]
				i++
			}
		case strings.HasPrefix(flagArgs[i], "--memory="):
			ra.MemoryFlag = true
			ra.Memory = strings.TrimPrefix(flagArgs[i], "--memory=")
		case flagArgs[i] == "--on-live" && i+1 < len(flagArgs):
			ra.OnLive = flagArgs[i+1]
			i++
		case strings.HasPrefix(flagArgs[i], "--on-live="):
			ra.OnLive = strings.TrimPrefix(flagArgs[i], "--on-live=")
		case flagArgs[i] == "--no-workspace":
			ra.NoWorkspace = true
		case flagArgs[i] == "--telemetry-relay":
			ra.Relay = true
		case flagArgs[i] == "--trust":
			ra.Trust = true
		case flagArgs[i] == "--auto-approve" && i+1 < len(flagArgs):
			ra.AutoApprove = flagArgs[i+1]
			i++
		case strings.HasPrefix(flagArgs[i], "--auto-approve="):
			ra.AutoApprove = strings.TrimPrefix(flagArgs[i], "--auto-approve=")
		case flagArgs[i] == "--telemetry-relay-endpoint" && i+1 < len(flagArgs):
			ra.RelayEndpoint = flagArgs[i+1]
			i++
		case strings.HasPrefix(flagArgs[i], "--telemetry-relay-endpoint="):
			ra.RelayEndpoint = strings.TrimPrefix(flagArgs[i], "--telemetry-relay-endpoint=")
		case flagArgs[i] == "--label" && i+1 < len(flagArgs):
			ra.Labels = append(ra.Labels, flagArgs[i+1])
			i++
		case strings.HasPrefix(flagArgs[i], "--label="):
			ra.Labels = append(ra.Labels, strings.TrimPrefix(flagArgs[i], "--label="))
		case flagArgs[i] == "--install":
			ra.Action = "install"
		case flagArgs[i] == "--clean":
			ra.Action = "clean"
		case flagArgs[i] == "--interactive":
			ra.Interactive = true
		case flagArgs[i] == "--isolated-mcp":
			ra.IsolatedMCP = true
		case !strings.HasPrefix(flagArgs[i], "-"):
			switch {
			case firstPositional:
				// First positional arg is the harness name
				ra.HarnessName = flagArgs[i]
				firstPositional = false
			case prevPassthrough && (separated || i < lastBare):
				// The value of the vendor flag before it ("--model haiku"),
				// not the prompt: the prompt follows --, or is a later bare
				// word.
				ra.VendorArgs = append(ra.VendorArgs, flagArgs[i])
			case ra.Prompt == "":
				ra.Prompt = flagArgs[i]
			default:
				ra.VendorArgs = append(ra.VendorArgs, flagArgs[i])
			}
		default:
			ra.VendorArgs = append(ra.VendorArgs, flagArgs[i])
			afterPassthrough = !strings.Contains(flagArgs[i], "=")
		}
	}

	// Everything after the prompt (or all of it, when the first word after --
	// is a flag) goes to the vendor in order, after the flags before --.
	ra.VendorArgs = append(ra.VendorArgs, tail...)

	// Env var fallbacks
	if ra.FocusFlag == "" {
		ra.FocusFlag = os.Getenv("YNH_FOCUS")
	}
	if ra.HarnessFile == "" {
		ra.HarnessFile = os.Getenv("YNH_HARNESS_FILE")
	}

	return ra
}

// harnessRunRef returns the reference to print in a hint that tells the user
// to run `ynh run <ref>`: the canonical id when the harness was run by id,
// otherwise the harness directory's absolute path. A bare name is never
// returned, because `ynh run` refuses it (#851). A path with anything a shell
// would act on is single-quoted (an embedded single quote is closed, escaped
// and reopened), so the printed command pastes as it is for any path.
func harnessRunRef(id, dir string) string {
	if id != "" {
		return id
	}
	return shellQuote(dir)
}

// shellQuote returns s as one POSIX shell word: unchanged when it holds only
// characters a shell leaves alone, else single-quoted.
func shellQuote(s string) string {
	const plain = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+=:@%,"
	if s != "" && strings.Trim(s, plain) == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// resolveModelArgs rewrites a --model <tier> or --model=<tier> in the vendor
// passthrough arguments, where the value is a model tier word (fast, balanced
// or deep), to the vendor's model, through the user's config, the harness's
// model_tiers and the adapter's row. Any other value, and every other argument,
// is left as it is. A tier with no cell on the vendor is a usage error, so the
// vendor never starts.
func resolveModelArgs(vendorName string, args []string, p *harness.Harness, cfg *config.Config) ([]string, error) {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--model" && i+1 < len(args) && modeltier.Is(args[i+1]):
			m, err := vendor.ResolveModel(vendorName, args[i+1], p.ModelTiers(), cfg)
			if err != nil {
				return nil, fmt.Errorf("--model: %w", err)
			}
			if out == nil {
				out = append([]string{}, args[:i]...)
			}
			out = append(out, a, m)
			i++
			continue
		case strings.HasPrefix(a, "--model=") && modeltier.Is(strings.TrimPrefix(a, "--model=")):
			m, err := vendor.ResolveModel(vendorName, strings.TrimPrefix(a, "--model="), p.ModelTiers(), cfg)
			if err != nil {
				return nil, fmt.Errorf("--model: %w", err)
			}
			if out == nil {
				out = append([]string{}, args[:i]...)
			}
			out = append(out, "--model="+m)
			continue
		}
		if out != nil {
			out = append(out, a)
		}
	}
	if out == nil {
		return args, nil
	}
	return out, nil
}
