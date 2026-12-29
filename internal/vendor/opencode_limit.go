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
// (provider/model) in dir with env: the lowest one a config declares, else the
// one in its model list. The configs are read first because the server lists a
// provider before it has applied a project's config. 0 with no error means the
// model has none, or OpenCode does not list it. It starts a private `opencode serve` and stops it again, because a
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

	query := "?" + url.Values{"location[directory]": {dir}}.Encode()
	for {
		limit, loaded, err := readOpencodeConfigLimit(ctx, base+"/api/config"+query, password, model)
		if err == nil && !loaded {
			limit, loaded, err = readOpencodeLimit(ctx, base+"/api/model"+query, password, model)
		}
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

// getOpencode decodes one answer of the private server into v.
func getOpencode(ctx context.Context, endpoint, password string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth("opencode", password)
	// The server is on this machine: no proxy.
	res, err := (&http.Client{Transport: &http.Transport{}}).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", req.URL.Path, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

// readOpencodeConfigLimit is the lowest input limit any loaded config declares
// for model; found is false when none does.
func readOpencodeConfigLimit(ctx context.Context, endpoint, password, model string) (limit int, found bool, err error) {
	var docs []struct {
		Info struct {
			Providers map[string]struct {
				Models map[string]struct {
					Limit struct {
						Input int `json:"input"`
					} `json:"limit"`
				} `json:"models"`
			} `json:"providers"`
		} `json:"info"`
	}
	if err := getOpencode(ctx, endpoint, password, &docs); err != nil {
		return 0, false, err
	}
	provider, id, _ := strings.Cut(model, "/")
	for _, d := range docs {
		if own := d.Info.Providers[provider].Models[id].Limit.Input; own > 0 && (!found || own < limit) {
			limit, found = own, true
		}
	}
	return limit, found, nil
}

// readOpencodeLimit asks once. loaded is false until the list holds the
// model's provider: the server answers with an empty list while it starts.
func readOpencodeLimit(ctx context.Context, endpoint, password, model string) (limit int, loaded bool, err error) {
	var doc struct {
		Data []struct {
			ID         string `json:"id"`
			ProviderID string `json:"providerID"`
			Limit      struct {
				Input int `json:"input"`
			} `json:"limit"`
		} `json:"data"`
	}
	if err := getOpencode(ctx, endpoint, password, &doc); err != nil {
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
