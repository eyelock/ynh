package agent

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"

	"github.com/eyelock/ynh/internal/gate"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/warn"
)

// RunResult is the machine-readable outcome of one agent run.
//
// `--emit-jsonl` is an event *stream*, not a result. A pipeline that wants to
// know what happened had to request the stream, tail it, find the last
// session_end and reconstruct the rest by inference across events — which is
// exactly the bespoke tooling a factory is not allowed to grow. Every other ynh
// command answers `--format json` with one object; this makes `agent run` the
// same.
//
// Everything here already existed inside the loop. Nothing new is measured —
// it is collected and stated once, at the end, in one place.
type RunResult struct {
	Capabilities string `json:"capabilities"`
	YnhVersion   string `json:"ynh_version"`

	// ExitCode mirrors the process exit code, so a consumer reading the JSON
	// and a consumer branching on $? never disagree.
	ExitCode int    `json:"exit_code"`
	Reason   string `json:"reason,omitempty"`
	// ErrorCode is the structured code of a refusal: "untrusted" when the
	// trust gate refused the harness. Absent for every other end.
	ErrorCode string `json:"error_code,omitempty"`
	Converged bool   `json:"converged"`

	SessionID  string `json:"session_id,omitempty"`
	SessionDir string `json:"session_dir,omitempty"`
	Worktree   string `json:"worktree,omitempty"`
	Backend    string `json:"backend,omitempty"`
	// Model is the model the worker reported running, as the backend states
	// it (an alias resolved to its id). Absent when the backend reported
	// none, which is never filled in from ModelRequested. After a resume it
	// is the latest process's.
	Model string `json:"model,omitempty"`
	// ModelRequested is the model this process asked for, from --model or
	// the harness's default_model. Absent when neither named one and the
	// backend chose. A resume does not restore --model.
	ModelRequested string `json:"model_requested,omitempty"`
	// AutoApprove is the --auto-approve level the worker ran with. Absent
	// means none.
	AutoApprove string `json:"auto_approve,omitempty"`
	// Sandbox is the sandbox the worker ran under, "srt"; absent means none.
	Sandbox string `json:"sandbox,omitempty"`
	// SandboxDenyRead is the paths the worker was denied reading under
	// --sandbox srt (ynh's credential defaults, adjusted by the srt_deny_read
	// and srt_allow_read config keys). Absent without --sandbox srt.
	SandboxDenyRead []string `json:"sandbox_deny_read,omitempty"`
	// Effort is the reasoning effort the worker reported it ran with. Absent
	// means the backend did not report one, not that none was in force; it is
	// never inferred from the model name.
	Effort string `json:"effort,omitempty"`
	// EffortRequested is the effort this process asked the worker for, from
	// --effort, the harness's default_effort or its agent.effort. Absent when
	// none was asked for. Effort stays what the backend reported, so a request the backend
	// changed shows as the two disagreeing. A resume does not restore --effort.
	EffortRequested string `json:"effort_requested,omitempty"`

	// Context is the context level asked for, ContextFrom where it came from
	// (flag, checkpoint or delegate_default, the harness's default_context)
	// and ContextApplied whether the worker was given it. All absent when no
	// level was asked for.
	Context        string `json:"context,omitempty"`
	ContextFrom    string `json:"context_from,omitempty"`
	ContextApplied *bool  `json:"context_applied,omitempty"`

	Harness *RunHarness `json:"harness,omitempty"`

	Budgets       BudgetLimits `json:"budgets"`
	BudgetSources BudgetSource `json:"budget_sources"`
	Consumed      RunConsumed  `json:"consumed"`
	// BoundBy names the cap that ended the run — turns, tokens or wall_clock —
	// and is empty when no cap bound it. A cap nobody chose that fires is noise
	// in a batch of a hundred runs; a cap that was chosen and fires is a
	// finding. BudgetSources is what tells those apart.
	BoundBy string `json:"bound_by,omitempty"`

	// Convergence carries the convergence-verifier's last word, when one was
	// declared. Absent means none was declared, which is different from one
	// that ran and disagreed.
	Convergence *RunConvergence `json:"convergence,omitempty"`
	// Sensors is the final gate result — the evidence behind Converged.
	Sensors []gate.Result `json:"sensors,omitempty"`

	// ChangedFiles is what the run actually did to the tree, relative to the
	// commit it started from. A converged run that changed nothing, and a run
	// that rewrote forty files nobody asked about, are both findings.
	ChangedFiles []string `json:"changed_files"`
	BaseCommit   string   `json:"base_commit,omitempty"`
	// ImageDigest pins the run to a toolchain. Absent means it was not
	// recorded, not that the run was uncontainerised — see imageDigest.
	ImageDigest string `json:"image_digest,omitempty"`

	// Warnings is every warning the run printed on stderr, in order, as
	// {message, fix}; fix is "" when no command or edit clears it. Always
	// present under --format json, [] when there were none. It is a different
	// thing from ynh doctor's integer "warnings" count.
	Warnings []warn.Warning `json:"warnings"`

	// budget and planIterations are read by finalise. They are held rather
	// than copied at each of the loop's twenty-odd exit points, because one of
	// those forgetting to copy them would produce a result that looked
	// complete and under-reported what the run actually spent.
	budget         *Budget
	planIterations *int
}

