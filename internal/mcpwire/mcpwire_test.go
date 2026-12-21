package mcpwire

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestShape(t *testing.T) {
	meta := json.RawMessage(`{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}`)
	cacheable := map[string]any{"a": 1, "resultType": "complete", "ttlMs": 0, "cacheScope": "private"}
	for _, c := range []struct {
		name, method string
		params       json.RawMessage
		in, want     map[string]any
	}{
		{"discover, no meta", "server/discover", nil, map[string]any{"a": 1}, cacheable},
		{"tools/list", "tools/list", meta, map[string]any{"a": 1}, cacheable},
		{"tools/call", "tools/call", meta, map[string]any{"a": 1}, map[string]any{"a": 1, "resultType": "complete"}},
		{"a task stays a task", "tools/call", meta, map[string]any{"resultType": "task"}, map[string]any{"resultType": "task"}},
		{"an earlier revision", "tools/list", json.RawMessage(`{}`), map[string]any{"a": 1}, map[string]any{"a": 1}},
		{"no params", "ping", nil, map[string]any{}, map[string]any{}},
	} {
		if got := Shape(c.method, c.params, c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Shape = %v, want %v", c.name, got, c.want)
		}
	}
}
