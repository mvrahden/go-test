# Mutation drill

The drill is a test of the tests. gotest runs its own test suites, so a bug
in gotest's core could hide a failure from gotest itself. The checks that
close that loophole (the census, the ring-0 suites and the canary) are only
worth trusting if they demonstrably catch such bugs. `make drill` plants one
deliberate bug at a time and requires those checks to fail.
The checks themselves are described in `ARCHITECTURE.md` under "Testing gotest", and its Glossary defines the terms used here.

## What a run does

`drill.sh` builds the orchestrator (`tests/drill/driver`, code in
`internal/drill`) from the unmodified tree and runs it. The drill requires
Linux 5.3 or later (pidfd support), Go, `patch` and `grep`.
The orchestrator and every supervisor are Linux subreapers, so processes that
fork, detach or leave a process group are still collected when a worker ends.
Neither the supervisor nor its verdict accounting uses the mutated framework.
Each supervisor runs in a session of its own and its worker in another, so a
mutant that signals a process group reaches neither the orchestrator nor
another worker. SIGINT, SIGTERM and SIGHUP, unless ignored, stop the drill; the orchestrator
ignores one sent by a process it started, and names it. A worker or supervisor that dies fails only its own
mutant: the orchestrator kills what it left behind, and the next mutant gets a
fresh worker.

The orchestrator snapshots the current repository, including uncommitted
changes, then builds the judge and reads the selection plan from that snapshot.
The snapshot and the worker trees sit at fixed paths under
`<user cache dir>/gotest/drill/<checkout hash>-<i>-of-<n>/`, the same on every
run of one checkout and shard: Go keys a package's build on its directory, so
a tree at a new path would rebuild every package into the build cache. The
directory is emptied when the drill starts and when it ends. Without a cache
dir it can write, the drill uses `<temp dir>/gotest-drill-<uid>/` instead.
A lock file beside the directory admits one drill per checkout and shard; every
supervisor and worker holds it open too, so a drill killed outright keeps it
until the last process that could still write there has exited. A drill
starts by removing the directories no drill used for 7 days. Each mutant is judged in the worker tree its name hashes to,
whichever mutants are selected, so a rerun finds its builds in the cache; a
worker with no mutants of its own takes the last one of a worker still busy,
from the one with the most expected seconds left.
For each mutant, a worker:

1. restores the snapshot at its fixed source path, creates fresh temporary
   state and empties its gotest cache for child runs (see below);
2. applies the patch with exact context and no fuzz;
3. runs `go build ./...` to retain the whole-source compilation contract;
4. runs only its selected checks using the pristine judge's `-json` pipeline,
   which generates and compiles the actual harness once;
5. rejects any structured `build-fail` event, abnormal process termination or
   empty/malformed event stream, then renders the stream with the pristine
   `summary --input --render-only` command;
6. requires a nonzero judge result and every `Expect:` expression to match the
   rendered log, as a POSIX ERE (`grep -E`).

A worker has an independent wall-clock deadline covering copying, compilation,
execution and rendering. Expiry, missing results, planner failure, cancellation
and failed cleanup fail the drill; none count as a caught mutant. All selected
mutants must have exactly one terminal result. Every supervisor cleans its
remaining descendants before the worker directory is reused.

Only caches keyed on the current sources outlive a mutant: Go's build cache
(`GOCACHE`) and the worker's `cache/cli`, whose binaries the testkit files
under a key from `go list -export` build IDs, the Go settings and the
checkout, and copies to a caller-private executable before running. The worker's `cache/children` (`GOTEST_TEST_CACHE_DIR`)
holds the binary-cache entries of gotest's own child runs. Go does
not validate those, and a mutated CLI writes them, so each mutant starts with
it empty. The pristine judge's cache (`cache/judge`) is written only by the
pristine judge. Marker files, snapshots and other mutable test state are never
reused. The canary does not depend on shared fixture machinery to obtain its CLI.

Workers run without the host's `CI`, `GITHUB_ACTIONS` and `GOTEST_*`
settings, so a mutant gets the same verdict on a CI runner as on a laptop
(under `CI`, for one, a missing snapshot baseline fails by itself).
`GOTEST_SLOW_BUILD_THRESHOLD` alone passes: it describes the machine, not
the checks, and a slow runner slows the judge's builds as much as the host's.
Set very low, it puts the slow-build notice on the stderr of every CLI the
judged checks start. The
bootstrap builds `test2json` into Go's build cache before any worker starts:
Go writes a tool there in place, and a run that resolves it meanwhile cannot
execute it.

The drill exits 0 only when every selected mutant was caught. CI splits it into
six shards, retains each shard's logs and phase timings even on failure, and
then checks with `--check-shards` that the shards split the mutants exactly.

`bash tests/drill/drill.sh <name> ...` selects named mutants; no names selects all.
`bash tests/drill/drill.sh --check-patches` (`make drill-check`) applies no patch and judges none: it names every patch that no longer applies exactly.

| Variable | Meaning |
|---|---|
| `DRILL_JOBS` | Concurrent mutants in this invocation; defaults to half the available CPUs, at least one. It never changes which shard a mutant lands in. |
| `DRILL_SHARD=i/n` | Select one deterministic shard, with `1 <= i <= n`. |
| `DRILL_TIMEOUT` | Independent deadline per mutant in seconds, default 600. |
| `DRILL_LOGS` | Parent for a unique log directory per invocation; the actual path is printed. |
| `DRILL_TIMINGS` | Optional JSON file mapping mutant names to previous elapsed seconds. All shards must read the same file. |
| `DRILL_CHANGED` | A file listing changed paths, one per line, relative to the checkout root. Set, the drill judges only the mutants that change can touch: its own patch, a file it patches, a file in a package that judges it, or the spec file stating a clause it names; a change to the driver, the planner, the testkit or the module's requirements selects all. All shards must read the same list. It cannot be combined with named mutants. |

Historical durations schedule long mutants first and greedily balance projected
shard wall time, accounting for the serial timing-sensitive tail: a shared
mutant counts half its duration, whatever the local CPU count. Unknown mutants
get an estimate of 30 seconds. The assignment reads only the mutant names,
their modes and `DRILL_TIMINGS`, so shards on runners with different CPUs
split one list exactly. Each shard writes the whole assignment to its
`selection-i-of-n.json`; `bash tests/drill/drill.sh --check-shards <dir>`
reads every selection file under `<dir>` and fails unless all shards computed
the same assignment, every shard wrote one selection, and each selected exactly
its part. The output `timings-i-of-n.json` files contain successful
observations; merge their objects to supply the next run's input.
CI reads the committed `tests/drill/timings.json` (a path relative to the
checkout root). `bash tests/drill/timings.sh [run-id ...]` rewrites it from
those files in the given runs' drill artifacts, by default the last three
successful `nightly.yml` runs on main: each mutant's longest observation,
rounded to 0.1s, and only mutants that have a patch.
Every result also records copy, patch, build, judge and render durations. A
`*.phase.json` file identifies the active phase if a worker times out.
Concurrent workers divide the available CPUs through `GOMAXPROCS`, Go's `-p`,
and the judge's compile and dispatch limits. Isolated mutants get the full budget.

The orchestrator's synthetic-process tests do not execute the drill:

```sh
go run ./cmd/gotest ./internal/drill
```

## Mutants and the specs

A patch may carry `Clause: <WHEN> → <THEN>` lines above its diff, naming
the scenario outcomes in [`specs/`](../../specs/README.md) it falsifies: one
WHEN bullet and one of its THEN or AND bullets, joined by ` → `. The THEN is
written as in the spec. The WHEN is spelled as `gotest spec` renders a When
label: `when ` goes in front (`a flag is unknown` reads `when a flag is
unknown`); a WHEN whose first word is `when` in any case reads `when` and the
rest as written (`When the run stops` reads `when the run stops`); a WHEN whose
first word is another connective (`whenever`, `with`, `without`, `given`, `if`,
`unless`, `after`, `before`, `while`, `once`, `on`, `upon`, `as`, `for`,
`during`, `under`, in any case) is written as in the spec. `bash
tests/drill/drill.sh --list-unmutated` prints the clauses no patch names.
Their number may not exceed `tests/drill/unmutated-allow.txt`: a new clause
either gets a mutant or the budget is raised on purpose in the same change. A
conventions suite enforces both, and that every `Clause:` line names a clause
a scenario states; the listing and the suite share one reading
(`internal/speccatalog`), so they cannot disagree about what is unmutated.

A ring-0 twin in `tests/canary`, the same check in plain Go, is required
exactly when the mutant lives in what a test binary links (`pkg/gotest`,
`pkg/gotestruntime`, `internal/gotestgen`): a conformance suite asserts with
that code, so such a mutant is judged without the conformance suites, and
its `Expect:` lines match the twin's output. Any other clause is judged by its
own conformance suite, and the `Expect:` line is that It's failure line as the
judge prints it: `^FAIL .*conformance/<capability> ...`. A `Clause:` line
naming no clause of `specs/` fails the drill.

### What judges a mutant

A mutant runs only what its `Expect:` lines can match. A check left out of
the run cannot match them, so running less never passes for a catch: at
worst it turns one into a failure of the drill.

- An `Expect:` line anchored to a conformance package's `FAIL` line is
  judged by that package, under a `-run` selecting the suites and methods
  holding the `It`s the patch's `Clause:` lines of that capability bind; the
  planner reads them with the judge before any mutant runs, `gotest
  scenarios` binding `specs/` to the unmodified conformance suites. With no
  such `Clause:` line the whole package runs.
- Every other `Expect:` line is judged by the patch's `Judge:` lines, each
  selecting `Judge: <package dir> [<Suite>/<Method>[/<subtest>...] ...]`, the tests named by
  their declarations (`Judge: ./tests/canary CanaryTestSuite/TestLifecycleRunsInOrder`),
  with no test names selecting the whole package. Nested paths use literal subtest names
  as `gotest spec --static --format=json ./tests/conformance/...` lists them, including
  underscores, and run separately to avoid regex cross-products. An explicit `Judge:`
  for a conformance package replaces that package's automatic method selection; a
  nested path the conformance suites do not declare is rejected.
- No check runs by default. The plan refuses an `Expect:` line that names a
  conformance package without starting `^FAIL .*conformance/<capability> `,
  and one that names another check while the patch has no `Judge:` line.
- A mutant whose runs reach a suite whose `SuiteConfig` sets `Exclusive`
  runs alone, after the others: its verdicts
  read the wall clock, so no other mutant may load the machine meanwhile.
  So does a patch with an `Alone: <why>` line, for a check that races the
  clock in a suite that does not declare `Exclusive`.

A conventions suite holds every patch to this reading
(`internal/speccatalog`): each `Judge:` line names a package directory and
tests it declares, and each `Clause:` line a clause `specs/` states.

## Reading a failure

Each mutant ends in one line, `drill  <name>: caught (<seconds>s)` or
`DRILL  <name>: <reason> (<seconds>s)`, and the run in
`drill  <judged>/<selected> mutants judged in <seconds>s`. The reasons:

- `SURVIVED, the guards did not catch it` — the bug went unnoticed. A check
  has a hole; its retained log shows what the run reported. Fix the check,
  not the mutant.
- `patch does not apply, refresh it` — the code the mutant targets has
  changed. Re-create the patch against the current source.
- `mutant does not compile, refresh it` — the patch applies but breaks
  `go build ./...`; the judge would exit 2 on that and hide whether any check
  fired. Re-create the patch.
- `generated judge harness does not compile, refresh it` — the judge's event
  stream carries a `build-fail` event: the patch breaks a test package.
- `caught by the wrong check; no line matches: <expression>` — the run went
  red, but not through the check the patch's `Expect:` lines name. Only the
  first `Expect:` expression that matches no line is named; the rest are not
  checked. The mutant may have landed somewhere else, or the named check lost
  its hold; the retained `<name>.log.plain` shows what the run printed.
- `no Expect: line` — the patch does not name its check.
- `judge emitted no events`, `judge emitted a non-JSON line`,
  `judge emitted an invalid event` — the judge's `-json` stream is empty or
  not a stream of events.
- `judge terminated abnormally (<code>)` — the judge exited other than 0, 1
  or 2, for example on a signal.
- `could not render judge events` — `summary --render-only` failed on the
  stream.
- `independent watchdog deadline exceeded` — the worker outlived
  `DRILL_TIMEOUT`; `<name>.log.phase.json` names the phase it was in.
- `worker cancelled`, `process cleanup failed: <error>`,
  `worker ended by <signal>`,
  `worker or supervisor exited without a valid result`,
  `worker produced no valid terminal result` — the worker or its supervisor
  ended without a verdict of its own.
- `DRILL  <name>: no terminal result` — a selected mutant got no verdict,
  because the drill was stopped from outside, a worker thread failed, or what
  a dead supervisor left behind could not be killed.
- `DRILL  stopped by SIGTERM from pid <pid> (<command>)` — something outside
  the drill stopped it, a `pkill -f` matching `gotest-drill` for one; the
  mutants not judged yet print `no terminal result`.
- `drill  ignored SIGTERM from pid <pid>, a process under judgment` — a
  mutant signalled the orchestrator; the drill goes on, and the mutant is
  judged by its own result.

A failure before any mutant runs prints one line and exits 1:

- `DRILL  could not build the drill driver` — `drill.sh` could not build the
  orchestrator; `go build` printed why.
- `DRILL  could not build gotest; see bootstrap.log` (or `clauses`,
  `test2json`) — the unmodified tree does not build.
- `DRILL  could not read judge plan; see plan.tsv and bootstrap.log` — a
  patch header cannot be judged as it stands. `plan.tsv` holds a
  `bad<TAB><name><TAB><reason>` line for each problem, such as
  `Clause line names no clause of specs/: <clause>` (a `Clause:` line quotes
  a sentence no scenario states), `the conformance suites declare no selected
  behavior: <path>` (a nested `Judge:` path names no subtest), `./<dir> declares no <Suite>/<Method>` (a
  `Judge:` line names a test that is not there; a renamed check needs its
  `Judge:` lines renamed with it), `Alone: line gives no reason` or
  `no Expect: line, name the check that must catch it`. With no such line,
  the planner could not read the conformance suites: `bootstrap.log` names
  the `gotest scenarios` or `gotest spec --static` run that failed.
- `DRILL  another drill is running on <checkout> as shard <i>/<n> (lock <file>); wait for it or stop it`
  — a drill on the same checkout and shard, or a process a killed one left,
  holds the scratch directory.
- `DRILL  cannot lock <file>: its filesystem cannot lock files (...)` — the
  cache dir is on NFS without locks, virtiofs or 9p; point `XDG_CACHE_HOME`
  at a local disk.
- `DRILL  no mutant named <name>`, `DRILL  a mutant was selected more than once`,
  or a complaint about `DRILL_JOBS`, `DRILL_SHARD`, `DRILL_TIMEOUT` or
  `DRILL_TIMINGS` — the command line or environment is wrong.

`--check-shards` prints `drill  <n> shards agree on one assignment`, or
`DRILL  shards computed different assignments`,
`DRILL  expected one selection per shard 1..<n>, got <shards>`,
`DRILL  shard <i> selected other mutants than its assignment names`,
`DRILL  no selection files` or `DRILL  unreadable selection file` when the
shards of one run do not add up to every mutant exactly once.

## The mutants

