package conformance

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// vendorPrograms maps each vendor to the program its adapter starts.
var vendorPrograms = map[string]string{
	"claude": "claude", "codex": "codex", "cursor": "agent", "copilot": "copilot", "opencode": "opencode",
}

// relayProgram is the program ynh starts a telemetry relay with. The fake
// stands in for it, so a relay a case forbids shows in the vendor's
// environment whether or not ynr is installed.
const relayProgram = "ynr"

// vendorRecordEnv names the file the fake vendor appends its record to.
const vendorRecordEnv = "YND_CONFORMANCE_VENDOR_RECORD"

// fakeScriptEnv names the file that says how the case's fakes behave.
const fakeScriptEnv = "YND_CONFORMANCE_FAKE_SCRIPT"

// fakeScriptFile is the script's name in the case's folder, beside the folder
// the fakes are linked in.
const fakeScriptFile = "fake.json"

type fakeScript struct {
	// Record is the vendor record, for a fake started with a filtered
	// environment.
	Record string           `json:"record"`
	Vendor FakeVendorScript `json:"vendor"`
	Ynr    FakeYnrScript    `json:"ynr"`
}

func readScript() (s fakeScript) {
	path := os.Getenv(fakeScriptEnv)
	if path == "" && filepath.IsAbs(os.Args[0]) {
		// A program may start a vendor with only some of its environment, as
		// `ynh agent run` does: the script is then found from the fake's own path.
		path = filepath.Join(filepath.Dir(filepath.Dir(os.Args[0])), fakeScriptFile)
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

// vendorRecord is one invocation of the fake vendor.
type vendorRecord struct {
	Program string            `json:"program"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	Cwd     string            `json:"cwd"`
	Stdin   string            `json:"stdin,omitempty"`
	// Spooled and SpoolFiles are what the spool held when the program started.
	Spooled    []string `json:"spooled,omitempty"`
	SpoolFiles []string `json:"spool_files,omitempty"`
}

// probe reports whether the invocation only asked about the program, so
// started no session.
func (r vendorRecord) probe() bool {
	return len(r.Args) == 1 && (r.Args[0] == "--version" || r.Args[0] == "--help")
}

// FakeVendor acts as a fake and reports true when the process was started as a
// vendor CLI or ynr inside a conformance case. The program that runs cases links
// itself under those names, so its main must call this first and exit when it
// answers true. As a vendor it records its invocation.
func FakeVendor() bool {
	record := os.Getenv(vendorRecordEnv)
	program := filepath.Base(os.Args[0])
	if record == "" && (program == relayProgram || slices.Contains(vendorNames(), program)) {
		record = readScript().Record
	}
	if record != "" && program == relayProgram {
		if len(os.Args) > 1 && os.Args[1] == "relay" {
			if err := appendRecord(record, vendorRecord{Program: program, Args: os.Args[1:]}); err != nil {
				fmt.Fprintln(os.Stderr, "fake ynr:", err)
				os.Exit(1)
			}
		}
		fakeRelay(os.Args[1:], readScript().Ynr, os.Stdin, os.Stdout)
		return true
	}
	if record == "" || !slices.Contains(vendorNames(), program) {
		return false
	}
	r := vendorRecord{Program: program, Args: os.Args[1:], Env: map[string]string{}}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		r.Env[k] = v
	}
	r.Cwd, _ = os.Getwd()
	if dir := os.Getenv("YNR_SPOOL"); dir != "" {
		if held, err := readSpool(dir); err == nil {
			r.SpoolFiles = held.files
			for _, rec := range held.records {
				r.Spooled = append(r.Spooled, rec.String())
			}
		}
	}
	script := FakeVendorScript{}
	if !r.probe() {
		// Printed before the input is read: a program that drives a session
		// keeps the input open until it has its answer.
		script = readScript().Vendor
		fmt.Print(script.Stdout)
	}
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
	if script.Exit != 0 {
		os.Exit(script.Exit)
	}
	return true
}

// fakeRelay answers as ynr would. `ynr relay` prints a loopback endpoint and
// runs until its stdin closes; nothing listens there, since the fake vendor
// sends nothing. Any other command, `ynr info` among them, reports nothing
// unless the case says what.
func fakeRelay(args []string, script FakeYnrScript, in io.Reader, out io.Writer) {
	if len(args) == 0 || args[0] != "relay" {
		_, _ = fmt.Fprintln(out, cmp.Or(script.Info, "{}"))
		return
	}
	if script.Refuse != "" && slices.Contains(args, script.Refuse) {
		fmt.Fprintln(os.Stderr, "unknown flag", script.Refuse)
		os.Exit(2)
	}
	// ynh closes stdin and sends SIGTERM together: leave by the former, so
	// the exit is clean.
	signal.Ignore(syscall.SIGTERM)
	_, _ = fmt.Fprintln(out, `{"endpoint":"http://127.0.0.1:9"}`)
	_, _ = io.Copy(io.Discard, in)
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
