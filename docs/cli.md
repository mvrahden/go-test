# Running and configuring gotest

[All guides](README.md) · [Commands](#commands) · [Configuration](#configuration) · [Test Selection](#test-selection) · [Tooling](#tooling) · [Naming Conventions](#naming-conventions)

## Commands

```bash
gotest ./... -v -race          # generate overlays and run tests (default)
gotest --failed               # rerun only what the last run here failed
gotest --changed ./...        # skip the packages that passed and did not change since
gotest runs                    # list the runs made here, and what is still current
gotest bench ./...             # run BenchmarkX suite methods, serially
gotest fuzz ./... --for=5m     # run FuzzX suite methods, budgeted
gotest spec ./...              # behavioral specification view
gotest summary ./...           # failure-focused summary for CI
gotest watch ./... -v          # watch mode with auto-rerun
gotest scaffold ./pkg/user.Svc # generate suite skeleton from type
gotest lint ./...              # static analysis for test suites
gotest audit --base=origin/main  # what a change did to the suites, and what got weaker
gotest audit --base=origin/main --run  # and what a run of what changed proved
gotest audit --base=origin/main --mutate  # experimental: whether a test notices each changed line made wrong
gotest scenarios --verify      # OpenSpec scenarios bound to When/It by text, judged by a run
gotest refactor toggle-focus user_test.go UserTestSuite  # toggle an F_ prefix on a suite (or Suite.Method)
gotest skill install           # install the agent skill matching this version
gotest hook pre-shell          # answer a coding agent's hook event on stdin (the plugin wires it)
gotest migrate ./...           # convert testify/suite to go-test
gotest generate ./...          # run code generation only (no tests)
gotest clean ./...             # remove orphaned generated files
gotest clean --cache           # empty the test binary cache, the audit's base trees and mutants
gotest discover ./...          # suite metadata as JSON (editor/AI surface)
gotest prepare ./tests/e2e     # start shared fixtures for debugging
gotest version                 # print version
gotest help                    # show help
```

To compare two runs, follow the [suite review guide](suite-review.md). For CI setup, see the [GitHub Action](github-action.md).

`gotest audit --mutate` is experimental: a later release may change or remove it without the notice a breaking change gets. It asks, of each changed line a test executed, whether a test would notice it made wrong: it compiles the line's mutants into one build, runs the suites that executed the line once per mutant through the runner, and lists, grouped per file, the lines whose mutant survived or timed out, within `--mutate-budget` (three minutes); a run's limit grows with how long the suites took to run, start-up included, with no mutant on, and a mutant reads as a timeout only after a second run, alone and given twice as long, also outran it, so a slow or busy machine does not pass for a line that never ends ([Mutants of the changed lines](../specs/audit/spec.md#requirement-mutants-of-the-changed-lines), [A mutant's verdict](../specs/audit/spec.md#requirement-a-mutants-verdict)). A survivor no test can tell apart, such as one of a heuristic's equally valid answers, takes `//gotest:mutate-ignore <reason>` on its line or above its function; the audit lists each one added as a suppression ([Keeping a line from mutation](../specs/audit/spec.md#requirement-keeping-a-line-from-mutation)).

The `go test` flags keep their meaning: `-race`, `-cover`, `-count`, `-run`, `-skip`, `-list`, `-json`, `-short`, `-timeout`, `-v`, `-p`, `-exec` and the build flags. A few would break what gotest does and are refused with the reason, exit 2 ([Go test flags gotest implements](../specs/cli/spec.md#requirement-go-test-flags-gotest-implements)): `-o`, `-c` and `-n`, since gotest builds the binaries itself; `-overlay`, since gotest builds through an overlay of its own; `-fuzz`, which `gotest fuzz` replaces; and `-cpuprofile`, `-memprofile`, `-blockprofile`, `-mutexprofile` and `-trace` on a run that starts more than one suite process, which would each write the one file. Every word after `-args` goes to the test binary as written.
`-run` reaches each suite process as a pattern for that suite alone ([A -run pattern in each suite process](../specs/cli/spec.md#requirement-a--run-pattern-in-each-suite-process)). `-run '^TestMySuite$'` names the suite's test function only, so its fuzz seeds do not replay; name the fuzz wrapper as well, or drop the anchors, to replay them.
A filtered run builds only the packages it runs, so a build or vet failure in a package the filter leaves out is not reported by that run; `go test` builds every matched package ([Packages a run builds](../specs/cli/spec.md#requirement-packages-a-run-builds)).
Test binaries are stripped of their symbol table and debug information, as `go test` strips them; `-ldflags` (an argument or in `GOFLAGS`), a profile flag such as `-cpuprofile`, or `--debug` keeps both in ([How test binaries are linked](../specs/cli/spec.md#requirement-how-test-binaries-are-linked)).
`--debug` also ends a run with one line on stderr of the time each phase took, `DEBUG: phases: discover=… generate=… compile=… run=… report=… total=…`; compiling overlaps running, so `compile` is a part of `run`, not a phase after it ([Where a run's time went](../specs/cli/spec.md#requirement-where-a-runs-time-went)).

A run exits `0` when everything passed, `1` on a failed test (one that panics or calls `os.Exit` included — `os.Exit(0)` too, as under `go test`), a shared fixture that failed to set up or tear down, a suite that failed under a binary that exited 0 ([A failure a binary exits 0 over](../specs/cli/spec.md#requirement-a-failure-a-binary-exits-0-over)), or an expired `--timeout` (a suite it stopped fails its package even when its methods passed: [A suite cut short by --timeout](../specs/cli/spec.md#requirement-a-suite-cut-short-by---timeout)), `2` on a usage, generation or build error, on a text run in which a suite reports that it ran no tests ([A suite that ran no tests](../specs/cli/spec.md#requirement-a-suite-that-ran-no-tests)), on a green run in which a declared test never ran (a plain text run judges each suite by what its process reported, else its result line: [What a suite process reports](../specs/cli/spec.md#requirement-what-a-suite-process-reports), and `-run`, `-skip`, `-list`, `-count=0` and `-h` after `-args` stand the census down), and when the patterns match no package, and `130` when it was interrupted. `lint` and `fuzz` state their own codes in `gotest help lint` and `gotest help fuzz`.

To feed a JUnit consumer, run the tests through a converter that reads the events, without the events of the package `gotest run`, which carry the run's manifest and result and which a converter would count as one package more: `gotestsum --junitfile report.xml --raw-command -- bash -o pipefail -c "go tool gotest -json ./... | jq -c 'select(.Package != \"gotest run\")'"`. The report is red whenever the run is — a package that does not build or a shared fixture that fails included — and gotest's exit code passes through. A converter that parses the printed text instead of the events, such as `go-junit-report`, reports those failures as plain output or not at all. Do not filter on `RunLevel`: a failed shared fixture and a failed build are marked so too ([The go test -json stream](../specs/cli/spec.md#requirement-the-go-test--json-stream)). `gotest summary --input` and `gotest spec --input` want the stream as gotest wrote it: they exit as its closing result says ([A replayed stream's exit code](../specs/cli/spec.md#requirement-a-replayed-streams-exit-code)).

A `-json` run writes a suite's events when its suite process ends, all at once. `--live` (or `GOTEST_LIVE=1`) writes them as the process writes them, so a reader sees each test start and end while its suite still runs; only the suite's own events keep their order, and a package's verdict still waits for its last suite ([A live event stream](../specs/cli/spec.md#requirement-a-live-event-stream)).

## Configuration

Every fixture and suite runs with defaults: a fixture's setup has two minutes, and a test's `t.Context()` ends after 30 seconds. A default only ends the context; a test is failed for overrunning only a `Timeout` its suite declares ([A context the default deadline ended](../specs/lifecycle/spec.md#requirement-a-context-the-default-deadline-ended)).
Override with optional marker methods:

```go
func (f *InfraFixture) FixtureConfig() gotest.FixtureConfig {
    return gotest.FixtureConfig{
        Timeout:    5 * time.Minute,
        Retries:    1,
        RetryDelay: 5 * time.Second,
    }
}

func (f *PostgresSharedFixture) SharedFixtureConfig() gotest.FixtureConfig {
    return gotest.ContainerFixtureConfig()
}

func (s *BatchTestSuite) SuiteConfig() gotest.SuiteConfig {
    return gotest.SuiteConfig{
        Timeout:      1 * time.Minute,
        SetupTimeout: 2 * time.Minute,
        FailFast:     true,
        Parallel:     false,
    }
}
```

A duration the returned config leaves at zero (omitted or explicit) gets the default, exactly as if the marker were absent, so `gotest.SuiteConfig{Parallel: true}` runs with the 30-second timeouts.
`gotest.NoDeadline` (or any negative duration) disables a deadline; booleans, `Retries` and `RetryDelay` are used as written.
Start from a preset to override its durations (`cfg := gotest.IntegrationSuiteConfig(); cfg.Parallel = true; return cfg`).

`Exclusive: true` schedules the suite's process strictly alone: after every non-exclusive suite has finished, one exclusive suite at a time, in deterministic order.
Use it for suites whose verdicts depend on wall-clock behavior or contended resources (timing budgets, containers, ports, heavy child builds) — a budget verdict taken on a saturated machine is not a verdict you can act on.
Like `Parallel`, it is resolved statically by the generator and affects scheduling only.
Two runs of one module on one machine, such as two agents in sibling worktrees, take turns at their Exclusive suites and at each named group; a run that has to wait says so once on stderr, and `GOTEST_EXCLUSIVE_LOCK=0` turns this off ([Exclusive across runs](../specs/lifecycle/spec.md#requirement-exclusive-across-runs)).

`ExclusiveGroup: "e2e"` puts the suite in a named group that runs apart from every other suite, its members in parallel among themselves: the default group runs first, then each named group by name, and `Exclusive` then means alone within the group ([Exclusive groups](../specs/lifecycle/spec.md#requirement-exclusive-groups)).
A shared fixture only the group reads starts when the group starts and is released at its last use; a group that runs first, such as the one `--group` selects, starts it beside compilation, as the default group does.
The value must be a string literal or a string constant, possibly from another package (`testgroups.E2E`), using `A-Z`, `a-z`, `0-9`, `_` and `-`.
`gotest ./... --skip-group=e2e` and `gotest ./... --group=e2e` split a run along the same lines, for example into two CI jobs ([Selecting groups](../specs/cli/spec.md#requirement-selecting-groups)); `gotest summary` prints each group's suites and wall time.
Group only what needs isolation: a grouped suite gives up the overlap it had with the rest of the run.

Preset constructors for common scenarios:

| Preset | Timeout | SetupTimeout | Retries | RetryDelay | Use case |
|--------|---------|--------------|---------|------------|----------|
| `DefaultFixtureConfig()` | 2 min | — | 0 | — | Standard fixtures |
| `ContainerFixtureConfig()` | 5 min | — | 1 | 5 sec | Testcontainers, image pulls |
| `DefaultSuiteConfig()` | 30 sec | 30 sec | — | — | Unit/integration tests |
| `IntegrationSuiteConfig()` | 2 min | 5 min | — | — | Heavier integration tests |

### Project Configuration

Project-level defaults live in `.gotest.yml` at the repository root (or nearest parent with a `go.mod`).
CLI flags always take precedence over config values, and a value its flag would refuse fails the run with exit 2, naming the key ([A broken config](../specs/cli/spec.md#requirement-a-broken-config)); omitted keys fall back to defaults (an explicit `0` on a duration key disables the deadline — a flag or a key can be absent, so `0` is free to mean off; a `SuiteConfig` field cannot, so there `0` means the default and `gotest.NoDeadline` means off).

```yaml
# .gotest.yml
tags: "integration,e2e"
timeout: 15m
setup-timeout: 5m
min-coverage: 80
parallel: 12
debounce: 500ms
lint:
  skip:
    - stdlib-test
    - testify
```

| Field | Type | CLI flag | Description |
|-------|------|----------|-------------|
| `tags` | string | `-tags` | Comma-separated build tags |
| `timeout` | duration | `--timeout` | Global pipeline deadline (default: 15m, 0 to disable); `gotest fuzz` ignores it and `setup-timeout`, since `--for` is its clock ([Config defaults a command cannot take](../specs/cli/spec.md#requirement-config-defaults-a-command-cannot-take)) |
| `setup-timeout` | duration | `--setup-timeout` | Flat budget for shared fixture setup (default: what the fixtures declare — each one's `Timeout × (Retries+1) + RetryDelay × Retries`, plus `Timeout × Retries` for the releases between attempts when it has an `AfterAll`, 30s until the first reports; 0 to disable; see [the setup-budget requirement](../specs/fixtures/spec.md#requirement-a-shared-fixtures-declared-setup-budget)) |
| `min-coverage` | int | `--min` | Minimum coverage percentage (0–100) |
| `parallel` | int | `--parallel` | Total concurrent test method budget |
| `compile-parallel` | int | `--compile-parallel` | Concurrent compilation processes (default: NumCPU, auto-halved for -race/-msan/-asan) |
| `debounce` | duration | `--debounce` | Watch mode re-run delay |
| `lint.skip` | list | — | Non-integrity lint rules to disable project-wide |
| `lint.nolint-allow` | list | `-nolint-allow` | Linter names a `//nolint` may name beside golangci-lint's |
| `bench.baseline` | path | `--against`, `--save=` | Baseline `gotest bench` compares against and a bare `--save=` writes |
| `bench.gate` | float | `--gate` | Regression percentage that fails a bench run (0 disables) |
| `fuzz.harvest` | bool | `--no-harvest` | Seed harvesting from table tests (default: true) |
| `scenarios.specs` | list | `--specs` | Spec files and directories `gotest scenarios` reads, relative to the module root (default: `specs`, `openspec/specs`) |

## Test Selection

### Verify specific cases

Use a [positive pattern](../specs/cli/spec.md#requirement-a-requested-behavior) to look for at least one match across packages. If a script previously relied on a typo returning success, handle exit 2. Use `-run='^$'` to explicitly request no tests.

When combining `-run` and `-skip`, anchor sibling names such as `^price$` and `^quantity$`. If two complex expressions might overlap on a dynamically named child, gotest can still report a miss. Use the same expression at that level when you intend to exclude the whole selection.

For a checklist, copy full Go names from a run into [exact selections](../specs/cli/spec.md#requirement-exact-behavior-selection).

```sh
go tool gotest --exact=TestCartTestSuite/TestAdd/one_item/quantity \
  --exact=TestCartTestSuite/TestAdd/one_item/price ./cart/
```

Choose one package and supply leaves, including any suffix Go assigned to duplicate names. A name can refer to a different case after reordering rows or same-named suite variants. The command checks current Go names only. For long-term comparisons use [suite review](suite-review.md). In JSON, inspect `Result.Selection.Targets` for individual outcomes and `Result.Behaviors` for the overall tally. Go ancestors remain in `Tests`. A successful traversal event is marked `Traversal` and contributes no successful behavior.


For exact reruns, upgrade the module’s gotest runtime along with the CLI. An older runtime leaves targets marked `unsupported` before dispatch. Use methods and `When` for grouping. Exact mode treats `It` and `Each` callbacks as endpoints. Go may report the start of a shorter prefix while looking for a slash-bearing label, but gotest leaves that endpoint’s body untouched.

A native `testing.T.Run` callback runs under Go’s matcher. To supply [leaf evidence](../specs/cli/spec.md#requirement-exact-execution-evidence), use a gotest assertion on the native child handle. If the child is opaque to gotest, an exact run reports `unverified`. Use `-run` for ordinary Go matching, including nested callbacks under table rows.

### Focus and Exclude

```go
type F_UserServiceTestSuite struct { ... }  // F_ prefix: only this suite runs
type X_BrokenTestSuite struct { ... }       // X_ prefix: this suite is skipped

func (s *MySuite) F_TestCreate(t *gotest.T) {} // focus a single test
func (s *MySuite) X_TestFlaky(t *gotest.T)  {} // exclude a single test
```

Focus spans the whole run: a focused suite or method in any package skips every unfocused suite in every package of the run ([Focus across a run](../specs/discovery/spec.md#requirement-focus-across-a-run)).
Outside CI mode a focused run, `gotest spec` and `gotest summary` say so on stderr before anything runs, with how many items carry `F_` and where the first is declared ([A focused run outside CI mode](../specs/cli/spec.md#requirement-a-focused-run-outside-ci-mode)).

Use `--ci` in CI to fail the build if any `F_` prefix slipped through or a test passed without an assertion, and to enable snapshot read-only mode (missing baselines fail instead of being generated). Every output mode judges it, a text run without `-v` too ([Passes without an assertion under CI mode](../specs/cli/spec.md#requirement-passes-without-an-assertion-under-ci-mode)):

```bash
gotest --ci ./... -v -race
```

CI mode is auto-detected: when the standard `CI` environment variable is set and `GOTEST_CI` is unset, `--ci` is enabled automatically, and with it both gates, so a test that passes without an assertion fails a CI run that never names `--ci` ([What turns CI mode on](../specs/cli/spec.md#requirement-what-turns-ci-mode-on)). Set `GOTEST_CI=0` to opt out.

### SuiteGuard

Skip a suite at runtime based on environment conditions:

```go
func (s *IntegrationTestSuite) SuiteGuard() string {
    if os.Getenv("DATABASE_URL") == "" {
        return "DATABASE_URL not set"
    }
    return "" // empty = run
}
```

Returns a non-empty reason to skip the entire suite.
The guard runs before the suite's fixtures, config, `BeforeAll` and every test method, so a skipped suite sets up none of its package fixtures; its fixture fields are still nil inside the guard.
A shared fixture the suite binds is still started by the runner, which cannot evaluate the guard.
Unlike `X_` (static exclude), `SuiteGuard` makes the decision at runtime — useful for integration tests that need external services.

## Tooling

### Watch Mode

Re-run tests on file changes with 200ms debounce:

```bash
gotest watch ./... -v
gotest watch ./... --spec     # watch + spec view
```

The changed package and the packages that depend on it are re-run.
Combine with `F_` prefix for a tight feedback loop — only focused tests run on each save.

### Scaffold

Generate a test suite skeleton from any Go type:

```bash
gotest scaffold ./pkg/user.UserService
# Generated: pkg/user/user_service_suite_test.go
```

### Migrate from testify/suite

After [installing](getting-started.md#install), start from a clean branch. Substitute a package you know well for `./pkg/user`. Preview the diff, then apply it and check both kinds of tests.

```sh
go tool gotest migrate --dry-run ./pkg/user
go tool gotest migrate ./pkg/user
git diff
go test ./pkg/user
go tool gotest ./pkg/user
```

Resolve any `TODO(gotest-migrate)` comments before expanding to the whole module.

```bash
gotest migrate ./...
# Migrated 12 suites:
#   pkg/user/user_test.go: UserSuite → UserTestSuite
```

Renames lifecycle methods, rewrites assertions (picking, by the argument's type, the gotest assertion that keeps testify's verdict), removes the testify imports nothing uses any more. The result is type-checked for real, in every build its `//go:build` tags need: anything it cannot convert, and every line that does not compile, gets a `TODO(gotest-migrate)` marker, and every run exits 1 while one is left. Exit 0 means every migrated package compiles and every hook and test testify ran is one gotest calls; a package that does not compile before is left alone, exit 2, as is a run whose files cannot all be written (it writes them all or none). Files headed `// Code generated ... DO NOT EDIT.` are skipped (named on stderr), and only the host OS's builds are checked: a test file only another GOOS builds is refused, so run migrate on each platform whose test files differ. The module must require `github.com/mvrahden/go-test`; `--dry-run` prints the diff without writing.

Where a one-to-one translation would change what a test passes or fails on, or what runs when, migrate leaves the code under a marker that gives the reason and the gotest way ([Kept verdicts](../specs/migrate/spec.md#requirement-kept-verdicts)). A suite built on a base suite of the same test files migrates with it, the base becoming a helper the child calls, `BaseTestSuite` renamed `BaseSuiteHelper` ([Base suites](../specs/migrate/spec.md#requirement-base-suites)). Migrate never writes `go.mod` or `go.sum` ([Module files](../specs/migrate/spec.md#requirement-module-files)), and leaves no blank line where testify imports stood ([Imports](../specs/migrate/spec.md#requirement-imports)).

### Linter

Catch common mistakes in test suites with static analysis:

```bash
gotest lint ./...
```

Thirty-five rules in three tiers:

- **Integrity** — violations can make test outcomes unreliable or leak resources: committed `F_` prefixes, value receivers on suite methods, lifecycle hook typos, `BeforeAll` without `AfterAll`, `X_` prefixes on lifecycle hooks, wrong test signatures, suite-lifecycle bypasses via `t.T()` (`Cleanup`/`Parallel`/`Run`) and via `b.B()` or `f.F()` (`Cleanup`), outer `t` inside `Eventually`/`Consistently` callbacks, `Nil`/`Empty` assertions on types their runtime guards reject, reads of shared fixtures a suite never declared (window scheduling only starts what is declared), suites and fixtures declared inside a `type ( … )` block (the fix gives each its own declaration), embedded suites, fixtures or hook-carrying types and suite-typed fields, direct calls of a lifecycle hook the harness already calls, `Test`, `Benchmark` and `Fuzz` methods no suite runs (on a type without the `TestSuite` suffix, named just `Test`, or on a generic suite without an alias; [Cases that never run](../specs/lint/spec.md#requirement-cases-that-never-run)), every other shape the generator rejects, `//nolint` comments naming no rule a linter knows or giving no reason, and generated files checked into version control.
- **Expressiveness** — the test is correct but its syntax can be improved: simplifiable assertions (`True(t, a == b)` → `Equal`, `Len(t, x, 0)` → `Empty`, …), redundant assertions, `if cond { Fail(...) }` guards that an assertion expresses directly, unnecessary `t.T()`, `b.B()` and `f.F()` escapes, `When("when …")`/`It("it …")` descriptions that spell the word the spec already supplies, and a literal negative `SuiteConfig`/`FixtureConfig` timeout (every negative disables the deadline; the fix writes `gotest.NoDeadline`, keeping the old meaning). `-fix` applies the safe rewrites in one run, overlapping ones included (an assertion counts as redundant only when the arguments of both are plain names, fields, elements or literals, so removing it cannot skip a call), then reports what it could not fix (exit 3 while findings remain); `-diff` prints exactly what `-fix` would write, as a unified diff with paths relative to the current directory, and writes nothing — `gotest lint -diff ./... | git apply` applies it (a file outside that directory needs `git apply --unsafe-paths`; a symlink is named by the file it leads to, which `-fix` writes).
- **Migration** — adoption aids for codebases moving to gotest: stdlib test functions and testify imports; coexistence is legitimate.

`gotest lint -rules` lists them, and `gotest lint -rules -json` gives each rule's tier, scope, whether it can be skipped or fixed, and its description as a document an editor or a script reads ([The rules](../specs/lint/spec.md#requirement-the-rules)).

Each finding line ends with its rule in parentheses, `file:line:col: message (rule)`, the id `//nolint:<rule>` takes.
Suppress per line with `//nolint:<rule> // <reason>` (on the same line, or in a comment block of its own ending on the line directly above — a comment trailing other code does not reach the next line); expressiveness and migration rules can also be disabled project-wide via `.gotest.yml` (`lint.skip`). A suppression gives its reason after ` //`, and `gotest lint -suppressions` lists every one, with its reason and whether it suppressed anything, as a JSON document an auditor can diff between two trees ([A nolint comment gives its reason](../specs/lint/spec.md#requirement-a-nolint-comment-gives-its-reason), [The suppression list](../specs/lint/spec.md#requirement-the-suppression-list)). See the [design spec](design/spec.md#linter) for the full rule table.
Inside GitHub Actions (or with `--github`), the plain-text report is replaced: findings are printed as `::error` annotations, which GitHub shows inline on the PR, and appended as a table to the step summary; `--github=false` keeps the plain report inside GitHub Actions. (The standalone `gotest-lint` binary was retired; `gotest lint` accepts the same targets and driver flags.)

`gotest lint` is the reference driver, and `pkg/lint` exports the analyzer for two others. golangci-lint runs it as a module plugin, `github.com/mvrahden/go-test/pkg/lint/golangci`, named in `.custom-gcl.yml` at the gotest version your `go.mod` requires and enabled as `gotestlint` with the settings `skip` and `nolint-allow`; `go vet -vettool` runs it through a small `main` around `unitchecker`. The [`pkg/lint` package documentation](https://pkg.go.dev/github.com/mvrahden/go-test/pkg/lint) shows both setups and what each driver leaves out.

## Naming Conventions

| Convention | Meaning |
|---|---|
| `*TestSuite` suffix | Test suite struct |
| `BeforeAll` / `AfterAll` | Suite-level lifecycle |
| `BeforeEach` / `AfterEach` | Test-level lifecycle |
| `Test*` method | Test case |
| `F_` prefix | Focus (run only this) |
| `X_` prefix | Exclude (skip this) |
| `SuiteGuard()` method | Runtime-conditional suite skipping |
| `*Fixture` suffix | Package fixture: one instance for each suite that binds it |
| `*SharedFixture` suffix | Cross-package shared fixture |
| `FixtureConfig()` method | Fixture timeout/retry config |
| `SharedFixtureConfig()` method | Shared fixture timeout/retry config |
| `SuiteConfig()` method | Suite timeout/parallelism/exclusive/failfast config |
| `Hydrate` / `Dehydrate` | SharedFixture test-process resource reconstruction |