| Patch | Bug it plants | Check that must catch it |
|---|---|---|
| `assert-always-passes` | `CheckEqual` reports success for every input | ring-0 assert suite: its raw checks see the wrong verdict string |
| `bench-json-drops-failures` | `bench --json` leaves out what a failed benchmark printed | bench conformance: the report's failures name the panicking benchmark with its message |
| `bench-panic-skips-afterall` | the generated benchmark wrapper no longer recovers a panic | canary: the panicking benchmark fixture reports no result for the benchmark after it, and neither AfterAll runs |
| `bench-panic-taken-for-skip` | a benchmark's recovered panic skips the benchmark instead of failing it | canary: the panicking benchmark fixture's run exits 0 instead of 1 |
| `bench-stderr-dropped` | a plain bench run never prints a benchmark suite's stderr | lifecycle conformance: the panic and its stack are missing from stderr |
| `body-starts-after-a-hook-overran` | a method's body starts after its `BeforeEach` overran the `Timeout` | canary: the body of the suite whose `BeforeEach` waits on its context runs |
| `callsite-drops-dotted-element-modules` | under `-trimpath` a module whose path has a dot only after its first element is not counted among the build's modules, so it reads as the standard library | conformance: a helper's failure in `corp/tools.v2` does not name both lines |
| `callsite-reads-escaped-root-package` | under `-trimpath` the `%2e` the linker writes for a dot in the last path element is not read back, so a module's root package reads as the standard library | conformance: a helper's failure in `corp/tools.v2` does not name both lines |
| `contains-lossy-number-hinted` | a number that the element type cannot hold exactly (`3.7` for an `[]int`, `300` for an `[]int8`) is told to convert, which would truncate or wrap it | ring-0 predicates suite |
| `contains-text-needle-unhinted` | a rune, byte or `[]byte` needle for a string is refused without naming the string type to convert it to | ring-0 predicates suite |
| `contains-wrapped-sign-hinted` | a number whose conversion wraps its sign both ways (`-1` for a `[]uint`) is told to convert | ring-0 predicates suite |
| `each-method-t-reported-as-a-goexit` | a row that skips or fails the method's own T is reported as leaving through Goexit without a verdict | canary: the eachskip method that skips in a row fails, saying its row left without a verdict |
| `each-row-deadline-t-stops` | `NewTWithDeadline` on an Each row's `T` gives a `T` whose failing assertion ends the method | canary: the eachfailing row stops at its failure on its deadline `T` |
| `each-row-failnow-goes-on` | `FailNow` on an Each row's `T` only marks the row failed and returns | canary: the eachfailing row after one that called FailNow runs |
| `each-row-failure-stops-the-row` | a failing assertion on an Each row's `T` ends the method | canary: the eachfailing row's second failure is missing, and the row after a failing one never runs |
| `each-row-failure-swallowed` | a failing assertion on an Each row's `T` returns without reporting | canary: the eachfailing rows pass, against the golden list |
| `each-row-t-passed-into-its` | `It` on an Each row's `T` hands its body a `T` that goes on past a failure | canary: the eachfailing It goes on past its failure |
| `each-rows-not-soft` | an Each row's `T` is fatal, so a failing row ends the method | canary: the eachfailing row after the failing one never runs |
| `empty-always-true` | `IsEmpty` reports every value as empty | ring-0 predicates suite, and the canary's `Empty` row |
| `notempty-pointer-to-a-number-passes` | `IsEmptyable` takes every pointer as one that can be empty, so `NotEmpty` on a pointer to a number is a nil check | ring-0 predicates suite |
| `noerror-error-method-panics` | `ErrorText` reads `<nil>` for an error whose `Error` method panicked, naming neither its type nor the panic | ring-0 predicates suite |
| `elementsmatch-unhashable-panics` | `CheckElementsMatch` passes lists whose elements `==` cannot compare | ring-0 predicates suite |
| `elementsmatch-matches-nan` | `CheckElementsMatch` passes lists holding a NaN, which matches nothing | ring-0 predicates suite |
| `fail-is-noop` | `fail()` in `pkg/gotest` records nothing | canary: the fixtures that must fail stay green |
| `failfast-drops-the-skipped` | a FailFast suite drops the methods it did not run instead of reporting them | canary: the FailFast fixture's later methods have no skip verdict |
| `failfast-reads-before-cleanup` | a parallel FailFast method's verdict is read before its cleanups ran | canary: both methods of the cleanup-failing FailFast fixture run under `-parallel=1` |
| `failfast-skip-located-in-runtime` | a FailFast skip is located in the runtime's `methods.go` | canary: the FailFast fixture's skips name a runtime file |
| `failfast-trips-before-a-failure` | a FailFast suite trips before any method failed, so its first method is skipped | canary: the FailFast fixture's run exits 0 and its first method has no fail verdict |
| `failfast-trips-on-the-suite` | FailFast trips on a failure the suite recorded before its methods | canary: the soft-failing FailFast fixture's second method is not run |
| `fixture-afterall-goexit-passes` | a fixture `AfterAll` that left through `runtime.Goexit` counts as a clean teardown | ring-0 runtime suite |
| `fixture-beforeall-goexit-passes` | a fixture `BeforeAll` that left through `runtime.Goexit` comes up without an error | ring-0 runtime suite |
| `fixture-aftereach-context-unbounded` | a fixture's `AfterEach` gets `context.Background()`, so the method's declared Timeout does not end it | ring-0 lifetimes suite |
| `fixture-aftereach-ended-by-the-default-deadline` | a fixture's `AfterEach` gets a context the default deadline ends, so a release that honours it fails a suite that declares no Timeout | ring-0 lifetimes suite |
| `fixture-aftereach-only-never-runs` | a fixture with only an `AfterEach` never runs it | canary: the fixtureorder `AfterEach` ahead of the failed `BeforeEach` does not run |
| `fixture-aftereach-only-runs-out-of-turn` | a fixture with only an `AfterEach` runs it whether or not its turn came | canary: the fixtureorder `AfterEach` behind the failed `BeforeEach` runs |
| `fixture-aftereach-reported-in-runtime` | an error a fixture's `AfterEach` returns is located in the runtime's `methods.go` | canary: the fixtureafterfail failure names a runtime file, not the hook's |
| `fixture-aftereach-without-before` | a fixture's `AfterEach` runs for a method whose fixture `BeforeEach` failed | canary: the fixturehookfail markers show an `AfterEach` after the failed `BeforeEach` |
| `fixture-setup-located-in-runtime` | a failed fixture `BeforeAll` is reported with `tb.Fatalf`, located in the runtime's `hold.go` | lifecycle: the edges setup failure names `hold.go:` |
| `fixture-teardown-error-left-on-stderr` | a failed fixture `AfterAll` is reported as a bare `fixture teardown failed`, its error only on stderr | lifecycle: the edges teardown line names no fixture, hook or error |
| `fixture-beforeeach-after-a-fixture-overran` | a fixture's `BeforeEach` starts after an earlier fixture's overran the `Timeout` | canary: the hookoverrun later fixture's `BeforeEach` runs |
| `fixture-beforeeach-context-unbounded` | a fixture's `BeforeEach` gets a context the `Timeout` never ends | canary: the waiting fixture gives up instead of seeing its context end |
| `fixture-hook-elsewhere-joined-onto-the-suite` | a hook declared in another directory is recorded by its base name, so `-fullpath` joins it onto the suite's directory | canary: the fixtureelsewhere `-fullpath` failure names a file that does not exist |
| `fixture-hook-elsewhere-unlocated` | a hook of a fixture another package declares is left unlocated | canary: the fixtureelsewhere remote failure is unlocated |
| `fixture-beforeall-unlocated` | the generator leaves a package fixture's `BeforeAll` unlocated | gotestgen: the hook locations test misses where `LocalFixture.BeforeAll` is declared |
| `fixture-afterall-unlocated` | the generator leaves a package fixture's `AfterAll` unlocated | gotestgen: the hook locations test misses where `LocalFixture.AfterAll` is declared |
| `fixture-report-in-runtime` | an error a fixture's `BeforeEach` returns is located in the runtime's `methods.go` | canary: the fixturehookfail failure names a runtime file, not the hook's |
| `focus-ci-guard-tests-only` | `--ci` checks only test methods for the `F_` prefix, so a focused benchmark or fuzz method passes | cli conformance: `--ci` fails a run whose only focused method is a benchmark or a fuzz target |
| `fuzz-panic-discarded-by-aftereach` | a fuzz execution's AfterEach runs in the panic's unwinding, so its fatal assertion discards the panic | canary: the hookpanics fuzz execution's panic is never reported |
| `go-goexit-unexplained` | a goroutine that left through `runtime.Goexit` with no verdict fails the method without saying why | canary: no failure of the goroutines fixture names the Goexit |
| `go-skip-reported-as-a-failure` | a goroutine that skipped the test fails the method at the wait | canary: the goroutines fixture's skipping method fails |
| `go-wait-outside-the-method-timeout` | the wait on a `gotest.Go` goroutine among the method's cleanups is held to no `Timeout` | lifecycle holds suite: the lingering goroutine's method passes |
| `method-cleanups-held-to-the-timeout` | the method's watch runs through all its cleanups, so a helper's slow cleanup fails it, named as a `gotest.Go` wait | lifecycle holds suite: the slow-cleanup method fails |
| `harness-drops-methods` | the shared suite-methods template omits the first method of each suite | census: declared methods have no verdict, exercised by the canary's passing fixture |
| `bubble-on-the-real-clock` | `gotest.Bubble` runs its callback on the test's own T, outside a bubble | canary: the bubble fixture's hour of backoff fails and its `Eventually` does not fail after an hour of fake time |
| `bubble-assertions-uncounted` | the bubble's T counts its assertions for no test | canary: the bubble leaf that asserts only inside its bubble reports 0 |
| `bubble-failure-located-in-gotest` | a bubble's T marks gotest's frames on itself, not on the parent its failures are located by | canary: the bubble fixture's failure names a gotest file |
| `bubble-row-failure-ends-the-method` | a failing bubble on an `Each` row's T ends the method | canary: the bubble fixture's row after the failing one has no verdict |
| `settle-waits-for-nothing` | `Settle` returns without waiting for the bubble's goroutines | canary: the bubble fixture reads the goroutine's value before it is written |
| `bubble-runs-an-it` | an `It` on a bubble's T is not refused, so testing's own panic names `t.Run` | canary: the bubble fixture's `It` does not say a bubble runs no subtest |
| `bubble-parallel-panics` | testing's panic for `Parallel` in a bubble is carried out as a panic | canary: the bubble fixture's `Parallel` does not say it cannot run in a bubble |
| `bubble-takes-the-tests-own-t` | the method's own T is not refused inside its bubble | canary: the bubble fixture's method that asks its own T for its Context passes |
| `bubble-deadlock-unlisted` | a deadlocked bubble's failure lists no goroutine | canary: the bubble fixture's deadlock names no blocked line |
| `settle-outside-a-bubble-unrefused` | `Settle` on a T outside a bubble reaches synctest's own panic | canary: the bubble fixture's `Settle` outside a bubble does not say it runs only in one |
| `bubble-abandoned-silently` | a bubble abandoned at the test's deadline fails nothing of its own | canary: the bubble fixture's blocked bubble does not say it was abandoned |
| `bench-harness-drops-methods` | the bench template omits the first benchmark of each suite | bench census, exercised by the canary's benchmark fixture |
| `fuzz-harness-drops-target` | the fuzz template omits the first fuzz target of each suite | canary: the fuzzing fixture's golden list (the fixture is red, so the census stands down) |
| `exit-code-zero` | `WorstExitCode` always returns 0 | canary: exit codes differ from the golden list |
| `hex-row-start-named` | a hunk in a hex rendering names the start of its row, not the byte that differs | ring-0 equal suite |
| `hooks-calling-t-alias-unfollowed` | a hook's `t.T()` through a local alias of `t` (`tt := t`) is not seen | cli conformance: the alias row of the suites reaching `t.T()` other than by a plain call is accepted |
| `hooks-calling-t-fuzz-each-refused` | a fuzz suite's `BeforeEach` and `AfterEach` are refused for calling `t.T()`, which is real there | cli conformance: the fuzz suite whose per-input hooks call `t.T()` exits 2 instead of running |
| `hooks-calling-t-guard-ignored` | a `t.T()` checked for nil before use is refused like an unchecked one | cli conformance: the fuzz suite with guarded hooks exits 2 instead of running |
| `hooks-calling-t-named-last-first` | the error for hooks calling `t.T()` lists them last first and is located at the last | cli conformance: the fuzz row's error names the hooks out of source order |
| `late-goroutine-left-unwaited` | the drain waits once for what BeforeAll registered, so a goroutine started meanwhile is never waited for | canary: the setupwaits late suite passes and its panic is lost |
| `list-pattern-left-unchecked` | a `-list` pattern is not checked before the run, so each package's binary refuses it in turn | cli conformance: the pattern is not refused with exit 2 |
| `long-rendering-cut` | two long single-line renderings are shown cut at 160 bytes, hiding a difference past the cut | ring-0 equal suite |
| `long-unended-line-unmarked` | a long changed last line without a final newline is shown around its difference but without the `\ No newline at end of file` marker | ring-0 equal suite |
| `method-panic-discarded-by-aftereach` | `gotestruntime.AfterEach` runs AfterEach in the panic's unwinding, so its fatal assertion discards the panic | canary: the hookpanics test method's panic is never reported |
| `method-panic-carries-a-second-stack` | `gotestruntime.AfterEach` re-raises a method's panic with a stack of its own beside the runtime's traceback, and names no line | ring-0 panic-site suite |
| `method-panic-recovered` | the method loop swallows a method's panic | canary: the panicking method passes and its sibling runs to the end |
| `overrun-names-no-phase` | an overrun's verdict does not name the hook that overran | canary: the slow fixture's verdict does not name its `BeforeEach` |
| `setup-waits-unwatched` | the wait on BeforeAll's goroutines is not held to the SetupTimeout | canary: the setupwaits slow suite gets no SetupTimeout verdict |
| `shared-fixture-each-hooks-accepted` | a shared fixture another package declares with a `BeforeEach` passes generation, and the hook never runs | cli conformance: the cross-package shared fixture row exits 0 instead of 2 |
| `suite-afterall-goexit-passes` | a suite `AfterAll` that left through `runtime.Goexit` without a verdict passes | lifecycle holds suite: the Goexit AfterAll suite exits 0 |
| `suite-beforeeach-after-a-fixture-overran` | the suite's `BeforeEach` runs after a fixture's `BeforeEach` overran the `Timeout` | canary: the slow fixture's suite marks its `BeforeEach` |
| `testing-t-hook-misses-the-setup-waits` | `gotest.Go` finds the suite's waits only through the T's context, so a T wrapped around a `*testing.T` hook waits as a plain cleanup, not held to the SetupTimeout | canary: the setupwaits `*testing.T` slow suite gets no SetupTimeout verdict |
| `timeout-scale-any-value` | a `GOTEST_TIMEOUT_SCALE` that is no number runs the suites unscaled instead of failing them | canary: the `fast` run's methods run instead of failing their suites |
| `timeout-scale-ignored` | `GOTEST_TIMEOUT_SCALE` multiplies no budget | canary: a 1.5s method and fixture fail their 1s budgets, and the overruns name 1s |
| `timeout-scale-inherited` | the scale stays in the environment of the processes the tests start | canary: the method reading the environment fails |
| `timeout-scale-misses-the-headroom` | the shared fixture process adds the unscaled 30s to its teardown budget under `GOTEST_TIMEOUT_SCALE` | canary: under 0.1 the hung release is force-killed after 32s, not 5s |
| `timeout-scale-misses-the-setup-floor` | the runner waits the unscaled 30s for a fixture process that reported no budget | lifecycle conformance: under 0.1 the quiet process reports at 5s and the run passes |
| `timeout-scale-misses-the-suite-headroom` | a suite process adds the unscaled 30s to the teardown budget it reports under `GOTEST_TIMEOUT_SCALE` | canary: under 0.1 the stopped suite lingers its 20s, not killed after 3.2s |
| `budget-reported-after-the-setup` | a suite process reports its teardown budget only once its fixtures are up, so a stop during their setup meets the fallbacks | canary: under 0.1 the suite frozen in its setup is not killed at its 5.1s budget, and the one whose setup hangs does not give up within it |
| `timeout-scale-misses-the-unreported-teardown` | the runner gives a process that reported no teardown budget the unscaled 2m | runner: under 0.1 the wait is 2m, not 12s |
| `timeout-watches-nothing` | a suite's `Timeout` holds nothing to a budget | canary: the slow-hook fixtures' methods pass instead of failing their budget |
| `tree-fail-is-pass` | `BuildTree` classifies `fail` events as `pass` | ring-0 tree suite (the canary reads raw events, not the tree) |
| `branch-keeps-a-pass-over-a-failure` | a suite whose own line says pass stays passed above a failed method | spec conformance: the composed stream's suite renders unlike the one go test failed |
| `failed-branch-counted-as-its-own` | a branch failed by a failure beneath it counts as a failure of its own | spec conformance: the composed stream counts two failures |
| `first-verdict-of-a-test-stands` | a test keeps the first verdict a stream holds for it | spec conformance: the method that failed in the later run reads passed |
| `package-keeps-only-its-later-verdict` | a package that failed on its own reads passed once a later run of it passed | spec conformance: the crashed package's stream counts no failed package |
| `replay-exit-ignores-the-result` | a replay exits by the verdicts alone, whatever code the run closed its stream with | cli conformance: the vacuous-only run's stream replays 0, the stopped run's 1 |
| `replay-exit-trusts-the-result-alone` | a replay of a stream without a closing result exits 0 over a failed test | cli conformance: go test's failed stream replays 0 |
| `replay-keeps-only-the-later-run` | a test that failed reads passed once a later run of it passed | spec conformance: the failed run's method, suite and package read passed |
| `stream-ends-as-its-last-run` | a stream of several closed runs reads by the last one's exit code | cli conformance: a failed run followed by a passed one replays 0 and names exit code 0 |
| `testresult-exits-as-the-run` | `--format=intoto-test-result` exits with the run's code | cli conformance: the predicate of a failed run exits 1 |
| `unclosed-run-replays-by-its-tree` | a run that never closed its stream replays as a whole one | cli conformance: the unclosed stream exits 0 |
| `declared-node-shown-as-passed` | `--declared` gives a declared node the stream did not report a pass | spec conformance: the left-out method's rows carry a verdict |
| `not-run-uncounted` | the behaviors without a verdict are not counted as not run | spec conformance: the declared package counts 0 not run, and a behavior that started without a verdict counts nowhere |
| `no-verdict-row-timed` | the terminal spec times a behavior that started and reported no verdict | spec conformance: the row reads `○ DeleteUser` instead of NOT RUN |
| `excluded-read-as-not-run` | a method the X_ prefix excludes reads as not run under `--declared` | spec conformance: the parked method has no skip verdict |
| `observed-rows-dropped` | `--declared` drops the rows only the stream names | spec conformance: the method over a table that is no literal has no rows |
| `hidden-hook-failure` | `--hide` keeps a branch only for a row shown beneath it | spec conformance: the suite whose AfterAll failed vanishes under `--hide=pass` |
| `hidden-package-kept` | `--hide` keeps a package none of whose rows is shown | spec conformance: the green run's package stays in the document |
| `hide-under-static-accepted` | `--hide` is accepted beside `--static` | spec conformance: the static run exits 0 instead of 2 |
| `hiding-recounts` | the trailer and each package's stats count only the rows `--hide` shows | spec conformance: the hidden passes are missing from the counts |
| `match-case-sensitive` | `--match` compares the label in the case it was typed | spec conformance: the uppercase search finds no behavior |
| `only-position-unchecked` | `--only` renders nothing instead of refusing a position the stream does not hold | spec conformance: the pick exits 0 instead of 2 |
| `match-header-unnamed` | the header leaves out the search it was made with | spec conformance: the Markdown header lacks `search "…"` |
| `only-keeps-the-whole-package` | `--only` names a node and renders the whole package | spec conformance: the picked package shows the rows of the node's neighbours |
| `only-position-ignores-hide` | `--only` counts positions among all children, hidden rows included | spec conformance: the position under `--hide` picks another node |
| `finding-without-extent` | a lint finding ends where it starts | lint conformance: the call's and the signature's findings end at their posn |
| `runlevel-start-unmarked` | the start line of a package the run books for itself carries no RunLevel | cli conformance: the shared fixtures package's start line is unmarked |
| `runlevel-package-unread` | the spec tree drops the RunLevel its events carry | cli conformance: the spec document does not mark the shared fixtures package |
| `discover-lists-the-run-set` | discover lists the methods a run would select, not the ones the source declares | discovery conformance: the excluded and unfocused methods are listed |
| `skipped-branch-rows-not-run` | under `--declared`, the rows of a suite the run skipped read as not run | spec conformance: the guarded suite's rows have no skip verdict |
| `hidden-package-dropped` | the JSON document drops a package whose rows `--hide` leaves out, with its stats | spec conformance: the green run's packages vanish from the document |
| `package-failure-shown-under-hide` | the JSON document keeps a package's own failure output under `--hide=fail` | spec conformance: the build failure's output stays in the document |
| `it-skips-body` | `gotest.T.It` opens the subtest and never runs its closure | canary: the behavior rows under every `It` vanish from the golden list |
| `run-failure-stays-on-stderr` | `bookRunFailure` books a run-level failure only into the captured stream, never the live `-json` one | canary: the `teardownfailing` fixture's `fail` row for the synthetic package vanishes from the golden list |
| `guard-after-fixtures` | the suite frame holds its fixtures before the guard runs | canary: the `guardskip` fixture's failing fixture turns a run its guard should leave green red, so its golden rows differ |
| `snapshot-always-matches` | `MatchSnapshot` never reports a differing value | canary: the `snapshotting` fixture's `fail` row vanishes from the golden list |
| `exclusive-runs-in-bulk` | the dispatcher never defers an Exclusive suite past the bulk | canary: the `exclusive` fixture's window stamps overlap |
| `group-streams-with-the-default` | a named group's suites stream with the default group's | lifecycle conformance: an e2e suite runs beside a default suite |
| `group-bulk-one-at-a-time` | a later group runs its suites one after another | lifecycle conformance: two 1s e2e suites do not overlap |
| `group-exclusive-in-the-bulk` | a named group's Exclusive suites run beside its other suites | lifecycle conformance: the e2e Exclusive suite starts before the others end |
| `group-fixture-up-front` | every shared fixture starts up front, a later group's included | lifecycle conformance: the e2e fixture is up before the default group ends |
| `exclusive-wait-unsaid` | a run that waits for another run's exclusive scope says nothing of it | lifecycle conformance: the waiting run's stderr has no wait line naming the holder's pid |
| `exclusive-lock-ignored` | no run ever takes an exclusive scope's lock | lifecycle conformance: the second run's Exclusive suite starts while the first run's holds |
| `exclusive-group-shares-the-default` | a named group's lock is the default group's | lifecycle conformance: the run's default Exclusive suite waits for another run's e2e group |
| `exclusive-scope-held-through-the-run` | a run keeps a scope's lock until it ends, not until the scope ends | lifecycle conformance: a third run's Exclusive suite waits while the second waits for e2e |
| `exclusive-group-unheld` | a named group takes no lock across runs | lifecycle conformance: the second run's e2e suite starts while the first run's holds |
| `exclusive-wait-ignores-stop` | a wait for another run's lock outlasts a stop | lifecycle conformance: the interrupted run does not exit 130 while the other run holds |
| `record-lock-waits-in-silence` | a run waiting for the record lock never says so | lifecycle conformance: the waiting run's stderr never names the record lock |
| `record-lock-gives-up-after-its-notice` | a run stops waiting for the record lock once it has said that it waits | lifecycle conformance: the run ends unrecorded although the lock was released |
| `record-lock-wait-outlasts-a-stop` | a wait for the record lock outlasts a stop signal | lifecycle conformance: the interrupted run is still waiting when the holder is asked |
| `stopped-record-wait-writes-unlocked` | a run stopped while it waits for the record lock writes its record without the lock | lifecycle conformance: the interrupted run rewrites last.json |
| `exclusive-timeout-unnamed` | a `--timeout` that passes during a wait does not say the run waited | lifecycle conformance: the failure lacks "waited for another gotest run" |
| `exclusive-off-switch-ignored` | `GOTEST_EXCLUSIVE_LOCK=0` leaves the lock on | lifecycle conformance: the run with the lock off waits for the other run |
| `exclusive-held-not-inherited` | a run a suite starts ignores the locks its parent holds for it | lifecycle conformance: the nested run waits for its parent until the suite's budget ends |
| `teardown-error-dropped-after-setup-failure` | a shared fixture's `AfterAll` that failed while a sibling's setup failure claimed the process's exit status passes unreported | fixtures conformance: the run fails on the teardown as well, reporting that `AfterAll`'s error |
| `shared-teardown-reads-stderr` | a line a shared fixture writes that reads like an `AfterAll` failure fails the teardown | fixtures conformance: the run passes |
| `teardown-reports-dropped-from-the-verdict` | a teardown error goes out without the `AfterAll` reports that say why | teardown verdict unit test: a teardown error comes back without the reports |
| `bench-gate-passes-on-nothing` | a bench gate with no benchmark in both the baseline and the run passes | canary: the gate against a foreign baseline exits 0 instead of 1 |
| `bench-unmatched-dropped` | a bench comparison reports no benchmark as missing or added | canary: the report against a foreign baseline lists no missing benchmark |
| `bench-same-file-accepted` | `bench --save` and `--against` on one file compare the run against itself | canary: the same file for both is not refused with exit 2 |
| `bench-gate-judges-without-samples` | a bench gate judges a run with fewer than 4 samples a side | canary: a gate without `-count` is not refused with exit 2 |
| `bench-gate-refuses-enough-samples` | a bench gate refuses a run with exactly 4 samples a side | canary: the gate against a foreign baseline exits 2 instead of 1 |
| `bench-heuristic-mark-dropped` | a delta row judged by the ±20% rule of thumb is not marked as one | ring-0 render suite: the heuristic row lacks its mark |
| `bench-gate-zero-judges` | `--gate=0` arms a gate instead of disabling it | canary: a zero gate without `-count` is refused with exit 2 |
| `bench-verbose-behind-args` | the `-v` a bench run adds lands behind the user's `-args` | canary: a bench run with words after `-args` fails on the binary's flag parsing |
| `bool-false-reads-true` | a boolean flag given any explicit value, `=false` included, reads as true | cli conformance: `--ci=false` does not let a focused run pass |
| `foreign-flag-accepted` | a command takes a gotest flag another command owns | cli conformance: `clean --debug` is not refused with exit 2 |
| `flags-after-dashdash-dropped` | the flags after a bare `--` never reach the test binary | cli conformance: the binary's own check fails after `--` |
| `exec-command-left-in-build-flags` | `-exec <cmd>` lifts the command but leaves it among the build flags | cli conformance: a run under `-exec env` fails |
| `run-flag-table-kept-by-hand` | a flag the testing package declares is left out of the run flags | cli conformance: the run given -artifacts exits 2 as an unknown flag |
| `run-flag-unknown-to-testing-taken` | a flag the testing package does not declare is kept among the run flags | cli conformance: the run given -mutexprofilerate reaches the test binary and exits 1 |
| `spaced-coverprofile-missed` | `-coverprofile <file>` is not read as the run's profile | cli conformance: summary prints no coverage for the spaced spelling |
| `spec-skips-stdlib-note` | spec runs without noting the stdlib tests it left to go test | cli conformance: spec's stderr lacks the stdlib note |
| `color-codes-into-pipe` | color follows only `--no-color` and `NO_COLOR`, never the terminal | cli conformance: summary into a pipe prints color codes |
| `json-summary-annotated` | summary writes GitHub annotations after a JSON document too | cli conformance: the JSON summary inside GitHub Actions carries `::error` |
| `group-line-dropped` | the terminal summary prints no line for a named group | cli conformance: no `group e2e: …, run apart` line |
| `group-json-entry-dropped` | the JSON summary carries no groups entry | cli conformance: the document has no group |
| `group-markdown-lines-dropped` | the Markdown and GitHub step summaries list no named group | cli conformance: no `- group e2e: …, run apart` line in either |
| `summary-accepts-json-flag` | summary takes `-json` beside its terminal format | cli conformance: `summary -json` is not refused with exit 2 |
| `misspelled-command-runs` | a word one edit from a subcommand is not suggested | cli conformance: `sumary` runs instead of suggesting `summary` |
| `config-loaded-before-version` | `.gotest.yml` is loaded before version and help | cli conformance: version exits 2 under a config that does not parse |
| `scaffold-absolute-path-read-as-relative` | scaffold reads every file path relative to the working directory | cli conformance: an absolute path is not scaffolded beside the file |
| `beforeall-goroutine-waited-before-afterall` | the waits of goroutines BeforeAll started run before AfterAll | canary: the server suite deadlocks until go test's alarm instead of passing |
| `beforeall-resources-undone-before-afterall` | the AfterAll cleanup is registered before BeforeAll runs, so BeforeAll's temp dir and Setenv are undone first | ring-0 lifetimes suite |
| `beforeall-context-ends-at-the-setuptimeout` | BeforeAll's context keeps its SetupTimeout deadline after BeforeAll returned and ends mid-suite | ring-0 lifetimes suite |
| `beforeall-context-outlives-the-methods` | BeforeAll's context ignores the end of the suite's methods and is still live in AfterAll | ring-0 lifetimes suite |
| `beforeall-context-never-ends-in-setup` | BeforeAll's context is not ended at the SetupTimeout while BeforeAll waits on it | ring-0 lifetimes suite |
| `bench-skip-ignored` | a bench run plans and dispatches the benchmark suites `-skip` names | fixtures conformance: the fixture of the benchmark suite `-skip` names still starts |
| `bytes-one-per-line` | a byte slice that is not text renders one byte per line | ring-0 equal suite |
| `bytes-text-as-hex` | a byte slice of text renders as hex, so its lines are not diffed as text | ring-0 equal suite |
| `callsite-ignores-required-modules` | under `-trimpath` a dotless module the build requires is judged by import path alone, so it reads as the standard library | conformance: a behavior another dotless module declares does not name both lines |
| `callsite-ignores-the-main-module` | under `-trimpath` the main module's packages are judged by import path alone, so a dotless module reads as the standard library | canary: a helper's failure in a dotless module does not name both lines |
| `contains-convert-hint-dropped` | a number of another numeric type is refused without naming the type to convert it to | ring-0 predicates suite |
| `contains-interface-needle-unchecked` | any needle is taken for a slice of an interface type, one that does not implement it included | ring-0 predicates suite |
| `contains-named-kinds-refused` | `Contains` refuses a haystack of a named string type | canary: the passing fixture's typed-arguments method fails |
| `contains-nil-element-accepted` | a nil needle is looked up as the zero element of an `int` slice | ring-0 predicates suite |
| `contains-nil-element-never-found` | a nil needle is never found in a slice whose elements can be nil | ring-0 predicates suite |
| `contains-nil-substring-unguarded` | a nil needle for a string is reported absent, not refused, so `NotContains` passes | ring-0 predicates suite |
| `contains-nil-key-never-found` | a nil needle is never found in a map whose keys can be nil | ring-0 predicates suite |
| `contains-nil-key-read-as-zero-key` | a nil needle is looked up as the zero key of a map whose keys cannot be nil | ring-0 predicates suite |
| `contains-type-guard-silent` | a slice needle of a type the slice cannot hold is reported absent, not refused | canary: no failure message names both types |
| `contains-unhashable-key-looked-up` | a needle that is not comparable is looked up in a map, which panics | ring-0 predicates suite |
| `cut-difference-unnamed` | renderings cut before they differ do not name where the values differ | ring-0 equal suite |
| `cut-difference-values-unshown` | renderings cut before they differ name the path but not the two values there | ring-0 equal suite |
| `deadline-from-testing-context` | NewTWithDeadline derives from testing's context, not the suite's | canary: the tighter T outlives the suite's deadline |
| `deleted-element-misaligned` | a deleted element is marked from its middle into the next one's | ring-0 equal suite |
| `depth-unnamed` | lines deeper than the indented levels do not name their depth | ring-0 format suite |
| `derived-t-drops-the-setup-waits` | `gotest.Go` looks the suite's waits up by the T's `testing.TB` alone, so a `When`, `It` or `Each` T of BeforeAll's waits as a cleanup before AfterAll | canary: the setupwaits fixture's derived-T suite does not pass |
| `diff-dropped` | `Equal` on multi-line values shows no diff | canary: no failure message carries the diff heading |
| `diff-file-headers-kept` | the diff keeps a file diff's `---`/`+++` headers above its hunks | ring-0 equal suite |
| `diff-final-newline-hidden` | the diff ends both sides in a newline, so a final newline only one side has shows no change | ring-0 equal suite |
| `each-break-ignored` | `Each` goes on to the next row after the loop body broke, so Go panics on the next yield | canary: the each-break fixture's method fails and never reaches the marker after the loop |
| `each-rows-share-the-method-verdict` | an Each row's assertions report on the method, not the row's subtest | canary: the failing and the skipping rows pass on their own, and the row verdicts of the golden list are off |
| `erroras-type-unnamed` | `ErrorAs` does not name the type it expected | canary: no failure message names `*fs.PathError` |
| `fixture-failure-leaves-the-suite-unreported` | a suite whose shared fixture never came up gets no verdict | fixtures conformance: the guarded suite gets no fail verdict |
| `flag-first-occurrence-wins` | a repeated `-run`, `-skip`, `-bench` or `-count` counts by its first value, where the flag package keeps the last | fixtures conformance: the suite the last `-skip` leaves runs without its fixture |
| `fuzz-aftereach-skipped-when-beforeeach-leaves` | a fuzz execution registers AfterEach only once BeforeEach returned | canary: the AfterEach markers of the fuzz-only suites, the `fuzzskiphook` one included, are missing |
| `go-wait-ignores-goexit` | a goroutine that left through FailNow counts as finished | canary: the method goes on after the wait on its failed goroutine |
| `hidden-difference-shown-twice` | values that render alike are printed twice instead of named as such | ring-0 equal suite |
| `hung-benchmark-named-as-its-suite` | a text bench run names the suite of a hung benchmark, not the benchmark | bench conformance: the `--timeout` names the suite instead of the hung benchmark |
| `hung-hook-suite-unnamed` | a suite that hangs before any method starts is never named | lifecycle conformance: the `--timeout` names the hung method but not the suite hung in its `BeforeAll` |
| `hunk-location-dropped` | a hunk does not name the path of its first change | ring-0 equal suite |
| `hunks-replacement-scattered` | a line replaced among repeated ones shows as an insertion and a deletion far apart | ring-0 equal suite |
| `indelta-difference-overflows` | `InDelta` subtracts integers in their own type, so the distance between the int64 extremes wraps to 1 | ring-0 compare suite |
| `indelta-infinities-differ` | `InDelta` fails two equal infinities | canary: the passing fixture's typed-arguments method fails |
| `indelta-integers-as-float64` | `InDelta` measures signed integers through float64 | ring-0 compare suite |
| `indelta-nan-delta-passes` | `InDelta` with a NaN delta passes | canary: the failing fixture's NaN-delta method passes |
| `ordering-nan-operand-passes` | `Less` passes when an operand is NaN | ring-0 compare suite |
| `jsoneq-exponent-zeros-kept` | `JSONEq` keeps a number's trailing zeros in its digits, so `100` and `1e2` differ | ring-0 predicates suite |
| `jsoneq-negative-zero-signed` | `JSONEq` keeps the sign of zero, so `-0` and `0` differ | ring-0 predicates suite |
| `jsoneq-numbers-as-float64` | `JSONEq` decodes numbers into float64 | canary: the failing fixture's big-integer method passes |
| `jsoneq-numbers-by-spelling` | `JSONEq` compares numbers by spelling | canary: the passing fixture's `1` against `1.0` fails |
| `jsoneq-trailing-data-accepted` | `JSONEq` ignores what follows the value | ring-0 predicates suite |
| `jsoneq-invalid-utf8-accepted` | `JSONEq` decodes JSON text that is not valid UTF-8 | ring-0 predicates suite |
| `jsoneq-named-string-marshaled` | `JSONEq` marshals a named string type instead of reading it as JSON text | ring-0 predicates suite |
| `long-bytes-unpointed` | two long single-line byte slices of text show no offset of their first difference | ring-0 equal suite |
| `long-line-unpointed` | a long changed line is shown cut instead of around its first difference | ring-0 equal suite |
| `long-string-unpointed` | two long single-line strings that differ show no offset of their first difference | ring-0 equal suite |
| `map-key-ties-unordered` | map entries whose keys render alike keep the map's random order | ring-0 equal suite |
| `message-drops-trailing-args` | a message whose first argument is not a string keeps only that argument | canary: no failure message carries every argument |
| `message-named-format-ignored` | a message whose first argument is of a named string type is not used as its format | ring-0 format suite |
| `notequal-addresses` | `NotEqual` shows the shared value with `%#v`, addresses included | ring-0 equal suite |
| `raw-fields-unshown` | values whose GoString methods render alike are not shown field by field | ring-0 equal suite |
| `regexp-named-pattern-is-empty` | `Regexp` reads a pattern of a named string type as empty | canary: the failing fixture's named-pattern method passes |
| `render-nested-collapsed` | nested structs render on one line, so one changed field marks the whole line | ring-0 equal suite |
| `render-pointer-addresses` | pointers render as addresses, so equal elements behind distinct pointers are marked changed | ring-0 equal suite |
| `render-text-unsplit` | a string that spans lines renders on one line, so its text is not diffed by line | ring-0 equal suite |
| `render-unexported-skipped` | the rendering leaves unexported fields out, so a change to one is not marked | ring-0 equal suite |
| `run-cut-at-its-first-slash` | `-run` is matched by its text up to the first `/`, so a later alternative's suite is dropped | fixtures conformance: the suite the second alternative names does not run |
| `run-of-a-missing-test-function-replays-seeds` | a `-run` naming the Test function of a suite without test methods replays its seeds | fuzz conformance: the seeds replay and the shared fixture starts |
| `run-pattern-reaches-every-suite-process` | a `-run` pattern reaches every suite process whole, so a first level that matches two suites runs both in each | CLI conformance: the hooks and the method run twice, and the shared-fixture suite runs in a process without its state |
| `run-pattern-keeps-unnamed-fuzz-seeds` | a `-run` without a subtest level reaches the suite process unnarrowed, so naming the Test function also replays the fuzz seeds | CLI conformance: the fuzz wrapper has a verdict |
| `args-words-read-by-gotest` | `-json` after `-args` is stripped and read as gotest's own | CLI conformance: the run streams JSON and the binary never sees `-json` |
| `user-overlay-accepted` | a user `-overlay` reaches the build and replaces the generated harness | CLI conformance: the run exits 0 with no tests to run |
| `goflags-overlay-refused` | an `-overlay` in `GOFLAGS` is refused as if given on the command line | CLI conformance: the run exits 2 instead of running the suite |
| `profile-file-shared-by-suite-processes` | a profile flag reaches every suite process of a run, each writing the one file | CLI conformance: the two-package run exits 0 |
| `profile-flag-refused-for-one-suite` | a profile flag is refused even when the run starts one suite process | CLI conformance: the one-suite run exits 2 |
| `list-runs-the-suites` | `-list` dispatches the suites, their fixtures and the testing package's list per suite process | CLI conformance: the shared fixture is started and the run exits 1 |
| `config-timeout-reaches-fuzz` | `gotest fuzz` takes the config's timeout and setup-timeout as flags it refuses | CLI conformance: the session exits 2 naming `--timeout` |
| `fuzz-timeout-flag-accepted` | `gotest fuzz` no longer refuses `--timeout` given as a flag | CLI conformance: the flagged session does not exit 2 |
| `config-values-unchecked` | `.gotest.yml` values out of their flag's range load without a word | CLI conformance: the run does not exit 2 naming the key |
| `focus-narrows-in-silence` | a run narrowed by `F_` outside CI mode says nothing | CLI conformance: stderr holds no note |
| `focus-note-fails-the-run` | the focus note outside CI mode ends the run with exit 1 | CLI conformance: the focused run exits 1 |
| `suite-that-ran-nothing-passes` | a text run never holds a suite to the tests it runs | CLI conformance: the wrapped binary that ran nothing passes |
| `dropped-case-gated-alias-reported` | lint reports a generic suite whose only alias sits in a test file the build constraints leave out | lint conformance: the gated generic suite is reported |
| `dropped-case-generator-verdict-silences-all` | wherever the generator's verdict is known, lint reports no case of a type that is no suite | lint conformance: the case reached from nowhere beside the gated ones is not reported |
| `verification-outcome` | execute an unrequested shorter outcome | exact sibling canary |
| `verification-row` | yield a shorter row for a longer exact name | exact sibling canary |
| `verification-native` | trust a native pass without leaf evidence | CLI verification conformance |
| `verification-boundary` | run a slash sibling beyond an exact path | CLI verification conformance |
| `verification-placement` | discard a leaf whose own label contains a slash | CLI verification conformance |
| `verification-vacuous` | judge traversal as a vacuous pass | CLI verification conformance |
| `verification-sibling-skip` | let a disjoint sibling hide a miss | CLI verification conformance |
| `verification-twin-exclusion` | forget exclusions on external twins | CLI verification conformance |
| `verification-synthetic-pass` | credit a synthetic parent without inputs | CLI verification conformance |
| `verification-fuzz-prefix` | credit a fuzz target without a matching input | CLI verification conformance |
| `verification-unrelated-skip` | allow an unrelated skip to hide a typo | CLI verification conformance |
| `verification-skip-raw` | lose native children under a skip filter | CLI verification conformance |
| `verification-loses-raw` | omit native subtest verdicts from text verification | CLI verification conformance |
| `verification-forgets-member` | forget a requested leaf that passed | CLI verification conformance |
| `verification-refuses-empty` | reject a deliberate empty selection | CLI verification conformance |
| `verification-credits-wrapper` | count the wrapper beside a matching method | CLI verification conformance |
| `verification-miss-passes` | ignore an unsatisfied selection | CLI verification conformance |
| `nothing-to-run-unnoted` | a package whose suites a `-run` deselected passes without `[no tests to run]` | CLI conformance: the `-run` that matches nothing is not noted as no tests to run |
| `ran-nothing-rule-matches-substrings` | the no-tests rule matches the testing package's warning inside a longer line | runner unit: a child's line that quotes the warning fails the suite |
| `binary-count-zero-held-to-tests` | the no-tests rule ignores `-test.count=0` after `-args` | CLI conformance: the run exits 2 naming the suite |
| `merged-coverage-keeps-the-maximum` | a merged count or atomic cover profile keeps each block's largest count | CLI conformance: the block two suites ran reads 1 |
| `vendored-module-gets-no-advice` | a vendored module's build failure for the missing runtime names no fix | CLI conformance: stderr lacks the tool declaration |
| `cover-profile-outlives-its-run` | the cover profile a `--min` run makes for itself is left behind | CLI conformance: a `gotest-work-*` dir stays in the temp directory |
| `forced-exit-books-nothing` | an exit at a further stop leaves a stream that never books the run as interrupted | runner unit: the stream ends without the `interrupted` package |
| `deadline-cut-suite-passes` | a suite whose method returned when `--timeout` stopped it keeps its passing verdict | CLI conformance: the package verdict is `pass` |
| `deadline-names-no-suite` | an expired `--timeout` with no method left running fails the run without naming the suite it stopped | CLI conformance: the FAIL line names nothing |
| `stop-ended-method-reads-passed` | a method the runtime says the stop ended keeps its passing verdict at an expired `--timeout` | runner unit: the deadline books nothing for the method |
| `stop-ended-method-named-running` | a method the runtime says the stop ended counts as still running at an expired `--timeout`, so the run's FAIL line names it, on stderr only, not its suite | runner unit: the FAIL line names the method and the stream lacks it |
| `damaged-cached-binary-reused` | a cached binary the go command left alone is reused without comparing it with its record | CLI conformance: the truncated binary's run exits 1 |
| `unrecorded-cached-binary-trusted` | a cached binary without a record is reused as if it matched one | CLI conformance: the second run links nothing |
| `clean-cache-removes-nothing` | `gotest clean --cache` exits 0 and leaves the cache as it was | CLI conformance: a cached binary is left |
| `clean-cache-takes-packages` | `gotest clean --cache` with a package beside it clears the cache instead of refusing | CLI conformance: the run exits 0 |
| `build-only-modes-accepted` | `-c`, `-n` and `-fuzz` reach the go command or the binaries unrefused | CLI conformance: `-c` exits with the raw `go list` usage |
| `setup-waits-not-deferred` | the waits BeforeAll registered run last first without defer, so a failing one skips the rest | canary: setupwaits' fixtures are released before the first goroutine ended |
| `short-values-diffed` | values that each fit one short line are diffed instead of shown side by side | ring-0 equal suite |
| `skip-filter-ignored` | -skip plays no part in which suites a fixture starts for | fixtures conformance: the fixture of a suite -skip names whole still starts |
| `skip-kept-from-the-binary` | `-skip` is applied when suites are planned and never reaches the test binary | fuzz conformance: the skipped test method runs |
| `skip-last-alternative-decides` | the last `-skip` alternative matching a function decides instead of the first | fixtures conformance: the suite go test enters is dropped with its fixture |
| `skip-of-a-method-drops-the-suite` | a -skip naming one method drops the whole suite from the plan | fixtures conformance: the suite's other method runs without its fixture |
| `skip-of-every-function-keeps-a-fuzz-suite` | a `-skip` naming every Test and Fuzz function never drops a suite with fuzz methods | fuzz conformance: the suite's shared fixture starts |
| `skip-of-every-wrapper-keeps-a-testless-suite` | a `-skip` naming every fuzz wrapper never drops a suite without test methods, judged by a Test function it lacks | fuzz conformance: the suite's shared fixture starts |
| `skip-of-the-test-function-drops-the-seeds` | a `-skip` naming a suite's Test function drops the suite, fuzz seeds included | fuzz conformance: the seed replay has no pass verdict |
| `skip-pattern-left-unchecked` | a `-skip` pattern is not checked before the run, so one go test rejects runs nothing and passes | cli conformance: the pattern is not refused with exit 2 |
| `group-flag-ignored` | `--group` selects nothing, so every group runs | cli conformance: `--group=e2e` runs the default and load groups and starts their fixtures |
| `skip-group-ignored` | `--skip-group` leaves nothing out | cli conformance: `--skip-group=e2e` runs the e2e suites and starts their fixture |
| `unknown-group-checked-after-build` | an unknown group name is refused only after the run built and ran | cli conformance: the run leaves test binaries in its work dir before exit 2 |
| `group-flags-ignored-where-nothing-runs` | `--group` and `--skip-group` are taken silently by `summary --input`, `spec --input` and `spec --static` | cli conformance: `summary --input --group=e2e` does not exit 2 saying it runs nothing |
| `suite-ended-on-its-own-left-running` | what a suite process that ended on its own left open stays counted as running | lifecycle conformance: the `--timeout` names the crashed test besides the hung one |
| `sync-internals-shown` | values of package sync render their bookkeeping fields | ring-0 equal suite |
| `typed-long-strings-unpointed` | long single-line strings of different types show no offset of their first difference | ring-0 equal suite |
| `types-unnamed` | values of different dynamic types are not named as such | ring-0 equal suite |
| `unsigned-as-hex` | unsigned integers render in hex | ring-0 format suite |
| `verbose-first-v-sticks` | the first `-v` decides verbosity, so `-v -v=false` still prints verbose output | cli conformance: the last `-v` wins |
| `waiting-test-named-by-the-timeout` | a parallel test still waiting for a slot counts as running | lifecycle conformance: the `--timeout` names the queued methods besides the one holding the slot |
| `watch-ends-before-fixture-aftereach` | a method's budget watch ends before its fixtures' `AfterEach` hooks run | canary: the method whose fixture `AfterEach` sleeps past the `Timeout` passes |
| `wide-caret-narrow` | the caret counts a wide character as one column | ring-0 equal suite |
| `poll-args-unchecked` | a zero tick or waitFor is polled with | canary: the failing fixture's zero-tick method passes and no message says the durations must be positive |
| `poll-cut-off-at-the-deadline` | a poll still running at waitFor counts as hung, with no grace | canary: the `latepolls` fixture's late polls fail as still running |
| `poll-final-skipped` | the deadline fails `Eventually` without a last poll | canary: the passing fixture's final poll never runs |
| `poll-waited-out` | a poll that runs past the deadline is waited for | canary: the failing fixture's hanging polls pass once their sleep ends, and no message names a poll still running past its deadline |
| `poll-grace-one-tick` | a poll in flight at the deadline gets one tick, not waitFor, before it counts as hung | canary: the `latepolls` fixture's polls of many ticks fail as still running |
| `poll-late-panic-swallowed` | a panic raised by a poll abandoned past its deadline is dropped | canary: the `latepolls` fixture reads no stderr line for it |
| `poll-final-skipped-consistently` | the deadline ends `Consistently` without a last poll | canary: the passing fixture's `Consistently` counts one poll, not two |
| `snapshot-dir-from-file-only` | the snapshot dir is always beside the caller's file path | canary: under `-trimpath` the `snapshotting` baselines are not found |
| `snapshot-ext-from-file-only` | the `_ext` suffix comes from opening the caller's file alone | canary: under `-trimpath` the `snapshotting` baselines are not found |
| `snapshot-poll-recorder-unnamed` | a poll's recorder carries no test name, so a snapshot taken in a poll is filed under `unknown` | ring-0 snapshot internals suite |
| `snapshot-skipped-method-section-unread` | a method that skipped itself is not recorded, so its section is named unread | lifecycle holds suite: the gated method's section is named |
| `snapshot-unread-sections-unnamed` | a section no test of the run read is never named | ring-0 snapshot internals suite |
| `snapshot-unread-named-in-a-narrowed-run` | a run that `-run` narrows to one method names the sections of the others as unread | lifecycle: the narrowed edges run names an unread section |
| `snapshot-keys-strip-twin-suffix` | a snapshot key drops testing's `#01` and `#0` | canary: twins and unnamed rows share one baseline and the second fails |
| `snapshot-name-unchecked` | a snapshot name that spans lines is written as it is | canary: the failing fixture's bad name passes |
| `snapshot-update-switch-any-value` | `GOTEST_UPDATE_SNAPSHOTS=0` rewrites baselines | canary: the stale baseline passes and the file changes |
| `switch-false-spellings-on` | `FALSE` and `f` switch `GOTEST_CI` and `GOTEST_UPDATE_SNAPSHOTS` on | canary: a stale baseline is rewritten and a missing one refused |
| `switch-unknown-value-runs` | a run given a `GOTEST_CI` or `GOTEST_UPDATE_SNAPSHOTS` value that is no boolean goes on | assertions conformance: the run exits 1 instead of 2 and its tests run |
| `snapshot-unknown-switch-value-read` | `MatchSnapshot` reads and writes baselines under a switch value that is no boolean | ring-0 snapshot internals suite: the snapshot passes and a file is written |
| `switch-true-spellings-refused` | `GOTEST_UPDATE_SNAPSHOTS` spelled `true` or `T` is refused | assertions conformance: the stale baseline is not rewritten |
| `switch-empty-value-refused` | `GOTEST_UPDATE_SNAPSHOTS` set to the empty string is refused | assertions conformance: the missing baseline is not written |
| `snapshot-legacy-ignored` | a baseline under the key the release before exact names used is not looked up | canary: the `snapshotlegacy` sections fail under `GOTEST_CI=1` |
| `snapshot-legacy-renamed-under-ci` | an old-keyed section is renamed under `GOTEST_CI` | canary: the `snapshotlegacy` baseline changes in a CI run |
| `snapshot-legacy-not-renamed` | an old-keyed section that matches keeps its old key | canary: the `snapshotlegacy` baseline is not migrated |
| `snapshot-legacy-claims-ignored` | an old-keyed section its exact key already read serves a second key | canary: the `snapshotlegacy` second twin compares against the first and fails |
| `snapshot-cr-runs-kept` | only CRLF is a line ending in a snapshot value | canary: the `snapshotting` fixture's carriage returns no longer match |
| `shared-fixture-runs-under-plain-go-test` | a suite binding a shared fixture runs under plain go test with empty state | canary: the staged fixture-chain suite's method runs instead of the suite naming the fixture it binds |
| `shared-fixture-failed-setup-not-released` | a shared fixture whose setup failed is not released | canary: the leaking fixture's AfterAll marker is missing |
| `release-leaves-the-group` | releasing a suite's process tree leaves its stragglers alive | canary: a sleep the test never waited for outlives the run |
| `fixture-failed-setup-not-released` | a fixture whose BeforeAll failed is not torn down | canary: the setup-failing fixture's AfterAll never runs |
| `release-between-attempts-best-effort` | the AfterAll between two setup attempts is run bare and its error dropped | canary: a package and a shared fixture whose release between attempts fails leave the run green and say nothing of it |
| `last-attempt-failure-only-logged` | a setup whose last attempt fails is logged and then reported as a success | canary: a suite bound to a shared fixture that never comes up runs and the run goes green |
| `unattempted-shared-fixture-released` | the shared fixture process releases every started fixture, whether or not its BeforeAll ran | canary: a stopped run releases the fixture whose setup ended before its BeforeAll |
| `release-cut-short-by-a-stop` | the release between two setup attempts runs under the setup's context, so a stop cancels it | canary: the stopped run's release between attempts sees its context cancelled |
| `attempt-after-a-stop-during-the-release` | a stop seen after the release between attempts still lets the next attempt start | canary: the stopped run's fixture starts a second attempt |
| `released-attempt-released-again` | an attempt released between retries stays marked for release, so the teardown releases it again | canary: the stopped run's fixture is released twice |
| `release-ignores-its-timeout` | the release between attempts is not held to the fixture's declared Timeout | canary: a package fixture whose release overruns its Timeout leaves the run green |
| `failed-hydrate-not-dehydrated` | a shared fixture whose Hydrate failed gets no Dehydrate | canary: the failed Hydrate's Dehydrate marker is missing |
| `fuzz-without-shared-fixtures` | `gotest fuzz` and its triage start no shared fixture for the targets that bind one | fuzz conformance: the fuzz workers and the triage re-run are refused for want of the fixture's state |
| `fuzz-target-runs-without-its-fixture` | a fuzz target whose shared fixture did not come up runs anyway, without its state | fuzz conformance: the target is refused by its own hold instead of never running |
| `stop-keeps-running-methods` | a stopped run still starts the methods that have not started | canary: the stopping fixture's later methods are not skipped, and they run after the runner is gone |
| `stop-ended-line-read-too-deep` | the runner reads the stop line only on a subtest's output, so a method `--timeout` ended reads passed | lifecycle conformance: the `clitimeoutctx` method is booked pass in `-json` |
| `stop-ended-method-unsaid` | a method body running when the stop came returns without saying so | lifecycle: the held method's output under plain go test lacks `run stopping: the stop came while this method ran` |
| `stop-ended-said-of-every-method` | every method body says the stop came while it ran, the one that returned before the stop too | lifecycle: the method done before the stop says the stop came while it ran |
| `stop-leaves-the-method-context` | a stop does not end a running method's context | canary: the stopped fixture's holding method never marks its context ended |
| `stop-releases-before-afterall` | a stop releases the fixtures before the suite's AfterAll runs | canary: the stopped fixture's markers show the release ahead of AfterAll |
| `stop-grace-past-5s` | a stopped method body that ignores its context gets 15s instead of 5s | canary: the stopgrace run does not say the body was cut short after 5s |
| `stop-grace-bounds-the-hooks` | the 5s grace a stopped body gets also bounds the AfterEach and AfterAll after it | canary: the stopgrace slow AfterEach is cut off before AfterAll and the release |
| `stop-grace-skips-beforeall` | a stop gives a `BeforeAll` that ignores its context no grace, so the run waits out the release bound | canary: the stopgrace hung `BeforeAll` is not cut short after 5s |
| `stop-grace-skips-late-bodies` | a body that starts after the stop gets no grace and is never cut short | canary: the stopgrace late body is not cut short 5s after it began |
| `stop-ends-the-aftereach-context` | a method's AfterEach gets the method's context, which the stop has ended | canary: the stopgrace AfterEach sees its context end instead of running to its end |
| `stopped-suite-fails-silently` | a suite a stop kept from starting is booked as failed, with no skip and no reason | lifecycle conformance: the later group's suite is not skipped with `run stopping` |
| `group-starts-after-a-stop` | a group's shared fixtures start at its turn even after a stop | lifecycle conformance: the later group's fixture comes up after the stop |
| `forced-release-gets-no-time` | a forced stop leaves the release none of the bound, so the fixtures are cut off mid-teardown | canary: the stopgrace slow release never ends |
| `second-signal-waits-out-the-grace` | a second stop signal, or the runner's force line, is ignored while the grace runs | canary: the stopgrace fixture is not released at once on the second signal |
| `stop-runs-the-benchmarks-not-started` | a stopped benchmark run still starts the benchmarks not started | canary: the stopbench second benchmark runs |
| `stop-grace-skips-benchmarks` | a running benchmark body gets no grace and is never cut short | canary: the stopbench benchmark that ignores the stop is not cut short after 5s |
| `stop-runs-the-seeds-not-started` | a stopped run still replays the fuzz seeds not started | canary: the stopbench second seed runs |
| `cut-short-releases-nothing` | a stop that cuts a body short ends the process without releasing the fixtures | canary: the stopgrace fixture's release marker is missing |
| `interrupt-exit-keeps-the-verdict` | an interrupted run exits with the suites' verdict instead of 130 | lifecycle conformance and canary: the stopped run's exit code is not 130 |
| `interrupted-package-unmarked` | the verdict of a package whose suite an interrupt stopped carries no `Interrupted` | cli conformance: the stopped package is not among the marked |
| `unstarted-package-unmarked` | the verdict of a package whose suite an interrupt kept from starting carries no `Interrupted` | cli conformance: the later group's package is not among the marked |
| `interrupted-on-every-verdict` | every suite package's verdict carries `Interrupted` | cli conformance: the package that ended before the stop is marked |
| `deadline-cut-read-as-interrupt` | a suite the deadline stopped marks its package `Interrupted` | cli conformance: a run its `--timeout` ended holds a marked verdict |
| `deadline-unstarted-read-as-interrupt` | a suite the deadline kept from starting marks its package `Interrupted` | cli conformance: a run its `--timeout` ended holds a marked verdict |
| `late-signal-ends-the-settled-suite` | a settled stop gives the stop signals their default action back, so a signal landing after the runner's stop line settled the run ends the process by it | canary: the latesignal run never marks lingered |
| `runner-end-not-heeded` | a suite process neither stops at the end of its runner's channel nor gets the death signal | canary: after the runner is killed the stopping fixture holds on, AfterAll never runs and the suite process lives |
| `plain-run-taken-for-the-runner` | a run without the runner's channel is taken for one under the runner, so a plain run's Ctrl-C ends it with its tests' status | ring-0 lifecycle: a plain go test run stopped by Ctrl-C does not end by the signal |
| `hangup-not-a-stop` | the CLI does not catch SIGHUP, so a closing terminal ends it by the signal with its suites and fixtures left to themselves | lifecycle conformance: the run stopped by SIGHUP does not exit 130 as the SIGTERM run does |
| `ignored-hangup-taken-for-a-stop` | the CLI catches SIGHUP even when it was ignored at start, so a run under nohup stops when its terminal closes | lifecycle conformance: the nohup run's holding method sees its context end on the SIGHUP |
| `second-signal-leaves-the-processes` | the CLI's second signal exits without killing the processes still running | lifecycle conformance: a suite process outlives the run after a second SIGINT |
| `second-signal-not-forwarded` | the CLI's second signal kills the suites without sending them the force line first | lifecycle conformance: the fixture of a method ignoring its context is never released |
| `second-signal-leaves-the-shared-fixture` | the shared fixture process is not among the trees the second signal kills | lifecycle conformance: the shared fixture process outlives the CLI after a second SIGINT during its teardown |
| `second-signal-kills-the-shared-fixture` | the CLI's second signal kills a tree with no way of its own to be stopped again instead of asking it to tear down | runner unit suite: that tree never tears down |
| `third-signal-waits-out-the-bound` | a further signal while the second one waits for the suites is ignored | runner unit suite: the wait runs to its bound |
| `stopped-suite-leaves-its-processes` | a suite stopped by its stop line leaves the rest of its process group running, and its release leaves it too | lifecycle conformance: a process the test started outlives the run, never interrupted |
| `stop-kills-the-suite` | the runner stops a suite that took its channel by killing its tree instead of sending the stop line | lifecycle conformance: AfterAll never runs before the fixture's release |
| `stopped-run-reads-as-a-pass` | an interrupted run books no stop into the stream | lifecycle and CLI conformance: the stopped run's stream has no failed package, and neither a forced stop's stream nor the events file ends with the run booked as interrupted before its close |
| `run-manifest-args-of-the-command` | the run's manifest drops its first argument | CLI conformance: the opening event's arguments are not the run's |
| `run-manifest-names-no-commit` | the run's manifest leaves out the commit of a checkout on a branch | CLI conformance: the opening event and the spec and summary JSON documents name no commit |
| `run-manifest-dirty-outside-a-checkout` | the run's manifest gives a run outside a checkout a dirty flag | CLI conformance: the opening event outside a checkout carries Dirty |
| `agent-variable-ignored` | the agent is never read from `AI_AGENT` | CLI conformance: a run under `AI_AGENT=my-agent` names claude-code |
| `agent-named-without-a-variable` | the agent is named whenever `CLAUDECODE` is not `0`, set or not | CLI conformance: a run with no agent variable names claude-code |
| `codex-thread-id-ignored` | the agent is never read from `CODEX_THREAD_ID` | CLI conformance: a run with `CODEX_THREAD_ID` set names no agent and prints no agent output |
| `agent-any-value-read-as-one` | a row of the agent table that takes any value takes only `1` | CLI conformance: a run under `CURSOR_AGENT=any` or `CODEX_THREAD_ID=thread-1` names no agent |
| `ai-agent-falsey-taken-as-a-name` | `AI_AGENT=0` names the agent `0` | CLI conformance: a run under `AI_AGENT=0` names an agent and prints agent output |
| `ai-agent-falsey-ends-detection` | `AI_AGENT=0` stops the table from being read on | CLI conformance: a run under `AI_AGENT=0` and `CLAUDECODE=1` names no agent |
| `run-tally-counts-every-test-passed` | the run's close counts every test verdict as a pass | CLI conformance: the closing event of a failing run counts no failed test |
| `run-tally-counts-every-verdict-a-behavior` | the run's close counts every test verdict as a behavior's | CLI conformance: a failing It's run counts its When, method and suite among the behaviors |
| `behaviors-remember-a-finished-package` | a package's tests still count as having tests of their own after the package's verdict | CLI conformance: the method the census books after its package's verdict counts no failed behavior |
| `behaviors-never-count-a-failed-container` | a test that failed while none of its own did counts as no behavior | CLI conformance: the method that fails after its Its counts no failed behavior |
| `text-behaviors-drop-skipped-leaves` | a text run counts no skipped leaf its counts file names | CLI conformance: the text run counts 0 behaviors skipped |
| `text-behaviors-count-every-reported-function` | a text run counts a reported function as a behavior although tests were reported under it | CLI conformance: the text run counts the suite beside its leaves |
| `behaviors-count-each-fuzz-input` | a -json run counts each input a fuzz target replays as a behavior, and no target its inputs ran under | CLI conformance: the fuzz targets count 6 behaviors passed and 2 failed |
| `text-behaviors-count-failed-fuzz-inputs` | a text run counts each failed input of a fuzz target and not the target | CLI conformance: the text run counts 2 behaviors failed |
| `tests-skip-fuzz-inputs` | the run's close counts no input a fuzz target replays among the tests | CLI conformance: the fuzz targets count 3 tests passed and 1 failed |
| `text-behaviors-trust-hello-2` | a text run counts the behaviors of a process that says hello with version 2 | CLI conformance: the run records behaviors and its closing line counts tests |
| `runs-word-ignores-a-records-tests` | `gotest runs` words a record without behaviors by its packages although it counts tests | cli conformance: the record whose tests were all skipped reads PASS exit 0 |
| `run-close-forgets-the-census` | the census's judgement never reaches the run's close | CLI conformance: a passing run's closing event carries no count of units not run |
| `run-close-claims-a-census` | the run's close counts units not run when the census did not judge | CLI conformance: the closing event of a -run narrowed run carries NotRun |
| `saved-run-drops-the-exit-code` | a saved stream's run is read without the exit code its close carries | CLI conformance: summary --input names no exit code where the live summary named 1 |
| `stream-without-a-manifest-names-a-run` | a document of a stream with no manifest names an empty run | CLI conformance: spec of go test's own stream holds a run |
| `agent-output-prints-passing-packages` | agent output writes what a package that passed printed | CLI conformance: an agent's run of a failing and a passing package names the passing one on stdout |
| `agent-closing-line-drops-the-rerun` | agent output's closing line never names the rerun command | CLI conformance: the closing line of an agent's failing run ends at the package counts |
| `agent-output-unannounced` | agent output says nothing on stderr when it comes on | CLI conformance: an agent's run under `CLAUDECODE=1` opens stderr with no word of agent output |
| `agent-off-switch-ignored` | `--agent=false` and `GOTEST_AGENT=0` are read as unset | CLI conformance: a run under `CLAUDECODE=1` given either prints no ok line |
| `agent-asked-for-ignored` | `--agent` and `GOTEST_AGENT=1` turn agent output on only where an agent is detected | CLI conformance: a run with no agent variable given either prints go test's text |
| `closing-line-on-stdout-in-a-text-run` | a plain text run prints its closing line on stdout | CLI conformance: a passing text run's stdout holds more than go test's ok line |
| `text-run-counts-no-package-passed` | a text run counts no package that passed | CLI conformance: a passing text run's closing line reads EMPTY with 0 packages passed |
| `text-run-takes-no-census` | a text run takes no census | CLI conformance: the text runs under a `TestMain` that never calls `m.Run` and under `-exec true` pass, and so do the `--changed` runs of such a package |
| `text-census-counts-nothing-not-run` | a text run's census finds units without a verdict but counts none | CLI conformance: the closing line of those runs names no test not run |
| `census-judges-a-zero-count` | the census judges a run given `-count=0` | CLI conformance: the `-json` run given `-count=0` exits 2 and neither run notes the census skipped |
| `record-names-no-failure` | a run's record lists no failed unit | CLI conformance: the record of a failing run names no method |
| `record-counts-text-tests-zero` | a text run records test counts of zero | CLI conformance: the record's result holds `Tests` |
| `record-written-into-the-module` | a run's record is written under the working directory instead of the cache | CLI conformance: the cache holds no record and the module holds a new file |
| `failed-reruns-whole-packages` | `--failed` reruns every suite of a package that failed | CLI conformance: the text, `-json` and spec reruns run the passing method too |
| `failed-runs-packages-that-passed` | `--failed` over packages none of which failed runs them | CLI conformance: `--failed` given the passing package exits 0 with nothing to run |
| `second-signal-taken-for-the-first` | the window for a repeat of the first signal never closes, so a second Ctrl-C is taken for the first delivered again | lifecycle conformance: the direct run's second SIGINT does not abandon the teardown |
| `stop-line-ignored` | the CLI reads a `stop` line on its standard input and does nothing with it | lifecycle conformance: the run sent a `stop` line holds until it is killed, never exiting 130 or booking the stop |
| `force-line-taken-for-a-repeat` | a `force` line within the window of a repeat is taken for the first stop delivered again | lifecycle conformance: the run forced right after its stop waits out the five-second grace without saying it was interrupted again |
| `force-line-alone-only-stops` | a `force` line with no stop under way starts a stop and never forces it | lifecycle conformance: the run sent only a `force` line waits out the five-second grace without saying it was interrupted again |
| `control-input-end-ignored` | the end of the control input is no stop | lifecycle conformance: the run whose standard input was closed holds until it is killed |
| `stdin-read-without-the-flag` | the CLI reads its standard input for stop lines without `--control=stdin` | lifecycle conformance: the run without the flag is stopped by its `stop` line and exits 130 instead of 0 |
| `stop-line-taken-for-a-force` | a `stop` line counts as a `force` line, so a SIGINT right after it is a second stop | lifecycle conformance: the SIGINT at once after a `stop` line abandons the teardown |
| `control-value-unchecked` | `--control` takes any value as stdin | CLI conformance: `--control=pipe` and the others run instead of exiting 2 |
| `control-refused-by-bench` | `bench` does not take `--control` | CLI conformance: `bench --control=stdin` exits 2 |
| `control-beside-stdin-input` | `--control=stdin` beside `--input=-` is not refused, so both read standard input | CLI conformance: the refusal does not say that both read standard input |
| `fixture-stdout-is-protocol` | a shared fixture's stdout is the protocol stream | canary: a setup that prints a fragment and a forged `_done` fails the run |
| `setup-wait-ignores-the-fixtures-budget` | the runner's wait for shared fixtures ignores the budgets they report | canary: a 2s-budget fixture taking 15s is waited for in full; fixtures conformance: a hanging 2s-budget fixture is given up only after 30s, and a container fixture taking 5s under a scale of 0.1 is given up at 3s |
| `fixture-held-past-its-last-use` | a parallel suite that finishes never hands its shared fixtures to the releaser | fixtures conformance: the fixture is released after an unrelated suite ends |
| `build-failure-holds-its-fixtures` | a package that fails to build keeps its planned suites' shared fixtures until the end of the run | fixtures conformance: the fixture is released after an unrelated suite ends |
| `ledger-without-dependency-closure` | the fixture ledger counts a suite only for the shared fixtures it binds directly, not their dependencies | fixtures conformance: the dependency is released while its dependent is up, and the run fails |
| `release-before-the-suite-is-gone` | a parallel suite frees its shared fixtures as its process starts, not once its process group is gone | fixtures conformance: the fixture is released while the suite, or what it started, still runs |
| `tail-fixtures-start-at-the-first-slot` | every shared fixture the exclusive tail needs starts before its first suite, not just before the suite that reads it | fixtures conformance: a fixture only the second exclusive suite reads is up before the first runs |
| `release-given-up-waited-again` | a shared fixture process holding nothing but releases given up at their budget is waited for that budget again at the end of the run | fixtures conformance: under a scale of 0.2 the tail's and the bench slot's runs take 8s more |
| `slot-waits-for-releases` | an exclusive suite's slot waits for every release in flight before it starts its fixtures | fixtures conformance: the suite runs only after a slow release ends |
| `ledger-without-the-tail` | the release ledger counts only the concurrent suites, so a fixture an exclusive suite still needs is released before it runs | fixtures conformance: the fixture is released before the exclusive suite reading it |
| `teardown-kills-instead-of-asking` | the end of the run kills the shared fixture process instead of asking it to shut down, cutting short a release still running | fixtures conformance: a stopped run's release never finishes |
| `release-blocks-its-suite` | a suite goroutine waits for the releases it freed before it ends, so a slow release holds up the exclusive tail | fixtures conformance: the tail suite runs only after the slow release ends |
| `end-of-run-releases-one-by-one` | at the end of the run the queued releases are sent one after another before the final teardown, instead of left to it | fixtures conformance: a fixture still held is released only after the release before it ends |
| `release-before-dependents` | a shared fixture's release no longer waits for the fixtures depending on it | fixtures conformance: a dependent is released after its dependency |
| `start-before-dependencies` | a shared fixture started late no longer waits for its dependencies to come up | fixtures conformance: the tail's fixture starts before the dependency it reads |
| `teardown-budget-summed` | the setup process reports the sum of the resident fixtures' shares as its teardown budget | canary: under a scale of 0.1 the hung release is force-killed after 10s, not 8s |
| `teardown-budget-keeps-released` | a released fixture's share stays in the teardown budget | canary: under a scale of 0.1 the hung release is force-killed after 13s, not 8s |
| `late-start-waits-the-default` | a shared fixture started late, for the exclusive tail or a bench slot, is waited for a flat 2m instead of its declared budget | fixtures conformance: the tail and bench-slot waits outlast the fixture's 2s budget |
| `reported-teardown-budget-ignored` | the runner ignores the teardown budget on the setup process's `_done` line | fixtures conformance: the sibling's 8s AfterAll is force-killed at the 5s fallback |
| `grace-deaf-to-a-late-budget` | a stopped process's grace ignores a teardown budget reported after the stop began, so the fallback stands | lifecycle conformance: the lcsgrace fixture process is killed after the 24s fallback |
| `late-start-outlives-the-run` | the wait for a late shared fixture start ignores the run's cancellation | fixtures conformance: the run's --timeout no longer ends the wait, and the fixture process is left behind |
| `late-teardown-budget-unreported` | the shared fixture process's acknowledgement of a start carries no teardown budget, so a fixture started late is released under the budget reported before it came up | canary: the `latebudget` fixture's hung AfterAll is force-killed under a scale of 0.2 after 6s instead of its 8s |
| `unready-fixture-served-empty` | a shared fixture that never came up is taken for one that did, and its state file is written without its state | fixtures conformance: the suite, the exclusive-tail suite and the benchmark reading a hung fixture run against an empty one |
| `long-command-ends-the-reader` | the shared fixture process stops reading its stdin at a command line over 64 KiB, as if the runner were gone | runtime: a start naming thousands of keys ends the program instead of being acknowledged |
| `unknown-sentinel-stored-as-state` | the runner stores a protocol sentinel it does not know, from a newer setup program, as a fixture's state | runner: the unknown sentinel's key shows up among the fixtures' state |
| `setup-budget-drops-the-release` | the setup budget a fixture reports leaves out the AfterAll between attempts | canary: a 2s-Timeout fixture whose attempts and release take 1.6s each is given up |
| `given-up-setup-passes-the-run` | a shared fixture setup that is given up is not booked, and the suite reading it is recorded as passed | fixtures conformance: the run whose setup was given up beside a released sibling exits 0 |
| `protocol-handed-to-started-processes` | the shared fixture process leaves the protocol descriptor and its variable to the processes a fixture starts | canary: the started process sees the variable and its write to descriptor 3 fails the setup |
| `orphan-exits-without-its-budgets` | a shared fixture process whose runner is gone exits at once instead of after its budgets | canary: the CLI killed while the fixture is up cuts the fixture's AfterAll short |
| `default-deadline-line-dropped` | a method whose context the default deadline ended is not named | canary: the defaultdeadline waiting method is named no times |
| `default-deadline-line-fails-the-method` | the line naming a context the default deadline ended also fails its method | canary: the defaultdeadline verdicts differ from the golden list |
| `default-deadline-line-under-a-declared-timeout` | a method past its declared `Timeout` is also named as ended at the default deadline | canary: the defaultdeadline run names the default deadline twice |
| `overlay-shared-between-runs` | every run writes its overlay into one shared dir | runner: two runs of one overlay get the same dir |
| `overlay-outlives-its-run` | the overlay is written beside the work dir, so the run's cleanup leaves it | runner: the overlay outlives its run |
| `overlay-also-written-to-the-cache` | a run also writes its overlay under the cache's `overlays` dir | runner: a run wrote under the cache's overlays dir |
| `debug-run-drops-its-overlay` | a `--debug` run removes its work dir and overlay at its end like any run | cli conformance: the overlay a --debug run named is gone |
| `debug-run-names-no-phases` | a `--debug` run does not end by naming how long each phase took | cli conformance: the last line of a --debug run's stderr is not the phases line |
| `debug-phases-run-spans-the-command` | the phases line gives `run` the whole command, not the pipeline's span | cli conformance: the spans add up to more than the total |
| `debug-phases-compile-spans-the-command` | the phases line gives `compile` the whole command, not the compile stage's span | cli conformance: compile is longer than run |
| `plain-run-names-its-phases` | a run without `--debug` also ends by naming its phases | cli conformance: the plain run's stderr names phases |
| `old-overlay-entries-never-drain` | the sweep no longer evicts the `overlays` entries older CLIs left in the cache | runner: an aged overlay entry outlives the sweep |
| `lock-taken-on-a-replaced-file` | a run that waited on a binary's lock uses the cache though an eviction replaced the lock file meanwhile | runner: the run places the binary it found under the replaced lock |
| `untouched-binary-ready-after-a-failed-build` | a placed cached binary go did not replace counts as up to date after go exited non-zero | runner: the row "same file, newer, exit 1" reads confirmed |
| `filtered-run-builds-every-package` | a run builds every suite package, including those its filter dispatches no suite of | cli conformance: a filtered run reports the vet finding of a package it does not run |
| `dispatched-package-left-unbuilt` | a run builds no suite package, so even the packages it dispatches report no tests to run | cli conformance: an unfiltered run misses the vet finding |
| `p-only-lowers-the-process-count` | `-p` above GOMAXPROCS still stops at GOMAXPROCS suite processes | cli conformance: three suites that wait for each other under `-p 3` and GOMAXPROCS=1 fail |
| `suite-processes-ignore-gomaxprocs` | without `-p` a run starts a process per suite, whatever GOMAXPROCS is | cli conformance: the suites that wait for each other pass under GOMAXPROCS=1 |
| `refused-link-fails-the-build` | a hard link the filesystem refuses fails the placement instead of falling back to a copy | runner: a refused link returns its error |
| `build-failure-booked-under-every-package` | a failed package of a batched build is given the reports of other packages of its group | cli conformance: one vet finding is reported under the other package too |
| `go-command-per-package` | every package gets a compile group of its own, so a run starts one `go test -c` per package | perf: twelve staged packages start twelve `go test -c` instead of one |
| `same-named-packages-share-a-stage-dir` | every compile group builds into one stage dir, so a later group's binary replaces an earlier one's of the same name | cli conformance: one of two `util` packages does not run its suite |
| `confirmed-binaries-reported-with-rebuilt` | the binaries go confirmed are reported in staged order beside those it rebuilt | runner: confirmed and rebuilt binaries ready together are reported in staged order |
| `suites-race-for-slots` | each suite queues for a process slot from its own goroutine, in no set order | cli conformance: after an edit to the last of four packages, it does not run first |
| `strip-overrides-goflags-ldflags` | the strip flag is added though GOFLAGS carries `-ldflags`, which it then overrides | cli conformance: a GOFLAGS `-X` value is not printed and the binary has no DWARF |
| `test-binaries-never-stripped` | test binaries keep their symbol table and DWARF on a plain run | cli conformance: a plain run's binary carries debug information |
| `profiled-binary-stripped` | a run with a profile flag strips its binary all the same | cli conformance: a `-cpuprofile` run's binary has no DWARF |
| `placed-binary-run-before-go-confirms-it` | a cached binary placed for go to confirm is handed out while go still runs, before go touched or replaced it | cli conformance: a run after a source change prints the old value |
| `shared-touch-read-as-confirmation` | the cache key leaves out GOFLAGS and a newer mtime on the placed binary counts as go's confirmation, though another run's go touches the same entry | cli conformance: a run with a GOFLAGS build tag beside a plain one executes the untagged binary |
| `goflags-n-accepted` | a `-n` the go command reads from `GOFLAGS` is no longer refused | cli conformance: a run under `GOFLAGS=-n` is not refused with the usage error |
| `go-settings-read-from-the-environment-alone` | the go command's settings are taken from the process environment and the host, never from `go env` | cli conformance: a `-n` set in go's env file is not refused |
| `stage-slot-named-for-the-host` | a package's stage slot is named for the CLI's own operating system, not the one go builds for | cli conformance: under another `GOOS` the package fails to build instead of failing at its start |
| `binary-cache-keyed-for-the-host` | the binary cache key takes the CLI's own platform, not the one go builds for | cli conformance: a run for another `GOOS` replaces the host's cached binary |
| `foreign-binary-start-unexplained` | a suite whose binary did not start is reported without the platform it was built for | cli conformance: the stderr of a run for another `GOOS` lacks the platform line |
| `unseen-cached-binary-confirmed` | a placed cached binary counts as confirmed once go exited 0, though go never touched it | runner: the row "same file, not newer, exit 0" reads confirmed, and the package is not built again |
| `goflags-dropped-from-the-build` | the go command that builds a run's binaries is started with `GOFLAGS` emptied | cli conformance: build tags and link flags given in GOFLAGS do not reach the binary |
| `stage-builds-without-vet` | the compile stage passes `-vet=off` to every build | cli conformance: a run without `-vet=off` misses a vet finding |
| `publish-leaves-its-temp-file` | a rebuilt binary is copied onto its cache entry and its temporary file is left beside it | cli conformance: runs at once leave a temporary file in the cache |
| `live-checkout-evicted` | the sweep evicts every key that records a checkout, not only one whose checkout is gone | runner: a key whose checkout exists loses its binaries |
| `cap-evicts-newest-first` | over its cap, the binary cache evicts the binaries used most recently first | runner: the newest binaries go and the oldest stay |
| `eviction-ignores-a-held-lock` | the binary cache sweep evicts a binary whose lock a run holds | runner: the locked binary goes and the next one stays |
| `eviction-ignores-a-use-since-the-scan` | the sweep evicts a binary a run used after the scan | runner: the binary used since the scan goes |
| `emptied-key-removed-with-its-new-lock` | the sweep removes an emptied key dir with `RemoveAll`, taking a lock file a run just created | runner: the key dir and its fresh lock file go |
| `gone-checkout-kept` | the sweep keeps the binaries of a key whose checkout no longer exists | cli conformance: the gone checkout's binary outlives the run |
| `unused-binaries-kept` | the sweep keeps binaries unused for 7 days | cli conformance: the stale binary outlives the run |
| `events-file-not-written` | the collector never tees the event stream into the `--events-file` file | cli conformance: the file differs from what -json prints |
| `events-file-replaces-output` | the `--events-file` file takes the event stream instead of sharing it with the run's own output | cli conformance: the summary, annotations and step summary differ from a run without the flag |
| `events-file-held-until-exit` | the `--events-file` file is buffered in memory and written only when the CLI exits | cli conformance: a CLI killed mid-run leaves the events of the suites that had ended out of the file |
| `events-file-open-error-ignored` | a `--events-file` path that cannot be created is ignored and the run goes on | cli conformance: the run builds its packages instead of exiting 2 at once |
| `live-relay-never-on` | `--live` is read but the collector never relays a suite's events before its process ends | cli conformance: neither suite's first pass is on stdout while both hold |
| `live-variable-misread` | `GOTEST_LIVE` is looked up under `GOTEST_AGENT`'s name | cli conformance: a run under `GOTEST_LIVE=1` writes nothing before its suites end |
| `live-flag-taken-by-a-text-run` | `--live` without `-json` is taken, and `--live=false` refused, instead of the other way round | cli conformance: the text run exits 0 instead of 2 |
| `live-relay-writes-a-suite-twice` | a relayed suite's events are written again from its kept output when the process ends | cli conformance: each suite's events differ from a run without `--live` |
| `live-relay-bypasses-the-events-file` | a relayed line goes straight to stdout, past the writer that opens packages and tees the `--events-file` | cli conformance: the events file differs from stdout |
| `package-verdict-after-its-first-suite` | a package's verdict is written when its first suite ends, not its last | cli conformance: the verdict precedes the other suite's end |
| `census-shared-by-live-suites` | every suite process's output is read by one census reading, as before suites could interleave | cli conformance: the method still hanging when the other suite ended is not named at the deadline |
| `group-expr-accepted` | an `ExclusiveGroup` the generator cannot resolve is read as the default group | cli conformance: the suite runs instead of exit 2 naming the accepted forms |
| `promote-refusal-unlocated` | a crasher file outside Go's corpus format is refused without its line | conformance: the fuzz promote It for a call in a crasher finds no `file:line` |
| `promote-refusal-promotes-the-rest` | a refused crasher fails the run but the session's other crashers are still promoted | conformance: the fuzz promote It for a call in a crasher finds the valid crasher promoted |
| `fuzz-session-not-recorded` | a fuzz session records none of the crashers it wrote | conformance: the fuzz session It finds promote adding no seed |
| `promote-takes-every-corpus-file` | promote takes every corpus file of a target, not only the latest session's | conformance: the fuzz promote It for a file the session did not write finds it promoted |
| `promote-splices-raw-leaves` | a decoding target's crasher whose re-run echoes nothing is spliced from its raw leaves | conformance: the fuzz promote It for a decoding target finds the raw leaf spliced |
| `stale-corpus-suggests-promote` | the stale-corpus warning tells the user to run promote | conformance: the fuzz session It finds promote in the warning |
| `fuzz-seed-error-at-flush` | a seed of the wrong type is reported where gotest flushes the seeds, not at its `f.Add` call | canary: the `fuzzseedtype` failure does not name the fixture's `f.Add` line |
| `promote-splices-the-echo-whole` | a decoding target's echo of several arguments is spliced as one value | conformance: the fuzz promote It for a decoding target of several arguments finds no seed added |
| `fuzz-session-drops-other-targets` | a fuzz session's record drops the crashers of targets it did not fuzz | conformance: the fuzz session It for another checkout finds its crasher not promoted |
| `spec-label-pipe-unescaped` | the Markdown spec leaves a pipe in a label unescaped | spec conformance: the When's line lacks its escaped pipe |
| `spec-label-line-break-kept` | the Markdown spec keeps a line break in a label | spec conformance: a label's second half is a line of its own; canary: the `specmarkdown` spec has a line that is no item |
| `spec-label-item-start-unescaped` | the Markdown spec leaves a label that opens a list, a heading, a quote or a code block as it is | spec conformance: the rows of `TestOpenings` open blocks inside their items |
| `spec-label-html-unescaped` | the Markdown spec leaves angle brackets in a label unescaped | spec conformance: a label's tags reach the reader as HTML; canary: the `specmarkdown` spec carries `<b>` |
| `spec-slash-splits-run` | the tree of a run splits every name at its slashes instead of placing it by the stream's order | spec conformance: the run's and the replay's spec show "reads a" as a level and labels that start or end with a slash, a When that ends with one and a parallel sibling cut into levels; canary: the `specmarkdown` live spec has no "reads a/b paths" row |
| `spec-slash-splits-source` | the spec read from source reads the text after a label's last slash as a level of its own | spec conformance: the static spec has no "reads a/b paths" row, splits labels that start or end with a slash into levels, and --declared sees rows the run never reported |
| `spec-excluded-method-unmarked` | the Markdown spec read from source leaves an X_ method's heading unmarked | spec conformance: the parked method's heading lacks EXCLUDED; canary: the `specmarkdown` static spec misses `- **Parked** — EXCLUDED` |
| `spec-label-link-unescaped` | the Markdown spec leaves brackets, asterisks, underscores and ampersands in a label as they are | spec conformance: a label's link, emphasis and entity reach the reader |
| `spec-slash-nests-under-a-finished-it` | the tree of a run nests an It under an earlier, finished It its label begins with | spec conformance: the run's spec shows "reads a/b" under "reads a" |
| `spec-slash-nests-under-a-declared-it` | the spec read from source nests an It under an earlier It its label begins with | spec conformance: the static spec shows "reads a/b" under "reads a" |
| `spec-group-failure-unshown` | the Markdown spec shows a group that failed on its own without a verdict | spec conformance: the failed When's item carries no FAIL and no message |
| `report-attention-dropped` | the spec lists nothing under Needs attention | spec conformance: the failure and the row not run are missing from the Markdown and the terminal spec |
| `terminal-suite-counts-dropped` | the terminal spec's suite lines lose their counts | spec conformance: `UserRepository — 2 passed` reads `UserRepository` |
| `terminal-label-never-wrapped` | the terminal spec's labels stay whole at any width | spec conformance: a label wider than the width stays on one line |
| `terminal-wrapped-when-redirected` | the terminal spec wraps at 100 columns even when stdout is not a terminal | spec conformance: a 143-column behavior is broken over lines in a redirected spec |
| `terminal-failures-not-listed` | the terminal spec leaves out its Needs attention block | spec conformance: no failure is listed after the packages |
| `report-provenance-dropped` | the Markdown spec's header leaves out where its numbers come from | spec conformance: no time range and no hiding part |
| `report-checkout-on-the-wrong-render` | the spec names the checkout when rendered from a saved stream and not for a live run | spec conformance: a live run in a fresh checkout names no commit, a saved stream rendered there names it |
| `report-suite-counts-dropped` | the Markdown spec's suite headings lose their counts | spec conformance: `#### UserRepository` carries no counts |
| `report-external-unmarked` | the Markdown spec heads an external suite like the internal one | spec conformance: no heading carries EXTERNAL |
| `report-short-durations-shown` | a When or an It shows a duration under a second | spec conformance: the 128ms When and It read `(128ms)` in the Markdown and terminal spec |
| `spec-method-durations-under-a-second-hidden` | suite and method rows show their duration only from one second up | spec conformance: the 128ms suite and method carry no duration |
| `spec-long-behavior-durations-hidden` | a When or an It never shows its duration | spec conformance: the 1.2s When and It carry none |
| `spec-unrun-method-duration-shown` | a Markdown method row without a verdict carries a duration | spec conformance: the method that never reported reads `(<1ms)` |
| `spec-terminal-unrun-row-timed` | a terminal row without a verdict carries a duration | spec conformance: the method that never reported reads `NOT RUN (<1ms)` |
| `shapes-grouped-suite-accepted` | a suite declared inside a type block is not refused | canary: the `shapes/grouped` package exits 0 instead of 2 |
| `shapes-grouped-fixture-accepted` | a fixture declared inside a type block is not refused | canary: the `shapes/groupedfixture` package exits 0 instead of 2 |
| `shapes-embedding-accepted` | an embedded field of a suite or fixture is never checked | canary: the embedding `shapes` packages are not refused with exit 2 |
| `shapes-nested-suite-accepted` | a suite-typed field of a suite is not refused | canary: the `shapes/nested` package exits 0 instead of 2 |
| `shapes-every-field-rejected` | every field of a suite or fixture is refused | canary: the `shapes/plain` package exits 2 instead of 0 |
| `alias-receiver-unresolved` | a method whose receiver names the suite through an alias is not read | canary: the `shapes/aliasrecv` package exits 2 instead of 0 |
| `alias-of-alias-skipped` | an alias of an alias is not unwrapped to the suite it names | canary: the `shapes/aliasalias` alias of an alias has no pass verdict |
| `defined-over-suite-accepted` | a defined type over a suite, or over any type that declares a case, is read as a helper with no case | canary: the `shapes/sigdefined` and `shapes/recvdefined` packages exit 0 instead of 2 |
| `receiver-matched-by-name` | a suite's methods are found by the receiver's name, not its type | canary: the `shapes/recvcollide` alias, named like another type of the aliased package, exits 2 instead of 0 |
| `method-results-accepted` | a Test method that returns a value is not refused | canary: the `shapes/sigresult` run has no line naming the returning method |
| `shared-fixture-in-test-file-accepted` | a shared fixture declared in a `_test.go` file is not refused | canary: the `shapes/sharedintest` package exits 1 instead of 2 |
| `cross-package-alias-methods-dropped` | an alias of another package's generic suite is read in its own package only | canary: the `shapes/xpkgcontract` package exits 2 instead of 0 |
| `cross-package-fixture-hooks-unchecked` | the hook signatures of another package's fixture are not checked | canary: the `shapes/xpkgfixture` package is not refused with the signature it needs |
| `cross-package-fixture-methods-unchecked` | a package fixture from another package is checked for its hooks alone, not its `FixtureConfig`, `Hydrate` or `Dehydrate` | canary: the `shapes/xpkgconfig` run fails to build instead of naming the method, and `shapes/xpkghydrate` runs instead of exiting 2 |
| `fixture-field-by-value-accepted` | a fixture field held by value is not refused | canary: the `shapes/fieldvalue` and `shapes/fieldalias` packages exit 1 instead of 2 |
| `fixture-field-alias-pointer-unbound` | a field typed by an alias of a fixture pointer is not seen as a fixture | canary: the `shapes/fieldaliasptr` package exits 1 instead of 0 |
| `fixture-field-duplicate-accepted` | a second field of the same fixture type is not refused | canary: the `shapes/fielddup` and `shapes/fielddupparent` packages exit 0 instead of 2 |
| `unreached-fixture-validated` | every type named like a fixture is checked, bound or not | canary: the `shapes/fieldunreferenced` package exits 2 instead of 0 |
| `lowercase-after-test-is-a-case` | a method continuing `Test` with a lowercase letter is read as a case | canary: the `shapes/nameistest` package exits 2 instead of 0 |
| `lowercase-case-taking-t-accepted` | a method taking its case's T under a name go test would not run passes as a helper | canary: the `shapes/namelower` package exits 0 instead of 2 |
| `caseless-suite-accepted` | a type named like a suite that declares no case is accepted | canary: the `shapes/caseless` package exits 0 instead of 2 and `discover` does not report it broken |
| `caseless-excluded-case-uncounted` | an excluded case does not count as a declared one | canary: the `shapes/excludedonly` package exits 2 instead of 0 |
| `caseless-helper-is-a-suite` | a type named like a suite is a suite even without a case | canary: the `shapes/caseless` package is refused at its helper field as a nested suite, not at the helper's declaration |
| `caseless-testify-base-collected` | a testify suite embedding testify's suite through a base is read as a gotest suite | conformance: the discovery It for a testify base suite sees exit 2 |
| `orphan-case-type-accepted` | case-named methods on a type that is no suite are never collected | conformance: the discovery It for a type nothing calls sees exit 0 instead of 2 |
| `orphan-case-called-helper-refused` | a helper a suite calls is refused as if nothing called it | conformance: the discovery It for a helper a suite calls sees exit 2 |
| `orphan-case-sibling-variant-unread` | calls are read from the declaring test variant alone | conformance: the discovery It for a helper only the external test package calls sees exit 2 |
| `orphan-case-non-test-file-refused` | a type a non-test file declares is read like one in a test file | conformance: the discovery It for a non-test file's type sees exit 2 |
| `orphan-generic-accepted` | a generic suite no alias instantiates is never refused | conformance: the discovery It for an uninstantiated generic suite sees exit 0 instead of 2 |
| `orphan-generic-instantiated-refused` | a generic suite is refused although an alias instantiates it | conformance: the discovery It for an instantiated generic suite sees exit 2 |
| `orphan-left-out-alias-unread` | an alias in a file a build tag leaves out is not read as an instantiation | conformance: the discovery It for a tag-off run sees exit 2 |
| `orphan-left-out-selector-unread` | a call in a file the build leaves out is not read as a call | conformance: the discovery It for a file of another platform sees exit 2 |
| `orphan-loaded-call-unread` | a call the type checker records on the helper's own type is ignored | conformance: the discovery It for a tag-on run sees exit 2 |
| `orphan-left-out-file-exempts-all` | any file the build leaves out exempts every helper | conformance: the discovery It for a helper no file names sees exit 0 |
| `orphan-interface-conversion-unread` | a helper handed to an interface is not read as reached | conformance: the discovery It for a harness package's interface sees exit 2 |
| `orphan-any-conversion-reaches-all` | any conversion to an interface reaches every method of the type | conformance: the discovery It for a helper converted to any sees exit 0 |
| `orphan-generic-excluded-refused` | an excluded generic suite without an alias is refused | conformance: the discovery It for an X_ generic suite sees exit 2 |
| `shared-unexported-advice-named` | the refusal of an unexported embedded type suggests a named field of it | conformance: the discovery It for an unexported embedded type misses the advice |
| `bare-case-name-ignored` | a suite method named Test, Benchmark or Fuzz alone that takes its case's handle is read past | conformance: the discovery It for a bare case name sees exit 0 instead of 2 |
| `bare-helper-name-refused` | a helper named Test, Benchmark or Fuzz alone is refused whatever it takes | conformance: the discovery It for a bare helper name sees exit 2 |
| `parallel-fixture-hooks-accepted` | a fixture hook that uses the fixture is accepted under a parallel suite | conformance: the discovery It for a racing fixture hook sees exit 0 instead of 2 |
| `parallel-stub-hooks-refused` | every fixture hook is taken to use the fixture | conformance: the discovery It for fixture hooks that never use the fixture sees exit 2 |
| `parallel-single-method-hooks-refused` | a parallel suite with one test method is refused for its fixture's hooks | conformance: the discovery It for a one-method suite sees exit 2 |
| `parallel-setenv-accepted` | Setenv in a method of a parallel suite is accepted | conformance: the discovery It for Setenv under Parallel sees exit 1 instead of 2 |
| `parallel-setenv-beforeall-refused` | Setenv in BeforeAll of a parallel suite is refused | conformance: the discovery It for Setenv in BeforeAll sees exit 2 |
| `shared-embedded-field-accepted` | a shared fixture's embedded type with exported fields is left out of the transfer in silence | conformance: the discovery It for an embedded shared fixture field sees exit 1 instead of 2 |
| `shared-inert-embedded-refused` | an embedded type without exported fields is refused like one with them | conformance: the discovery It for inert embedded fields sees exit 2 |
| `shared-promoted-hydrate-unread` | Hydrate's assignments of promoted fields are not read | conformance: the discovery It for a fully hydrated embedded struct sees exit 2 |
| `shared-partial-hydrate-accepted` | an embedded struct Hydrate assigns in part is accepted | conformance: the discovery It for a partly hydrated embedded struct sees exit 0 |
| `shared-embedded-nonstruct-accepted` | an embedded interface or non-struct type is left out of the transfer in silence | conformance: the discovery It for an embedded non-struct type sees exit 1 instead of 2 |
| `shared-hydrated-embedded-refused` | an embedded field Hydrate assigns is refused | conformance: the discovery It for a hydrated embedded handle sees exit 2 |
| `shared-interface-field-accepted` | a shared fixture's transfer field of an interface type with methods is accepted | conformance: the discovery It for an interface transfer field sees exit 0 instead of 2 |
| `shared-self-referential-type-unguarded` | the transfer check reads a type that refers to itself without end | conformance: the discovery It for a self-referential transfer field sees the generator's stack overflow, exit 2 |
| `harness-imports-unaliased` | the generated harness imports `strconv` under its own name | canary: the `shapes/gencontext` package, which declares `strconv`, exits 2 instead of 0 |
| `harness-imports-collide-by-name` | two imported packages of the same name get the same alias | canary: the `shapes/genpgpg` package exits 2 instead of 0 |
| `predeclared-clash-accepted` | a package redeclaring a name Go predeclares that the harness uses is generated for | conformance: the discovery It for `shapes/genpredeclared` sees a build failure instead of the located refusal |
| `generate-loads-stale-files` | the go command compiles the generated files on disk when a broken package is built for its report | gotestgen: the report of the broken `shapes/stalebroken` names the stale generated file's `OldTestSuite` |
| `dependency-failure-read-as-a-wrong-signature` | a package that compiles but imports one that does not is loaded as intact, so a fixture bound from that import reads as a wrong signature | gotestgen: the suite package of `brokendep` is not booked broken with `fix`'s report |
| `generate-keeps-a-suiteless-variants-file` | `generate` leaves the generated file of a variant that no longer has suites | discovery conformance: the external harness of the renamed `genrename` is still there |
| `discover-reads-stale-files` | a load parses the generated files on disk as written | canary: `discover` does not list `shapes/stalerename`'s NewTestSuite alone |
| `generate-rewrites-unchanged` | `generate` writes a generated file whose content did not change | conformance: the discovery It for an unchanged generated file finds a new mtime |
| `compile-overlay-keeps-stale-files` | a run's overlay stubs no generated file it does not regenerate | conformance: the discovery It for a stale generated file fails to build |
| `tags-flag-unnormalized` | `--tags` is not spelled as go's `-tags` | conformance: the discovery It for `--tags=` sees `--tags` refused as an unknown flag with exit 2 |
| `scaffold-package-path-loaded-as-pattern` | `scaffold` loads a type's or function's package path as a pattern from the working directory, not from the path itself | conformance: the CLI scaffold It for an absolute package path named from outside the module fails with exit 1 |
| `scaffold-absolute-package-path-not-a-path` | an absolute package path is not read as a directory path | conformance: the CLI scaffold It for a package path through a symlinked directory fails with exit 1 |
| `scaffold-generic-type-accepted` | `scaffold` writes a suite for a generic type | conformance: the CLI scaffold It for a generic type sees exit 0 and a written file |
| `scaffold-caseless-type-written` | `scaffold` writes a suite without a case for a type without an exported method | conformance: the CLI scaffold It for such a type sees exit 0 and a written file |
| `scaffold-suite-name-read-from-non-test-files` | the suite-name check reads only the package's non-test files | conformance: the CLI scaffold It for a suite name a test file declares sees exit 0 and a duplicate written |
| `scaffold-subject-self-qualified` | the type scaffold names its subject through its own package | conformance: the CLI scaffold It for a type with methods sees go vet fail |
| `scaffold-ignores-symlinks` | `scaffold` loads a file's package by its directory as a pattern, not from the directory itself | conformance: the CLI scaffold It for a file named through a symlinked directory fails with exit 1 |
| `scaffold-working-directory-resolved` | `scaffold` loads a type's package from its directory as the go command resolves it, not as the working directory names it | conformance: the CLI scaffold It for a symlinked working directory sees the generated file named by a path through the real directory |
| `migrate-workspace-dir-resolved` | migrate loads a directory by its resolved path, which the go command judges outside a go.work reached through a symlink | conformance: the migrate It for a workspace through a symlinked directory sees the file left unchecked |
| `focus-decided-per-package` | the generator decides focus for each package on its own, not for the whole run | canary: the `shapes/focusacross` unfocused suite is not skipped and its fixtures start |
| `focus-decided-per-variant` | the external test package decides its focus on its own | canary: the `shapes/focusvariants` external suite is not skipped |
| `focus-ci-guard-dropped` | the `--ci` focus guard lets a focused run through | conformance: the discovery It for `--ci` sees exit 0 instead of 1 |
| `external-generic-alias-dropped` | an alias of a generic suite in the external test package is read as a suite without cases | canary: none of the `shapes/pxgenericalias` aliases' methods passes |
| `focus-method-not-run-wide` | only a focused suite, never a focused method, focuses the whole run | canary: the `shapes/focusmethod` unfocused suite in the other package is not skipped |
| `focus-fuzz-method-not-run-wide` | a focused fuzz method does not focus the whole run | conformance: the discovery It for a focused fuzz method sees the unfocused suite in the other package run |
| `generate-narrows-under-focus` | `generate` narrows each harness to the run's focus, so a package without a focused item loses its harness | discovery conformance: the unfocused method and the other package's harness are missing, and go test does not run them |
| `generate-focus-unannounced` | `generate` writes every harness whole under a focus but says nothing | discovery conformance: stderr holds no note |
| `focus-ignored-by-a-run` | a run generates the whole harness, ignoring the focus | discovery conformance: the run of the focused packages runs the unfocused method and the other suite |
| `hooks-calling-t-alias-unseen` | the hooks of a generic suite another package declares are read with the alias's package's types | cli conformance: the cross-package alias row runs instead of failing with exit 2 |
| `fuzz-alias-methods-read-in-alias-package` | a fuzz method of a generic suite another package declares is read with the alias's package's types | conformance: the fuzz It for a cross-package alias sees the method refused as never calling `f.Fuzz` |
| `fuzz-alias-type-parameter-unread` | a fuzz callback's type parameter is not read as the type the alias instantiates | conformance: the fuzz It for a type-parameter callback sees the target refused as not fuzzable |
| `testify-suite-generated` | the generator reads a testify suite as a gotest suite | cli conformance: the package holding a testify suite beside a gotest suite fails with exit 2 |
| `lint-generation-rejects-silent` | the `generation-rejects` lint rule reports nothing | conformance: the lint It for a package the generator rejects finds no `generation-rejects` finding |
| `discover-rejected-not-broken` | `discover` lists a package the generator rejects without marking it broken | conformance: the lint It for `discover` on a rejected package sees no `broken` flag |
| `lint-suite-declaration-silent` | `suite-declaration` never reports a suite inside a type block | conformance: the lint It for a suite in a type block finds no `suite-declaration` finding |
| `lint-suite-declaration-fix-drops-comment` | the `suite-declaration` fix moves the suite without its doc comment | conformance: the lint `-fix` It finds the doc comment left behind in the block |
| `lint-no-embedding-silent` | `no-embedding` never reports a field | conformance: the lint It for an embedded fixture finds no `no-embedding` finding |
| `lint-fixture-hook-call-silent` | `fixture-hook-call` never reports a call | conformance: the lint It for a hook call finds no `fixture-hook-call` finding |
| `lint-fixture-hook-call-own-connect` | a shared fixture's `BeforeAll` calling its own `Hydrate` is reported as a hook called twice | conformance: the lint It for a shared fixture connecting in its own setup finds the call reported |
| `lint-error-mapping-accepts-implementers` | a nil check maps to `NoError`/`Error` for any type implementing error, a concrete pointer included | conformance: the lint It for a concrete pointer's nil comparison sees a typed nil fail `NoError` |
| `lint-nil-check-of-interface-fixed` | `Nil`/`NotNil` of an error is fixed into `NoError`/`Error` | conformance: the lint It for a Nil check of an interface sees an error holding a nil pointer flip its verdict |
| `lint-type-parameter-read-as-constraint` | a type parameter's operand is read as its constraint interface, not its core type | conformance: the lint It for type parameters finds no `Zero` fix and a `Zero` that does not compile |
| `lint-len-rewrite-any-operand` | a length rewrite is offered whatever the operand's type, a pointer to an array or an interface included | conformance: the lint It for lengths finds a rewritten row whose verdict changed |
| `lint-equality-structure-reaching-pointers` | `True(a == b)` on values that reach a pointer is rewritten into `Equal` | conformance: the lint It for equalities finds the struct row's verdict changed |
| `lint-type-argument-ignored` | `Equal` under an explicit type argument is rewritten by the operand's own type | conformance: the lint It for type arguments finds a rewritten row whose verdict changed |
| `lint-errors-is-fixed` | `True(errors.Is(err, target))` gets an `ErrorIs` fix | conformance: the lint It for `errors.Is` finds the nil-target row's verdict changed |
| `lint-guard-fixed` | `ErrorIs` with a nil target is rewritten into `NoError` | conformance: the lint It for guards finds the row's verdict changed |
| `lint-redundant-notnil-unguarded` | a `NotNil` that fails its type guard is removed as redundant | conformance: the lint It for redundant assertions finds the string row's verdict changed |
| `lint-redundant-notnil-of-an-interface` | a `NotNil` of an interface or of a type parameter with no core type is removed as redundant | conformance: the lint It for such operands finds the `NotNil` removed and the verdict changed |
| `lint-redundant-len-zero-read-by-text` | a `Len` length is read by its text, so a zero written `0x0` or `00` counts as non-zero and the `NotEmpty` or `NotNil` before it is removed | conformance: the lint It for a Len of zero finds the assertion removed and the verdict changed |
| `lint-redundant-impure-operand` | an assertion before one on the same call or receive is removed as redundant | conformance: the lint It for impure operands finds the call rows' verdicts changed |
| `lint-redundant-impure-argument` | only the checked operand must be pure; a call among the other arguments may write it | conformance: the lint It for impure operands finds the target-call row's verdict changed |
| `lint-bool-rewrite-any-operand` | `Equal(t, true, v)` becomes `True(t, v)` whatever `v`'s type | conformance: the lint It for bool literals sees the fix for a named bool and an `any` fail to compile |
| `lint-error-contains-any-receiver` | `Contains(t, v.Error(), s)` becomes `ErrorContains` on a receiver that does not implement error | conformance: the lint It for Error searches sees the fix fail to compile |
| `lint-float-ordering-rewritten` | float orderings are rewritten into the ordering assertions | conformance: the lint It for float comparisons sees NaN rows flip their verdict |
| `lint-fix-all-or-nothing` | a `-fix` run with one fix that does not compile applies none | conformance: the lint `-fix` It finds the run failed and the other fixes unwritten |
| `lint-fix-errors-repeated` | a compiler error is listed again as the go command printed it | conformance: the lint It for a target that does not compile counts its error twice |
| `lint-rule-testify-suites-checked` | a struct embedding testify's `suite.Suite` is read as a gotest suite | conformance: the lint It for a testify suite finds gotest suite rules or generation-rejects reporting on it |
| `lint-rule-own-t-method-escapes` | a `T()` call on any type counts as the `*gotest.T` escape | conformance: the lint It for a type with its own `T` method finds `t-escape` findings |
| `lint-escape-b-loop-unreported` | `Loop` through `b.B()` is not reported | conformance: the lint It for a benchmark escaping to `testing.B` finds no `Loop` finding with a fix |
| `lint-escape-f-add-unreported` | `Add` through `f.F()` is not reported | conformance: the lint It for a fuzz target escaping to `testing.F` finds no seed finding |
| `lint-escape-bench-loop-through-b` | the bench and fuzz rules do not read `b.B()` or `f.F()` as the benchmark or fuzz target | conformance: the lint It for a loop written through the escape finds `bench-loop` reporting the loop |
| `lint-escape-own-b-method-reported` | a `B()` call on any type counts as the `*gotest.B` escape | conformance: the lint It for a type with its own `B` method finds `t-escape` findings |
| `lint-escape-fix-on-t-only` | a method reached through an escape is fixed onto the wrapper only through `t.T()` | conformance: the lint `-fix` It for a benchmark looping through `b.B()` finds `b.B().Loop` left in place |
| `lint-escape-env-through-b-unreported` | `Setenv` and `TempDir` are no escapes through any wrapper | conformance: the lint Its for `Name`, `Setenv` and `TempDir` through `t.T()`, `b.B()` and `f.F()` find no finding with a fix, and the `-fix` It finds `b.B().TempDir` left in place |
| `lint-rule-poll-scope-misses-helpers` | `poll-scope` never reports the outer `t` passed to a helper | conformance: the lint It for a helper inside a polling callback finds no `poll-scope` finding |
| `lint-rule-len-message-reads-equal` | `True(t, len(x) != 0)` is reported as a `len == 0` check | conformance: the lint It for `len(x) != 0` finds the message naming `== 0` |
| `lint-rule-redundant-fix-drops-message` | the `assertion-redundant` fix drops the removed assertion's message | conformance: the lint `-fix` It finds the stronger assertion without the message |
| `lint-rule-simplify-fix-drops-comments` | the `assertion-simplify` fix drops comments between the arguments | conformance: the lint `-fix` It finds the comment gone |
| `lint-fail-guard-row-ending-guard-fixed` | `fail-guard` fixes a guard on an Each row's T that ends the method with `FailNow` or a return | conformance: the lint It for a guard that ends the method finds it reported |
| `lint-fail-guard-row-alias-unread` | `fail-guard` reads an alias of an Each row's T as a T that halts | conformance: the lint It for a guard that ends the method finds the alias's guard reported |
| `lint-fail-guard-row-chain-split` | `fail-guard` splits an or-chained or else-if guard on an Each row's T into assertions that all run | conformance: the lint It for a guard of several conditions finds it reported |
| `lint-fail-guard-row-claims-a-halt` | `fail-guard` says an assertion on an Each row's T halts where `Errorf` goes on, and offers no fix | conformance: the lint It for a guard that goes on finds the `Errorf` guard without a fix |
| `lint-t-escape-row-fixed-onto-the-row` | `t-escape` fixes an assertion given an Each row's `T()` into one given the row, which goes on | conformance: the lint It for an assertion given a row's `T()` finds it reported |
| `lint-redundant-row-pair-removed` | `assertion-redundant` removes one of a pair split between an Each row's T and another T | conformance: the lint It for a pair across a row's T finds the split pairs reported |
| `lint-rule-fail-guard-ignores-shadow` | `fail-guard` takes a local that shadows the `gotest` import for the package | conformance: the lint It for a local named `gotest` finds the guard in its scope reported |
| `lint-erg-bare-nolint-reason-ignored` | a bare `//nolint` followed by a reason is not read as a nolint comment | conformance: the lint It for a bare nolint comment finds the line's finding reported |
| `lint-erg-nolint-all-is-a-rule` | `//nolint:all` names a rule called `all` instead of every rule | conformance: the lint It for `nolint:all` finds the line's finding reported |
| `lint-erg-unknown-nolint-silent` | a nolint comment naming an unknown rule is never reported | conformance: the lint It for an unknown rule finds no `nolint-unknown` finding |
| `lint-erg-unknown-nolint-suppressible` | the unknown-rule finding goes through nolint suppression | conformance: the lint It for `nolint:all,not-a-rule` finds the comment silencing its own finding |
| `lint-erg-foreign-nolint-unknown` | a golangci-lint linter's id counts as an unknown rule | conformance: the lint It for another linter's rule finds a `nolint-unknown` finding |
| `lint-nolint-reason-silent` | a nolint comment without a reason is never reported | conformance: the lint It for a comment without a reason finds no `nolint-reason` finding |
| `lint-nolint-reason-suppressible` | the `nolint-reason` finding goes through nolint suppression | conformance: the lint It for `nolint:nolint-reason,stdlib-test` finds the comment silencing its own finding |
| `lint-nolint-reason-unread` | the reason after a nolint comment's rules is dropped | conformance: the lint It for a reason after the rules finds `nolint-reason` findings on reasoned comments |
| `lint-nolint-reason-foreign` | a comment naming only another linter's rule needs a reason too | conformance: the lint It for another linter's comment finds a `nolint-reason` finding |
| `lint-suppressions-unsorted` | `-suppressions` sorts files in reverse | conformance: the lint It for the list finds `nolint_test.go` before `a_test.go` |
| `lint-suppressions-never-used` | `-suppressions` marks no comment as having suppressed a finding | conformance: the lint It for `suppressed` finds every entry false |
| `lint-suppressions-foreign-listed` | `-suppressions` lists a comment naming only another linter's rule | conformance: the lint It for foreign comments finds the `gosec` comment listed |
| `lint-suppressions-beside-accepted` | `-suppressions` takes `-json` and `-fix` beside it | conformance: the lint It for the pair sees exit 0, not 2 |
| `lint-erg-generated-untracked-reported` | `generated-file` reports a generated file git does not track | conformance: the lint It for an untracked generated file finds it reported |
| `lint-erg-git-failure-reads-as-outside` | `generated-file` reads every git failure as lying outside a repository | conformance: the lint It for an unreadable repository finds the plain checked-in finding |
| `lint-erg-generated-tracked-dropped` | `generated-file` treats every file in a git repository as untracked | conformance: the lint It for a staged generated file finds no finding |
| `lint-erg-generated-no-git-dropped` | `generated-file` reads a failed `git ls-files` as untracked | conformance: the lint It outside a git repository finds no finding |
| `lint-erg-integrity-skip-usage` | `-skip-<integrity rule>` falls through to the driver's usage text | conformance: the lint It for `-skip-focus` finds the usage text instead of the refusal |
| `lint-erg-nolint-allow-ignored` | a linter `-nolint-allow` lists is still an unknown rule in a nolint comment | conformance: the lint It for `-nolint-allow` finds two `nolint-unknown` findings |
| `lint-erg-config-nolint-allow-ignored` | `lint.nolint-allow` of `.gotest.yml` never reaches the analyzer | conformance: the lint It for a linter the project lists finds `nolint-unknown` findings |
| `lint-erg-config-nolint-allow-unchecked` | an entry of `lint.nolint-allow` that is no linter name is accepted | conformance: the lint It for such an entry sees exit 3, not 2 |
| `lint-plain-line-without-rule` | a plain finding line ends without its rule | conformance: the lint It for rule names finds no `(stdlib-test)` at the line end |
| `lint-json-message-carries-rule` | the rule is appended to the diagnostic's message, so `-json` carries it twice | conformance: the lint It for rule names finds the `-json` message changed |
| `lint-poll-scope-names-untyped` | inside a poll callback, a call that only shares an assertion's name is reported whatever its first argument | conformance: the lint It for namesakes finds `strings.Contains` and three more reported |
| `lint-generation-rejects-hidden-by-any-finding` | a skippable rule's finding, shown or suppressed, hides the generator's rejection of its line | conformance: the lint It for another finding on the rejected line finds the two fuzz rejections gone |
| `lint-generation-rejects-never-stands-down` | the generator's rejection is reported beside an integrity finding shown on its line | conformance: the lint It for an integrity finding on the line finds two findings on line 9 |
| `lint-bench-loop-ignores-helpers` | bench-loop reads only the benchmark's own body, not the helper it hands `b` to | conformance: the lint It for helpers finds `BenchmarkDelegated` reported |
| `lint-reach-foreign-unread` | lint reads no fact of another package of the module: every helper there is unread | conformance: the lint Its for helpers of another package find no finding through them, and go vet none |
| `lint-reach-nolint-ignored` | a nolint comment in a helper's package does not keep the misuse out of its fact | conformance: the lint It for the nolint comment finds the call to the helper reported |
| `lint-reach-rounds-capped` | helpers are followed for five rounds instead of to a fixed point | conformance: the lint It for twelve helpers finds the Cleanups unreported |
| `lint-reach-oracle-ignores-helpers` | fuzz-no-oracle reads only the callback's own body, not the helper it hands t to | conformance: the lint It for helpers finds `FuzzLocal` and `FuzzImported` reported |
| `lint-reach-read-callee-does-all` | a callee lint reads counts as doing what an absence rule looks for, whatever it does | conformance: the lint It for a helper that asserts nothing finds `FuzzNoAssert` unreported |
| `lint-reach-unread-does-nothing` | a callee lint cannot read counts as doing nothing an absence rule looks for | conformance: the lint It for a function value finds `FuzzFuncValue` reported |
| `lint-reach-hook-io-helpers-dropped` | fuzz-hook-io reads only the hook's own body | conformance: the lint It for IO two calls deep finds the open unreported |
| `lint-reach-hook-helpers-dropped` | fixture-hook-call reads only the method's own body | conformance: the lint It for a hook called by a helper finds it unreported |
| `lint-reach-globals-dropped` | shared-fixture-undeclared reads only the method's own body | conformance: the lint It for a helper reading a shared fixture finds it unreported |
| `lint-reach-bench-wait-helpers-dropped` | bench-wait reads only the measured loop itself | conformance: the lint It for a helper that sleeps finds the sleep unreported |
| `lint-reach-bench-wait-any-file` | bench-wait reports a wait in the code under test | conformance: the lint It for the code under test finds its wait reported |
| `lint-reach-tb-unread` | a helper's testing.TB parameter is read as no testing value | conformance: the lint It for a testing.TB helper finds the Cleanup unreported |
| `lint-bench-loop-any-handoff` | any call the benchmark hands `b` to counts as its loop | conformance: the lint It for a helper that only asserts finds `BenchmarkAsserted` unreported |
| `lint-dropped-case-silent` | `dropped-case` never runs | conformance: the lint Its for cases that never run find no `dropped-case` finding |
| `lint-dropped-case-called-helper-reported` | `dropped-case` reports a helper's case the package calls | conformance: the lint It for a called helper finds `Harness.TestConnection` reported |
| `lint-dropped-case-aliased-generic-reported` | `dropped-case` reports a generic suite an alias instantiates | conformance: the lint It for an aliased generic finds `StoreContractTestSuite` reported |
| `lint-dropped-case-own-package-uses` | gotest lint reads the uses of the internal test package only | conformance: the lint It for cases the external package reaches finds them reported |
| `lint-dropped-case-silenced-by-other-files` | any other test file in the directory silences the rule, a comment included | conformance: the lint It for a case reached from nowhere finds none reported |
| `lint-dropped-case-one-package-unproven` | a driver seeing one test package reports as if it saw all | conformance: the go vet It finds `never runs` in a directory with an external test package |
| `lint-dropped-case-one-package-silent` | a driver seeing one test package never reports | conformance: the go vet It finds no finding in a directory with one test package |
| `lint-exported-analyzer-reports-nothing` | the analyzer `pkg/lint` exports reports nothing | conformance: the lint It for `go vet -vettool` sees go vet pass |
| `lint-gh-properties-unescaped` | an annotation's properties keep their `:` and `,` unescaped | conformance: the lint `--github` It finds the comma of the file name unescaped |
| `lint-gh-paths-from-working-directory` | annotation paths are relative to the working directory, not `$GITHUB_WORKSPACE` | conformance: the lint `--github` It for a step in a subdirectory finds a `../` path |
| `lint-gh-cut-splits-rune` | a long annotation is cut at its byte cap, inside a multibyte character | conformance: the lint `--github` It finds the output is not valid UTF-8 |
| `lint-gh-false-still-arms` | `--github=false` arms the annotations like a bare `--github` | conformance: the lint It for `--github=false` finds `::error` on stdout |
| `lint-gh-bad-value-accepted` | a `--github` value that is no boolean is accepted | conformance: the lint It for a value that is no boolean sees exit 3, not 2 |
| `toggle-focus-declaring-file-only` | `refactor toggle-focus` renames only the references in the file that declares the suite | conformance: the discovery It for a suite spread over several files finds receivers left unrenamed |
| `rename-skips-instantiations` | the rename engine does not look inside a type instantiation, so `X[T]` receivers, literals and aliases keep the old name | conformance: the discovery It for a generic suite finds them unrenamed |
| `toggle-focus-external-package-skipped` | `refactor toggle-focus` leaves the external test package out | conformance: the discovery It for the external test package finds its reference unrenamed |
| `rename-embedded-field-skipped` | the rename engine leaves the selectors and literal keys that name an embedded suite's field | conformance: the discovery and lint Its for an embedded suite find `BaseTestSuite` left in the wrapper |
| `toggle-constrained-files-unloaded` | `refactor toggle-focus` never type-checks a file a build constraint leaves out | conformance: the discovery It for files behind a build constraint sees the toggle refused |
| `toggle-unresolved-reference-accepted` | a name in a file no build type-checks is left as it was without a word | conformance: the discovery It for an unresolvable reference sees exit 0 |
| `toggle-interface-method-renamed` | a method an interface in the package names is renamed anyway | conformance: the discovery It for an interface method sees exit 0 |
| `toggle-name-taken-ignored` | a toggle to a name already declared goes ahead | conformance: the discovery It for a taken name sees exit 0 |
| `rename-by-spelling` | the rename engine renames every identifier spelled like the suite | conformance: the discovery It for a reused name finds the other scope's identifiers renamed |
| `lint-focus-fix-declaring-file-only` | the `focus` fix renames only the references in the file that declares the suite | conformance: the lint `-fix` It for a suite spread over several files finds the fix dropped |
| `rename-generic-type-unnamed` | the rename engine cannot name a generic type, so the `focus` fix renames only its declaration | conformance: the lint `-fix` It for a generic suite finds the fix dropped |
| `lint-focus-fix-external-package-skipped` | the `focus` fix leaves the external test package out | conformance: the lint `-fix` It for the external test package finds the fix dropped |
| `lint-focus-tests-only` | the `focus` rule reports only focused suites and Test methods, not benchmark or fuzz methods | conformance: the lint `-fix` It for benchmark and fuzz methods finds their `F_` left |
| `lint-focus-constrained-files-skipped` | the `focus` fix leaves the files a build constraint leaves out | conformance: the lint `-fix` It for files behind a build constraint finds the focus left there |
| `lint-focus-unresolved-accepted` | a constrained file no build type-checks is renamed past | conformance: the lint `-fix` It for such a file finds the fix applied |
| `migrate-base-tests-not-forwarded` | a child of a base suite gets no forwarding method for the base's tests | conformance: the migrate Its for a child of a base, a base by pointer, a generic base and a base's tests among the child's find the base's test unforwarded |
| `migrate-helper-keeps-suite-name` | a base no runner ran keeps a name gotest reads as a suite | conformance: the migrate It for the helper base finds the base still named BaseTestSuite |
| `migrate-helper-name-collision-ignored` | a base's helper name already declared is taken anyway | conformance: the migrate It for a taken helper name finds no marker naming the collision |
| `migrate-caseless-suite-migrated` | a testify suite that declares no test is migrated to a suite without a case | conformance: the migrate It for a suite with no test finds no marker |
| `migrate-value-embedding-refused` | a child embedding its base by value is refused as before | conformance: every migrate It whose child embeds its base by value finds the child refused under the embedding marker |
| `migrate-helper-keeps-suite-embedding` | a helper base keeps its `suite.Suite` embedding | conformance: the migrate It for a child of a base finds a testify lint finding |
| `migrate-outside-base-ignored` | a base declared outside the migrated test files does not fail the run | conformance: the migrate It for an outside base finds an exit other than 2 |
| `migrate-goroutine-assertion-translated` | an assertion inside a `go` statement is translated like any other | conformance: the migrate It for an assertion on a goroutine finds no marker |
| `migrate-elements-compared-by-identity` | `ElementsMatch`/`Subset` over pointer or interface elements are translated | conformance: the migrate It for elements compared deeply finds no marker |
| `migrate-interface-zero-translated` | `Zero` on an interface-typed value is translated | conformance: the migrate It for Zero or Empty on an interface finds no `Zero` marker |
| `migrate-untyped-constant-converted` | `Equal` with an untyped constant of another type than the value is translated | conformance: the migrate It for an untyped constant finds no marker |
| `migrate-teardown-guarantee-unmarked` | a `SetupSuite` that can stop early leaves `AfterAll` unmarked | conformance: the migrate It for TearDownSuite beside such a SetupSuite finds no marker |
| `migrate-lifecycle-bypass-kept` | `s.T().Parallel()` and `s.T().Cleanup` become `t.T()` calls with no marker | conformance: the migrate It for Parallel and Cleanup finds no marker |
| `migrate-order-change-unnoted` | a suite whose tests gotest runs in another order gets no note | conformance: the migrate It for tests in another order finds no note |
| `migrate-forwards-before-own-tests` | a base's forwarded tests all go right after the child's type | conformance: the migrate It for a base's tests among the child's finds them out of name order |
| `migrate-load-mod-flag-dropped` | the package load runs without `-mod=readonly`, so `GOFLAGS=-mod=mod` lets the go command write go.sum | conformance: the migrate It for `GOFLAGS=-mod=mod` finds go.sum changed |
| `migrate-import-lines-kept` | removed testify imports leave their lines behind as blank lines | conformance: the migrate It for testify imports between others finds a blank line in the block |
| `migrate-pointer-embedding-refused` | a child embedding its base by a pointer its runner sets fresh is refused | conformance: the migrate It for a base embedded by pointer finds the exit 1 of a marker |
| `migrate-generic-base-refused` | a generic base embedded by a child is refused like a generic suite run directly | conformance: the migrate It for a generic base finds the exit 1 of a marker |
| `migrate-local-embedding-unexplained` | a local struct embedding a base is marked without the package-level reason | conformance: the migrate It for a local or anonymous embedding finds the old marker |
| `migrate-nontest-base-exits-2` | a base in a non-test file of the suite's directory fails the run with exit 2 | conformance: the migrate It for a base in a non-test file finds exit 2 |
| `migrate-child-method-keeps-no-t` | a child's method calling a base method that gains t gets no t | conformance: the migrate It for a child's method calling the base finds a compile marker |
| `migrate-interface-notnil-guarded` | `NotNil` on an interface becomes `gotest.NotZero`, which passes a typed nil testify failed | conformance: the migrate It for NotNil on an interface finds no marker |
| `migrate-import-comment-orphaned` | a removed import leaves its comment behind | conformance: the migrate It for a comment on a removed import finds the comment in the import block |
| `migrate-setup-callee-unfollowed` | a `SetupSuite` that stops only through a helper, a suite method or code handed its T counts as unable to stop | conformance: the migrate It for a SetupSuite stopping through what it calls finds no marker |
| `migrate-base-setup-ignored` | a `SetupSuite` the child has from its base is not read | conformance: the migrate It for suite hooks a base gives finds no marker on the child's AfterAll |
| `migrate-qualified-constant-converted` | an untyped constant named through its package counts as typed | conformance: the migrate It for a constant of another package finds no marker |
| `migrate-concrete-types-instantiated` | `Equal`/`NotEqual` of two concrete types is instantiated with one of them | conformance: the migrate It for two concrete types finds no marker |
| `migrate-interface-equal-uninstantiated` | `Equal`/`NotEqual` of an interface and a value it holds is left to inference | conformance: the migrate It for two concrete types finds the interface comparison uninstantiated |
| `migrate-pointer-array-len-translated` | `Len` on a pointer to an array is translated | conformance: the migrate It for Len on a pointer to an array finds no marker |
| `migrate-nan-indelta-translated` | `InDelta` is translated whatever may be NaN | conformance: the migrate It for InDelta where a NaN decides finds no marker |
| `migrate-workspace-vendor-ignored` | the vendor directory is looked for beside go.mod even where a workspace governs | conformance: the migrate It for a vendored workspace finds the load failing offline |
| `migrate-goenv-gowork-ignored` | the workspace is resolved without the `go env -w` settings | conformance: the migrate It for a workspace turned off by go env finds the load failing offline |
| `migrate-comment-drifts-to-next-call` | the converted assertion's callee keeps the positions of the source it was parsed from | conformance: the migrate It for trailing comments finds `// one` inside the next call |
| `migrate-exact-forms-unmapped` | `WithinDuration` is left unmapped | conformance: the migrate It for exact gotest forms sees exit 1 and a marker |
| `migrate-positive-float-translated` | `Positive` on a float is translated into `Greater` against 0 | conformance: the migrate It for the forms left unconverted finds no marker on `s.Positive(f)` |
| `migrate-summary-silent` | migrate prints no closing summary of what it did not keep | conformance: the migrate It for the closing summary finds no `Not kept` section |
| `migrate-summary-always` | the `Not kept` header is printed with nothing under it | conformance: the migrate It for a migration with nothing to say finds the header |
| `migrate-unran-base-test-kept` | a base test every child overrides is carried over, a case on a helper | conformance: the migrate It for such a test finds it in the output and the run refused |
| `migrate-called-base-test-removed` | a base test something calls is removed with the ones no suite ran | conformance: the migrate It for the kept tests finds `TestCalled` gone |
| `e2e-bench-note-dropped` | a test run drops the note on the benchmarks it left out | conformance: the CLI It for a package that declares a benchmark sees no note on stderr |
| `e2e-excluded-suite-passes` | an X_ suite is booked as passed, not skipped | conformance: the discovery It for an X_ suite sees it not reported skipped |
| `e2e-discover-when-kind-misnamed` | discover reports a When's kind as it | conformance: the discovery It for a When with Its sees the wrong kind |
| `e2e-when-connective-dropped` | a When's label loses its when on every surface | conformance: the spec It for labels with underscores sees discover's When label without when |
| `e2e-run-spec-labels-reconstructed` | a run's spec ignores the labels source declares | conformance: the spec It for a run's spec sees underscores turned into spaces |
| `e2e-static-spec-labels-reconstructed` | the spec read from source ignores the labels as written | conformance: the spec It for --static sees underscores turned into spaces |
| `each-row-constant-named-by-index` | the spec read from source names a table row a constant names by its index | conformance: the spec Its for a row named by a constant see `#0` rows |
| `each-row-runtime-name-guessed` | the spec read from source names a table row only a run can name by its index | conformance: the spec Its for a row named at run time see a listed `#1` row |
| `e2e-replay-labels-reconstructed` | a replayed stream's spec ignores the labels source declares | conformance: the spec It for a replay sees underscores turned into spaces |
| `e2e-connective-doubled` | a label that opens with a connective gets a second when | conformance: the spec It for a connective of its own sees "when with …" |
| `discover-splits-slash-labels` | discover keeps only the text after a label's last slash | conformance: the spec and discovery Its for discover see the label cut short |
| `discover-external-flag-inverted` | discover marks the internal test package's suites external and the external one's not | conformance: the spec and discovery Its for discover see the external flag on the wrong suites |
| `discover-orphans-unreported` | discover reports neither a case no run reaches nor an uninstantiated generic suite | conformance: the discovery Its for discover on `orphantype` and `orphangeneric` see the package not broken |
| `discover-orphan-warning-duplicated` | discover warns again of a method the refusal of its type covers | conformance: the discovery It for discover on `orphantype` sees two warnings |
| `discover-unrefused-warning-dropped` | discover drops every warning of a Benchmark or Fuzz method on a type that is no suite | conformance: the discovery It for discover on `orphanwarned` sees no warning |
| `spec-focus-note-missing` | `gotest spec` outside CI mode never says that F_ narrows the run | conformance: the CLI It for spec on `focused` sees no note on stderr |
| `summary-focus-note-missing` | `gotest summary` outside CI mode never says that F_ narrows the run | conformance: the CLI It for summary on `focused` sees no note on stderr |
| `nested-suite-label-read-as-suite` | a nested subtest whose name ends in `TestSuite` becomes a suite node, its label cut at the suffix | conformance: the spec Its on `suitelabel` see the label cut short and three suites counted |
| `nested-fixture-label-read-as-fixture` | a nested subtest whose name ends in `Fixture` becomes a fixture node, its label cut at the suffix | conformance: the spec It on `suitelabel` sees `is told to bind a DB` |
| `spec-run-twin-unmarked` | a suite's second run in one process is not marked external | conformance: the spec It for a suite of both test packages sees neither suite marked |
| `stamp-instance-on-runs-only` | the runner stamps `Gotest.Instance` on run events only, not on the other events of a later instance | cli conformance: the external twin suite's output and verdict events carry no Instance 2 |
| `stamp-remarshals-the-event` | the runner re-marshals a stamped event instead of splicing the object in, reordering go test's fields | cli conformance: a stamped line minus its `Gotest` object is not the line go test wrote |
| `stamp-input-written-back-unstamped` | `spec --input --stamp` writes the saved stream back without stamping it | cli conformance: a stream stripped of its stamps does not come back as gotest -json wrote it |
| `stamp-subtest-drops-the-repeat` | the runner stamps the written name as `Gotest.Subtest`, without testing's `#NN` | cli conformance: the twin's `TestShared#01` and the repeated `example.com/m/pkg#01` run events carry no suffix |
| `spec-run-twins-merged` | a suite's second run lands on the first one's nodes | conformance: the spec Its for a suite of both test packages see one suite holding both suites' methods |
| `placement-twin-method-repeat-unread` | a suite method's `#NN` is read as testing's only when its earlier name was seen, so a rerun of the external twin's shared method keeps `#01` | spec conformance: the declared spec under that rerun shows `TestShared#01` beside a not-run `TestShared` |
| `spec-run-twin-order-reversed` | the first of a suite's two runs is marked external | conformance: the spec It for go test's order sees the external suite holding the internal suite's method |
| `e2e-bench-sample-iterations-lost` | a saved sample records 1 iteration, not the ones it ran | conformance: the bench It for saving with --json sees iterations other than 10 |
| `e2e-bench-report-drops-gate` | the --json report leaves out the gate verdict | conformance: the bench It for comparing under a gate sees no gate |
| `e2e-helper-caller-line-dropped` | a failure names the innermost user frame, not the caller | canary: the trimpath helper check sees the failure not naming both lines |
| `user-directory-read-as-gotest` | a frame under any directory named `pkg/gotest` counts as gotest's own, so a user's helper there loses its line | ring-0 helper suite |
| `e2e-assertion-line-left-to-testing` | testing's location for a failure points into gotest | canary: the trimpath helper check sees the failure not naming both lines |
| `fixs-external-overlay-dropped` | the overlay leaves out the external test package's harness | fixtures conformance: the external test package's suite never runs |
| `fixture-program-built-without-the-run-flags` | the shared fixture program is built without the run's build flags | conformance: a fixture behind a build tag does not come up |
| `lcs-spec-ignores-the-interrupt` | `spec` runs without the shutdown handling | lifecycle conformance: an interrupted spec run does not exit 130 |
| `lcs-failed-run-kills-the-shared-fixture` | a failed run kills the shared fixture process instead of releasing it | lifecycle conformance: the FailFast run never runs the shared fixture's AfterAll |
| `lcs-stop-during-teardown-reads-as-interrupt` | the exit code reads the stop that arrived after the last verdict | lifecycle conformance: a green run interrupted during its teardown exits 130 |
| `lcs-abandon-leaves-the-fixture-process` | a second signal kills nothing once its bound has passed | lifecycle conformance: the shared fixture process outlives the CLI |
| `lcs-abandon-kills-the-fixture-process` | a second signal kills the shared fixture process instead of asking it to tear down | lifecycle conformance: the shared fixture's AfterAll never runs |
| `lcs-timeout-names-nothing` | an expired `--timeout` no longer names what was running | lifecycle conformance: no FAIL line names the method or the suite |
| `shared-stop-verb-ignored` | the shared fixture process ignores the stop line on its stdin | canary: the stopped run does not end within 20s, the fixture process never stopped |
| `shared-stop-sent-by-signal-only` | the runner stops the shared fixture process by an interrupt, never by the stop line | canary: a signal reaches the shared fixture process |
| `shared-force-verb-ignored` | the shared fixture process ignores the force line on its stdin | canary: the AfterAll's context does not end on the second stop, and a force before any stop stops nothing |
| `shared-force-leaves-the-process-serving` | a force line before any stop ends the releases' context but leaves the shared fixture process serving | canary: the second stop does not stop the shared fixture process while its suite still runs |
| `fallback-never-fires` | a suite that said no hello on its channel gets no Ctrl-C when the run stops, so the stop waits out its budget | canary: under a wrapper that closes descriptor 3 the run does not end within 15s of the stop, and the suite's group gets no SIGINT |
| `failed-stop-write-not-noticed` | a stop line that cannot be written is taken as sent, and no Ctrl-C follows | canary: under a wrapper that said hello for the suite, its group gets no SIGINT and AfterAll never runs |
| `stopped-line-unbooked` | a suite stopped by a signal from outside the runner is booked as a plain signal death | canary: stderr does not name the stop from outside the runner |
| `converter-in-the-group` | the converter is started in the runner's process group, which the Ctrl-C that stops the run reaches | canary: the stop reaches the converter, whose stream is converted again |
| `crash-tail-missing` | a stream the suite left without its final result line gets no crash tail, so the verdicts the converter holds back are lost | canary: a method that panics leaves its suite without the fail testing reported |
| `reconversion-skipped` | a converter that ended early is not replaced | canary: what the suite wrote after the converter was killed is missing from the stream, and stderr says nothing |
| `converter-fed-by-the-output-copy` | the copy of the suite's output hands each chunk to the converter itself, so a converter slow to read holds up the reading | lifecycle conformance: the suite's output is cut at the drain delay and its verdicts are lost |
| `link-closed-at-wait` | the channel is closed once the root exits, before the tree is released | canary: a suite an `-exec` wrapper ran in the background stops when the wrapper exits |
| `signalled-suite-read-as-passing` | a suite process ended by a signal is read as having exited 0 | canary: a suite process that kills itself leaves a passing package and exit 0 |
| `channel-stop-line-ignored` | a suite process drops the runner's stop line, so the stop never reaches the method that holds | canary: the stopline run holds until it is killed, its method's context never ended |
| `hello-never-sent` | a suite process never says hello on its channel, so the runner falls back to a Ctrl-C and the suite ends by the signal | canary: the stopline run's stderr names the signal and the stream has no verdict for the suite |
| `eof-ignored` | the end of a suite process's channel starts no stop | ring-0 lifecycle: the orphaned binary outlives its channel |
| `runner-gone-leaves-the-group` | a suite process whose runner is gone does not end its process group | canary: the process the runnergone holding method started outlives the suite |
| `drain-at-open-skipped` | a stop that reached the channel before the first suite opened is not read at the open | canary: the stopatopen suites are not skipped with the reason run stopping |
| `reader-outlives-the-suite` | the channel's reader is neither stopped nor waited for when the last suite ends | canary: the channel fixture's TestMain finds the reader still running |
| `suite-process-polls-at-rest` | the watcher polls for a stop file every 25ms beside its channel reader, allocating on the heap while the tests wait | canary: the atrest fixture counts more allocations in its long window than in its short one, and `testing.AllocsPerRun` of a sleep reports more than 0 |
| `budget-line-ignored` | a suite process never sends its teardown budget, so the runner waits the default | canary: the stopbudget suite outlives its 32s budget |
| `budget-line-leaves-out-the-fixtures` | the teardown budget a suite process sends is its setup timeout alone | canary: the stopbudget suite whose budget outlasts its linger is killed first |
| `channel-cloexec-dropped` | the channel is moved without close-on-exec, so a process a test starts inherits it | canary: the channel fixture's child finds a socket among its descriptors |
| `channel-type-unchecked` | the channel's variable is taken for a descriptor of any type, so a regular file it names is closed | canary: the channel fixture's child cannot write to its descriptor 3 |
| `runtime-imports-a-third-party-module` | the control channel calls golang.org/x/sys again, a module tidy cannot keep | conformance: the tidied module's run fails to build for a missing go.sum entry |
| `signal-forces-under-the-runner` | under the runner a second signal during a stop forces it | canary: the outside run's second SIGTERM releases the fixture without AfterAll |
| `signal-not-announced` | a stop a signal from outside began is neither told to the runner nor ends by the signal | canary: the outside run's stream names no stop from outside and the run passes |
| `outside-signal-dropped` | under the runner a signal the runner did not send is dropped | canary: the outside run's holding method never sees its context end |
| `force-before-stop` | the runner's force line with no stop under way is ignored | ring-0 lifecycle: the process the force reached keeps running |
| `summary-headline-counts-skips-as-passed` | the summary headline counts skipped tests as passed and leaves them unnamed | cli conformance: the headline of a run with passed and skipped tests names the skipped ones |
| `summary-markdown-drops-stdlib-note` | a live summary passes no note of the stdlib tests it did not run to the Markdown summary | cli conformance: the Markdown summary of a suite package with a stdlib test carries the note |
| `event-line-capped` | spec and summary refuse a stream with an event line over a mebibyte | spec conformance: a saved stream with a 2 MiB line renders its test with its verdict |
| `annotation-compiler-path-prefixed` | a build failure is annotated with its package directory put in front of the path the compiler printed | cli conformance: the annotation of a compile error names the file from the working directory |
| `output-file-colored` | a report --output writes takes its colour from stdout | cli conformance: a report written to a file while stdout is a character device holds no color codes |
| `bench-numbered-name-read-as-procs` | the repetitions of a benchmark named with a trailing number are keyed without that number | bench conformance: a sub-benchmark named size-1024 under -cpu=1 -count=2 keeps both samples |
| `bench-suffixed-repetitions-dropped` | a repetition whose line carries a GOMAXPROCS suffix is matched to no benchmark | bench conformance: under -cpu=8,1 -count=2 every benchmark keeps four samples |
| `spec-skip-reason-dropped` | a skipped row no longer shows the reason its skip gave | spec conformance: the terminal spec shows a skipped row's reason after SKIPPED |
| `spec-skip-reason-first-logged-line` | a skipped row's reason is read from its first logged line | spec conformance: a row that logs and then skips shows the skip's reason |
| `spec-skip-reason-from-a-log-line` | a skipped row's last logged line is taken for its reason without a skip call there | spec conformance: a row that logs and then skips without a reason shows none |
| `spec-live-declared-not-overlaid` | `spec --declared` on a live run renders the run alone, without the declared specification under it | spec conformance: the rows of a table after its failing row show as not run |
| `spec-declared-over-the-first-run-only` | under -count `--declared` lays the declared specification over the first run only | spec conformance: every run of a repeated suite shows its rows not run and its X_ method skipped |
| `spec-markdown-skip-reason-dropped` | the Markdown spec leaves a skipped row's reason out | spec conformance: the Markdown spec shows a skipped row's reason after the row |
| `spec-guard-reason-dropped` | a suite skipped by its guard shows no reason | spec conformance: a guarded suite's line shows the guard's reason |
| `summary-failure-path-without-run` | the summary's failure path leaves out the run a failure happened in | spec conformance: the summary of three runs names the failing run |
| `spec-twin-marked-in-the-first-run-only` | under -count only the first run's external twin is marked | spec conformance: twins run twice show the external suite marked in each run |
| `bench-numbered-name-sets-gomaxprocs` | a benchmark name's trailing number is read as its GOMAXPROCS | bench conformance: a run of size-1024 on one processor records no GOMAXPROCS of 1024 |
| `bench-zero-sample-dropped` | a result line without ns/op, a sample that measured no time, is dropped | bench conformance: samples that measured no time are kept at 0 ns/op |
| `annotation-test-path-unprefixed` | a failed test is annotated at its file's base name, without its package directory | cli conformance: a failed test's annotation names the file in its package's directory |
| `summary-markdown-all-dropped` | the Markdown headline of a run in which every test passed does not say All | cli conformance: the Markdown headline of an all-pass run says All |
| `summary-headline-no-pass-unsaid` | the headline of a run in which nothing passed does not say so | cli conformance: an all-skipped run's headline says no tests passed |
| `run-failure-annotation-with-an-empty-file` | the annotation of a run that failed with no failed test is written with an empty `file=` | cli conformance: no `::error title=gotest run failed::` line |
| `summary-heading-passes-a-policy-failure` | the summary of a run that failed with no failed test opens with the passed count | cli conformance: the vacuous-only and the coverage-limit run's headline says tests passed |
| `summary-policy-failure-unannotated` | a run that failed with no failed test gets no annotation | cli conformance: the vacuous-only run's `--github` summary holds no `::error` line |
| `summary-failed-headline-drops-passes` | the headline of a run with failures leaves out the passed count | cli conformance: a failed run's headline names the failed, passed and skipped counts |
| `summary-markdown-all-beside-skips` | the Markdown headline says All beside skipped tests | cli conformance: the Markdown headline of a run with skips does not say All |
| `summary-markdown-all-beside-a-note` | the Markdown headline says All above a note of stdlib tests not run | cli conformance: the Markdown summary with the stdlib note does not say All |
| `summary-step-summary-not-written` | `summary --github` writes nothing into the GitHub step summary | cli conformance: the step summary carries the headline and the stdlib note |
| `spec-repeated-run-read-as-twin` | every repeated top-level suite is read as a twin pair, its later runs as external suites | spec conformance: three runs of a suite show as runs 1, 2 and 3 of 3, none external |
| `spec-stdlib-twin-read-as-runs` | a stdlib test both test packages declare is not marked a twin, so its two halves read as two runs | spec conformance: a replayed stdlib twin shows its external half marked, once and under -count=2 |
| `test-variants-built-for-export-data` | the package loader asks for types in its listing with tests, so go list builds every test variant and test main | pkgload: the load with tests asks for types |
| `run-books-a-cached-result` | a suite that ran before is booked passed without running again | cli conformance: a package run twice runs its tests again and marks nothing cached |
| `hook-unknown-event-exits-0` | `gotest hook` answers an event it does not know with exit 0 | cli conformance: an unknown hook event exits 1 and names the events |
| `post-edit-ignores-the-patch-path` | post-edit reads no file from a Codex `apply_patch` in `tool_input.command` | CLI conformance: a Codex patch that edits test files with lint findings gets no note |
| `plugin-hook-bare-gotest-unnoted` | the sh wrapper never notes a bare `gotest` | CLI conformance: a bare gotest in a module that pins the tool gets no note |
| `plugin-hook-notes-any-module` | the sh wrapper notes a bare `gotest` whatever go.mod declares | CLI conformance: a bare gotest in a module without the tool line gets a note |
| `plugin-hook-note-replaces-the-answer` | the sh wrapper's note replaces the answer of `gotest hook pre-shell` | CLI conformance: the CLI's own note is gone from the answer |
| `plugin-hooks-windows-event-swapped` | the stop hook's `commandWindows` hands the PowerShell wrapper the pre-shell event | CLI conformance: the hooks file's Stop hook runs another event on Windows |
| `plugin-hook-powershell-bare-gotest-unnoted` | the PowerShell wrapper never notes a bare `gotest` | CLI conformance: the PowerShell wrapper answers a bare gotest unlike the sh wrapper (needs pwsh) |
| `hook-stop-audits-against-head` | `gotest hook stop` audits against HEAD where origin names a default branch | cli conformance: the stop reason does not name the merge base with origin/main |
| `hook-stop-lists-information` | `gotest hook stop` lists a changed body among the weakenings | cli conformance: the stop reason names the changed `TestMultiplies` |
| `hook-stop-reports-again` | `gotest hook stop` forgets what it reported | cli conformance: the second end of the turn blocks again |
| `hook-stop-without-default-audits-the-parent` | without a default branch, `gotest hook stop` audits against HEAD's parent | cli conformance: the stop reason lists the committed removal of `TestSubtracts` |
| `hook-stop-ignores-stop-hook-active` | `gotest hook stop` blocks a turn a stop hook already continued | cli conformance: the end of a turn with `stop_hook_active` set writes a decision |
| `testresult-vacuous-pass-passed` | a test that passed without an assertion is listed in `passedTests` | cli conformance: the failed run's `warnedTests` is empty |
| `testresult-configuration-without-args` | the predicate's configuration leaves out the run's arguments | cli conformance: the configuration names no arguments |
| `testresult-url-dropped` | the predicate leaves out the Actions run's url | cli conformance: the passed run under GitHub Actions has no url |
| `testresult-without-manifest-attested` | a stream without a run manifest is attested | cli conformance: summary exits 0 instead of 2 |
| `hook-lint-findings-dropped` | `gotest hook post-edit` drops the findings lint reports | cli conformance: an edited test file with a finding gets it as additional context |
| `hook-lints-any-go-file` | `gotest hook post-edit` lints the package of any edited `.go` file, not only of a test file | cli conformance: an edited file that is not a test gets no answer |
| `hook-note-keeps-go-test` | the `pre-shell` note gives the command line with `go test` left in it | cli conformance: the note's command line runs gotest in place of go test |
| `hook-note-for-stdlib-tests` | a test file without a suite counts as declaring one | cli conformance: go test over a package with only stdlib tests gets no note |
| `assertion-count-dropped` | an assertion counts nothing for its test | canary: the assertcount leaf that asserts everywhere reports 0 |
| `assertion-on-testing-t-uncounted` | an assertion given a test's `*testing.T` counts nothing | canary: the assertcount leaf that asserts everywhere reports 5 |
| `time-is-now-counted-twice` | `TimeIsNow` counts once and again through `TimeWithin` | canary: the assertcount leaf that asserts everywhere reports 7 |
| `method-count-opens-after-beforeeach` | a method's count opens as its body starts, so what `BeforeEach` asserts counts nothing | canary: the assertcount method that asserts only in its hooks reports 1 |
| `interior-tests-report-counts` | a test that opened an It, When or Each row still reports a count | canary: the assertcount method holding an It and a row reports one |
| `skipped-tests-report-counts` | a skipped test reports a count | canary: the skipped assertcount method reports one |
| `its-count-into-the-method` | an It counts into the method's count instead of its own | canary: the assertcount It that asserts on the method's T reports none |
| `empty-each-opens-the-method` | ranging over an empty Each table marks the method as no leaf | canary: the assertcount method whose Each table is empty reports none |
| `asserts-by-dropped` | `AssertsBy` on a counted test records no reason | canary: the assertcount leaf that declares a reason reports none |
| `asserts-by-not-handed-down` | an It opened after `AssertsBy` does not get the reason | canary: the assertcount It below a declaration reports no reason |
| `asserts-by-empty-reason-accepted` | `AssertsBy("")` is taken as a reason | canary: the emptyreason fixture passes |
| `vacuous-passes-under-ci` | `--ci` keeps exit 0 for a run with a vacuous pass | cli conformance: a vacuous pass under --ci exits 0 |
| `ci-variable-arms-nothing` | the standard CI variable turns CI mode on in neither place that reads it | cli conformance: the CI mode Its for CI=true find exit 0 |
| `gotest-ci-read-as-unset` | GOTEST_CI is read as unset, so it neither arms nor disarms | cli conformance: the CI mode Its for GOTEST_CI=1 and GOTEST_CI=0 find the other exit |
| `github-actions-arms-ci-mode` | GITHUB_ACTIONS=true turns CI mode on | cli conformance: the CI mode It for GITHUB_ACTIONS alone finds exit 1 |
| `ci-flag-loses-to-gotest-ci` | --ci yields to GOTEST_CI=0 | cli conformance: the CI mode It for the flag beside GOTEST_CI=0 finds exit 0 |
| `vacuous-declared-means-ignored` | the runner counts a pass that declared how it asserts as vacuous | cli conformance: the package's asserting tests fail under --ci |
| `vacuous-note-dropped` | a run outside CI mode says nothing of its vacuous passes | cli conformance: no note names the vacuous pass |
| `vacuous-count-left-out` | the run's closing event carries no `Vacuous` | cli conformance: the stream closes without a vacuous count |
| `vacuous-count-without-counts` | a run whose tests reported no count closes with `Vacuous` 0 | cli conformance: the guarded run's stream closes with a vacuous count |
| `vacuous-failed-leaves` | a failed leaf with no assertion is vacuous | spec conformance: the JSON spec marks the failed leaf vacuous |
| `vacuous-stats-uncounted` | stats count no vacuous leaf | spec conformance: the JSON stats say 0 vacuous |
| `vacuous-terminal-row-unmarked` | the terminal spec's row of a vacuous leaf carries no mark | spec conformance: the terminal row says nothing of it |
| `vacuous-markdown-row-unmarked` | the Markdown spec's row of a vacuous leaf carries no mark | spec conformance: the Markdown row says nothing of it |
| `vacuous-summary-unnamed` | the summary lists no vacuous leaf | spec conformance: the summary names none |
| `unknown-count-read-as-zero` | a leaf with no count is read as one that made none | spec conformance: an older runtime's stream marks leaves vacuous |
| `asserts-by-json-dropped` | the JSON spec drops a leaf's declared reason | spec conformance: the declared leaf carries no reason |
| `asserts-by-terminal-dropped` | the terminal spec shows no declared reason | spec conformance: the declared row shows no reason |
| `skip-reason-json-dropped` | the JSON spec drops a skipped node's reason | spec conformance: the guarded and the excluded suite carry no reason |
| `excluded-uncounted` | stats count no excluded leaf | spec conformance: the JSON stats say 0 excluded |
| `text-run-asks-no-counts` | a text run asks its suite processes for no assertion counts | cli conformance: a text run under --ci exits 0, with and without -v, notes nothing outside CI and its closing line counts nothing vacuous |
| `closing-line-drops-the-vacuous-count` | the closing line never counts the tests vacuous | cli conformance: the text and the agent's closing line end the tests at not run |
| `failed-skips-vacuous-passes` | the vacuous passes that failed a --ci run are not recorded as failed | cli conformance: --failed after that run has nothing to rerun |
| `text-run-panic-read-as-a-pass` | a leaf that reported its count and then panicked reads as a pass in a text run | runner suite: the panicked leaf is vacuous |
| `counts-file-never-opened` | the runtime writes no count to the file a text run names | canary: the assertcount text run under --ci exits 0 |
| `raw-subtest-parent-a-text-leaf` | a test that ran a subtest through `t.T().Run` writes its count as a leaf's | canary: the assertcount text run names the raw parent vacuous |
| `audit-hash-counts-comments` | a body's hash counts its comments, so a body only commented anew hashes differently | audit conformance: the record It finds the reworded It's hashes apart |
| `audit-helper-change-counted-by-callers` | a helper edit with the same callers is ignored | audit conformance: the shared helper It clauses miss the removed and replaced assertions |
| `audit-helper-loss-left-ungrouped` | a measured assertion decline stays outside its helper review | audit conformance: the shared helper It finds no grouped declines |
| `audit-helper-layout-counted` | a helper's comments and layout produce a review | audit conformance: the helper formatting It finds an advisory |
| `audit-helper-compared-across-variants` | internal and external helper declarations are paired with each other | audit conformance: the helper variants It finds a review in the wrong variant |
| `audit-assertions-counted-once` | a body's assertions count as one however many it writes | audit conformance: the record It counts 1 assertion where the It writes 2 |
| `audit-nodeadline-read-as-default` | `NoDeadline` is recorded as the 30s default | audit conformance: the record It finds the Stock suite's SetupTimeout 30s, not none |
| `audit-record-paths-absolute` | a record's files are absolute paths | audit conformance: the record holds the staged directory |
| `audit-rename-base-is-the-head` | a reworded or moved behavior's base place is its head's | audit conformance: the behaviors It finds the head's path on the base side |
| `audit-ambiguous-rename-guessed` | a rename two removed behaviors could explain pairs the first | audit conformance: the ambiguous It finds the first copy reworded |
| `audit-guard-unfound` | a guard the head adds is no finding | audit conformance: the weakenings It misses the guard finding |
| `audit-changed-counted-as-a-weakening` | a changed body is a weakening | audit conformance: the informational It finds no informational finding |
| `audit-suppression-matched-by-line` | suppressions are matched by line too, so one that moved is added | audit conformance: the moved-suppression It finds the moved comment |
| `audit-reworded-suppression-weakens` | a suppression that only changed its reason is a suppression added | audit conformance: the new-reason It finds no informational suppression |
| `audit-evidence-null` | the document's evidence is null instead of an empty list | audit conformance: the JSON It finds no `"evidence":[]` |
| `audit-text-behaviors-first` | the text format leaves the behaviors out | audit conformance: the text It finds no behaviors line |
| `audit-markdown-weakenings-untabled` | the Markdown leaves the weakenings' table out | audit conformance: the Markdown It finds no weakenings table |
| `audit-weakenings-fail-by-default` | a weakening fails the audit without a policy | audit conformance: the default-policy It sees exit 1 |
| `audit-short-settings-ignored` | compares a short run with a regular run | audit conformance: the shorter selection clause fails |
| `audit-test-only-profile-refused` | refuses a header-only profile for a suite with no production code | audit conformance: the header-only profile clause fails |
| `audit-review-no-rerun` | loses the rerun target of the next action | audit conformance: the review clause fails |
| `audit-baseline-helper` | omits helper losses from local history comparisons | audit conformance: AuditHelperReview / AutomaticHelperReview |
| `audit-baseline-stale` | uses obsolete head inputs | audit conformance: AuditRuntimeReview / AutomaticBaseline |
| `audit-text-second-variant` | discards the second complete wrapper in a text report | audit conformance: AuditRuntimeReview / TextVariants |
| `audit-baseline-text` | discards the case reports from plain runs | audit conformance: AuditRuntimeReview / TextBaseline |
| `audit-baseline-dirty` | publishes a dirty baseline | audit conformance: AuditRuntimeReview / PortableBaseline |
| `audit-runner-mismatch` | compares different gotest versions | audit conformance: AuditRuntimeReview / IncompatibleStreams |
| `audit-review-next-hidden` | omits the next action in text and Markdown | audit conformance: the review clause fails |
| `audit-review-decoded-path` | reads a literal percent escape in a file name as URL syntax | audit conformance checks the commit link |
| `audit-fail-on-ignored` | `--fail-on` never fails | audit conformance: the policy It sees exit 0 |
| `audit-unknown-class-taken` | an unknown class is taken | audit conformance: the unknown-class It sees exit 0 |
| `audit-base-recorded-from-the-worktree` | `--base` records the working tree as the base | audit conformance: the git It finds no finding where the records find 15 |
| `audit-base-in-a-git-worktree` | `--base` checks the commit out as a git worktree of the checkout | audit conformance: the git It finds the worktree list changed |
| `audit-unknown-ref-names-no-flags` | a ref the checkout lacks is refused without naming the record flags | audit conformance: the unknown-ref It finds the flags unnamed |
| `audit-broken-package-unrecorded` | a package that does not compile is left out of the record | audit conformance: the broken-tree It finds no package |
| `audit-broken-package-compared` | a package the head cannot read is compared, every behavior removed | audit conformance: the broken-tree It finds behaviors listed |
| `audit-evidence-assertions-dropped` | a leaf's evidence leaves out the assertions its run reported | audit conformance: the evidence It finds no count on a passing leaf |
| `audit-evidence-unreported-passes` | a behavior the stream does not report reads as passed | audit conformance: the not-run It finds the empty-stock When passed |
| `audit-evidence-exit-code-dropped` | a stream's exit code is left out of its entry | audit conformance: the stream It finds no exit code |
| `audit-dirty-stream-current` | a stream of a tree with uncommitted changes is current | audit conformance: the stale It finds the uncommitted stream current |
| `audit-first-stream-wins` | the first stream given judges a behavior, stale or not | audit conformance: the two-streams It finds the stale pass |
| `audit-runtime-base-is-the-head` | an assertions finding carries the head's run-time count for the base's | audit conformance: the run-time It finds 1 → 1 |
| `audit-own-run-stale` | `--run`'s stream is read as a saved one, stale on an uncommitted head | audit conformance: the run It finds the stream stale |
| `audit-own-run-uncovered` | `--run`'s profile is not read for the unproven lines | audit conformance: the run's unproven It finds no profile read |
| `audit-unproven-every-block-ran` | a block that never ran counts as run | audit conformance: the unproven It finds no unexecuted line |
| `audit-unproven-unspanned-counted` | a changed line no block spans counts as executable | audit conformance: the unspanned It counts 11 changed lines |
| `audit-unproven-uncovered-dropped` | a file of a package no profile covers is left out | audit conformance: the no-coverage It finds no ledger entry |
| `audit-git-untracked-ignored` | the changed lines leave out the files git does not track | audit conformance: the git-lines It finds no ledger entry |
| `audit-failing-uncounted` | `--fail-on=failing` finds no failing behavior | audit conformance: the policy It sees exit 0 |
| `audit-all-takes-proof` | `all` takes the proof classes too | audit conformance: the all It finds failing among the classes |
| `audit-proof-without-evidence-taken` | a proof class without a stream is taken | audit conformance: the refusal It sees exit 0 |
| `audit-text-marks-dropped` | the text rows carry no verdict | audit conformance: the text It finds no FAIL mark |
| `audit-text-rows-unordered` | a weakened behavior is not put first | audit conformance: the order It finds the weakened change after the failing one |
| `audit-text-rows-unfolded` | seven rows alike are not folded | audit conformance: the folding It finds seven rows |
| `audit-markdown-unproven-untabled` | the Markdown leaves the unproven lines out | audit conformance: the Markdown It finds no unproven table |
| `audit-base-exported-every-time` | the export's marker never matches, so every audit exports again | audit conformance: the export It finds a new file |
| `audit-clean-leaves-base-trees` | `clean --cache` removes only an empty base tree | audit conformance: the clean It finds the tree left |
| `audit-ids-from-lines` | a finding's id is made from its lines too | audit conformance: the id It finds other ids once the lines moved |
| `audit-base-location-dropped` | a behavior's finding has no base location | audit conformance: the locations It finds no base file of a removed test |
| `audit-run-pattern-unanchored` | the -run pattern is not anchored, so it selects siblings sharing a prefix | audit conformance: the selector It finds an unanchored pattern |
| `audit-head-branch-dropped` | the head's provenance names no branch | audit conformance: the branch It finds none on the head |
| `audit-needs-decision-only-on-failure` | only a failing row needs a decision | audit conformance: the decision It finds the vacuous row undecided |
| `version-json-without-schema` | `version --json` names a schema the audit does not write | cli conformance: the version It finds schema 2 |
| `version-json-without-events-schema` | `version --json` names no schema of the event stream | cli conformance: the stream schema It finds no events entry |
| `version-json-drops-a-schema` | version --json leaves the scenarios document's schema out | cli conformance: the every-schema It finds four entries |
| `audit-base-records-a-missing-directory` | a directory the commit lacks is recorded as a package that cannot be read | audit conformance: the missing-directory It sees exit 2 |
| `scenarios-openspec-dir-unread` | the default directories leave out openspec/specs | scenarios conformance: the It of its clause fails |
| `scenarios-bare-keywords-unread` | a clause whose keyword is bare capitals is not read | scenarios conformance: the It of its clause fails |
| `scenarios-fences-read` | a code fence is read like the text around it | scenarios conformance: the It of its clause fails |
| `scenarios-removed-requirements-read` | a REMOVED requirement of a delta spec is read | scenarios conformance: the It of its clause fails |
| `scenarios-config-specs-ignored` | the scenarios.specs key is not read | scenarios conformance: the It of its clause fails |
| `scenarios-no-spec-taken` | finding no spec file is no error | scenarios conformance: the It of its clause fails |
| `scenarios-first-letter-unfolded` | the first letter keeps its case | scenarios conformance: the It of its clause fails |
| `scenarios-given-ignored` | only the last condition is compared | scenarios conformance: the It of its clause fails |
| `scenarios-missing-it-bound` | a clause no behavior states counts as bound | scenarios conformance: the It of its clause fails |
| `scenarios-non-ascii-dropped` | letters outside ASCII are dropped before comparing | scenarios conformance: the It of its clause fails |
| `scenarios-excluded-its-bind` | a behavior of an excluded suite binds | scenarios conformance: the It of its clause fails |
| `scenarios-two-its-one-clause` | a clause two behaviors state binds the first | scenarios conformance: the It of its clause fails |
| `scenarios-shared-it-unflagged` | a behavior two scenarios bind is no ambiguity | scenarios conformance: the It of its clause fails |
| `scenarios-rows-apart` | each row of a table is a behavior of its own | scenarios conformance: the It of its clause fails |
| `scenarios-unstated-unlisted` | --unstated lists nothing | scenarios conformance: the It of its clause fails |
| `scenarios-unstated-unasked` | the unstated behaviors are listed without --unstated | scenarios conformance: the It of its clause fails |
| `scenarios-vacuous-verified` | a pass with no assertion is verified | scenarios conformance: the It of its clause fails |
| `scenarios-run-packages-unnamed` | the run names no package | scenarios conformance: the It of its clause fails |
| `scenarios-skip-verified` | a skipped behavior reads as verified | scenarios conformance: the It of its clause fails |
| `scenarios-verify-runs-everything` | --verify runs every package given | scenarios conformance: the It of its clause fails |
| `scenarios-paths-absolute` | the document names files by their absolute path | scenarios conformance: the It of its clause fails |
| `scenarios-text-faults-unsaid` | the text format names no clause at fault | scenarios conformance: the It of its clause fails |
| `scenarios-markdown-untabled` | the Markdown writes no table header | scenarios conformance: the It of its clause fails |
| `scenarios-default-policy-without-evidence` | the default policy holds without evidence too | scenarios conformance: the It of its clause fails |
| `scenarios-no-default-policy` | evidence has no default policy | scenarios conformance: the It of its clause fails |
| `scenarios-fail-on-statuses-ignored` | --fail-on matches no scenario status | scenarios conformance: the It of its clause fails |
| `scenarios-unknown-status-taken` | an unknown status is taken | scenarios conformance: the It of its clause fails |
| `scenarios-evidence-status-taken` | an evidence status is taken without evidence | scenarios conformance: the It of its clause fails |
| `scenarios-broken-package-passes` | a package that does not compile leaves the exit at 0 | scenarios conformance: the It of its clause fails |
| `scenarios-verify-exit-ignored` | the exit of the run --verify made is not judged | scenarios conformance: the It of its clause fails |
| `scenarios-verify-passing-run-failed` | a run of --verify that passed is marked failed | scenarios conformance: the It of its clause fails |
| `scenarios-stale-unmarked` | --check-fresh never reads a package's freshness | scenarios conformance: the It of its clause fails |
| `scenarios-stale-without-flag` | a package's freshness is read without --check-fresh | scenarios conformance: the It of its clause fails |
| `scenarios-stale-without-hash` | a package the run stamped no input hash for reads as stale | scenarios conformance: the It of its clause fails |
| `scenarios-check-fresh-unrefused` | --check-fresh without --input is taken | scenarios conformance: the It of its clause fails |
| `scenarios-stale-policy-ignored` | --fail-on cannot name stale | scenarios conformance: the It of its clause fails |
| `scenarios-schema-one` | the document keeps schema 1 | scenarios conformance: the It of its clause fails |
| `input-hash-on-test-events` | the input hash is stamped on test verdicts too, not only on a package's | cli conformance: a -json run's test events carry an InputHash |
| `spec-json-drops-the-input-hash` | spec's JSON gives no package its `inputHash` | cli conformance: the document's hashes are not the stream's |
| `input-hash-skips-dependencies` | a package's hash leaves out the packages it imports | cli conformance: a dependency's edit leaves its importer current |
| `stale-check-marks-every-package` | `--check-fresh` compares the hash with the wrong field, so no package is current | cli conformance: a package that reads no edited file is marked stale |
| `input-hash-ignores-build-flags` | the hash leaves out the run's build flags | cli conformance: runs with and without -tags carry one hash |
| `input-hash-reads-the-whole-directory` | the hash digests each directory above the package instead of its testdata | cli conformance: a file outside the testdata trees makes the package stale |
| `input-hash-opens-a-pipe` | the hash opens a file under testdata that is not a regular one | cli conformance: a run over a pipe under testdata never ends |
| `input-hash-reads-a-directory-link-as-a-file` | a link to a directory under testdata is digested as one file | cli conformance: a file reached through a directory link leaves its package current |
| `input-hash-follows-links-around` | a link back to a directory the hash is already inside is followed again | cli conformance: two links to their own directory keep the run reading |
| `shared-testdata-hashed-per-package` | a tree several packages ask for is digested by each of them | inputhash suite: eight askers read each file eight times |
| `input-hash-wait-outlasts-the-run` | a run waits for its input hashes past the end of its context | cmd/gotest suite: the stamp of hashes never made does not return |
| `manifest-names-no-build-flags` | the manifest never names the build flags the hashes cover | cli conformance: the manifest of a -tags run has no Build |
| `stats-count-no-stale-package` | the stats count no stale package | cli conformance: `--check-fresh` counts 0 stale |
| `stream-without-hashes-reads-current` | a verdict without a hash reads as current | cli conformance: go test's own stream reads current, not unknown |
| `terminal-spec-hides-stale-packages` | the terminal spec marks no stale package | cli conformance: the terminal spec names no stale package |
| `check-fresh-without-input-runs` | `--check-fresh` without `--input` runs the packages | cli conformance: a live spec given --check-fresh does not exit 2 |
| `changed-skips-failed-packages` | `--changed` leaves out a package whose last verdict failed | cli conformance: the failing package does not run again |
| `spec-changed-runs-everything` | `spec --changed` renders every package, not those it runs | cli conformance: spec --changed renders the unchanged package |
| `changed-trusts-narrowed-verdicts` | `--changed` takes a narrowed verdict as current | cli conformance: the narrowed package does not run again |
| `changed-silent-without-a-record` | `--changed` without a record says nothing on stderr | cli conformance: stderr names no missing record |
| `changed-failed-reruns-whole-packages` | `--changed --failed` reruns a failed package whole | cli conformance: the passing method of the failed package runs too |
| `closing-line-hides-the-narrowing` | the closing line of a `--changed` run says nothing of the packages it left out | cli conformance: the closing line ends at the package counts |
| `manifest-hides-the-narrowing` | a `--changed` run's manifest holds no `Changed` | cli conformance: the opening event has no Changed |
| `changed-lists-the-packages-left-out` | a `--changed` run's manifest lists in `Changed` every loaded package, those it left out too | cli conformance: `Changed.Packages` names the unchanged package |
| `changed-without-a-record-lists-nothing` | a `--changed` run without a record lists no package in `Changed` | cli conformance: `Changed.Packages` is empty |
| `changed-ignores-what-tests-read` | `--changed` never compares what a package's tests read | cli conformance: a variable or a file the test read changed and the package stays out |
| `changed-holds-a-record-without-inputs` | `--changed` takes a verdict without `Inputs` as current | cli conformance: a record stripped of its inputs leaves both packages out |
| `inputs-keep-a-variable-value` | the record keeps a variable's value instead of its digest | cli conformance: the record holds the secret value |
| `inputs-keep-paths-outside-the-module` | a path outside the module is kept among the inputs | cli conformance: the null device is kept beside the module's file |
| `inputs-see-past-a-started-program` | a process that said it started a program is still trusted | cli conformance: the package that starts a program has no Blind and stays out |
| `inputs-overlook-a-users-test-log` | a user's `-test.testlogfile` is not noticed | cli conformance: stderr names a missing log, not the user's flag |
| `inputs-digest-a-file-by-its-mtime` | a file's digest takes in its mtime | cli conformance: a file edited and reverted runs its package again |
| `inputs-skip-the-variables-read` | the variables a test reads are not kept | cli conformance: a variable the test read changed and the package stays out |
| `record-keeps-no-inputs` | a record keeps no package's `Inputs` | cli conformance: a run after the record without inputs runs both packages again |
| `runtime-misses-a-child-not-reaped` | the runtime sees only children it reaped | gotestruntime ring 0: a child started by ForkExec and not reaped is not seen |
| `changed-forgets-kept-verdicts` | `--changed` reads no kept verdict, only the checkout's record | cli conformance: the package another run or checkout passed runs again |
| `kept-verdicts-keep-narrowed-passes` | a pass of a part of a package's tests is kept | gotestrunner suite and cli conformance: the narrowed pass is kept and taken as current |
| `failure-keeps-older-passes` | a failure keeps the passes of runs that started before it | gotestrunner suite: the earlier pass is still kept |
| `changed-passes-over-kept-failures` | `--changed` looks past a kept failure to an older pass | cmd/gotest suite: a failure before a pass reads as held |
| `kept-verdicts-unbounded` | a package and hash keep every verdict | gotestrunner suite: ten passes are kept |
| `changed-run-narrows-with-run` | a `--changed` run narrows itself with `-run`, which stands the census down | cli conformance: the closing event has no count of units not run |
| `record-ignores-run-narrowing` | a run whose flags select its tests records its packages as whole | cli conformance: the recorded package is not marked narrowed |
| `changed-run-replaces-the-record` | a `--changed` run replaces the record instead of keeping the packages it left out | cli conformance: the record holds only the packages the run ran |
| `record-forgets-the-events-file` | a run's kept record never names its `--events-file` | cli conformance: the third record names no events file |
| `clean-keeps-run-records` | `gotest clean --cache` leaves the run records | cli conformance: the history and last.json are still there |
| `history-keeps-one-more` | the history keeps 51 records | cli conformance: the full history holds 51 |
| `history-keeps-old-records` | a record kept over 30 days is not removed | cli conformance: the old record is still there |
| `record-forgets-its-stream` | a run's record never names the stream kept beside it | cli conformance: the -json run's record names no stream |
| `events-file-run-keeps-a-stream` | a run given `--events-file` keeps a stream in the history too | cli conformance: the history holds a stream of the run given `--events-file` |
| `spec-keeps-no-stream` | `spec` keeps no stream beside its record | cli conformance: the spec run's record names no stream |
| `kept-stream-left-unclosed` | a kept stream is kept without the event that closes the run | cli conformance: summary --input of the agent run's stream exits 2 |
| `history-keeps-every-stream` | the history keeps the streams of every record | cli conformance: the oldest record's stream is still there |
| `history-keeps-left-streams` | a stream a run left unrecorded a day ago is not removed | cli conformance: the day-old hidden stream is still there |
| `runs-list-a-gone-stream` | `gotest runs` names a kept stream that is no longer there | cli conformance: the run whose stream was removed still lists it |
| `kept-stream-read-as-plain` | a saved stream is read as plain text, gzipped or not | cli conformance: summary, spec and runs --import fail on the kept stream |
| `runs-listed-oldest-first` | `gotest runs` lists the records oldest first | cli conformance: the first entry is the older run |
| `runs-count-every-hash-current` | `gotest runs` counts any recorded package the tree still has as current | cli conformance: the changed package counts current |
| `runs-text-counts-stale-as-current` | the text listing counts stale packages as current | cli conformance: the older run's line counts 2 current, 0 stale |
| `runs-without-a-record-fails` | `gotest runs` prints nothing without a record | cli conformance: stdout does not say no run is recorded |
| `runs-list-no-packages` | `gotest runs` lists no package a run judged | cli conformance: the entries have no `ran` |
| `runs-count-text-runs-zero-tests` | `gotest runs` gives a text run test counts of zero | cli conformance: the text runs' result has `tests` |
| `runs-history-dir-names-the-checkout` | `gotest runs` names the checkout's record directory, not its history | cli conformance: the files of `historyDir` are not the listed runs |
| `older-cli-budget-file-unrefused` | a suite process an older CLI started with a teardown budget file named and no channel is not refused | canary: the lifecycle and oldharness runs under `GOTEST_TEARDOWN_BUDGET_FILE` exit 0 instead of 1 |
| `older-cli-stop-file-unrefused` | a suite process an older CLI started with a stop file named and no channel is not refused | canary: the lifecycle run under `GOTEST_STOP_FILE` exits 0 and records its hooks |
| `older-cli-refusal-names-no-fix` | the refusal of an older CLI no longer names `go tool gotest` | canary: the refusal under `GOTEST_TEARDOWN_BUDGET_FILE` does not name the runtime and `go tool gotest` |
| `older-cli-old-harness-unrefused` | `RunSetup`, which the harness of v1.18 to v1.31 opens a suite with, does not refuse an older CLI | canary: the oldharness run exits 0 and records BeforeAll |
| `older-cli-old-harness-runs-afterall` | under an older CLI the v1.18 to v1.31 harness still runs AfterAll after its suite was refused | canary: the oldharness run records AfterAll |
| `import-forgets-the-file` | an imported run's record names no file | cli conformance: the imported entry has no events file |
| `import-takes-an-empty-stream` | `--import` keeps a stream without a package verdict | cli conformance: the empty file is imported with exit 0 |
| `audit-judges-hashed-streams-by-commit` | the audit judges a stream with input hashes by the tree's commit | audit conformance: the unchanged package's evidence is stale on the dirty tree |
| `audit-trusts-every-hashed-package` | the audit takes every package a stream hashed as current | audit conformance: the changed package's evidence reads current |
| `audit-findings-unlinked` | a finding names no evidence row | audit conformance: the links It finds a finding without its row's id |
| `audit-evidence-location-dropped` | an evidence row's location keeps its file, not its lines | audit conformance: the location It finds no lines |
| `audit-mark-without-stale-star` | the `*` goes on the marks of current streams | audit conformance: the mark It finds a stale mark without it |
| `audit-order-by-document` | a behavior's order is its place in the document | audit conformance: the order It finds the changes in the document's order |
| `audit-stopped-run-unnamed` | a stopped `--run` is not named among what was not compared | audit conformance: the stopped-run It finds nothing not compared |
| `audit-stopped-run-exits-by-policy` | a stopped `--run` exits 130 only where the policy passes | audit conformance: the closing-line It sees exit 1 |
| `audit-control-without-run-taken` | `--control` without `--run` is taken | audit conformance: the refusal It sees exit 0 |
| `audit-stream-currency-by-commit` | a stream with input hashes is listed current or stale by commit | audit conformance: the stream-currency It finds the hashed stream stale for uncommitted changes |
| `audit-stream-current-with-changed-inputs` | a stream whose packages' inputs changed is listed current | audit conformance: the stream-currency It finds the changed stream current |
| `audit-stream-of-one-package-by-commit` | a stream that hashed one package is listed by commit | audit conformance: the stream-currency It finds the fresh/c stream stale |
| `audit-one-hashed-package-unread` | a stream that hashed one package is judged without its hash | audit conformance: the stream-currency It finds the fresh/c stream stale |
| `audit-base-stream-judged-by-hashes` | a stream of the base's run is judged by the working tree's hashes | audit conformance: the base-stream It finds it stale for changed inputs, not for the base's missing commit |
| `audit-run-children-without-coverdir` | `--run` gives its tests no `GOCOVERDIR` | audit conformance: the child-coverage It finds greet.go without coverage data |
| `audit-run-leaves-its-directory` | `--run` leaves its directory under `GOTMPDIR` | audit conformance: the run's and the interrupted run's directory Its find it left |
| `audit-run-empty-profile-refused` | a `--run` profile with no block is refused as an empty `--coverage` | audit conformance: the without-cover It sees exit 2 |
| `audit-run-child-note-dropped` | no note says how a binary a test starts counts | audit conformance: the note It finds no such note |
| `audit-run-interrupt-kills-the-audit` | an interrupt ends the audit with its run unstopped | audit conformance: the interrupted-run It sees no exit 130 |
| `audit-last-stream-wins` | of two current streams the last judges a behavior | audit conformance: the two-current-streams It finds the fresh/c rows judged by the second stream |
| `audit-run-exit-ignored` | the code of the run `--run` made is not kept | audit conformance: the failed-run It finds no finding |
| `audit-text-run-unnamed` | the text format names no failed run | audit conformance: the renderings It finds no run: block |
| `audit-markdown-run-unnamed` | the Markdown names no failed run | audit conformance: the renderings It finds no Run heading |
| `audit-test-file-package-unrun` | a changed test file's package is not run | audit conformance: the hook-only It finds no run |
| `audit-nothing-ran-unsaid` | an empty run set is not said | audit conformance: the nothing-to-run It finds no note |
| `audit-added-skip-unseen` | a skip call added to a body is not found | audit conformance: the skip It finds one finding of three |
| `audit-kept-skip-flagged` | a body that keeps its skip count is found | audit conformance: the kept-skip It finds a finding |
| `audit-skips-of-an-uncounted-record` | skip counts are compared where a record has none | audit conformance: the old-record It finds findings and no note |
| `audit-skipped-row-proven` | a row the run skipped counts as proven | audit conformance: the guard It counts 0 not run |
| `audit-excluded-row-unproven` | a row X_ excludes counts as not run | audit conformance: the X_ It counts 3 not run |
| `audit-untested-package-proven` | a changed package the run tested nothing of lists no file | audit conformance: the untested It sees exit 0 |
| `audit-unproven-without-a-function` | a changed file without a function reads as without coverage data | audit conformance: the type-only It finds docs/doc.go listed |
| `audit-base-ancestry-unsaid` | a base that is no ancestor of HEAD is not said | audit conformance: the ancestry It finds no note |
| `audit-shallow-base-noted` | a shallow checkout is asked for ancestry | audit conformance: the shallow It finds a note |
| `audit-base-follows-a-link` | a workspace link of the exported base is written through | audit conformance: the link It finds the file the link points at |
| `mutate-boundary-never-written` | an ordering gets no boundary mutant, only its negation | audit conformance: the mutants It and the survivor It find no boundary mutant |
| `mutate-schemata-written-into-the-module` | the mutants' source is also written beside each file of the module | audit conformance: the module It finds a file the audit added |
| `mutate-tests-of-the-mutated-package-only` | only the mutated package's own tests judge its mutants | audit conformance: the suites It finds Grade's line judged by no suite |
| `mutate-children-coverage-unread` | what a binary a test starts executed is not read | audit conformance: the suites It finds Label's line judged by no suite |
| `mutate-uncovered-line-run-by-every-suite` | a mutant no suite executes is run by every suite | audit conformance: the not-covered It finds Unused's line judged |
| `mutate-killer-unnamed` | a killed mutant names its package, not the test that failed | audit conformance: the killed It finds no test named |
| `mutate-survivor-suites-dropped` | a line names its last suite by name alone | audit conformance: the survivor It finds the suite without its package |
| `mutate-timeout-read-as-killed` | a run past its limit counts as killed | audit conformance: the timeout It finds the i-- mutant killed |
| `mutate-timeout-of-one-run` | a mutant whose one run passed its limit is a timeout, never run again | audit conformance: the second-run It finds Grade's stalled mutant a timeout |
| `mutate-second-run-given-the-first-limit` | a mutant's second run gets no more time than its first | cmd/gotest: the limit It finds the second limit equal to the first |
| `mutate-judged-on-a-failing-run` | mutants are classified as judged although the coverage run failed | audit conformance: the failing-suite It counts mutants not covered |
| `mutate-budget-never-spent` | the scheduler is given an hour more than the budget | audit conformance: the budget It finds mutants killed under a budget of 1ns |
| `mutate-spent-read-as-the-budget` | the time spent is written as the budget | audit conformance: the budget It reads 1ns spent |
| `mutate-group-without-function` | a line's group leaves out its function | audit conformance: the JSON It finds the group without the function |
| `mutate-summary-uncounted` | the summary holds no mutation counts | audit conformance: the summary It finds none |
| `mutate-section-in-every-document` | the summary writes its mutation counts as null without --mutate | audit conformance: the plain-document It finds a mutation key |
| `mutate-text-timeouts-folded` | a timed-out line counts among the others instead of being listed | audit conformance: the text and Markdown Its miss the timeout line |
| `mutate-closing-line-without-timeouts` | the closing line leaves out the timeouts | audit conformance: the closing-line It misses the timeout count |
| `mutate-survived-uncounted-as-a-class` | no line counts in the survived class | audit conformance: the policy It sees exit 0 |
| `mutate-survived-taken-without-mutate` | --fail-on=survived is taken with --run alone | audit conformance: the refusal It sees the audit run |
| `mutate-ignore-keeps-nothing` | a comment at a line's end does not keep that line | audit conformance: the ignored It finds the loop's mutants judged |
| `mutate-ignore-without-a-reason-keeps` | a comment without a reason keeps its function | audit conformance: the reasonless It finds Half's mutant ignored |
| `mutate-ignores-unrecorded` | a record lists no mutate-ignore comment | audit conformance: the record It finds none |
| `mutate-ignores-not-compared` | mutate-ignore comments are left out of the comparison | audit conformance: the suppression It finds no finding |
| `changed-ignores-the-mode` | `--changed` holds a verdict as current whatever mode it was taken under | cli conformance: the package judged under -short does not run again |
| `record-forgets-the-mode` | a run's record stamps no package with its mode | cli conformance: the record's package has no Mode, and an unchanged package runs again |
| `focus-leaves-the-record-whole` | a run narrowed by `F_` records its packages as whole | cli conformance: the package the focus kept from running is left out |
| `failed-refreshes-packages-it-skipped` | `--failed` records as whole a package given that it ran nothing of | cli conformance: the package broken since is left out |
| `changed-keeps-a-policy-failure` | a package whose test failed a `--ci` run for passing without an assertion is recorded as passed | cli conformance: the record lists the package as pass, and --changed leaves it out |
| `uncounted-package-refreshed-as-a-pass` | a failed run records as a whole pass a package whose binary ran none of its tests | cli conformance: the record does not mark that package's verdict as of a part |
| `unattributed-failure-refreshes-passes` | a run that failed outside its packages records their passes as whole | cli conformance: --changed after the teardown failure runs nothing |
| `teardown-failure-kept-from-the-record` | a teardown failure beside a failed test is not told to the record | cli conformance: --changed runs only the package that had failed |
| `unexplained-exit-refreshes-passes` | a run that exits non-zero with no failed package records its passes as whole | cli conformance: --changed under the minimum runs nothing |
| `empty-changed-run-replaces-the-record` | a `--changed` run that ran no package overwrites the record's run | cli conformance: the record holds exit code 0 and the --changed arguments |
| `failed-with-nothing-left-passes` | `--failed` reruns a failure whose test is gone, runs nothing and passes | cli conformance: the rerun after the rename exits 0 |
| `coverage-minimum-judged-with-nothing-run` | a `--changed` run that ran no package still reads a coverage profile for the minimum | cli conformance: the run exits 2 on the profile |
| `runs-call-an-empty-run-a-pass` | `gotest runs` prints PASS for a run in which nothing passed | cli conformance: the --changed run's line reads PASS exit 0 |
| `focus-narrows-a-package-without-tests` | a focused run records a package that declares no test as of a part | cli conformance: the package without tests is marked narrowed |
| `failed-row-panic-ends-the-suite` | a panic in an Each row that had failed is raised again past the method | canary: the eachfailpanic method after the panicking row never runs |
| `failed-row-panic-unsaid` | a failed Each row that panics does not report the panic | canary: the eachfailpanic row's output lacks the panic's value and line |
| `failed-row-panic-rows-uncounted` | a method ended by a failed row's panic does not say how many rows were left | canary: the eachfailpanic method's line lacks the count of rows not run |
| `panicking-row-counted-vacuous` | an Each row whose body panicked reports its count | canary: the eachpanic row that panicked reports a count |
| `failed-row-updates-its-snapshot` | a test that has already failed rewrites its baseline under an update | canary: the snapfailed baseline's failed sections change under GOTEST_UPDATE_SNAPSHOTS |
| `failed-row-writes-its-snapshot` | a test that has already failed writes a missing baseline | canary: the snapfailed baseline gains the failed row's section |
| `link-closed-before-its-last-line` | the runner closes a suite's channel without reading it to its end | control: the 20 lines a child wrote before exiting |
| `hello-version-forgotten` | the runner drops the version a suite process's hello carries | runner: the hello version of a stand-in suite process |
| `function-end-not-reported` | a generated function's end is not reported on the runner's channel | canary: the text run over the suite hiding its result line exits 2 |
| `function-end-reported-below-the-guard` | a suite its guard skips never reports its function's end | canary: the text run over the guarded suite that prints exits 2 |
| `text-census-reads-no-report` | a text run's census counts no function by its process's report | cli conformance: the suite that replaces os.Stdout exits 2 |
| `unreported-function-counts-as-run` | a text run counts every function of a suite process that said hello, reported or not | cli conformance: the suite that exits 0 inside its last test passes |
| `printed-warning-fails-a-reporting-suite` | the binary's warning on stderr fails a suite whose process reported its function | cli conformance: the test that prints the warning exits 2 |
| `failure-under-exit-0-reads-ok` | a suite that reported a failed function passes when its binary exits 0 | cli conformance: the text, -json and agent runs under the TestMain that exits 0 all exit 0 |
| `failed-function-reported-ok` | a generated function that failed reports its end as ok | canary: the text run under the TestMain that exits 0 passes |
| `silent-runtime-judged-by-its-output` | a text run holds a suite process that said hello with version 1 to its result line | cli conformance: the run under the wrapper that says hello 1 exits 2 |
| `silent-runtime-goes-unsaid` | a run says nothing of the suite processes on a runtime that reports nothing | cli conformance: stderr of the run under the wrapper that says hello 1 holds no note |
| `silent-runtime-said-of-every-run` | every suite process that said a hello is counted as on a runtime that reports nothing | cli conformance: the run whose suite process reports holds the note |
| `hello-keeps-version-1` | the runtime says hello with version 1 while it reports its functions | cli conformance: the suite that exits 0 inside its last test passes |
| `result-line-must-stand-alone` | a result line that ends a longer line of stdout is not read as one | cli conformance: the run under the wrapper that closes descriptor 3 exits 2 |
| `counts-file-closed-without-the-subtest-record` | without testing's record of subtests the runtime opens no counts file | gotest: the counts file is not opened once the record is taken away |
| `discover-race-flag-dropped` | discover drops `-race` | discovery conformance: the suite only a race build holds is not listed |
| `scenarios-left-out-unnamed` | a test left out of the build is never named | scenarios conformance: the It of its clause fails |
| `scenarios-left-out-package-unseen` | a package whose one file is left out is not looked at | scenarios conformance: the It of its clause fails |
| `scenarios-left-out-uncounted` | the summary counts one left-out scenario at most | scenarios conformance: the It of its clause fails |
| `scenarios-left-out-excused` | a left-out scenario does not count as unbound | scenarios conformance: the It of its clause fails |
| `scenarios-left-out-tag-never-off` | a tag the build has is never tried off | scenarios conformance: the It of its clause fails |
| `scenarios-left-out-host-only` | no other platform is tried | scenarios conformance: the It of its clause fails |
| `scenarios-left-out-on-bound` | a bound scenario names left-out tests too | scenarios conformance: the It of its clause fails |
| `scenarios-left-out-unread-unsaid` | a left-out file that cannot be read is not named | scenarios conformance: the It of its clause fails |
| `scenarios-left-out-without-evidence-only` | left-out tests are not looked for beside a run | scenarios conformance: the It of its clause fails |

