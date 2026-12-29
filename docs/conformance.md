# Conformance

`ynd conformance` runs the test vectors of ynh's specifications against an implementation
and reports every tagged statement. ynh is the built-in implementation; another tool is
tested by saying what it runs for each role.

The specs are [Harness manifest](spec/harness-manifest.md),
[Structured output](spec/structured-output.md), [Marketplace](spec/marketplace.md) and
[Telemetry](spec/telemetry.md).

## The command

```bash
ynd conformance [<spec>...] [--id <spec>/<ID>] [--implementation <file>] [--vectors <dir>] [--format text|json]
```

| Argument | Meaning |
|---|---|
| `<spec>` | `harness-manifest`, `structured-output`, `marketplace` or `telemetry`. Default: all four |
| `--id <spec>/<ID>` | Run one vector, and report only its statements |
| `--implementation <file>` | [What each role runs](#the-implementation-file). Default: ynh |
| `--vectors <dir>` | Read [vectors](#the-vector-format) from a folder. Default: the ones built into ynd |
| `--format` | `text` (default) or `json`, matching [`conformance-report.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/conformance-report.schema.json) |

The statements always come from the spec documents built into ynd, so a statement with no
vector cannot be left out of the report.

| Exit | Meaning |
|---|---|
| 0 | no statement failed |
| 1 | a statement failed |
| 2 | the run could not be made: a bad argument, a malformed vector or implementation file, or a program that is not there |

### Statuses

| Status | Meaning |
|---|---|
| `pass` | every case of every vector held. The only status that counts as a pass |
| `fail` | a case did not hold, or passed its time limit |
| `open` | the case tests an [open point](#the-vector-format): it ran, and never fails the run |
| `untested` | no vector yet, a vector that says why [nothing checks it](#the-vector-format), or the implementation has no such role |
| `untestable` | the spec says why the statement has no vector |
| `elsewhere` | the vector names another checker in [`checked_by`](#the-vector-format). Never a pass |

A statement tagged with more than one vector takes the worst of their statuses.

### How a case runs

Each case has its own work and home folders and 60 seconds, setup included. Cases run in
parallel. The environment is built from nothing: `HOME`, `TMPDIR`, the implementation's
`env`, the case's `env`, and Git settings that ignore the machine's configuration. Only
`PATH` is the caller's.

A case that [expects telemetry](#telemetry), or what the [vendor](#expectations) found in the
spool, also gets `YNR_SPOOL`, an empty spool folder of its own, which its `env` may override. No
other case is told of a spool.

A fake vendor stands first on that `PATH` as `claude`, `codex`, `agent` (Cursor), `copilot`
and `opencode`. It records its arguments, input, environment, folder and what the spool held
when it started, and exits 0: a vector needs no model and no secret. A case's `fake_vendor` can
give it text to print and another exit status. A vendor started with only some of the
environment is recorded all the same. It answers `--version` with `9999.0.0` (`2.9999.0` as `opencode`, since ynh supports OpenCode
2.x only), and a call with
only `--version` or `--help` does not count as a started session.

A fake `ynr` stands beside it, so a case runs the same whether or not ynr is installed. Its
`ynr relay` prints a loopback endpoint and runs until its input closes, with nothing listening,
and its arguments are recorded; any other command prints `{}`. A case's `fake_ynr` can say what
those print, or name an argument `relay` refuses. A relay started when a case forbids one therefore shows in the
vendor's environment.

## The implementation file

A spec binds roles, not programs, so a vector calls a role. The implementation file says what
each role runs. This is ynh's:

```yaml
name: ynh
env: { YNH_HOME: "{home}/.ynh" }
roles:
  validator: [ynd, validate, "{path}"]
  installer: [ynh, install, "{path}", --trust]
  launcher: [ynh, run, "local/{harness}", ["-v", "{vendor}"]]
  builder: [ynd, marketplace, build, ["-v", "{vendor}"]]
  cli: [ynh]
  registrar: [ynh, registry, add, "{url}"]
  searcher: [ynh, search, "{query}", --format, json]
  source-adder: [ynh, sources, add, "{path}"]
  name-installer: [ynh, install, "{name}", ["--ref", "{ref}"]]
  lister: [ynh, ls, --format, json]
allow_list:
  file: "{home}/.ynh/config.json"
  content: '{"allowed_remote_sources": {allow}}'
```

| Key | Meaning |
|---|---|
| `name` | required. Names the implementation in the report |
| `env` | variables added to every case's environment. `{work}` and `{home}` are filled |
| `roles` | required. Each role's command: the program, then its arguments |
| `allow_list` | the file that configures which repositories an install may fetch from: `file` and `content`. In `content`, `{allow}` is a JSON array of the allowed repositories' directories |

| Role | What it does |
|---|---|
| `validator` | checks the file or folder `{path}` |
| `installer` | installs the harness folder `{path}` and accepts it to run |
| `launcher` | runs the installed harness `{harness}`, on `{vendor}` when given |
| `builder` | writes the vendor indexes from the registry index of the current folder, for `{vendor}` (a comma list) when given |
| `cli` | the program itself: the case's `args` say what to do |
| `registrar` | configures the registry at `{url}` |
| `searcher` | searches for `{query}` and prints a JSON array of results, each with a `name` |
| `source-adder` | configures the local source folder `{path}` |
| `name-installer` | installs `{name}`, plain or `name@label`, at `{ref}` when given |
| `lister` | prints `{"harnesses": [...]}`, the installed harnesses, each with a `name` and `version_installed` |

- `{path}`, `{harness}`, `{vendor}`, `{url}`, `{name}`, `{ref}` and `{query}` are filled from the case's `with`. A nested list is an
  optional group, left out when the case gives no value for one of its placeholders. A case
  that does not give a value the command needs stops the run.
- The case's `args` are added after the command.
- A program written with a `/` is relative to the implementation file's folder. A bare name is
  found on `PATH`. Nothing goes through a shell.
- A role the file leaves out makes the vectors that call it `untested`, so a partial
  implementation can still report. So does leaving out `allow_list`, for a case that has `allow`.

A vector gives `{harness}` as the plain name in the harness's manifest. ynh installs a folder
as `local/<name>` and runs only what has been accepted, so its built-in roles add `local/` and
install with [`--trust`](trust.md#the-full-sha-rule-and-trust-flags). That flag also means ynh's
installer refuses a harness whose remote include brings commands without a full commit SHA: pin
such an include in a vector with `{sha:<name>:<n>}`.

ynh's built-in roles use the running `ynd`, and the `ynh` beside it, else the one on `PATH`.

## The vector format

One vector is one YAML file, `<spec>/<ID>.yaml`, matching
[`conformance-vector.schema.json`](https://github.com/eyelock/ynh/blob/develop/docs/schema/conformance-vector.schema.json).
ynh's are in
[`docs/spec/vectors/`](https://github.com/eyelock/ynh/tree/develop/docs/spec/vectors). A
vector's full name is `<spec>/<ID>`, because ids repeat between specs. The fixture tree is
written inside the file.

```yaml
id: V-SHAPE-3
statements: ["2.3"]
cases:
  - name: a registry index that does not match its schema
    files:
      r/.agents/harness/marketplace.json: "{}"
    role: validator
    with: { path: "{work}/r" }
    expect: { result: refused }
```

`id` is the file's name. Each entry of `statements` must be a statement of that spec tagged
with the id.

A vector holds one of `cases`; `checked_by`, the name of the checker that checks its
statements instead; or `untested`, why nothing checks them yet. The last two run nothing. A
`checked_by` vector is reported `elsewhere`, and an `untested` one `untested`, with its reason:

```yaml
id: V-RELAY-1
statements: ["7.4"]
checked_by: ynr conformance
```

### A case

| Key | Meaning |
|---|---|
| `name` | required |
| `files` | path to text, or to `{base64: ...}`, `{link: <target>}` or `{text: ..., mode: 0o755}`. A path is relative to the work folder, or begins `{home}/`, and cannot leave it |
| `repos` | Git repositories to build: name to a list of commits, each `{files, tag}`. `{repo:<name>}` is its `file://` URL, which ends `repos/<name>`, and `{sha:<name>:<n>}` its nth commit, from 1 |
| `env` | variables added to the environment |
| `setup` | role calls (`role`, `with`, `args`) that run first and must succeed, or with `result: refused` must fail |
| `allow` | names of the case's `repos` an install may fetch from, written by the implementation's `allow_list`. `[]` allows none; without the key any is allowed |
| `role`, `with`, `args` | the call under test, run in the work folder |
| `expect` | required: [what must be true](#expectations) |
| `open` | an open point of the spec (`D2`, `9.4`). The case runs and is reported `open` |
| `fake_vendor` | how the fake vendor behaves when started: `stdout`, printed before it reads its input, and `exit`, its status |
| `fake_ynr` | how the fake ynr answers: `info`, what a command other than `relay` prints, and `refuse`, an argument `relay` exits 2 on |

### Expectations

Every key given must hold. The wording of a message is never checked.

| Key | Holds when |
|---|---|
| `result` | `accepted`: exit 0. `refused`: any other exit |
| `exit` | the exit code is this one |
| `stdout`, `stderr` | `empty`; `one_json_value`; `{json: ...}`, equal; `{contains_json: ...}`, every expected field and element is there, with others allowed, in any order; `{schema: cli/<name>}`, valid against a published CLI schema (a name that is not one makes the vector malformed, exit 2) |
| `files` | path to its exact text, to `{json: ...}`, or to `absent` |
| `vendor` | `{started: false}`: no session was started. Else `name` (the vendor), `env` (`<absent>` requires a variable not to be set), `prompt_contains` (in an argument or the input), `cwd`, `spooled` (records the spool already held, each as `<signal> <name>`) and `spool_files` (a pattern every record file's name matched then) of the last session |
| `relay` | `{started: false}`: no relay was started. Else `args`: arguments the last relay was given, next to each other and in this order |
| `telemetry` | [the records written to the spool](#telemetry): `none`, or `{records: [...], without: [...]}` |

Prefer `contains_json`: a response may carry fields a consumer does not know.

A value that changes between runs is written as a typed placeholder, which checks its form:

| Placeholder | Accepts |
|---|---|
| `<any>` | any value |
| `<path>` | an absolute path |
| `<time>` | an RFC 3339 time in UTC |
| `<version>` | a semantic version |
| `<sha256>` | 64 lower-case hex digits, with or without `sha256:` |
| `<uuid>` | a lower-case UUID |
| `<empty>` | an array with no elements, which `contains_json` cannot otherwise require |

`<var:NAME>` stands for a value that changes between runs but must be the same wherever the
case writes that name, and two names must stand for different values. It may be part of a
string (`"ynh.session.id=<var:own>"`), and takes no comma, space or `=`. It works in a
vendor's `env`, a relay's `args`, a record's attributes and, once bound by one of those,
`without`.

`{work}` and `{home}` are the case's own folders, filled in the case's values.

### Telemetry

`telemetry` reads what the call under test wrote to the case's spool: every `.jsonl` file
under it, one OTLP/JSON batch per line. Records that `setup` calls wrote are removed first,
unless `setup: true` keeps them.
A line that is not a batch fails the case.

```yaml
telemetry:
  records:
    - signal: event
      name: ynh.session.started
      attributes:
        ynh.session.id: "<any>"
        ynh.session.vendor: claude
      resource_attributes:
        service.name: ynh
        service.instance.id: "<uuid>"
  without: ["{home}"]
```

| Key | Holds when |
|---|---|
| `none` (in place of the mapping) | no record was written |
| `records` | these are all the records written, in any order: none missing and none more |
| `without` | no record holds any of these strings, in a key or a value |
| `file_names` | a pattern every record file's name matches, and there is at least one file |
| `spool` | not a test: the folder to read, under `{work}` or `{home}`, when it is not the case's own spool |
| `setup` | not a test: `true` keeps the records the `setup` calls wrote |

| Key of a record | Meaning |
|---|---|
| `signal` | `span`, `event` (a log record with an event name) or `metric` (one data point) |
| `name` | the span, event or metric name |
| `attributes` | all the record's attributes, so one more fails. Left out, the record has none |
| `resource_attributes` | attributes its resource holds. It may hold more, since an SDK adds its own |

Timestamps, trace and span ids, span status and metric values are not checked. A metric
exported more than once with the same attributes counts once. `without` and `none` also hold
when an implementation writes nothing at all, so give them beside a case that shows it does
write.
