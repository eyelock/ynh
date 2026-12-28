#!/usr/bin/env python3
"""Time ynh commands against a copy of a ynh home (docs/performance.md).

Nothing is written outside a temporary folder: HOME, YNH_HOME, YNR_SPOOL and
TMPDIR all point into it, the home given with --home is only copied, and the
vendor CLI is a stand-in that records when it started and exits.

    python3 scripts/perf.py --bin release=/path/to/ynh --bin develop=bin/ynh \\
        --home ~/.ynh --harness local/a --delegator local/b \\
        --install /path/to/a/harness/folder --ynr "$(command -v ynr)"

--install and the update checks reach the network; leave --install out to
stay offline. Needs go (for the stand-in vendor), git and ps.
"""

import argparse
import collections
import json
import os
import platform
import shutil
import statistics
import subprocess
import tempfile
import time

STUB = """package main

import (
    "fmt"
    "os"
    "time"
)

func main() {
    now := time.Now().UnixNano()
    if len(os.Args) > 1 && os.Args[1] == "--version" {
        fmt.Println("2.1.358 (Claude Code)")
        return
    }
    f, err := os.OpenFile(os.Getenv("STUB_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
    if err == nil {
        fmt.Fprintln(f, now)
        _ = f.Close()
    }
}
"""


class Bench:
    def __init__(self, root, label, binary, home, ynr):
        self.label = label
        self.dir = os.path.join(root, label)
        for sub in ("bin", "home", "fakehome", "tmp", "spool", "cwd/tiny/.agents/harness"):
            os.makedirs(os.path.join(self.dir, sub), exist_ok=True)
        shutil.copy(binary, os.path.join(self.dir, "bin", "ynh"))
        if ynr:
            os.symlink(os.path.abspath(ynr), os.path.join(self.dir, "bin", "ynr"))
        with open(os.path.join(self.dir, "cwd/tiny/.agents/harness/plugin.json"), "w") as f:
            json.dump({"name": "tiny", "version": "0.1.0", "default_vendor": "claude"}, f)
        self.home = os.path.join(self.dir, "home")
        copy_home(home, self.home)
        self.stub_log = os.path.join(self.dir, "stub.log")
        self.exec_log = os.path.join(self.dir, "exec.log")
        self.stub = os.path.join(root, "stub")
        self.shim = os.path.join(root, "shim")

    def run(self, args, extra=None, stdin="", count=False):
        path = [self.stub, os.path.join(self.dir, "bin"), "/usr/bin", "/bin", "/usr/sbin", "/sbin"]
        if count:
            path.insert(0, self.shim)
            open(self.exec_log, "w").close()
        env = {
            "HOME": os.path.join(self.dir, "fakehome"),
            "YNH_HOME": self.home,
            "YNR_SPOOL": os.path.join(self.dir, "spool"),
            "TMPDIR": os.path.join(self.dir, "tmp"),
            "PATH": ":".join(path),
            "STUB_LOG": self.stub_log,
            "EXEC_LOG": self.exec_log,
        }
        env.update(extra or {})
        open(self.stub_log, "w").close()
        started = time.time_ns()
        t0 = time.perf_counter_ns()
        r = subprocess.run(
            [os.path.join(self.dir, "bin", "ynh"), *args],
            env=env, cwd=os.path.join(self.dir, "cwd"), input=stdin,
            capture_output=True, text=True, timeout=600,
        )
        return (time.perf_counter_ns() - t0) / 1e6, r, started

    def vendor_started(self, started, wait=0.0):
        """Milliseconds from the command's start to the vendor's, or None."""
        deadline = time.monotonic() + wait
        while True:
            with open(self.stub_log) as f:
                lines = f.read().split()
            if lines:
                return (int(lines[0]) - started) / 1e6
            if time.monotonic() >= deadline:
                return None
            time.sleep(0.05)

    def children(self):
        with open(self.exec_log) as f:
            calls = [line.split() for line in f]
        out = dict(collections.Counter(c[0] for c in calls))
        out["network"] = sum(1 for c in calls if {"fetch", "ls-remote", "clone"} & set(c))
        return out


