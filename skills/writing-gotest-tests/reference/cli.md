# CLI surface

Everything runs as `go tool gotest …` (see `setup.md`). Bare
invocation runs tests — there is NO `test` subcommand:

- `go tool gotest ./...` — run suites (never stdlib tests; those need
  `go test`). Passthrough flags work: `-v`, `-race`, `-count`, `-run`,
  `-json` (streams `go test -json` events incl. every subtest name; v1.42+
  the first and last event belong to the package `gotest run`, marked
  `RunLevel`: its start's `Manifest` names the CLI and Go versions, the
  arguments, the commit and dirty flag and the agent (see "Agents gotest
  recognises" below); its verdict's `Result` carries the
  exit code and the counts. `spec`/`summary --format=json` repeat them as
  `run`). A converter that counts packages drops `gotest run` by its name,
  never by `RunLevel`, which a failed shared fixture and a failed build
  carry too; `summary --input` wants the stream unfiltered.
  `-o` is refused with exit 2, and so are (v1.38+) `-c`, `-n`, `-overlay`,
  `-fuzz` (use `gotest fuzz`), and a profile flag (`-cpuprofile`, `-trace`, …) on a run
  that starts more than one suite process. `-run '^Test<Suite>$'` reaches
  only that suite's process and replays none of its fuzz seeds (v1.38+):
  name the `Fuzz<Suite>_<Method>` wrapper too, or drop the anchors.
  A filtered run builds only the packages it runs, so a build or vet
  failure in a package the filter leaves out goes unreported by that run
  (`go test` builds every matched package).
  Test binaries are stripped of symbols and debug information, as `go test`
  strips them; `-ldflags` (an argument or in `GOFLAGS`), a profile flag
  such as `-cpuprofile`, or `--debug` keeps them in.
  gotest has no result cache. Every run executes every suite it selects;
  it never prints `(cached)`.
  Outside CI mode a focused run notes on stderr that `F_` narrows it
  (v1.38+), and a text run fails with exit 2 when a suite's binary ran no
  tests (v1.38+).
  A text run ends with one closing line (v1.42+): `gotest:`, `PASS`,
  `FAIL` or `EMPTY` (exit 0, nothing passed), `exit <code>`, the counts,
  and how many passed without an assertion, if any, on stderr after go
  test's text. From v1.43 the tests it counts are behaviors, the tests
  with no tests of their own and a fuzz target once, not each seed, in a
  plain text run too ([the behaviors a
  text run counts](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-behaviors-a-text-run-counts)). `--agent` (on by itself under
  an agent of the table below; `--agent=false` or `GOTEST_AGENT=0` turns
  it off) prints only what failed and puts the line last on stdout, with
  the tests counted and the `rerun:` command. A suite binary that ran
  none of its tests, under a `TestMain` that never calls `m.Run` or an
  `-exec` that never starts it, fails a text run with exit 2 (v1.42+), as
  `-json` did. Every run records what it failed in the cache;
  `--failed` reruns only that, by method, a pass without an assertion
  that failed a `--ci` run included, of the packages given or the
  record's, with `-json`, `spec` and `summary` too, and exits 2 when
  there is no record or nothing to rerun (v1.42+).
  `--changed` (v1.42+) runs only the packages whose input hash, a digest
  of the source and build flags their verdict judged, differs from the
  record's, or that failed or ran narrowed in it; (v1.44+) every verdict
  is also kept in the cache by package and input hash for every checkout,
  so a run of one package, a `-run` run, an edit undone or a second
  worktree forgets no pass, and no pass outranks a later failure
  ([kept verdicts](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-verdicts-kept-by-their-inputs)); the closing line ends
  `changed only: N ran, M unchanged`, and a `-json` run's opening
  manifest lists the packages it runs. A hash sees no file read outside
  `testdata`, nor the environment; (v1.44+) the record also keeps what
  each package's tests were seen to read (variables as digests, files and
  directories in the module), and a package runs again when that differs,
  or always when its test starts a program, binds a shared fixture or runs
  under `-exec`
  ([what a run sees](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-what-a-run-sees-its-tests-read)).
  Databases, the network, the clock, files outside the module, variables
  read as one list with `os.Environ` and what
  package init or `TestMain` reads before `m.Run` stay unseen: finish with
  a full run
  ([Running what changed](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-running-what-changed)).
  `go tool gotest runs` lists the kept runs with the packages each judged
  (verdict and input hash) and how many are still current, and `runs --import=<file>` keeps a CI run's
  saved stream among them; a `-json`, agent-output, `spec` or `summary`
  run keeps its stream gzipped beside its record, named as its
  `eventsFile` (v1.43+,
  [the kept stream](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-a-runs-stream-kept-beside-its-record)), which
  every `--input` reads as it is; `spec --input=<file> --check-fresh` marks the
  stale packages of a saved stream. For reviewing a previous pass, see
  [Suite scope](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-scope-of-a-suite-result)
  and [Local reuse](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-reusing-a-historical-pass-locally).
