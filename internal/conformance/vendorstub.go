package conformance

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// vendorPrograms maps each vendor to the program its adapter starts.
var vendorPrograms = map[string]string{
	"claude": "claude", "codex": "codex", "cursor": "agent", "copilot": "copilot", "opencode": "opencode",
}

// vendorRecordEnv names the file the fake vendor appends its record to.
const vendorRecordEnv = "YND_CONFORMANCE_VENDOR_RECORD"

// vendorRecord is one invocation of the fake vendor.
type vendorRecord struct {
	Program string            `json:"program"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	Cwd     string            `json:"cwd"`
	Stdin   string            `json:"stdin,omitempty"`
}

// probe reports whether the invocation only asked about the program, so
// started no session.
func (r vendorRecord) probe() bool {
	return len(r.Args) == 1 && (r.Args[0] == "--version" || r.Args[0] == "--help")
}

// FakeVendor records this process's invocation and reports true when the
// process was started as a vendor CLI inside a conformance case. The program
// that runs cases links itself under the vendors' names, so its main must call
// this first and exit when it answers true.
func FakeVendor() bool {
	record := os.Getenv(vendorRecordEnv)
	program := filepath.Base(os.Args[0])
	if record == "" || !slices.Contains(vendorNames(), program) {
		return false
	}
	r := vendorRecord{Program: program, Args: os.Args[1:], Env: map[string]string{}}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		r.Env[k] = v
	}
	r.Cwd, _ = os.Getwd()
	if info, err := os.Stdin.Stat(); err == nil && info.Mode()&os.ModeCharDevice == 0 {
		data, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
		r.Stdin = string(data)
	}
	if err := appendRecord(record, r); err != nil {
		fmt.Fprintln(os.Stderr, "fake vendor:", err)
		os.Exit(1)
	}
	if r.probe() {
		fmt.Println(fakeVersion(program))
	}
	return true
}

// fakeVersion is what the fake answers a probe with: newer than any minimum,
// within the major version ynh supports where it supports only one.
func fakeVersion(program string) string {
	if program == vendorPrograms["opencode"] {
		return "2.9999.0"
	}
	return "9999.0.0"
}

func vendorNames() []string {
	names := make([]string, 0, len(vendorPrograms))
	for _, p := range vendorPrograms {
		names = append(names, p)
	}
	return names
}

func appendRecord(path string, r vendorRecord) error {
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(line, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

func readRecords(path string) ([]vendorRecord, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []vendorRecord
	dec := json.NewDecoder(strings.NewReader(string(data)))
	for dec.More() {
		var r vendorRecord
		if err := dec.Decode(&r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}