| `suite-scope-forgets-filter` | a filtered wrapper is recorded as fully exercised | CLI conformance: the single-row stream reports the wrong suite scope |
| `suite-scope-forgets-guard` | a wrapper its guard skipped is recorded as exercised | CLI conformance: the guard's scope and reason disappear |
| `suite-scope-forgets-deadline` | the runner records a deadline as a generic omission | CLI conformance: the saved wrapper lacks interrupted scope |
| `suite-scope-assumes-old-complete` | an old stream's wrapper is assumed to have run in full | CLI conformance: the rendered scope is not unknown |
| `historical-reuse-ignores-input-change` | historical passes are reused without checking their observed inputs | CLI conformance: the package's changed variable leaves its pass reusable |
| `historical-reuse-assumes-portable-pass` | an imported or unrecorded pass is treated as locally reusable | CLI conformance: the unchecked pass is reported as reusable |
| `audit-matched-assertion-loss-hidden` | a passing leaf's declining assertion count is missed | audit conformance: the unchanged method has no observed decline |
| `audit-missing-assertion-count-unexplained` | absent assertion data is described as a reported zero | audit conformance: the unavailable comparison lacks its reason |
| `audit-incompatible-build-compared` | different build environments are treated as compatible | audit conformance: the incompatible artifact is paired |
| `audit-repeated-stream-unexplained` | a repeated run loses its repetition reason | audit conformance: the repeat is not attributed to `-count` |
| `audit-legacy-scope-guessed` | a legacy stream is described as recording complete scope | audit conformance: the unavailable scope is explained incorrectly |
| `audit-new-row-lost` | the new runtime row is omitted | audit conformance: the row change shows only the missing name |
| `audit-moved-row-points-at-base` | the destination of a moved row points back to its origin | audit conformance: the move identifies the wrong head path |
| `audit-filtered-rows-compared` | filtered execution is treated as complete | audit conformance: the omitted row is incorrectly reported missing |
| `audit-absent-base-unexplained` | a missing baseline fails to name the absent stream | audit conformance: the availability reason omits the base |

## Adding a mutant

1. Pick a bug that one of the checks claims to catch, confined to one file.
2. Make the change in a scratch copy of the repository and save it as a
   unified diff with `a/` and `b/` path prefixes:
   `diff -u a/<path> b/<path> > tests/drill/mutants/<name>.patch`.
3. Run the copy's checks and read the log. Put one `Expect: <ERE>` line per
   signal of the named check above the diff, each matching a line of the
   log with colors stripped (a census verdict, a ring-0 suite's FAIL line,
   a canary golden mismatch), not merely a failure.
4. Unless every `Expect:` line is a conformance `FAIL` line, add `Judge:`
   lines naming the tests that print them, so the mutant does not run the
   whole canary.
5. Run `make drill`. The new mutant must be reported as caught; add it to
   the table above with the check its `Expect:` lines name.

A patch that stops applying exactly, stops compiling, or is caught by
another check fails the drill, so a mutant cannot silently stop testing
anything.