- `go tool gotest spec ./...` — run + render the behavioral spec view.
  `--format terminal|md|json` (terminal is the default), `--output <file>`; `--input <file|->` re-renders a
  captured `go test -json` stream WITHOUT running (v1.29+: it still reads
  the declared labels and `When` vocabulary from the source it can reach
  from the working directory, so a replay renders exactly like the run;
  packages it cannot load render from the names alone). `--input` exits
  as the run that wrote the stream did, and by the stream's own verdicts
  when the run left no result in it (same rule as `summary --input`:
  [A replayed stream's exit code](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-a-replayed-streams-exit-code)),
  so replaying a saved stream in CI needs no pipefail
  gymnastics — the render step itself is the verdict; `--render-only`
  lifts that rule for pure renderers (exit 0 on a failing stream, 2 on an
  unreadable one). From v1.33 a stream with no test events, or one cut
  off before every package reported, exits 2 too. `--static` renders the
  spec from source without running anything — nodes carry no verdict, and
  incompletely enumerable methods are reported on stderr. `--declared`
  lays the verdicts over the specification the source declares, so a
  behavior that never ran shows as not run: with `--input` a saved
  stream's, and without it the run's own (v1.38+; below, `--input` was
  required);
  `--hide=pass` (or `fail`, `skip`, `none`, comma-separated) leaves rows
  out of the rendering and none out of the counts; `--match=<text>` and
  `--only=<import path>` keep part of the rendering, with the counts of
  what is kept; `--stamp` (with `--input`) writes the stream back instead
  of rendering it.
- `go tool gotest watch ./...` — rerun on change; supports `--spec`,
  `--bench` (re-run the benchmarks, with ns/op deltas) and
  `--debounce=<dur>` (default 200ms).
- `go tool gotest lint ./...` — the linter; exit 3 on findings (`-json`
  exits 0 and carries them in the document). `-fix` applies suggested
  fixes and formats the files it rewrites. From v1.33 it applies composed
  and overlapping fixes in one run, reports what is left, and writes
  nothing when the fixed code would not load or a file cannot be written
  (exit 1); `-diff` previews
  exactly what `-fix` would write as a patch for `git apply` run in the
  same directory (files outside it need `git apply --unsafe-paths`),
  writing nothing. `-tags` reaches the loader. Below v1.33 repeat `lint -fix` + plain `lint` until plain
  `lint` exits 0 (`-fix` stops after one pass and never shows what it
  cannot fix), and `-diff` is no preview: alone it only lists findings,
  and `-fix -diff` prints one pass with headers `git apply` rejects.
  `-rules` lists the rules (`-rules -json` as a document);
  `-suppressions` lists every `//nolint` reaching a gotest rule, with
  its reason, as JSON (v1.42+);
  `-disable-nolint` ignores `//nolint` comments.
  Integrity rules yield only to `//nolint:<rule> // <reason>` (on the line, directly
  above it, or file-wide trailing the `package` line); others
  also to `.gotest.yml` `lint.skip` / `-skip-<rule>`. A plain finding
  line ends with its rule, `file:line:col: message (rule)` (v1.38+);
  `-nolint-allow` names other linters a `//nolint` may name (v1.38+, also
  `.gotest.yml` `lint.nolint-allow`); `--github=false` keeps the plain
  report inside GitHub Actions. golangci-lint can run the same analyzer
  as the module plugin `github.com/mvrahden/go-test/pkg/lint/golangci`
  (v1.38+), at the gotest version go.mod requires; `go doc
  github.com/mvrahden/go-test/pkg/lint` shows the setup.
- `go tool gotest discover ./...` — static suite metadata as JSON: suites,
  methods, direct suite→fixture edges, and (v1.27+) each method's declared
  `When`/`It` tree — `name` is the subtest segment `go test` will print,
  `display` the label as the spec renders it (v1.29+: spoken in its
  vocabulary, so `When("email is valid")` reads `when email is valid`),
  `kind` the call it came from. An `Each` over an inline literal table
  appears as rows;
  anything runtime-valued (a `When` behind a condition, a non-literal
  description or table) is missing and `behaviorsComplete: false` says
  so — never present an incomplete list as the whole specification.
- `go tool gotest scaffold ./pkg/path.TypeName` — generate a suite; an
  interface target generates a generic contract suite.
  `go tool gotest scaffold --fuzz ./pkg/path.FuncName` takes a
  single-parameter package-level function instead and scaffolds a
  `Fuzz<Func>` method for it, with round-trip and crash-safety skeletons.
  Own-module targets
  only (it writes into the target package's directory).
- `go tool gotest migrate ./...` — testify/suite conversion (see
  `migration.md` for its scope); `--dry-run` prints the diff of every edit
  instead of writing it.
- `go tool gotest refactor toggle-focus <file> <Suite[.Method]>` — toggles
  the `F_` focus prefix only (`X_` is a manual edit).
- `go tool gotest skill install [--dir=<skills-dir>]` (**v1.34+**) —
  rewrites this skill as shipped with the pinned version (default
  `.agents/skills`; Claude Code reads `.claude/skills`). Rerun after
  upgrading the pin.
- `go tool gotest audit --base=<ref>` (**v1.42+**) — compares the suites
  the working tree declares with those of the commit, read from source, and
  lists the weakenings, then the behaviors added, removed, reworded, moved
  and changed; `--record` writes a tree's record, `--base-record` and
  `--head-record` compare two, `--fail-on=<classes>` exits 1 on a listed
  class, `--format=json|md` for tools and pull requests. `--run` runs the
  packages of the changed behaviors and marks each with its verdict and
  run-time assertions, `--evidence=<stream>` reads a saved `-json` stream
  instead. For the [suite review](https://github.com/mvrahden/go-test/blob/main/docs/suite-review.md),
  pair one such head stream with `--base-evidence=<stream>` to check observed
  cases and assertion counts. Check the evidence limits before relying on a pass.
  When supported (see `versions.md`), `--baseline=auto` is the default with
  a Git `--base` and live working tree. It searches this checkout's run
  history without executing tests. Plain runs with complete case reports
  work alongside `summary`, `spec` and `-json`. Use a streamed run if
  the runtime cannot report the full case tree in text mode.
  `--baseline=off` skips discovery.
  `--baseline=<file>` supplies a trusted compact base, optionally alongside
  one `--evidence=<stream>` for the head. An explicit `--base-evidence`
  takes precedence. Keep discovery separate from comparing source records,
  `--run` and `--mutate`. In JSON check `baseline.origin`, `baseline.commit`
  and any `baseline.reason` before interpreting `runtimeComparison`.
  Supply `--coverage=<profile>` with `--base` or `--diff=<file>` to list
  changed production lines no test executed. Under `--run`, a binary a test
  starts counts when built with `go build -cover`, which writes to the
  `GOCOVERDIR` the run sets.
  `--fail-on=proof` fails on a failing, not run, vacuous or stale
  behavior, an unproven line or a survived one. `-v` lists the rows text
  groups. `--mutate` (**v1.42+**), experimental, runs as `--run` does,
  then makes each changed line a test executed wrong, one mutant at a time,
  and reruns the suites that executed it: a mutant no test fails *survived*, and
  `--fail-on=survived` exits 1 on one. `--mutate-budget=<d>` (default 3m)
  bounds the time, the rest reads not judged; `--mutate-strings` adds
  string literals; `--parallel=<n>` bounds the tests the runs make.
- `go tool gotest summary --input=<events file> --format=intoto-test-result`
  (**v1.42+**) — prints the saved run's result as the in-toto test-result
  predicate (PASSED, WARNED for a test that passed without an assertion,
  FAILED), for an attestation. Experimental.
- `go tool gotest scenarios` (**v1.42+**) — binds the OpenSpec scenarios
  under `specs/` and `openspec/specs/` (or `--specs=<paths>`) to the
  suites' `When`/`It` labels by text, read from source, and lists the
  unbound and ambiguous ones; `--verify` runs the bound packages, or
  `--input=<events file>` reads a run, to judge each bound scenario
  verified, failing, not-run or vacuous. `--unstated` lists extra `It` labels
  directly under a bound `When`. Standalone test methods stay outside this
  list. Review each extra check against the criteria in SKILL.md before
  adding a requirement. `--fail-on=<statuses>` exits 1 on a listed status.
  Use `--format=json|md` for tools and pull requests.
  **v1.43+:** `--input=<file> --check-fresh` marks `stale` a scenario
  whose behaviors' package changed since that run, and `--fail-on=stale` gates on it
  ([Evidence older than the tree](https://github.com/mvrahden/go-test/blob/main/specs/scenarios/spec.md#requirement-evidence-older-than-the-tree)).
  **v1.44+:** an unbound scenario whose test a build constraint leaves out
  names that file and what the build lacks (`behind integration`, `Linux
  only`, `needs -race`): do not write a second test for it
  ([Tests this build leaves out](https://github.com/mvrahden/go-test/blob/main/specs/scenarios/spec.md#requirement-tests-this-build-leaves-out)).
- `go tool gotest summary ./...` — run and print a failure-first summary
  for CI; `--input <file|->` renders a saved stream, `--coverage=<path>`
  names the coverage profile, `--badge=<path>` writes a coverage badge SVG.
  To share a base across checkouts, add `--save-baseline="$runs/base.baseline"`
  to the usual live summary on the clean base commit when supported
  (see `versions.md`). Choose a new path outside the checkout. Check the
  file was written even when tests passed. It includes package and case
  names, so keep it private. Only the full event stream can be replayed.
  Local baselines expire with run history. `go tool gotest clean --cache`
  clears that history and unused test binaries across checkouts. Exported
  files remain where you saved them.
- Also: `prepare`, `generate`, `clean`, `version`, `help <cmd>`.

Flags shared by run modes: `--ci` (or env `GOTEST_CI`/`CI`; `0`, `f`, `F`,
`false`, `FALSE` and `False` are falsy, v1.34+; below, `0` and `false`; v1.42+ refuses any other `GOTEST_CI` or `GOTEST_UPDATE_SNAPSHOTS` value with exit 2) — enables the focus guard (committed `F_` prefixes fail
the run) AND makes a missing `MatchSnapshot` baseline fail instead of
being created. `--update-snapshots` rewrites baselines — in CI too, so
never pass it there. `--spec` renders the spec view
instead of default output; `--no-color` strips ANSI codes from it.
Use `--exact=TestCartTestSuite/TestAdd/quantity` with one package to require
a literal Go leaf path. Repeat the flag to require every path to pass.
Copy current names from the stream, including duplicate suffixes such as
`#01`. A positive `-run` that matches nothing normally exits 2.

`--group=<name>` runs only the suites of that `ExclusiveGroup` and
`--skip-group=<name>` leaves them out (both repeatable).
`--compile-parallel=<n>` bounds concurrent compilations (default NumCPU,
halved under `-race`). `--github` emits annotations and the step summary
(on by default in GitHub Actions). `--events-file=<path>`, with `-json` or
in `summary`, also writes the event stream to that file; `--live` (**v1.42+**, with `-json`, or `GOTEST_LIVE=1`) writes each suite's events as they happen instead of when its process ends. `--timeout <dur>` is the global pipeline
deadline (default 15m) and `--setup-timeout <dur>` a flat shared-fixture
setup budget (default: what the fixtures declare, v1.34+) — `0` disables either; `--min <pct>` gates
coverage, `--no-cache` skips the test binary cache and forces a fresh link (`gotest clean --cache`, **v1.38+**, empties it), `--debug` keeps the run's work dir and overlay, and a test run then ends
with one stderr line, `DEBUG: phases: discover=… generate=… compile=… run=…
report=… total=…`; compile overlaps run, so it is part of `run`'s span, not
added to the total.
`--control=stdin` (**v1.37+**, every command that stops on Ctrl-C, and
`audit --run`, v1.42+) reads
`stop` and `force` lines on stdin, a first and a second Ctrl-C; the input's
end is a stop. For a program driving gotest that cannot signal it (Windows);
without the flag stdin is never read, and `--input=-` refuses it.

## Agents gotest recognises

The first variable of this table set as its row says names the agent: the
manifest records it and a text run prints agent output. On v1.42.0 only
`AI_AGENT` and `CLAUDECODE`; v1.42.1 adds Codex; v1.43 adds the rest and
passes over an `AI_AGENT` that says no (before v1.43, `AI_AGENT=0` names
the agent `0`).

| Variable | Value | Agent |
|---|---|---|
| `AI_AGENT` | any but `0`, `false`, `no` or `off` | the value |
| `CLAUDECODE` | `1` | `claude-code` |
| `CODEX_CI` | `1` | `codex` |
| `CODEX_THREAD_ID` | any | `codex` |
| `GEMINI_CLI` | `1` | `gemini-cli` |
| `COPILOT_CLI` | `1` | `copilot-cli` |
| `COPILOT_AGENT` | `1` | `copilot` |
| `OPENCODE` | `1` | `opencode` |
| `CURSOR_AGENT` | any | `cursor` |
| `CLINE_ACTIVE` | `true` | `cline` |

## Benchmarks — `gotest bench` (v1.29+)

`go tool gotest bench ./...` runs `Benchmark*` suite methods (signature
`func (s *X) BenchmarkParse(b *gotest.B)`, or stdlib `*testing.B`) through
the generated wrappers — always serially (it rejects `--parallel`, exit
2), because concurrent benchmarks time contention instead of code.
`-test.benchmem` is on by default.

Writing one: put the measured work inside `for b.Loop() { … }` —
`*gotest.B` has no `N`, timer or `Run` methods (`b.B()` reaches the
`*testing.B` for those; for `Loop`, `ReportAllocs`, `SetBytes`,
`ReportMetric`, `Name`, `Setenv` and `TempDir` call the `*gotest.B` itself
— `t-escape` flags the escape). Setup above the loop is not timed, nor are the suite's
`BeforeEach`/`AfterEach` around each benchmark. Assertions take `b`.
Lint: `bench-loop` (integrity) — the method never calls `b.Loop()`, so
nothing is measured; `bench-wait` — `time.Sleep`/`Eventually`/
`Consistently` inside the loop times the wait; `bench-fixture-io` — a
fixture field read inside the loop times whatever backs the fixture, so
hoist it above. A suite with benchmarks refuses a returning
`BeforeEach`, hooks taking `*testing.T`, and a hook calling `t.T()`
(nil in every hook under a benchmark) without checking it for nil. Flags:

- `--spec` — render the spec view; under GitHub Actions the markdown
  (with delta table) lands in the step summary automatically.
- `--save=<path>` — write this run as a JSON baseline. Bare `--save=`
  (empty value) falls back to `bench.baseline` from `.gotest.yml` and
  errors when neither names a path.
- `--against=<path>` — compare against a saved baseline and render the
  delta table (significant rows only unless `-v`; defaults to
  `bench.baseline`). Significance is Welch-tested, so run with `-count`
  high enough to give it samples. A baseline whose `goos`, `goarch`,
  `goVersion`, `cpu` or `gomaxprocs` differs from the run warns on stderr
  (`WARN: baseline was recorded in a different environment`) and reports the same under
  `envMismatch` in `--json`; the comparison still runs and the exit code
  is unchanged.
- `--gate=<pct>` — exit 1 when the worst significant regression exceeds
  the threshold (needs `--against` or `bench.baseline`, and `-count=4` or
  more: below that the gate exits 2 instead of judging on a rule of
  thumb). Without a gate, a comparison with fewer than 4 samples a side
  still prints; each such row ends in `(n<4, ±20% heuristic)`.
- `--json` — emit ONE versioned report document to stdout instead of
  human output: `schemaVersion` 1, the run's results in baseline shape,
  `deltas` when a comparison ran, `gate` with `breachedKeys` (every
  significant delta above the threshold) when a gate was active, and
  `envMismatch` when the baseline came from elsewhere. Consume this,
  never scrape text.
- Scoping: `-bench` matches the generated `Benchmark<Suite>` wrapper by
  its first slash segment; later segments select methods —
  `-bench='^BenchmarkFooTestSuite$/^BenchmarkParse$'` runs one method.
  `-benchtime=100x|2s` and `-count=<n>` pass through.

Baseline workflow: `bench --save= -count=4` on the trunk build; `bench
--against= --gate=10 -count=4` (or `bench.gate` in `.gotest.yml`) on branches;
promote a new baseline by re-running `--save=` after accepting a change.
In CI, prefer the action's `bench`/`bench-baseline`/`bench-gate`/
`bench-save` inputs (see `ci.md`).

## Fuzzing — `gotest fuzz` (v1.29+)

Suite methods named `Fuzz*` (`func (s *X) FuzzParse(f *gotest.F)`) declare
fuzz targets; inside, `f.Fuzz(func(t *gotest.T, in …) { … })` binds the
callback — any number of arguments after the `*gotest.T`, checked when
gotest generates. Plain `gotest ./...` already replays every
`f.Add` seed and committed corpus entry as regular subtests — reach for
the subcommand only to SPEND TIME SEARCHING for new inputs.
`go test -fuzz` cannot see suite targets (generated wrappers need the
overlay), so the orchestrator runs each `Fuzz<Suite>_<Method>` wrapper as
its own `go test -fuzz` process:

- `go tool gotest fuzz ./...` — fuzz every discovered target. Flags:
  `--for=<dur>` splits an approximate wall-clock budget jobs-aware across
  targets (default 1m; `--for=0` fuzzes
  until interrupted; per-target share floors at 10s; the schedule prints
  up front);
  `--jobs=<n>` (default max(1, GOMAXPROCS/2)) bounds concurrent targets;
  `--target=<FuzzSuite_Method>` fuzzes exactly one wrapper (unmatched
  names error with the available list); `--no-harvest` disables
  table-test seed harvesting for the run. `--for` is the session's only
  clock — the deadline follows it — and `gotest fuzz` refuses `--timeout`.
- Every session ends with one closing line (targets, execs, new
  interesting inputs, crashers); under GitHub Actions it also lands in the
  step summary as a per-target table.
- `go tool gotest fuzz triage ./...` — re-run each on-disk crasher under
  `testdata/fuzz/<Func>/`, print decoded input and cause; exit 1 while
  any still fails.
- `go tool gotest fuzz promote ./...` — splice each crasher into its
  method as a permanent typed `f.Add(...)` seed and delete the file —
  the durable form, especially for struct-typed targets whose corpus
  files are bound to the type's field order (the `fuzz-struct-corpus`
  lint rule flags them). v1.36.1+: only the crashers the latest
  `gotest fuzz` session wrote; an older corpus file is deleted or written
  as a typed `f.Add` seed by hand.

Any non-native argument, in any position, fuzzes through a generated fan
— one engine argument per leaf field. Write typed `f.Add` literals, never
raw `[]byte` seeds (`fuzz-raw-seed`; a wrong-typed seed is rejected at
`f.Fuzz`), keep
targets deterministic (`fuzz-determinism`), give the callback a property
to assert (`fuzz-no-oracle`), and keep per-execution hooks IO-free
(`fuzz-hook-io`).

Machine-readable capture, verified end-to-end:

```sh
go tool gotest -json ./... > events.json
grep -o '"Package":"[^"]*","Test":"[^"]*"' events.json | sort -u > cases.txt
grep -q 'TestProbeTargetTestSuite/TestAddsNumbers' cases.txt
grep -q 'two_plus_two' cases.txt
go tool gotest spec --input events.json > /dev/null
```

**v1.29.1+ census:** after a green `spec`, `summary` or `-json` run, every
suite method the source declares must have a verdict in the event stream.
If one is missing the run exits 2 with `FAIL: census: N declared test(s)
never ran` and the list: a harness that silently dropped a test is not a
passed test but an untrustworthy run. `bench --spec`, `--json`, `--save`
and `--against` runs apply the same rule to declared benchmark methods
(`... declared benchmark(s) never ran`). The census only judges green,
unfiltered runs; `-run`, `-skip`, `-list` and, for bench, `-bench` print
`note: census skipped` instead, and so do `-count=0` and `-h` after `-args`.
The plain text run is censused too (v1.42+), by what each suite process
reported to the runner, else its result line; below v1.42 it never was, so gate CI there on `summary`, `spec`,
`-json` or a capturing `bench` run.

**v1.30+ census bookings:** a unit the census finds missing is also booked
into the event stream as a test that ran and failed, with
`census: declared test never ran` as its output, and its suite and package
fail with it. Every run that writes the event stream carries the booking
(`spec`, `summary`, `-json`, `watch --spec`, `watch -- -json`, a capturing
`bench`), so a stream consumer (the editor's panel included) can name the
method that vanished instead of seeing "all passed" beside exit 2. A run cut
short is not censused: an interrupt exits 130, and a `--timeout` that expires
before the last verdict exits 1 on every command. It prints `FAIL: global
--timeout exceeded after <d> while running: <pkg> <test>` (up to five, then
`… N more`), naming the hung method, or only its suite in a plain text test
run. A suite the deadline stopped fails its package even when every method
it ran passed, and the FAIL line names that suite when no method was still
running (v1.38+); `gotest bench` names the hung benchmark in text and `--json` alike. A
suite that hangs in its `BeforeAll`, or in a package fixture's `BeforeAll`, is
named as the suite. A test whose suite process ended on its own, or that was
still waiting for a `-parallel` slot, is never named. Each one is booked into
the stream as failed with `gotest: --timeout expired while this test was
running` as its output, and its suite and package fail with it. A deadline
that hits during compilation or shared fixture setup, before any suite
process starts, is booked as a failed `global --timeout` package.
