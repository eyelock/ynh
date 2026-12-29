package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/config"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/migration"
	"github.com/eyelock/ynh/internal/plugin"
	"github.com/eyelock/ynh/internal/resolver"
	"github.com/eyelock/ynh/internal/vendor"
	"github.com/eyelock/ynh/internal/warn"
)

// imageTemplateData holds the data passed to the harness Dockerfile template.
type imageTemplateData struct {
	Base          string // e.g. ghcr.io/eyelock/ynh:latest
	Name          string // harness name
	DefaultVendor string // e.g. "claude"
	YnhVersion    string // version of ynh that assembled the image
	// HarnessVersion and HarnessSHA make the image self-describing. Version is
	// an author-declared string that can be reused across different content;
	// the SHA is what pins the image to one set of sensors and guards. An
	// orchestrator reads both with `docker inspect`, without running anything.
	HarnessVersion string
	HarnessSHA     string
	// TrustDigest is the trust digest of the harness the image carries, for
	// every image: the digest of a harness that executes nothing is still a
	// digest, so an expectation can always be set (ynh #1025, D2). An
	// orchestrator reads it with `docker inspect`, as it does the SHA.
	TrustDigest string
	// ContentDigest is one digest over the per-source content digests the
	// baked record carries (ynh #1026, D6), "" when none is baked.
	ContentDigest string
	// TrustVia and Source are the baked acceptance's way and where the
	// harness came from, "" when there is none. Informational: the gate never
	// reads the labels.
	TrustVia string
	Source   string
	// Entrypoint is "run" (interactive vendor session) or "agent" (the
	// autonomous loop). A factory image that can only start an interactive
	// session cannot do batch work.
	Entrypoint string
}

// imageDockerfileTmpl is the Dockerfile template for harness images.
// It layers pre-assembled vendor layouts on top of the base ynh image.
//
// All baked paths use the canonical-id layout: the harness source lands at
// the schema-2 install path (harnesses/local--<name>) and vendor layouts at
// the id-keyed run dirs (run/local--<name>/<vendor>), so the entrypoint's
// "ynh run local/<name>" resolves them directly. The entrypoint must be a
// canonical id — LoadQualified hard-rejects bare names.
//
// The copies use --chown by user name and no --link: BuildKit cannot resolve a user name for a
// --link copy on some Docker versions ("invalid user index: -1" on 27.4), and a numeric id would be
// wrong for custom bases, whose uid is configurable.
var imageDockerfileTmpl = template.Must(template.New("Dockerfile").Parse(`FROM {{.Base}}

# Pre-assembled vendor layouts (all five, ready to use)
COPY --chown=ynh:ynh vendors/claude/ /home/ynh/.ynh/run/local--{{.Name}}/claude/
COPY --chown=ynh:ynh vendors/codex/ /home/ynh/.ynh/run/local--{{.Name}}/codex/
COPY --chown=ynh:ynh vendors/cursor/ /home/ynh/.ynh/run/local--{{.Name}}/cursor/
COPY --chown=ynh:ynh vendors/copilot/ /home/ynh/.ynh/run/local--{{.Name}}/copilot/
COPY --chown=ynh:ynh vendors/opencode/ /home/ynh/.ynh/run/local--{{.Name}}/opencode/

# Harness source (metadata for ynh run)
COPY --chown=ynh:ynh harness/ /home/ynh/.ynh/harnesses/local--{{.Name}}/

# Schema version of the layout above, so ynh does not try to migrate it, the
# include cache (cache/), so included sensors are read from the build, and the
# accepted trust record (trust.json), which the run's trust gate checks
COPY --chown=ynh:ynh home/ /home/ynh/.ynh/

# Default vendor (override: docker run -e YNH_VENDOR=codex)
ENV YNH_VENDOR={{.DefaultVendor}}

{{if eq .Entrypoint "agent"}}# Autonomous loop. Pass the task as CMD:
#   docker run <image> --task "fix the failing test"
ENTRYPOINT ["tini", "-s", "--", "ynh", "agent", "run", "--harness", "local/{{.Name}}"]
{{else}}# Interactive vendor session. Pass the prompt as CMD.
ENTRYPOINT ["tini", "-s", "--", "ynh", "run", "local/{{.Name}}"]
{{end}}CMD []

LABEL dev.ynh.harness="{{.Name}}" \
      dev.ynh.harness.default-vendor="{{.DefaultVendor}}" \
      dev.ynh.harness.version="{{.HarnessVersion}}" \
      dev.ynh.harness.sha="{{.HarnessSHA}}" \
      dev.ynh.harness.trust-digest="{{.TrustDigest}}" \
      dev.ynh.harness.content-digest="{{.ContentDigest}}" \
      dev.ynh.harness.trust-via="{{.TrustVia}}" \
      dev.ynh.harness.source="{{.Source}}" \
      dev.ynh.entrypoint="{{.Entrypoint}}" \
      dev.ynh.assembled-by="{{.YnhVersion}}"
`))

