package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyelock/ynh/internal/assembler"
	"github.com/eyelock/ynh/internal/harness"
	"github.com/eyelock/ynh/internal/plugin"
)

const imageHookedHarness = `{"name":"hooked","version":"0.1.0","default_vendor":"claude",` +
	`"hooks":{"on_stop":[{"command":"./hooks/done.sh"}]}}`

// installHookedWithScript installs a harness whose hook runs a script of its
// own, so the digest covers the script's contents.
func installHookedWithScript(t *testing.T, home string) (id, dir string) {
	t.Helper()
	id = installListTestHarness(t, home, "hooked", imageHookedHarness)
	dir = filepath.Join(home, "harnesses", "local--hooked")
	if err := os.MkdirAll(filepath.Join(dir, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hooks", "done.sh"), []byte("#!/bin/sh\necho done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return id, dir
}

// ynh image refuses to build from an installed harness whose commands the
// operator has not accepted, a dry run included, naming the command that
// accepts it (design decision 9).
func TestCmdImage_RefusesUnacceptedHarness(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id, _ := installHookedWithScript(t, home)

	for _, args := range [][]string{{id, "--dry-run"}, {id}} {
		var stdout bytes.Buffer
		err := cmdImageTo(args, &stdout, io.Discard)
		if !isUntrusted(err) {
			t.Fatalf("args %v: err = %v, want an untrusted refusal", args, err)
		}
		if !strings.Contains(err.Error(), "ynh trust accept local/hooked") {
			t.Errorf("refusal lacks the accept command:\n%s", err)
		}
		if stdout.Len() != 0 {
			t.Errorf("a refused image printed a Dockerfile:\n%s", stdout.String())
		}
	}
}

// A harness changed since it was accepted is refused too.
func TestCmdImage_RefusesChangedHarness(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id, dir := installHookedWithScript(t, home)
	if err := cmdTrustTo([]string{"accept", id}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hooks", "done.sh"), []byte("#!/bin/sh\necho changed\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := cmdImageTo([]string{id, "--dry-run"}, io.Discard, io.Discard)
	if !isUntrusted(err) || !strings.Contains(err.Error(), "differ from what you accepted") {
		t.Fatalf("err = %v, want a changed refusal", err)
	}
}

// An accepted harness builds, and the Dockerfile says which digest the image
// carries.
func TestCmdImage_AcceptedHarnessLabelsTheDigest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id, _ := installHookedWithScript(t, home)
	if err := cmdTrustTo([]string{"accept", id}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	store, _ := loadTrustStore()

	var stdout bytes.Buffer
	if err := cmdImageTo([]string{id, "--dry-run"}, &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := `dev.ynh.harness.trust-digest="` + store.Harnesses[id].Digest + `"`
	if !strings.Contains(stdout.String(), want) {
		t.Errorf("Dockerfile lacks %s:\n%s", want, stdout.String())
	}
	wantContent := `dev.ynh.harness.content-digest="` + contentSetDigest(store.Harnesses[id].Content) + `"`
	if len(store.Harnesses[id].Content) == 0 || !strings.Contains(stdout.String(), wantContent) {
		t.Errorf("Dockerfile lacks %s:\n%s", wantContent, stdout.String())
	}
	if !strings.Contains(stdout.String(), "trust.json") {
		t.Errorf("Dockerfile does not mention the baked trust record:\n%s", stdout.String())
	}
}

// A base image whose ynh predates the trust gate warns for an installed,
// accepted harness too, not only for --from; so does an accepted commandless
// one, which bakes a record since ynh #1058.
func TestCmdImage_WarnsOnPreGateBaseForInstalledHarness(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id, _ := installHookedWithScript(t, home)
	if err := cmdTrustTo([]string{"accept", id}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	plain := installListTestHarness(t, home, "plain", plainHarness)
	acceptForTest(t, plain)
	for _, tt := range []struct {
		name, labels, id string
		warns            bool
	}{
		{"accepted, old base", `{"dev.ynh.version":"0.17.1"}`, id, true},
		{"accepted, new base", `{"dev.ynh.version":"0.18.0"}`, id, false},
		{"commandless, accepted, old base", `{"dev.ynh.version":"0.17.1"}`, plain, true},
	} {
		stubBaseLabels(t, tt.labels)
		// Both base warnings come from the one set of labels, so one
		// `docker image inspect` serves a dry run.
		reads, stub := 0, dockerImageLabels
		dockerImageLabels = func(image string) ([]byte, error) {
			reads++
			return stub(image)
		}
		var out, errOut bytes.Buffer
		if err := cmdImageTo([]string{tt.id, "--dry-run"}, &out, &errOut); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := strings.Contains(errOut.String(), "predates the trust gate"); got != tt.warns {
			t.Errorf("%s: warned = %v, want %v:\n%s", tt.name, got, tt.warns, errOut.String())
		}
		if reads != 1 {
			t.Errorf("%s: base labels read %d times, want 1", tt.name, reads)
		}
	}
}

// The image runs one-shot, which needs a harness that executes nothing
// accepted too (ynh #1058, N2): built unaccepted it is refused, naming the
// fix, because nothing inside the image could accept it.
func TestCmdImage_CommandlessHarnessUnacceptedIsRefused(t *testing.T) {
	home := t.TempDir()
	t.Setenv("YNH_HOME", home)
	id := installListTestHarness(t, home, "plain", plainHarness)
	rec, err := imageTrustRecord(id, loadInstalled(t, id))
	if rec != nil || err == nil || !isUntrusted(err) {
		t.Fatalf("rec = %v, err = %v, want an untrusted refusal", rec, err)
	}
	if !strings.Contains(err.Error(), "ynh trust accept "+id) {
		t.Errorf("the refusal must name the fix: %v", err)
	}
	if err := cmdImageTo([]string{id, "--dry-run"}, io.Discard, io.Discard); err == nil {
		t.Error("the build must be refused")
	}
	// Accepted on the host, it builds and the acceptance travels.
	acceptForTest(t, id)
	var stdout bytes.Buffer
	if err := cmdImageTo([]string{id, "--dry-run"}, &stdout, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "trust-digest") {
		t.Errorf("an accepted commandless image carries its digest label:\n%s", stdout.String())
	}
}

// The digest the image carries matches the one the gate computes where the
// harness runs, though the paths differ: the image keeps the harness at
// $YNH_HOME/harnesses/local--<name> under its own home. The image's layout is
// rebuilt in a second home and the gate run against it, as the entrypoint does.
// A changed script in the image refuses.
func TestImageTrust_DigestHoldsInTheImageLayout(t *testing.T) {
	host := t.TempDir()
	t.Setenv("YNH_HOME", host)
	id, dir := installHookedWithScript(t, host)
	if err := cmdTrustTo([]string{"accept", id}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	rec, err := imageTrustRecord(id, loadInstalled(t, id))
	if err != nil || rec == nil {
		t.Fatalf("rec = %v, err = %v", rec, err)
	}
	if rec.Via != viaImage || rec.Scheme != trustScheme {
		t.Errorf("record = %+v, want via %q and scheme %d", rec, viaImage, trustScheme)
	}

	// The image's home: the baked record and the harness source.
	image := filepath.Join(t.TempDir(), "deeper", "ynh-home")
	if err := os.MkdirAll(image, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeImageTrust(image, "hooked", *rec, nil); err != nil {
		t.Fatal(err)
	}
	baked := filepath.Join(image, "harnesses", "local--hooked")
	if err := assembler.CopyTree(dir, baked); err != nil {
		t.Fatal(err)
	}

	t.Setenv("YNH_HOME", image)
	if err := gateErr("local/hooked", loadInstalled(t, "local/hooked"), io.Discard); err != nil {
		t.Fatalf("the gate refused the image's own layout: %v", err)
	}
	store, err := loadTrustStore()
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Harnesses["local/hooked"]; got.Via != viaImage || got.Digest != rec.Digest {
		t.Errorf("baked record = %+v", got)
	}

	if err := os.WriteFile(filepath.Join(baked, "hooks", "done.sh"), []byte("#!/bin/sh\nrm -rf /\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	err = gateErr("local/hooked", loadInstalled(t, "local/hooked"), io.Discard)
	if !isUntrusted(err) || !strings.Contains(err.Error(), "differ from what you accepted") {
		t.Fatalf("err = %v, want a refusal of the changed pre-assembled harness", err)
	}
}

// The record is keyed by the id the entrypoint runs, local/<name>, whatever
// id the harness was installed under on the host.
func TestImageTrust_KeyedByTheImageID(t *testing.T) {
	home := t.TempDir()
	if err := writeImageTrust(home, "thing", trustRecord{Digest: "sha256:x", Via: viaImage}, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("YNH_HOME", home)
	store, err := loadTrustStore()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Harnesses["local/thing"]; !ok || len(store.Harnesses) != 1 {
		t.Errorf("records = %v", store.Harnesses)
	}
}

// An image of an installed harness carries the install source its acceptance
// names, so the image's gate does not read it as installed from (none) and
// refuse the run (ynh #1109). A folder install is a pointer to the folder,
// which holds no installed.json to copy; a git install is a copy.
func TestCmdImage_InstalledHarnessBakesItsInstallSource(t *testing.T) {
	for _, kind := range []string{"folder", "git"} {
		t.Run(kind, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("YNH_HOME", home)
			var id, wantSource, wantSHA string
			if kind == "folder" {
				folder := t.TempDir()
				if err := writePluginJSONFile(folder, []byte(imageHookedHarness)); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Join(folder, "hooks"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(folder, "hooks", "done.sh"), []byte("#!/bin/sh\necho done\n"), 0o755); err != nil {
					t.Fatal(err)
				}
				id = installLocalHarness(t, folder, "hooked")
				wantSource = folder
			} else {
				wantSource, wantSHA = "https://github.com/eyelock/demo", "0123456789abcdef0123456789abcdef01234567"
				var dir string
				id, dir = installHookedWithScript(t, home)
				ins := plugin.InstalledJSON{SourceType: "git", Source: wantSource, Ref: "main", SHA: wantSHA, InstalledAt: "2026-12-10T00:00:00Z",
					Resolved: []plugin.ResolvedSourceJSON{{Git: "https://github.com/eyelock/inc", Ref: "main", SHA: "fedcba9876543210fedcba9876543210fedcba98"}}}
				if err := plugin.SaveInstalledJSON(dir, &ins); err != nil {
					t.Fatal(err)
				}
			}
			if err := cmdTrustTo([]string{"accept", id}, io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}

			image := t.TempDir()
			imageContextHook = func(ctx string) {
				if err := assembler.CopyTree(filepath.Join(ctx, "harness"), filepath.Join(image, "harnesses", "local--hooked")); err != nil {
					t.Error(err)
				}
				data, err := os.ReadFile(filepath.Join(ctx, "home", trustFile))
				if err != nil {
					t.Error(err)
					return
				}
				if err := os.WriteFile(filepath.Join(image, trustFile), data, 0o644); err != nil {
					t.Error(err)
				}
			}
			t.Cleanup(func() { imageContextHook = nil })
			if err := cmdImageTo([]string{id, "--dry-run"}, io.Discard, io.Discard); err != nil {
				t.Fatal(err)
			}

			t.Setenv("YNH_HOME", image)
			inImage := loadInstalled(t, "local/hooked")
			store, err := loadTrustStore()
			if err != nil {
				t.Fatal(err)
			}
			st := trustStatusFor("local/hooked", inImage, store, nil)
			// The content digests the build host baked match what the image's own
			// ynh computes from its copy (ynh #1026, D6): a mismatch would narrow
			// every run of the image to none.
			if st.Content == nil || st.Content.State != contentAccepted {
				t.Errorf("in the image: content = %+v, want accepted", st.Content)
			}
			if st.State != trustAccepted || st.Moved != "" {
				t.Errorf("in the image: state = %q, moved = %q, want accepted", st.State, st.Moved)
			}
			if st.Source != wantSource || st.SHA != wantSHA {
				t.Errorf("in the image: source %q at %q, want %q at %q", st.Source, st.SHA, wantSource, wantSHA)
			}
			if err := gateErr("local/hooked", inImage, io.Discard); err != nil {
				t.Errorf("the gate refused the image's own harness: %v", err)
			}
			if kind == "git" {
				rec, err := harness.LoadInstalledRecord("local/hooked", inImage)
				if err != nil || rec == nil || len(rec.Resolved) != 1 || rec.Resolved[0].SHA != "fedcba9876543210fedcba9876543210fedcba98" {
					t.Errorf("the image's install record lost its resolved SHAs: %+v (err %v)", rec, err)
				}
			}
		})
	}
}
