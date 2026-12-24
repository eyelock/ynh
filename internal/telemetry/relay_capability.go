package telemetry

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// relayInfoTimeout bounds `ynr info`: like the relay's start, it must not hold
// a run up (NFR-1).
const relayInfoTimeout = 5 * time.Second

// ynrInfo is what ynh reads of `ynr info --format json`.
type ynrInfo struct {
	Capabilities string `json:"capabilities"`
	Relay        *struct {
		Endpoint     string `json:"endpoint"`
		Capabilities string `json:"capabilities"`
	} `json:"relay"`
}

// RelayKeepsContentOut reports whether the relay a vendor is about to be
// pointed at holds Claude Code's records to verified attribute names and
// drops their raw error strings, which `ynr info` says with capabilities
// 0.2.0 or later (ynr ADR-006, rule 10). Only behind such a relay may Claude
// Code's tool details be on.
//
// standing is "" for the per-launch relay ynh starts from bin, whose
// capabilities are bin's own. Otherwise it is the configured endpoint, and the
// running standing relay must be the one at it and report the capabilities
// itself: it may have been started by an older ynr. Anything ynh cannot read
// is a no.
func RelayKeepsContentOut(bin, standing string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), relayInfoTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "info", "--format", "json")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	var info ynrInfo
	if json.Unmarshal(out, &info) != nil {
		return false
	}
	if standing == "" {
		return safeRelayCapabilities(info.Capabilities)
	}
	if info.Relay == nil {
		return false
	}
	endpoint, err := ParseRelayEndpoint(info.Relay.Endpoint)
	return err == nil && endpoint == standing && safeRelayCapabilities(info.Relay.Capabilities)
}

// safeRelayCapabilities reports whether v is 0.2.0 or later.
func safeRelayCapabilities(v string) bool {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	var n [3]int
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return false
		}
		n[i] = x
	}
	return n[0] > 0 || n[1] >= 2
}
