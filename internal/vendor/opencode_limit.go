package vendor

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// opencodeLimitTimeout bounds the whole read of a model's limit.
var opencodeLimitTimeout = 15 * time.Second

var opencodeListening = regexp.MustCompile(`server listening on (http://\S+)`)

// OpencodeInputLimit is the input limit OpenCode holds for model
// (provider/model) in dir with env: its own model list with every config
// applied. 0 with no error means the model has none, or OpenCode does not list
// it. It starts a private `opencode serve` and stops it again, because a
// one-shot `opencode api --standalone` answers before the list has loaded.
// CONFIRMED by hand against v2.5.1.
func OpencodeInputLimit(env []string, dir, model string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), opencodeLimitTimeout)
	defer cancel()

	password := rand.Text()
	cmd := exec.CommandContext(ctx, "opencode", "serve", "--port", "0")
	cmd.Env = append(append([]string{}, env...), "OPENCODE_PASSWORD="+password)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()

	base := ""
	for lines := bufio.NewScanner(out); base == "" && lines.Scan(); {
		if m := opencodeListening.FindStringSubmatch(lines.Text()); m != nil {
			base = m[1]
		}
	}
	if base == "" {
		return 0, errors.New("opencode serve did not say where it listens")
	}
	go func() { _, _ = io.Copy(io.Discard, out) }()

	endpoint := base + "/api/model?" + url.Values{"location[directory]": {dir}}.Encode()
	for {
		limit, loaded, err := readOpencodeLimit(ctx, endpoint, password, model)
		if loaded {
			return limit, nil
		}
		select {
		case <-ctx.Done():
			if err == nil {
				err = errors.New("OpenCode did not list the model's provider in time")
			}
			return 0, err
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// readOpencodeLimit asks once. loaded is false until the list holds the
// model's provider: the server answers with an empty list while it starts.
func readOpencodeLimit(ctx context.Context, endpoint, password, model string) (limit int, loaded bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, false, err
	}
	req.SetBasicAuth("opencode", password)
	// The server is on this machine: no proxy.
	res, err := (&http.Client{Transport: &http.Transport{}}).Do(req)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("GET /api/model: %s", res.Status)
	}
	var doc struct {
		Data []struct {
			ID         string `json:"id"`
			ProviderID string `json:"providerID"`
			Limit      struct {
				Input int `json:"input"`
			} `json:"limit"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		return 0, false, err
	}
	for _, m := range doc.Data {
		if m.ProviderID+"/"+m.ID == model {
			return m.Limit.Input, true, nil
		}
		loaded = loaded || strings.HasPrefix(model, m.ProviderID+"/")
	}
	return 0, loaded, nil
}