// imageHome is ynh's home inside the image, where the Dockerfile template puts
// everything it bakes.
const imageHome = "/home/ynh/.ynh"

// imageHarnessDir is where the Dockerfile puts the harness source inside the
// image. It is the directory a relative include resolves against at runtime.
func imageHarnessDir(name string) string {
	return path.Join(imageHome, "harnesses", "local--"+name)
}

// profileOnlyIncludes returns the includes that profiles add to the harness's
// own, so a run with --profile finds them baked too. Profile includes only ever
// add to the base ones, so the base ones are dropped from each resolved profile.
func profileOnlyIncludes(p *harness.Harness) ([]harness.Include, error) {
	names := make([]string, 0, len(p.Profiles))
	for n := range p.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []harness.Include
	for _, n := range names {
		rp, err := harness.ResolveProfile(p, n)
		if err != nil {
			return nil, err
		}
		out = append(out, rp.Includes[len(p.Includes):]...)
	}
	return out, nil
}

// bakeIncludeCache copies into homeDir/cache the cached clone of every git
// source a run of p resolves: its includes, and each native delegate with that
// delegate's includes, under the names the image's own lookup will compute.
//
// A name is not the build-time one. The cache key is the source URL, and a
// relative source ("." or "../..") is joined to the directory of the harness
// that names it. In the image that directory is runtimeHarnessDir, so the key
// is computed from there. A remote URL is the same in both places. A relative
// source that resolves to a folder of the harness's git repository ("./sub", or
// "." from a harness in a subfolder) refuses the build when the image holds the
// harness as a plain folder, without that repository. A folder of an installed
// copy (resolver.InstalledFolder) has no clone: it is baked with the harness.
//
// Every git include is baked, including one with "sensors": false. Its
// artifacts are already assembled, but a run still resolves every include
// through the cache and a miss there is a network fetch. Local includes need
// nothing: they are read from the harness directory, which is baked.
//
// A native delegate is written into the vendor layouts at build time, but the
// image's trust gate reads it from the cache, so its clone is baked too. An
// a2a delegate's install is baked by bakeImageDelegates.
//
// The clone is copied with its .git, which assembler.CopyDir skips: the cache
// lookup requires it, and a shallow clone keeps it small.
func bakeIncludeCache(p *harness.Harness, includes []harness.Include, homeDir, runtimeHarnessDir string) error {
	b := &includeBaker{homeDir: homeDir, baked: map[string]string{}, seen: map[string]bool{}}
	if err := b.bake(p.Dir, runtimeHarnessDir, includes); err != nil {
		return err
	}
	return b.bakeNativeDelegates(p, runtimeHarnessDir)
}

// includeBaker walks the includes of a harness and, through every included
// harness that follows its own includes, theirs: a run resolves them
// transitively, so an image that baked only the first level would fetch the
// rest at run time.
type includeBaker struct {
	homeDir string
	baked   map[string]string // cache entry name -> source clone
	seen    map[string]bool   // harness dirs already walked, which also stops a cycle
}

