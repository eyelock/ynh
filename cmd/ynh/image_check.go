package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/eyelock/ynh/internal/config"
)

// buildCheckedImage builds the context in dir and, when the image bakes a trust
// record, asks the image's own ynh whether it accepts the harness before the
// image takes its tag (ynh #1343). The base's ynh, not this one, checks the
// record at run time, and one that computes another digest refuses the image's
// own harness. Asking the built image covers a base docker had to pull and one
// with no version label. A refused image is left untagged, so whatever the tag
// named before is untouched.
func buildCheckedImage(dir, tag, base, name string, rec *trustRecord, stdout, stderr io.Writer) error {
	args := []string{"build", "-t", tag, dir}
	iidFile := filepath.Join(dir, "image.iid")
	if rec != nil {
		args = []string{"build", "--iidfile", iidFile, dir}
	}
	cmd := exec.Command("docker", args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker build failed: %w", err)
	}
	if rec == nil {
		return nil
	}

	data, err := os.ReadFile(iidFile)
	if err != nil {
		return fmt.Errorf("reading the built image's id: %w", err)
	}
	id := strings.TrimSpace(string(data))
	if err := checkImageTrust(id, base, name, rec.Digest); err != nil {
		return err
	}
	if out, err := exec.Command("docker", "tag", id, tag).CombinedOutput(); err != nil {
		return fmt.Errorf("docker tag %s failed: %w: %s", tag, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// checkImageTrust runs the built image's `ynh trust show` and refuses the image
// unless it computes the digest the host accepted and reads it as accepted.
func checkImageTrust(id, base, name, digest string) error {
	var shown struct {
		State  string `json:"state"`
		Digest string `json:"digest"`
	}
	out, err := runImageYnh(id, "trust", "show", "local/"+name, "--format", "json")
	if err == nil {
		err = json.Unmarshal(out, &shown)
	}
	if err == nil && shown.Digest == digest && (shown.State == trustAccepted || shown.State == trustNoCommands) {
		return nil
	}

	baseVer := "of unknown version"
	if v, verr := runImageYnh(id, "version"); verr == nil && strings.TrimSpace(string(v)) != "" {
		baseVer = strings.TrimSpace(string(v))
	}
	why := fmt.Sprintf("it reads the harness as %q with digest %s, where this ynh accepted %s", shown.State, shown.Digest, digest)
	if err != nil {
		why = fmt.Sprintf("it could not check the trust record: %v", err)
	}
	return untrustedf("the image would refuse its own harness, so it was not tagged: base image %s carries ynh %s, "+
		"which cannot check the trust record this ynh (%s) wrote: %s.\n"+
		"  Fix: run 'docker pull %s' to refresh a cached base, or pass --base <image> with an image whose ynh matches this one, then build the image again",
		base, baseVer, config.Version, why, base)
}

// runImageYnh runs the ynh inside a built image, with no network: the image
// carries everything the trust check reads.
func runImageYnh(id string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", append([]string{"run", "--rm", "--network", "none", "--entrypoint", "ynh", id}, args...)...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("ynh %s in the image: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
