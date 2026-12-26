// Package mcpwire holds what ynh's MCP servers share about the shape of a
// reply on the wire.
package mcpwire

import (
	"encoding/json"
	"maps"
)

// ProtocolVersion is the MCP revision server/discover offers.
const ProtocolVersion = "2026-07-28"

const versionMeta = "io.modelcontextprotocol/protocolVersion"

// Shape returns result with the fields MCP 2026-07-28 requires of the reply to
// this request: resultType on every result, and ttlMs and cacheScope on a
// cacheable one. Codex rejects a server/discover reply without them and loads
// none of the server's tools (ynh #1292). Such a request is server/discover or
// one that names its protocol version in _meta; a reply to any other, from a
// client that initialized with an earlier revision, is returned as it is. A
// resultType already set is kept.
func Shape(method string, params json.RawMessage, result map[string]any) map[string]any {
	if method != "server/discover" {
		var p struct {
			Meta map[string]any `json:"_meta"`
		}
		_ = json.Unmarshal(params, &p)
		if _, ok := p.Meta[versionMeta]; !ok {
			return result
		}
	}
	out := maps.Clone(result)
	if _, ok := out["resultType"]; !ok {
		out["resultType"] = "complete"
	}
	if method == "server/discover" || method == "tools/list" {
		// Stale at once: the tools follow the session the server runs for.
		out["ttlMs"] = 0
		out["cacheScope"] = "private"
	}
	return out
}