// place bakes the clone of gs, named by the harness at buildDir (runtimeDir is
// where that harness lives in the image), and returns the source's directory
// here and in the image.
func (b *includeBaker) place(gs harness.GitSource, buildDir, runtimeDir string) (string, string, error) {
	// A folder of an installed copy is baked with the harness that holds it.
	if dir, ok := resolver.InstalledFolder(gs, buildDir); ok {
		rel, err := filepath.Rel(buildDir, filepath.Join(dir, gs.Path))
		if err != nil {
			return "", "", err
		}
		return filepath.Join(buildDir, rel), path.Join(runtimeDir, filepath.ToSlash(rel)), nil
	}
	url, sub := resolver.GitSourceRoot(gs, buildDir)
	runtimeURL, runtimeSub := resolver.GitSourceRootIn(gs, runtimeDir, bakedCloneRoot(runtimeDir))
	if sub != runtimeSub {
		return "", "", fmt.Errorf("source %q of the harness at %s is a relative path into that harness's git repository, and the image holds the harness's folder without the repository, so a run could not find it: name the repository by its URL", gs.Git, buildDir)
	}
	src, ok := resolver.LookupCache(url, gs.Ref)
	if !ok {
		return "", "", fmt.Errorf("source %s is not in the cache after resolving", gs.Git)
	}
	name := resolver.CacheEntryName(runtimeURL, gs.Ref)
	if prev, dup := b.baked[name]; dup {
		if prev != src.Path {
			return "", "", fmt.Errorf("sources %s and %s would share one cache entry in the image", prev, src.Path)
		}
	} else {
		b.baked[name] = src.Path
		if err := copyTreeWithGit(src.Path, filepath.Join(b.homeDir, "cache", name)); err != nil {
			return "", "", fmt.Errorf("baking %s: %w", gs.Git, err)
		}
	}
	return filepath.Join(src.Path, sub), path.Join(imageHome, "cache", name, filepath.ToSlash(sub)), nil
}

// bakedCloneRoot is the root of the baked clone that dir, a directory in the
// image, lies in: "" for one outside the cache, which is in no git tree.
func bakedCloneRoot(dir string) string {
	cache := path.Join(imageHome, "cache") + "/"
	rest, ok := strings.CutPrefix(dir, cache)
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return cache + name
}

// bake copies the clones of includes, which belong to the harness at buildDir
// (runtimeDir is where that harness lives in the image), then descends into the
// included harnesses. An include that picks artifacts does not follow its own
// includes, so the walk does not either.
func (b *includeBaker) bake(buildDir, runtimeDir string, includes []harness.Include) error {
	for _, inc := range includes {
		var innerBuild, innerRuntime string
		switch {
		case inc.IsLocal():
			dir := inc.Local
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(buildDir, dir)
			}
			innerBuild = filepath.Join(dir, inc.Path)
			rel, err := filepath.Rel(buildDir, innerBuild)
			if err != nil || strings.HasPrefix(rel, "..") {
				// Outside the harness, so outside the baked copy: nothing to
				// walk into, and nothing the image could read.
				continue
			}
			innerRuntime = path.Join(runtimeDir, filepath.ToSlash(rel))
		case inc.Git != "":
			var err error
			innerBuild, innerRuntime, err = b.place(inc.GitSource, buildDir, runtimeDir)
			if err != nil {
				return fmt.Errorf("include: %w", err)
			}
		default:
			continue
		}
		if len(inc.Pick) > 0 || !harness.IsHarnessDir(innerBuild) || b.seen[innerBuild] {
			continue
		}
		b.seen[innerBuild] = true
		inner, err := harness.LoadDir(innerBuild)
		if err != nil {
			return fmt.Errorf("loading included harness %s: %w", innerBuild, err)
		}
		if err := b.bake(innerBuild, innerRuntime, inner.Includes); err != nil {
			return err
		}
	}
	return nil
}

// bakeNativeDelegates bakes the clone of every native delegate p reaches, and
// of what each includes. It walks them as the trust gate does, from the cache.
func (b *includeBaker) bakeNativeDelegates(p *harness.Harness, runtimeDir string) error {
	runtime := map[string]string{p.Dir: runtimeDir}
	flat, _, err := resolver.FlattenDelegatesBy(p.DelegatesTo, p.Dir, p.Name, p.Transport, true, func(gs harness.GitSource, dir string) (string, error) {
		base, inImage, err := b.place(gs, dir, runtime[dir])
		if err != nil {
			return "", err
		}
		runtime[base] = inImage
		return base, nil
	})
	if err != nil {
		return err
	}
	for _, fd := range flat {
		if err := b.bake(fd.BasePath, runtime[fd.BasePath], fd.Harness.Includes); err != nil {
			return fmt.Errorf("delegate %s: %w", fd.Harness.Name, err)
		}
	}
	return nil
}

// copyTreeWithGit copies src to dst, .git included. Files stay writable so the
// build context can be removed.
func copyTreeWithGit(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case info.IsDir():
			return os.MkdirAll(target, 0o755)
		case info.Mode()&os.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case info.Mode().IsRegular():
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, info.Mode().Perm()|0o200)
		}
		return nil
	})
}