def copy_home(src, dst):
    """Copy a ynh home without its binaries, cloning where the OS can (APFS)."""
    for name in os.listdir(src):
        if name == "bin":
            continue
        s, d = os.path.join(src, name), os.path.join(dst, name)
        if subprocess.run(["cp", "-c", "-R", s, d], capture_output=True).returncode:
            subprocess.run(["cp", "-a", s, d], check=True)


def stats(values):
    return {"n": len(values), "min": round(min(values)), "median": round(statistics.median(values)), "max": round(max(values))}


def check(result, case):
    if result.returncode:
        raise SystemExit(f"{case}: exit {result.returncode}: {result.stderr[-600:]}")


def measure(benches, case, args, n, extra=None, stdin="", vendor=False, before=None, wait=0.0, variants=None):
    """Run case on each binary, and each variant of its environment, in turn,
    alternating the order, so that changes in the machine's load fall on all of
    them alike. The first run of each is reported apart and left out of the
    figures."""
    variants = variants or {None: extra}
    cells = [(b, v) for b in benches for v in variants]
    totals = {(b.label, v): [] for b, v in cells}
    vendors = {(b.label, v): [] for b, v in cells}
    first = {}
    for i in range(n + 1):
        for b, v in cells if i % 2 == 0 else cells[::-1]:
            extra, key = variants[v], (b.label, v)
            if before:
                before(b)
            ms, r, started = b.run(args, extra, stdin)
            check(r, case)
            reached = b.vendor_started(started, wait) if vendor else None
            if vendor and reached is None:
                raise SystemExit(f"{case}: the vendor never started: {r.stderr[-600:]}")
            if i == 0:
                first[key] = round(reached if vendor else ms)
                continue
            totals[key].append(ms)
            if vendor:
                vendors[key].append(reached)
    for b, v in cells:
        extra, key = variants[v], (b.label, v)
        row = {"case": f"{case}, {v}" if v else case, "bin": b.label, "first_ms": first[key], "ms": stats(totals[key])}
        if vendor:
            row["to_vendor_ms"] = stats(vendors[key])
        if before:
            before(b)
        _, r, started = b.run(args, extra, stdin, count=True)
        check(r, case)
        if vendor:
            b.vendor_started(started, wait)
        row["children"] = b.children()
        row["load"] = round(os.getloadavg()[0], 1)
        print(json.dumps(row), flush=True)