// untrustedCode is the error_code of a trust-gate refusal.
const untrustedCode = "untrusted"

// finalise fills the fields that are only knowable once the run has ended.
//
// It runs deferred, so it covers every exit path including the ones that
// return an error. A pipeline needs to know what a run consumed and what it
// touched precisely when it did *not* converge.
func (r *RunResult) finalise(err error) {
	if err == nil {
		r.ExitCode = ExitConverged
		r.Converged = true
	} else {
		r.Converged = false
		var exitErr *ExitError
		if errors.As(err, &exitErr) {
			r.ExitCode = exitErr.Code
			r.Reason = exitErr.Message
			r.ErrorCode = exitErr.ErrorCode
		} else {
			// A plain error is a refusal: the loop stopped before a worker
			// started, or ynh could not write its own records. Every worker
			// failure is an ExitError. Reporting 0 here would say "converged"
			// about a run that did not, and reporting 20 said "worker error"
			// about a worker that never ran (#509).
			r.ExitCode = ExitRefused
			r.Reason = err.Error()
		}
	}

	if r.budget != nil {
		r.Consumed.Turns = r.budget.Turns()
		r.Consumed.Tokens = r.budget.Tokens()
		r.Consumed.WallMS = r.budget.WallConsumed().Milliseconds()
		r.budget.fillConsumed(&r.Consumed)
	}
	if r.planIterations != nil {
		r.Consumed.PlanIter = *r.planIterations
	}

	r.ChangedFiles = changedFiles(r.Worktree, r.BaseCommit)
}

// noteEffort records the effort a turn reports. A turn that reports none
// leaves the last one seen in place.
func (r *RunResult) noteEffort(t Turn) {
	if t.Effort != "" {
		r.Effort = t.Effort
	}
}

// RunHarness identifies the harness the run was verified against.
type RunHarness struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	// SHA is the resolved commit of the harness source. Empty until C4 lands;
	// without it a run cannot be pinned to one toolchain.
	SHA string `json:"sha,omitempty"`
}

// RunConsumed is what the run actually spent.
//
// Tokens is input plus output, excluding cache reads and writes, as it always
// has been.
// The split and cost beside it are pointers because each is absent when the
// backend did not report it: a zero cost would read as "free", and a zero
// count as a measurement nobody took.
type RunConsumed struct {
	Turns               int      `json:"turns"`
	Tokens              int64    `json:"tokens"`
	InputTokens         *int64   `json:"input_tokens,omitempty"`
	OutputTokens        *int64   `json:"output_tokens,omitempty"`
	CacheReadTokens     *int64   `json:"cache_read_tokens,omitempty"`
	CacheCreationTokens *int64   `json:"cache_creation_tokens,omitempty"`
	CostUSD             *float64 `json:"cost_usd,omitempty"`
	WallMS              int64    `json:"wall_ms"`
	PlanIter            int      `json:"plan_iterations,omitempty"`
}