// imageArgs holds parsed flags for the image command.
type imageArgs struct {
	name       string
	tag        string
	base       string
	dryRun     bool
	from       string
	path       string
	ref        string // --ref: the commit, tag or branch of a remote --from source
	entrypoint string
	// trust is --trust: with --from, accept what the source executes and bake
	// the acceptance (via: image), refusing a source that is not pinned.
	trust bool
	// format is --format: text (default) or json, which prints the built
	// image's tag and trust digest on stdout for a CI job to capture.
	format string
	// sha is the commit resolved from --from, filled in during the build
	// rather than parsed from a flag.
	sha string
}

// imageUsage is the usage line shown for a missing name or an unknown flag.
const imageUsage = "usage: ynh image <name> [--tag <tag>] [--base <image>] [--from <source>] [--path <subdir>] [--ref <commit|tag|branch>] [--entrypoint run|agent] [--trust] [--format text|json] [--dry-run]"

// parseImageArgs parses flags for the image command.
func parseImageArgs(args []string) (imageArgs, error) {
	var ia imageArgs
	ia.base = "ghcr.io/eyelock/ynh:latest"
	ia.entrypoint = "run"

	var remaining []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--tag":
			if i+1 >= len(args) {
				return ia, fmt.Errorf("--tag requires a value")
			}
			i++
			ia.tag = args[i]
		case "--base":
			if i+1 >= len(args) {
				return ia, fmt.Errorf("--base requires a value")
			}
			i++
			ia.base = args[i]
		case "--entrypoint":
			if i+1 >= len(args) {
				return ia, fmt.Errorf("--entrypoint requires a value")
			}
			i++
			switch args[i] {
			case "run", "agent":
				ia.entrypoint = args[i]
			default:
				return ia, fmt.Errorf("unknown --entrypoint %q (want run or agent)", args[i])
			}
		case "--dry-run":
			ia.dryRun = true
		case "--trust":
			ia.trust = true
		case "--format":
			if i+1 >= len(args) {
				return ia, fmt.Errorf("--format requires a value")
			}
			i++
			switch args[i] {
			case "text", "json":
				ia.format = args[i]
			default:
				return ia, fmt.Errorf("invalid --format value %q (want text or json)", args[i])
			}
		case "--from":
			if i+1 >= len(args) {
				return ia, fmt.Errorf("--from requires a value")
			}
			i++
			ia.from = args[i]
		case "--path":
			if i+1 >= len(args) {
				return ia, fmt.Errorf("--path requires a value")
			}
			i++
			ia.path = args[i]
		case "--ref":
			if i+1 >= len(args) {
				return ia, fmt.Errorf("--ref requires a value")
			}
			i++
			ia.ref = args[i]
		default:
			if strings.HasPrefix(args[i], "-") {
				return ia, fmt.Errorf("unknown flag: %s\n%s", args[i], imageUsage)
			}
			remaining = append(remaining, args[i])
		}
	}

	if len(remaining) < 1 {
		return ia, fmt.Errorf("%s", imageUsage)
	}
	ia.name = remaining[0]

	if ia.ref != "" && ia.from == "" {
		return ia, fmt.Errorf("--ref is for an image built with --from")
	}
	if ia.format == "json" && ia.dryRun {
		return ia, fmt.Errorf("--format json reports a built image; --dry-run builds none and prints the Dockerfile")
	}
	if ia.trust && ia.from == "" {
		return ia, fmt.Errorf("--trust is for an image built with --from; an installed harness is accepted with 'ynh trust accept %s' before it is built", ia.name)
	}

	if ia.tag == "" {
		ia.tag = "ynh-" + ia.name + ":latest"
	}

	return ia, nil
}

// generateDockerfile renders the harness Dockerfile template.
func generateDockerfile(data imageTemplateData) (string, error) {
	var buf bytes.Buffer
	if err := imageDockerfileTmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("rendering Dockerfile template: %w", err)
	}
	return buf.String(), nil
}

// imageContextHook, when set, is given the build context just before a dry run
// prints its Dockerfile or a real build writes it, while the context still
// exists. Tests read what cmdImageTo baked into it; nothing else sets it.
var imageContextHook func(dir string)