def sizes(home):
    def count(sub, suffix=""):
        return sum(f.endswith(suffix) for _, _, files in os.walk(os.path.join(home, sub)) for f in files)

    ended = not_ended = 0
    presence = os.path.join(home, "presence")
    paths = [os.path.join(d, name) for d in (presence, os.path.join(presence, "ended"))
             if os.path.isdir(d) for name in os.listdir(d)]
    for path in paths:
        if path.endswith(".json"):
            with open(path) as f:
                if json.load(f).get("ended"):
                    ended += 1
                else:
                    not_ended += 1
    return {
        "installed_harnesses": count("installed", ".json"),
        "presence_records": {"ended": ended, "not_ended": not_ended},
        "delegation_records": count("delegations", ".json"),
        "cache_files": count("cache"),
    }


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("--bin", action="append", required=True, metavar="LABEL=PATH")
    p.add_argument("--home", required=True, help="ynh home to copy")
    p.add_argument("--harness", action="append", default=[], help="installed harness to run (repeatable)")
    p.add_argument("--delegator", help="installed harness with delegates_to: times starting its first delegate")
    p.add_argument("--install", help="harness folder to install and update in an empty home (network)")
    p.add_argument("--ynr", help="ynr binary, for the telemetry relay case")
    p.add_argument("--runs", type=int, default=9)
    a = p.parse_args()

    root = tempfile.mkdtemp(prefix="ynh-perf-")
    try:
        os.makedirs(os.path.join(root, "stub"))
        os.makedirs(os.path.join(root, "shim"))
        with open(os.path.join(root, "stub", "main.go"), "w") as f:
            f.write(STUB)
        subprocess.run(["go", "build", "-o", "claude", "main.go"], cwd=os.path.join(root, "stub"), check=True)
        for tool in ("git", "ps"):
            shim = os.path.join(root, "shim", tool)
            with open(shim, "w") as f:
                f.write(f'#!/bin/sh\necho "{tool} $*" >> "$EXEC_LOG"\nexec {shutil.which(tool)} "$@"\n')
            os.chmod(shim, 0o755)
        benches = [Bench(root, *spec.split("=", 1), a.home, a.ynr) for spec in a.bin]

        print(json.dumps({"machine": platform.platform(), "cpus": os.cpu_count(), "home": sizes(benches[0].home), "load": os.getloadavg()}))
        n = a.runs
        for args in (["version"], ["help"], ["vendors"], ["ls"], ["ls", "--format", "json"], ["ps"]):
            measure(benches, " ".join(args), args, n)
        for h in a.harness:
            measure(benches, f"info {h}", ["info", h], n)

        run_tail = ["-v", "claude", "--", "-p", "hi"]
        for h in ["./tiny", *a.harness, *([a.delegator] if a.delegator else [])]:
            measure(benches, f"run {h}", ["run", h, *run_tail], n, vendor=True)

        def drop_snapshot(h):
            name = h.replace("/", "--")
            return lambda b: shutil.rmtree(os.path.join(b.home, "run", ".snapshots", name), ignore_errors=True)

        for h in a.harness:
            measure(benches, f"run {h}, no snapshot", ["run", h, *run_tail], n, vendor=True, before=drop_snapshot(h))

        conditions = {"telemetry disabled": {"OTEL_SDK_DISABLED": "true", "YNH_TELEMETRY_RELAY": "0"},
                      "telemetry to the spool": {"YNH_TELEMETRY_RELAY": "0"}}
        if a.ynr:
            conditions["telemetry to the spool, with the relay"] = {"YNH_TELEMETRY_RELAY": "1"}
        for h in ["./tiny", *a.harness]:
            measure(benches, f"run {h}", ["run", h, *run_tail], n, vendor=True, variants=conditions)

        session = {"YNH_SESSION_ID": "00000000-0000-0000-0000-000000000000"}
        hooks = {
            "inbox-hook before_prompt": ["inbox-hook", "--harness", "local--x", "--vendor", "claude", "--event", "before_prompt"],
            "inbox-hook on_stop": ["inbox-hook", "--harness", "local--x", "--vendor", "claude", "--event", "on_stop"],
            "stop-hook after_tool": ["stop-hook", "--vendor", "claude", "--event", "after_tool"],
            "permission-check": ["permission-check", "--expect", "default", "--event", "pre_tool"],
        }
        for label, args in hooks.items():
            measure(benches, label, args, n, extra=session, stdin='{"permission_mode":"default"}')

        if a.delegator:
            parent = a.delegator.replace("/", "--")
            measure(benches, f"delegate-run start ({a.delegator}, first entry)",
                    ["delegate-run", "start", "--parent", parent, "--entry", "0", "--task", "hi"],
                    n, vendor=True, wait=60)

        if a.install:
            src = os.path.abspath(a.install)
            for b in benches:
                b.home = os.path.join(b.dir, "install-home")

            def empty(b):
                shutil.rmtree(b.home, ignore_errors=True)
                os.makedirs(b.home)

            measure(benches, "install, empty cache", ["install", src], 3, before=empty)
            name = os.path.basename(src)

            def uninstalled(b):
                if os.path.exists(os.path.join(b.home, "installed", f"local--{name}.json")):
                    check(b.run(["uninstall", f"local/{name}"])[1], "uninstall")

            measure(benches, "install, cached", ["install", src], 3, before=uninstalled)
            measure(benches, "update, nothing new", ["update", f"local/{name}"], 3)
            for b in benches:
                b.home = os.path.join(b.dir, "home")
            measure(benches, "ls --check-updates", ["ls", "--format", "json", "--check-updates"], 3)
            for h in a.harness:
                measure(benches, f"info {h} --check-updates", ["info", h, "--format", "json", "--check-updates"], 3)
    finally:
        shutil.rmtree(root, ignore_errors=True)


if __name__ == "__main__":
    main()
