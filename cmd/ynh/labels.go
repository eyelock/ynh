package main

import (
	"fmt"
	"os"

	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/labels"
	"github.com/eyelock/ynh/internal/telemetry"
)

// resolveRunLabels is the run's labels: config.json, then the root harness's
// manifest, then YNH_LABELS, then --label, later winning per key. In a launch
// with a parent (an inherited ynh.session.id, or a delegate's record) the manifest and YNH_LABELS
// swap places (docs/spec/telemetry.md, section 4). The set is
// validated here, so a run whose labels break ynr's rule 10 is refused
// before it starts (docs/telemetry.md, "Run labels").
//
// root is the harness being run, as installed; the labels of harnesses it
// includes are never read. A nil root contributes none.
//
// The merged set is then exported as YNH_LABELS to this process's
// environment, so every process ynh starts inherits it: the vendor CLI, and
// the `ynh check` children. An empty set removes the variable, so a child
// never sees a label the run dropped.
func resolveRunLabels(flags []string, root *harness.Harness) (labels.Set, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	src := labels.Sources{
		Config: cfg.Labels,
		Env:    os.Getenv(labels.Env),
		Flags:  flags,
		// The record marks a delegate whose parent's vendor dropped OTEL_*
		// on the way, as Claude Code does.
		HasParent: telemetry.HasParentSession() || os.Getenv(delegationRecordEnv) != "",
	}
	if root != nil {
		src.Manifest = root.Labels
	}
	set, err := labels.Resolve(src, labels.Home())
	if err != nil {
		return nil, err
	}
	if len(set) == 0 {
		_ = os.Unsetenv(labels.Env)
	} else {
		_ = os.Setenv(labels.Env, labels.Encode(set))
	}
	return set, nil
}