// cmdImage builds a Docker image with a harness baked in.
func cmdImage(args []string) error {
	return cmdImageTo(args, os.Stdout, os.Stderr)
}

// cmdImageTo is the testable core of cmdImage, writing output to the given writers.
func cmdImageTo(args []string, stdout, stderr io.Writer) error {
	ia, err := parseImageArgs(args)
	if err != nil {
		// An argument error under --format json is the error envelope.
		return cliError(stderr, detectJSONFormat(args), errCodeInvalidInput, err.Error())
	}
	// With --format json the result repeats every warning the build printed,
	// so a consumer reading stdout does not have to scrape stderr for them.
	if ia.format == "json" {
		defer warn.Record()()
	}
	err = buildImage(ia, stdout, stderr)
	if err == nil || ia.format != "json" {
		return err
	}
	// Under --format json every error after the arguments are parsed is the
	// JSON error envelope (docs/cli-structured.md). The original error stays
	// in the chain, so errors.Is/As still see it; main.go prints nothing more.
	code := errCodeIOError
	switch {
	case errors.Is(err, harness.ErrNotFound):
		code = errCodeNotFound
	case isUntrusted(err):
		code = errCodeUntrusted
	}
	return errors.Join(cliError(stderr, true, code, err.Error()), err)
}

// buildImage is cmdImageTo after the arguments are parsed.
func buildImage(ia imageArgs, stdout, stderr io.Writer) error {
	if err := config.EnsureDirs(); err != nil {
		return err
	}

	// Load config for remote source checking
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// Load harness
	var p *harness.Harness
	var harnessSrcDir string

	var trustID string // install id of an installed harness, "" for --from
	var fromRef string // the ref --from resolved to, "" for a local source
	// fromProv is where a remote --from harness came from, baked into the
	// image as installed.json so the image's ynh reports it (ynh #1040).
	var fromProv *plugin.InstalledJSON
	fromLocal := false
	if ia.from != "" {
		// Build from source (Git or local)
		resolved, err := resolveInstallSource(ia.from, ia.path, cfg)
		if err != nil {
			return fmt.Errorf("resolving source: %w", err)
		}

		// --ref overrides any registry-resolved ref, as `ynh install --ref` does.
		if ia.ref != "" {
			if isLocalPath(ia.from) {
				return fmt.Errorf("--ref is not valid for a local --from source")
			}
			resolved.ref = ia.ref
			resolved.sha = ""
		}

		source := ia.from
		pathFlag := ia.path
		if resolved.gitURL != "" {
			source = resolved.gitURL
			if resolved.path != "" {
				pathFlag = resolved.path
			}
		}

		if isLocalPath(source) {
			absPath, err := filepath.Abs(source)
			if err != nil {
				return err
			}
			harnessSrcDir = absPath
			fromLocal = true
		} else {
			fromRef = resolved.ref
			// --trust refuses a floating source before anything is fetched.
			if ia.trust {
				if why := notPinned(resolved.ref); why != "" {
					return refuseUnpinnedWith("this image", "--trust", []string{"the source's own ref: " + why}, imageSourceUnpinnedClosing)
				}
			}
			if err := cfg.CheckSource(source, ""); err != nil {
				return err
			}
			result, err := resolver.EnsureRepo(source, resolved.ref)
			if err != nil {
				return fmt.Errorf("resolving %s: %w", source, err)
			}
			if err := verifyResolvedSHA(result.Path, resolved.sha); err != nil {
				return err
			}
			ia.sha = resolved.sha
			if ia.sha == "" && isFullSHA(resolved.ref) {
				ia.sha = resolved.ref
			}
			fromProv = &plugin.InstalledJSON{
				SourceType:   resolved.sourceType,
				Source:       source,
				Ref:          resolved.ref,
				SHA:          result.SHA,
				Path:         pathFlag,
				Namespace:    resolved.namespace,
				RegistryName: resolved.registryName,
				InstalledAt:  time.Now().UTC().Format(time.RFC3339),
			}
			harnessSrcDir = result.Path
		}

		if pathFlag != "" {
			harnessSrcDir = filepath.Join(harnessSrcDir, pathFlag)
			if _, err := os.Stat(harnessSrcDir); os.IsNotExist(err) {
				return fmt.Errorf("path %q not found in source", pathFlag)
			}
		}

		p, err = harness.LoadDir(harnessSrcDir)
		if err != nil {
			return fmt.Errorf("loading harness from source: %w", err)
		}
	} else {
		// Load from installed harnesses
		p, err = harness.LoadQualified(ia.name)
		if err != nil {
			return err
		}
		harnessSrcDir = p.Dir
		trustID = ia.name
	}

	// An installed harness must be one the operator accepted, as at run time
	// (design decision 9). The check comes before anything is copied or built.
	var bakedTrust *trustRecord
	var bakedTree *imageTree
	defer func() { bakedTree.Close() }()
	if trustID != "" {
		rec, err := imageTrustRecord(trustID, p)
		if err != nil {
			return err
		}
		bakedTrust = rec
		if rec != nil {
			tree, err := installedImageTree(trustID, p)
			if err != nil {
				return err
			}
			bakedTree = tree
		}
	} else {
		rec, tree, err := imageFromTrustRecord(p, cfg, ia, fromLocal, fromRef)
		if err != nil {
			return err
		}
		bakedTrust, bakedTree = rec, tree
		if rec != nil {
			// The same verb every other way of accepting prints. It goes to
			// stderr: with --dry-run stdout is the Dockerfile.
			_, _ = fmt.Fprintf(stderr, "Accepted local/%s (%s): %d command(s), %s\n", p.Name, viaImage, rec.Commands, rec.Digest)
			printUnlocks(stderr, manualApprovalOf(p))
		}
	}

	// Create temp build context
	tmpDir, err := os.MkdirTemp("", "ynh-image-*")
	if err != nil {
		return fmt.Errorf("creating build context: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	// Copy harness source into build context
	harnessDst := filepath.Join(tmpDir, "harness")
	if err := assembler.CopyTree(harnessSrcDir, harnessDst); err != nil {
		return fmt.Errorf("copying harness source: %w", err)
	}

	// An installed harness is baked with the install source it was accepted
	// from (ynh #1109): its record names that source, and the image's copy
	// carries no installed.json of its own, so the gate would read it as
	// installed from (none) and refuse a run the operator accepted.
	if trustID != "" {
		fromProv = installedProvenance(trustID, p)
	}

	if err := bakeFromProvenance(harnessDst, fromProv, bakedTrust); err != nil {
		return err
	}

	// Resolve includes (with remote source allow-list check)
	resolved, err := resolver.Resolve(p, cfg)
	if err != nil {
		return fmt.Errorf("resolving includes: %w", err)
	}

	// Includes a profile adds are not in the resolve above. Fetch them too, so
	// they are in the cache to bake.
	profileIncs, err := profileOnlyIncludes(p)
	if err != nil {
		return err
	}
	if len(profileIncs) > 0 {
		if _, err := resolver.Resolve(&harness.Harness{Dir: p.Dir, Includes: profileIncs}, cfg); err != nil {
			return fmt.Errorf("resolving profile includes: %w", err)
		}
	}

	// Extract ResolvedContent
	var content []resolver.ResolvedContent
	for _, r := range resolved {
		content = append(content, r.Content)
	}
	localContent := resolver.ResolvedContent{
		BasePath: harnessSrcDir,
	}
	content = append(content, localContent)

	// Assemble vendor layouts for all vendors
	vendorsDir := filepath.Join(tmpDir, "vendors")
	for i, name := range vendor.Available() {
		adapter, err := vendor.Get(name)
		if err != nil {
			return fmt.Errorf("getting vendor %q: %w", name, err)
		}

		// Everything a run assembles, but MCP: its servers hold expanded
		// values, which must not reach an image layer, so the run in the
		// container composes them. Nothing is prepared for a launch, which
		// would also run OpenCode's session_start hooks on the build host.
		if _, err := assembler.Build(assembler.BuildOptions{
			Dir:                     filepath.Join(vendorsDir, adapter.Name()),
			Adapter:                 adapter,
			Harness:                 p,
			Resolved:                resolved,
			Content:                 content,
			Config:                  cfg,
			SkipMCP:                 true,
			SkipDelegateLaunch:      true,
			SkipDataDir:             true,
			SkipCodexEnvPassthrough: true,
			SkipPrepareLaunch:       true,
			SkipIncludeWarnings:     i > 0,
		}); err != nil {
			return fmt.Errorf("assembling %s layout: %w", adapter.Name(), err)
		}
	}

	// Stamp the image's ynh home with the schema this ynh writes.
	homeDir := filepath.Join(tmpDir, "home")
	if err := migration.WriteSchemaVersion(homeDir, migration.CurrentSchemaVersion); err != nil {
		return fmt.Errorf("stamping schema version: %w", err)
	}

	// Bake the include cache, so included sensors are read from what the image
	// was built from and nothing is fetched at run time.
	if err := bakeIncludeCache(p, append(append([]harness.Include{}, p.Includes...), profileIncs...), homeDir, imageHarnessDir(p.Name)); err != nil {
		return err
	}

	// Bake the a2a delegates the build accepted (ynh #1058, N1): each runs
	// inside the image at its accepted level, so its install is carried with
	// its record, under the id the image resolves it by.
	if err := bakeImageDelegates(homeDir, bakedTree, cfg); err != nil {
		return err
	}

	// Bake the accepted trust record, so the gate the image's entrypoint goes
	// through finds what the operator accepted at build time.
	trustDigest, trustVia, trustSource := imageTrustDigest(p), "", ""
	contentDigest := ""
	if pr := p.InstalledFrom; pr != nil {
		trustSource = pr.Source
	}
	if fromProv != nil {
		trustSource = fromProv.Source
	}
	if bakedTrust != nil {
		if err := writeImageTrust(homeDir, p.Name, *bakedTrust, bakedTree.Records()); err != nil {
			return err
		}
		trustDigest, trustVia = bakedTrust.Digest, bakedTrust.Via
		contentDigest = contentSetDigest(bakedTrust.Content)
		if bakedTrust.Source != "" {
			trustSource = bakedTrust.Source
		}
	}

	// Determine default vendor
	defaultVendor := p.DefaultVendor
	if defaultVendor == "" {
		defaultVendor = "claude"
	}

	// Generate Dockerfile
	data := imageTemplateData{
		Base:           ia.base,
		Name:           p.Name,
		DefaultVendor:  defaultVendor,
		YnhVersion:     config.Version,
		HarnessVersion: p.Version,
		HarnessSHA:     harnessSHA(p, ia),
		Entrypoint:     ia.entrypoint,
		TrustDigest:    trustDigest,
		ContentDigest:  contentDigest,
		TrustVia:       trustVia,
		Source:         trustSource,
	}

	dockerfile, err := generateDockerfile(data)
	if err != nil {
		return err
	}

	// The image runs the base's ynh, not this one. Read from a local image's
	// labels only, so this neither pulls nor runs anything, in a dry run too.
	baseVer := baseYnhVersion(ia.base)
	if w, ok := baseVersionWarning(ia.base, baseVer, config.Version); ok {
		warn.Print(stderr, w)
	}

	// An image that bakes a trust record relies on the base's ynh to check it. A
	// real build asks the built image and fails; a dry run builds none, so it
	// warns from the label.
	if bakedTrust != nil && ia.dryRun {
		if w, ok := baseTrustGateWarning(ia.base, baseVer); ok {
			warn.Print(stderr, w)
		}
	}

	if imageContextHook != nil {
		imageContextHook(tmpDir)
	}

	if ia.dryRun {
		_, _ = fmt.Fprint(stdout, dockerfile)
		return nil
	}

	// Write Dockerfile to build context
	if err := os.WriteFile(filepath.Join(tmpDir, "Dockerfile"), []byte(dockerfile), 0o644); err != nil {
		return fmt.Errorf("writing Dockerfile: %w", err)
	}

	// Verify docker is available
	if _, err := exec.LookPath("docker"); err != nil {
		return fmt.Errorf("docker not found in PATH: install Docker to build harness images")
	}

	// Build image
	_, _ = fmt.Fprintf(stderr, "Building harness image %s...\n", ia.tag)
	buildOut := stdout
	if ia.format == "json" {
		// stdout carries the one JSON document.
		buildOut = stderr
	}
	if err := buildCheckedImage(tmpDir, ia.tag, ia.base, p.Name, bakedTrust, buildOut, stderr); err != nil {
		return err
	}

	_, _ = fmt.Fprintf(stderr, "\nHarness image built: %s\n", ia.tag)
	_, _ = fmt.Fprintf(stderr, "Trust digest: %s\n", trustDigest)
	if ia.format == "json" {
		return writeImageJSON(stdout, ia.tag, p.Name, trustDigest)
	}
	_, _ = fmt.Fprintf(stderr, "Run: docker run --rm -v $(pwd):/workspace -e ANTHROPIC_API_KEY %s -- \"your prompt\"\n", ia.tag)
	return nil
}

// harnessSHA resolves the commit the baked harness came from.
//
// Two paths reach an image build. `--from <git>` resolves a ref to a SHA
// before cloning, and that SHA is the pin. An installed harness carries its
// own in installed.json, recorded by `ynh install`.
//
// Empty is honest and expected: a harness built from a local working directory
// has no commit to name, and a label reading "unknown" would be worse than an
// absent one, because a reader cannot tell a missing value from a real one.
func harnessSHA(p *harness.Harness, ia imageArgs) string {
	if ia.sha != "" {
		return ia.sha
	}
	if p != nil && p.InstalledFrom != nil {
		return p.InstalledFrom.SHA
	}
	return ""
}

// bakeFromProvenance keeps a harness's install source inside the image. Two
// callers: a remote --from source (ynh #1040) and an installed harness's own
// record (ynh #1109). The image's harness/ folder has no installed.json of its
// own, so without this the image's ynh reports the harness as (local) and its
// baked trust record has no source or commit to name. prov is nil for a local
// --from folder, which has no source worth keeping: its path means nothing
// inside an image. An installed folder harness is the exception: its host path
// is baked as the source because the acceptance is keyed to it, and the image's
// gate compares the record against it. The record is given the same source,
// ref and commit, so it still reads accepted.
func bakeFromProvenance(harnessDst string, prov *plugin.InstalledJSON, rec *trustRecord) error {
	if prov == nil {
		return nil
	}
	if err := plugin.SaveInstalledJSON(harnessDst, prov); err != nil {
		return fmt.Errorf("recording the harness's source in the image: %w", err)
	}
	if rec != nil {
		rec.Source, rec.Ref, rec.SHA = prov.Source, prov.Ref, prov.SHA
	}
	return nil
}

// installedProvenance is the installed.json of an installed harness, for the
// image to carry. It is the install record itself (pointer- or tree-form), so
// the resolved include and delegate SHAs recorded at install survive; only when
// no record can be loaded is it rebuilt from what the harness's load read,
// which has no resolved SHAs. nil for a harness with no recorded install.
func installedProvenance(id string, p *harness.Harness) *plugin.InstalledJSON {
	if rec, err := harness.LoadInstalledRecord(id, p); err == nil && rec != nil {
		return rec
	}
	pr := p.InstalledFrom
	if pr == nil {
		return nil
	}
	ins := &plugin.InstalledJSON{
		SourceType:   pr.SourceType,
		Source:       pr.Source,
		Ref:          pr.Ref,
		SHA:          pr.SHA,
		Path:         pr.Path,
		Namespace:    pr.Namespace,
		RegistryName: pr.RegistryName,
		InstalledAt:  pr.InstalledAt,
		Format:       pr.Format,
	}
	if ff := pr.ForkedFrom; ff != nil {
		ins.ForkedFrom = &plugin.ForkedFromJSON{
			SourceType:   ff.SourceType,
			Source:       ff.Source,
			Ref:          ff.Ref,
			SHA:          ff.SHA,
			Path:         ff.Path,
			RegistryName: ff.RegistryName,
			Version:      ff.Version,
		}
	}
	return ins
}

// imageTrustDigest is the digest of what the harness executes, for the label
// every image carries. It is the digest the image's own ynh computes at start
// from the same harness, so an expectation set from it matches.
func imageTrustDigest(p *harness.Harness) string {
	return trustStatusFor("local/"+p.Name, p, trustStore{Version: 1, Harnesses: map[string]trustRecord{}}, nil).Digest
}

// imageJSON is `ynh image --format json`: what a CI job captures to pin the
// image's trust digest at run time (YNH_EXPECT_TRUST_DIGEST).
type imageJSON struct {
	Image       string `json:"image"`
	Harness     string `json:"harness"`
	TrustDigest string `json:"trust_digest"`
	// Warnings are those printed while building, [] when there were none.
	Warnings []warn.Warning `json:"warnings"`
}

func writeImageJSON(w io.Writer, tag, name, digest string) error {
	data, err := json.MarshalIndent(imageJSON{Image: tag, Harness: name, TrustDigest: digest, Warnings: warn.Recorded()}, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}