// RunConvergence is the convergence verifiers' verdict.
//
// Sensor, Passed and Summary speak for the first verifier, by name, that did
// not pass, or for the first verifier when all passed. Verifiers lists every
// one.
type RunConvergence struct {
	Sensor    string           `json:"sensor"`
	Passed    bool             `json:"passed"`
	Summary   string           `json:"summary,omitempty"`
	Verifiers []VerifierResult `json:"verifiers,omitempty"`
}

// VerifierResult is one convergence verifier's part in the verdict.
type VerifierResult struct {
	Sensor string `json:"sensor"`
	Kind   string `json:"kind,omitempty"`
	// Status is the sensor's `ynh check` status; "skipped" when it did not run.
	Status  string `json:"status"`
	Passed  bool   `json:"passed"`
	Summary string `json:"summary,omitempty"`
}

// changedFiles lists paths the run modified relative to base, including
// untracked files.
//
// Tracked changes alone would miss a run whose entire output is new files,
// which is most of them. Best effort: a worktree that is not a git repository
// reports nothing rather than failing the run.
func changedFiles(dir, base string) []string {
	if dir == "" {
		return []string{}
	}
	seen := map[string]bool{}

	if base != "" {
		if out, err := exec.Command("git", "-C", dir, "diff", "--name-only", base).Output(); err == nil {
			for _, l := range strings.Split(string(out), "\n") {
				if l = strings.TrimSpace(l); l != "" {
					seen[l] = true
				}
			}
		}
	}
	// --porcelain covers staged, unstaged and untracked in one pass, which is
	// what "what did this run do" actually means.
	if out, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--untracked-files=all").Output(); err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			if len(l) < 4 {
				continue
			}
			path := strings.TrimSpace(l[3:])
			// Renames read as "old -> new"; the new path is what exists now.
			if i := strings.Index(path, " -> "); i >= 0 {
				path = path[i+4:]
			}
			if path = strings.Trim(path, `"`); path != "" {
				seen[path] = true
			}
		}
	}

	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// imageDigestEnv names the variable a launcher uses to tell a run which image
// it is executing inside.
const imageDigestEnv = "YNH_IMAGE_DIGEST"

// imageDigest reports the digest of the container image this run executes in,
// or "" when it was not recorded.
//
// A run cannot observe this for itself. A digest is computed *after* a build,
// so it cannot be stamped into the image it identifies, and a process inside a
// container has no portable way to learn its own image — /proc/self/cgroup
// carries a container ID, not a digest, and is unreliable across cgroup v2,
// Docker Desktop and podman. The runtime knows; the process does not.
//
// So it is passed in, and absent means "not recorded" rather than "not
// containerised". Guessing would be worse than silence: a wrong digest in a
// graded corpus is indistinguishable from a right one until someone tries to
// reproduce the run and cannot.
func imageDigest() string {
	return strings.TrimSpace(os.Getenv(imageDigestEnv))
}

// harnessProvenance builds the harness identity for a run result.
//
// Split out from the loop so the mapping is testable without standing up an
// installed harness: no loop test loads one, so inline this branch would ship
// unexercised, and an untested provenance field is worse than none — it looks
// like evidence.
//
// Version is an author-declared string that can be reused across different
// content. The SHA is what actually pins a run to one set of sensors, so it is
// carried whenever the install recorded one.
func harnessProvenance(name string, h *harness.Harness) *RunHarness {
	if name == "" {
		return nil
	}
	rh := &RunHarness{Name: name}
	if h != nil {
		rh.Version = h.Version
		if h.InstalledFrom != nil {
			rh.SHA = h.InstalledFrom.SHA
		}
	}
	return rh
}

// autoApproveRefusal is the refusal of --auto-approve for a harness that did
// not pass the trust gate as trusted (ynh #952, decision 5c).
func autoApproveRefusal(h *harness.Harness, id, level string) string {
	if id == "" {
		name := "this harness"
		if h != nil {
			name = h.Name
		}
		return fmt.Sprintf("refusing --auto-approve %s: %s runs from a folder, which is not trust-checked, so nothing it executes is vouched for.\n"+
			"Install it and accept what it executes (ynh install <folder>, ynh trust accept local/<name>), or run without --auto-approve.", level, name)
	}
	return fmt.Sprintf("refusing --auto-approve %s: you have not accepted what %s executes.\nAccept it: ynh trust accept %s, or run without --auto-approve.", level, id, id)
}
