# Version differences

SKILL.md and the other references describe the newest release. Find the
installed version first (SKILL.md's version check), then read what differs
on it below. After an upgrade, the entries newer than the old pin are the
upgrade notes: each names the behavior it replaced.
What a release changed inside the runner is in its GitHub release, not here.

## v1.25.x

The skill targets **v1.26.0+**. On **v1.25.x** everything in SKILL.md
still applies EXCEPT these, which fail there:

1. **The compose form (`config.md`)** — v1.25.x requires the
   `SuiteConfig` body to be a SINGLE return statement, so composing onto a
   preset is a generation error. Rule 4's literal
   `gotest.SuiteConfig{Parallel: true}` works; on v1.25.x a partial
   literal inherits the 30s defaults.
2. **Config literalism (rule 3)** — v1.25.x merges your marker over the
   defaults: `0` means "keep the default", `-1` disables, and
   `Parallel`/`FailFast` are one-way latches in that merge (once true,
   never reset to false).
4. **Filtering `Each` rows** — on v1.25.x, `-run` selecting individual
   `Each` entries (e.g. `-run 'TestX/#1'`) DEADLOCKS the test binary until
   `-test.timeout` kills it with no teardown, and so does any entry after
   a `-failfast` trip. Filter whole suites or methods only there.
5. **`gotest.Go` (rule 2)** — does not exist on v1.25.x.
6. **`SuiteGuard` (rule 10)** — ignored on a suite bound to a package
   fixture; v1.25.x evaluates it only on suites without one.
7. **`//nolint` placement** — only on the finding's line or the package
   clause; a comment on its own line above the finding suppresses nothing.

## v1.25.x exit codes

Exit codes on v1.25.x are weaker than they look — never treat a green
gotest exit alone as proof there: a package failing to compile mid-run, a
suite binary killed by a signal, and `spec --input` on a failing stream
all exit 0, `gotest lint` exits 0 on a package it could not analyze, and
fixture-bound packages mis-count teardown under `-skip 'Suite/case'` and
`-count>1` (fixtures can be released while tests still run). All of these
fail properly on v1.26.0+. Cosmetic-only on v1.25.x: no `[no suites]`
note, `migrate` leaves no TODO markers, `CI=false` still enables CI mode,
no expanded value diffs.

## Config durations

**Config durations (rule 3) changed twice:** from v1.30 a duration a
marker leaves at zero gets the default and `gotest.NoDeadline` (any
negative value) disables it; on v1.26–v1.29 a zero duration meant no
deadline; v1.25.x merged the marker over the defaults (see v1.25.x, item 2).
So on v1.26–v1.29 rule 4's `gotest.SuiteConfig{Parallel: true}` runs
without any deadline: compose onto `gotest.DefaultSuiteConfig()` there.

## v1.26

1. **`SuiteConfig.Retries` is gone** — a v1.25.x suite setting it stops
   compiling after the upgrade; delete the field.
2. **Timeout verdicts start** — a declared `Timeout` fails a test that
   outlives it ("exceeded its configured Timeout"); v1.25.x only bounded
   the context.

## v1.27

Rules and sections tagged **v1.27+** need v1.27.0 or newer; skip them on
v1.26.x and earlier. What v1.27 adds:

1. **`SuiteConfig.Exclusive`** — an unknown field on v1.26.x, so a suite
   declaring it does not compile there.
2. **The `shared-fixture-undeclared` lint rule** — absent on v1.26.x, and
   absent silently: its findings are simply never reported, so do not
   rely on the linter for fixture-window mistakes there.
3. **`gotest spec --static`** — renders the specification from source
   without running anything, so you can read what a package promises
   before (or instead of) executing it. It reports on stderr any method
   whose behaviors it could not enumerate — a `When`/`It` inside a
   condition or a loop, a non-literal description, an `Each` over a
   non-literal table — so treat "incomplete:" lines as a prompt to write
   the behavior literally if you want it visible in tooling.
4. **`spec --input --render-only`** — exits 0 on a failing stream, for
   callers that render results rather than gate on them; without it
   `--input` exits 1 whenever the stream carries a failure.
5. **A duration on every `spec` row** — each row carries the wall clock
   it occupied, never the sum of the rows beneath it. To find what is
   slow, read top-down and stop where the children stop explaining the
   parent; never add sibling durations up, because they overlap whenever
   anything ran in parallel and their total can exceed the clock that
   passed. A row larger than everything under it held that time itself:
   a subprocess started in a `When` body, or a `BeforeAll`. On v1.26.x
   only leaf rows carry a duration at all, so there the expensive test
   can be the one showing nothing.

## v1.28

1. **Go 1.27 support** — on Go 1.27, `gotest lint` below v1.28 cannot
   analyze anything with the x/tools version its release pins ("internal
   error: package … without types", exit 1); generation and runs still
   work. Upgrade before linting on Go 1.27.

## v1.29

Rules and sections tagged **v1.29+** need v1.29.0 or newer. What v1.29 adds:

1. **The spec speaks the `When` vocabulary (rule 8)** — every `When` label
   renders as `when <condition>` on every surface, and a label that opens
   with its own connective (`with`, `given`, `after`, `if`, …) renders as
   written. Below v1.29 a `When` label renders verbatim (on v1.25–v1.26
   with underscores shown as spaces, even in live runs), so a bare
   condition reads as a bare phrase there; still write the condition
   alone — it is what the framework's own suites always did, and the
   connective arrives with the upgrade instead of having to be edited out.
2. **The `behavior-wording` lint rule** — absent below v1.29, and absent
   silently (like `shared-fixture-undeclared` on v1.26.x): a `When("when
   …")` or `It("it …")` is never reported there, so apply rule 8 by hand.
3. **`spec --input` reads source** — a replayed stream renders the
   declared labels and vocabulary when the packages it names are loadable
   from the working directory. Below v1.29 a replay renders from subtest
   names alone (underscores become spaces, no connective), so a replay and
   a live run can spell one behavior two ways there; judge wording from a
   live `gotest spec` on those versions.
4. **Fuzz targets on suites (rule 9)** — `Fuzz*` methods taking
   `*gotest.F`, `gotest fuzz` with `triage`/`promote`, and the six `fuzz-*`
   lint rules; see `reference/fuzzing.md`. Below v1.29 write no fuzz
   targets at all: a stdlib `func FuzzX(*testing.F)` is invisible to gotest
   on every version, and the suite form does not compile there.
5. **Benchmark methods on suites** — `Benchmark*` methods taking
   `*gotest.B`, `gotest bench` with baselines and gates, the action's
   `bench` inputs, and the three `bench-*` lint rules; see
   `reference/cli.md`. On v1.27–v1.28 `*gotest.B` already exists but
   nothing runs `Benchmark*` suite methods: one compiles and silently
   never runs. Below v1.27 it does not compile. Write none below v1.29.

From **v1.29.1**:

6. **The census** — a green `spec`, `summary` or `-json` run exits 2 when
   a declared method produced no verdict (`reference/cli.md`). On v1.29.0
   and below nothing notices a test the harness dropped.

## v1.30

Rules and sections tagged **v1.30+** need v1.30.0 or newer. What v1.30 adds:

1. **Census bookings in the stream** — a declared method with no verdict
   is booked into `-json`, `spec`, `summary` and `watch -- -json` as a
   failed test, its suite and package failing with it; see
   `reference/cli.md`. On v1.29.1 the census speaks only on stderr and
   through exit 2; below v1.29.1 there is none.

2. **A zero duration means the default deadline** — on
   `SuiteConfig.Timeout`/`SetupTimeout` and `FixtureConfig.Timeout`, omitted
   and explicit zeros alike, so a partial literal is no longer a suite
   without deadlines. `gotest.NoDeadline` disables one. A suite that
   relied on `0` for no deadline (v1.26–v1.29) now has its context
   canceled at the default, so code that honors `t.Context()` fails there
   (a defaulted duration is never enforced as a verdict); write
   `gotest.NoDeadline` where no deadline was the intent.

3. **The `config-no-deadline` lint rule** — a literal negative duration on
   those fields; every negative disables the deadline, so the rule reports
   it (expressiveness tier) and `lint -fix` spells it `gotest.NoDeadline`.
   The rewrite keeps the meaning. Below v1.30 it is not reported.

4. **An expired `--timeout` exits 1 on every command and names the hung
   tests**; exit 130 always means Ctrl-C, and an interrupted compile no
   longer looks like a pass.

From **v1.30.2**:

5. **`Same`/`NotSame`** — pointer identity assertions; `assertion-simplify`
   rewrites `True(t, p == q)` to them. Below v1.30.2 they do not exist.
6. **`migrate` exits 1 when a run leaves a `TODO(gotest-migrate)` marker,
   and `--dry-run` previews** — below v1.30.2 it exits 0 with markers left
   and has no `--dry-run`.
7. **`.gotest.yml` rejects unknown keys** — a misspelled key is an error
   instead of being ignored.
8. **Every JSON document opens with a `version` field** — parsers of
   `discover`, `bench --json` and the like can read the producing release.

## v1.32

Rules and sections tagged **v1.32+** need v1.32.0 or newer. What v1.32 changes:

1. **Benchmark and fuzz suites get setup deadlines** — their `BeforeAll`/
   `AfterAll` contexts carry `SetupTimeout` (default 30s), and a declared
   one is enforced, as for any other suite. Below v1.32 those contexts had
   no deadline, so a slow setup there that honors its context (a container
   start) now needs a declared `SetupTimeout`, e.g.
   `IntegrationSuiteConfig()`. A benchmark's `AfterEach` now runs even
   when the benchmark fails or panics.
2. **A suite without `Test*` methods has no test run** — a benchmark-only
   suite's `BeforeAll` and fixtures run only when its benchmarks do, and a
   fuzz-only suite opens once per `Fuzz*` method to replay its seeds.
   Below v1.32 both also got an empty `Test<Suite>` that ran `BeforeAll`
   in every test run.
3. **A suite sets up only its own fixtures, after its guard** — the
   fixtures it binds and their dependencies, after its `SuiteGuard` and
   before its `BeforeAll` (`fixtures.md`). Below v1.32 a suite set up
   every package fixture of its package, unrelated ones included, before
   its `SuiteGuard`: a guard there sees fixture fields already set and
   cannot keep a fixture from starting. (`go tool gotest` runs each suite
   in its own process on every version, so a package fixture never ran
   once for several suites there.)
4. **Teardown runs when a run is stopped** — on Ctrl-C or an expired
   `--timeout`, `AfterAll` and fixture teardown still release what setup
   built.

## v1.33

Rules and sections tagged **v1.33+** need v1.33.0 or newer. What v1.33 changes:

1. **`t-escape` reports more `t.T()` calls** — `Context` and `Deadline`
   (the `*testing.T` context carries no suite `Timeout`; `-fix` writes
   `t.Context()` and `t.Context().Deadline()`), also inside a `*testing.T`
   helper a suite method hands `t.T()` to, plus `Error`, `Fail` and
   `Logf`. Expressiveness tier, so skippable. Below v1.33 none of these is
   reported, so code that linted clean there can report after the upgrade.
2. **`suite-lifecycle` flags `t.T().Run` in any function**, not only suite
   methods — integrity tier, so it cannot be skipped project-wide; turn
   the subtest into `t.It`/`t.When`.
3. **`lint -fix` applies composed and overlapping fixes in one run and
   reports what it could not fix** (exit 3), and `-diff` previews exactly
   that result as a patch; below v1.33 `-fix` stops after one pass and
   exits 0 silently, so re-run it and plain `lint` there, and `-diff`
   previews nothing usable.
4. **`os.Exit(0)` in a test fails the run**, as under `go test`; below
   v1.33 the plain run reported it as passed. A panicking or exiting test
   exits 1 in every mode; below v1.33 the plain run passed the binary's
   own status through (2 for a panic).
5. **Every matched package ends in a verdict**, in text and `-json`
   (`[no test files]`, `[no suites]`, `[no tests to run]`), and
   `spec`/`summary --input` exit 2 on a stream with no events, one cut
   short, or a build failure (unless `--render-only`); below v1.33 the
   first two exited 0 and a replayed build failure 1. A green pre-v1.33
   run over packages without suites wrote an empty stream, so replay
   those with `--render-only`.
6. **`migrate` type-checks its result** — exit 0 means every migrated
   package compiles; every line that does not, and every construct it
   cannot convert, carries a marker (exit 1, on every run until none is
   left); a pattern matching nothing or a package that did not compile
   before exits 2, as does a run whose files cannot all be written (it
   writes all or none). It converts a suite wherever the package declares
   its parts, exports an unexported suite's name, converts the `…f`
   assertion forms, skips generated files and checks only the host OS's
   builds. Below v1.33 hooks declared in another file than the suite
   silently never ran and a clean exit could leave code that does not
   compile.
7. **A shared fixture may omit `AfterAll`**; below v1.33 one without it
   passes generation and then fails to start.
8. **A Timeout or SetupTimeout overrun names the test's file and line**;
   below v1.33 it pointed at `asm_amd64.s`.
9. **`scaffold` on an interface** writes a contract suite whose
   `BeforeEach` picks the constructor per instantiated type (add a
   `case`; an alias without one fails with "no constructor for <type>");
   below v1.33 its `factory` field could not be set through a type alias
   and the suite nil-panicked.
10. **Patterns that match no package fail** — a run (any mode, bench and
    fuzz included) exits 2 and `lint` exits 1 when no package matched; a
    wildcard pattern that matches nothing beside others that match only
    warns (a path that does not exist still fails the run). Below v1.33
    such a run passed green having tested nothing.
11. **Assertion locations name the user's line everywhere** — in generic
    suite code inlined into the harness, on a plain `*testing.T`, in
    benchmarks and fuzz bodies, helpers included, and for `Skipf`;
    `go test -fullpath` is honoured. Below v1.33 these could point into
    gotest, reflect or `gotest_psuite_test.go`.
12. **`-skip` passes through like `-run`**; v1.32 rejected it as an
    unknown flag. An empty pattern (`gotest "$PKG"` with `$PKG` unset) is
    the current directory, as for `go test`; `.go` file arguments exit 2
    (gotest takes packages, not files), and so does a bad test flag value
    or `-run`/`-skip` regexp — below v1.33 those ran and failed as a test.
    `gotest fuzz` refuses `-run`, `-skip` and `-bench`; pick the target
    with `--target`.

## v1.34

Rules and sections tagged **v1.34+** need v1.34.0 or newer, which in
practice means v1.35.0: **v1.34.0 is retracted** (its tag moved after the
module proxy recorded it, so the proxy and GitHub serve different code).
Upgrade a v1.34.0 pin as SKILL.md's version check says. What v1.34 changes:

1. **`gotest skill install` writes this skill** into `.agents/skills`
   (`--dir=.claude/skills` for Claude Code), as shipped with the pinned
   version, replacing an older copy. Below v1.34 there is no `skill`
   command: `gotest skill install` reads both words as package patterns
   and fails the build (`package skill is not in std`, exit 2).
2. **A panicking benchmark always fails** (`--- FAIL`, exit 1) — a panic
   in a benchmark method, its `BeforeEach`/`AfterEach`, or the suite's
   `BeforeAll`/`AfterAll` is recovered, printed with its stack, and fails
   that benchmark; the remaining benchmarks, `AfterAll` and the fixture
   teardown still run. Below v1.34 the panic went to Go's testing package,
   which ends the run (exit 2) but now and then loses the panic and
   reports `PASS` with exit 0 (a Go race, about 1 run in 200 under load):
   on an older pin, never take one green benchmark run as proof that the
   code under it does not panic.
3. **`NotContains` fails on a needle of another type** — `NotContains(t,
   []int64{1}, 3)` (an untyped `3` is an `int`) fails, naming the type to
   convert it to; below v1.34 it passed without comparing anything. Write
   `int64(3)`. The same holds for a map key, and for a string: a rune,
   byte, `[]byte` or nil needle fails, and `NotContains(t, s, 'x')` asks
   for `string('x')`. `Contains` with such a needle never matched before
   either. A number gets the hint only when it converts without loss:
   `3.7` for an `[]int` fails with none.
4. **Snapshot sections keep testing's `#` suffixes** — `t.Run("issue #42")`
   is keyed `issue_#42`, an unnamed `Each` row `#0`, a second same-named
   subtest `x#01`; below v1.34 the trailing `#<digits>` was stripped, so
   twins and unnamed rows shared one section. A baseline under the old key
   is still compared: under `--ci`/`GOTEST_CI` read-only, otherwise renamed
   to the new key once it matches. A section another test's exact key
   already holds is not reused, so the second twin (`x#01`) has no baseline
   until one run outside CI records it. Benchmark and fuzz snapshots, which
   below v1.34 all went to `unknown.snap` (`unknown_ext.snap`) as `_`, are
   not migrated: run once with `--update-snapshots` and delete the
   `unknown*.snap` files.
5. **`GOTEST_CI` and `GOTEST_UPDATE_SNAPSHOTS` read like `strconv.ParseBool`**
   — off when unset or `0`, `f`, `F`, `false`, `FALSE`, `False`; any other
   value is on. Below v1.34 only `0` and `false` were off, so
   `GOTEST_UPDATE_SNAPSHOTS=FALSE` rewrote baselines.
6. **`-skip` takes a suite out of shared-fixture planning** when go test
   would enter none of its functions: its `Test` function, if it has test
   methods, and every `Fuzz` wrapper; in `gotest bench`, its `Benchmark`
   wrapper
   ([selection](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-selection-follows-go-tests-matching)):
   a shared fixture no remaining suite binds never starts. As in go test,
   the first alternative matching a function decides, so
   `-skip 'TestA/One|TestA'` still enters `TestA`, and a `-skip` naming
   only a suite's `Test` function still replays its fuzz seeds
   ([skip](https://github.com/mvrahden/go-test/blob/main/specs/fuzz/spec.md#requirement-skipping-a-suites-functions)).
   Below v1.34 `-skip` played no part in planning, so the fixture started
   anyway.
7. **`-run`, `-skip` and `-bench` read as the testing package reads them** —
   a pattern is refused with exit 2 when one of its `|` alternatives or `/`
   levels does not compile on its own (`-skip '[]|x]'`), a repeated flag
   (`-run`, `-skip`, `-bench`, `-count`, `-parallel`, `-coverprofile`, `-p`)
   counts by its last value, and a `-run` alternative's suite is found
   behind an earlier alternative with a `/` (`-run 'TestA/x|TestB'`). Below
   v1.34 such a `-skip` ran nothing and passed, the first of a repeated flag
   counted, and `TestB` was dropped. A suite with only `Fuzz` methods has
   no `Test` function: `-run TestSuite` no longer replays its seeds.
8. **`gotest.Go` in `BeforeAll` is waited for after `AfterAll`**, on the
   hook's `t` and on any `T` derived from it (`When`, `It`, `Each`,
   `NewTWithDeadline`; `gotest.NewT(t)` in a hook taking `*testing.T`),
   every such goroutine even when one fails, held to a declared
   `SetupTimeout`
   ([goroutines](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-goroutines-beforeall-starts)).
   Below v1.34 the wait on any of them ran before `AfterAll`, so
   `gotest.Go(t, func() { <-s.stop })` in `BeforeAll`, stopped in
   `AfterAll`, deadlocked even on the hook's own `t`, and
   `NewTWithDeadline` took only a `*testing.T`.
9. **A fatal assertion on a goroutine started by `gotest.Go` fails the
   method at the wait**, a skip there skips it, and a `runtime.Goexit`
   with neither fails it, saying so
   ([goroutines](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-goroutines-started-by-gotestgo)).
   Below v1.34 the method went on after such a wait as if the goroutine
   had finished.
10. **A method's `Timeout` covers its hooks**: a `BeforeEach` or
    `AfterEach`, the suite's or a fixture's, that overruns it fails the
    method, located at the hook and naming it, and nothing after that
    hook starts but the `AfterEach` hooks; a fixture's `BeforeEach` gets
    the method's context, which ends at the `Timeout`
    ([hooks](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-a-hook-or-body-going-wrong)).
    **`FailFast` reports what it skipped**: each method after the first
    failed one is skipped with the reason `FailFast: <method>`, and a
    failure `BeforeAll` records without stopping no longer trips it
    ([FailFast](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-failfast)).
    Below v1.34 only the body was held to the `Timeout`, the methods
    `FailFast` left out of a sequential suite had no verdict, and a soft
    `BeforeAll` failure stopped every method after the first, in
    sequential suites.
11. **A fixture's `AfterEach` pairs with its `BeforeEach`**: it runs only
    when every fixture `BeforeEach` up to its own in dependency order
    returned without an error, and an error either hook returns is
    reported at the hook's declaration
    ([order](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-fixture-per-method-hooks-in-dependency-order),
    [where reported](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-where-a-fixture-hook-failure-is-reported)).
    Below v1.34 the `AfterEach` ran after a `BeforeEach` that failed or
    panicked too, so it had to tolerate what was never set up, and the
    error was located inside gotest's runtime. To migrate, make a
    `BeforeEach` that can fail midway release what it acquired before it
    returns the error: its `AfterEach` no longer runs for it.
12. **A shared fixture with `BeforeEach` or `AfterEach` is refused**:
    generation fails at the hook
    ([refusal](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-a-shared-fixture-with-per-test-hooks)).
    Below v1.34 one from another package passed generation and the hooks
    never ran. To migrate, move the per-test work into a package fixture
    that binds the shared one, or into the suite's hooks.
13. **A fixture whose `BeforeAll` ran is released however it came out**
    ([package](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-a-package-fixtures-beforeall-or-afterall-going-wrong),
    [shared](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-a-failed-shared-setup-is-released)):
    its `AfterAll` runs after a `BeforeAll` that failed, panicked or was
    cancelled, and before each retry, not after a setup that ended before
    `BeforeAll` ran. Below v1.34 a failed setup was never released and a
    retry built on top of the failed attempt. To migrate, write `AfterAll`
    to release whatever `BeforeAll` reached, not to assume it finished.
14. **A failed release between setup attempts fails the run**
    ([release](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-a-failed-release-between-attempts)).
15. **A suite binding a shared fixture fails under plain `go test`**,
    naming the fixture and `go tool gotest`, before any method runs
    ([runner](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-shared-fixtures-need-the-gotest-runner)).
    Below v1.34 it ran with the fixture's fields empty. `gotest fuzz` and
    `gotest fuzz triage` start the suite's shared fixtures and every fuzz
    worker hydrates them
    ([fuzz](https://github.com/mvrahden/go-test/blob/main/specs/fuzz/spec.md#requirement-fuzzing-with-shared-fixtures)).
16. **A failed `Hydrate` is dehydrated**
    ([hydrate](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-a-failed-hydrate-is-dehydrated)):
    `Dehydrate` runs after a `Hydrate` that failed or panicked. To migrate,
    guard in `Dehydrate` what `Hydrate` may not have set.
17. **A stop lets the suite finish**
    ([stop](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-stopping-a-run)):
    on Ctrl-C or `--timeout` the methods not yet started are skipped with
    the reason `run stopping`, `AfterAll` runs, then the fixtures are
    released. A method body or `BeforeAll` that ignores its context is cut
    short after 5s, without `AfterAll`; the 5s bound only those, so a slow
    `AfterEach` runs to its end
    ([grace](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-the-grace-a-stopped-method-gets)).
    `AfterEach`'s context does not end at the stop; benchmarks and fuzz
    seeds not started are skipped too; a second stop signal releases the
    fixtures at once, and under gotest a second Ctrl-C sends the suites
    that signal, asks the shared fixtures to tear down and kills what
    still runs 2s later, or at a third Ctrl-C; on Windows it kills the
    suites at once
    ([second Ctrl-C](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-a-second-ctrl-c-to-gotest)).
    Under `-json` the stream carries every verdict of the stopped run, on
    Windows too, and ends with a failed run naming the suites the stop cut
    short
    ([stream](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-stopping-a-run)).
    Below v1.34 a stop released the fixtures and ended
    the process at once, without `AfterAll`, and only while fixtures were
    held. To migrate a `goleak.VerifyNone` inside a suite method, which now
    sees the stop watcher, pass it
    `goleak.IgnoreAnyFunction("github.com/mvrahden/go-test/pkg/gotestruntime.(*watcher).loop")`.
18. **Shared fixture setup waits for the declared budget** — without
    `--setup-timeout`, the runner waits as long as the fixtures'
    `SharedFixtureConfig()` declares, every attempt and every release
    between them counted, and 30s until the first reports
    ([the setup-budget requirement](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-a-shared-fixtures-declared-setup-budget)).
    Below v1.34 the wait is a flat 2m whatever the marker says, so a
    slower fixture needs `--setup-timeout` raised.
19. **Shared fixtures can print freely** — the state travels on a
    descriptor of its own (on Windows, the process's own stdout, taken
    from fixture code before any of it runs), so what a setup prints to stdout, a line
    without a newline or a JSON-shaped log line included, never reaches
    it, and the state has no size limit
    ([state](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-shared-fixture-state-reaches-its-suites));
    on Unix, a process the setup starts gets no part of it and does not hold the
    run open
    ([started processes](https://github.com/mvrahden/go-test/blob/main/specs/fixtures/spec.md#requirement-a-process-a-shared-fixtures-setup-starts)).
    Below v1.34 the state shared the fixture process's stdout, so such
    output could break it, and a state line past 1 MiB failed the setup.
20. **`Eventually` and `Consistently` poll on a goroutine of their own** —
    a poll that started before `waitFor` is judged by its result, one
    still running `waitFor` past the deadline fails as still running
    ([polls](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-polls-and-their-deadline)),
    and a `waitFor` or `tick` that is not positive fails before the first
    poll
    ([arguments](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-polling-arguments)).
    Below v1.34 a poll that never returned hung the test, and a `tick`
    that is not positive panicked.
21. **Numbers compare by value** — `InDelta` fails on a NaN delta, holds
    equal infinities within any delta and measures integers exactly
    ([edges](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-indelta-at-the-edges-of-float64),
    [integers](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-indelta-on-integers)),
    and `JSONEq` keeps integers past float64's exact range apart
    ([JSON numbers](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-json-numbers)).
    Below v1.34 both went through float64: a NaN delta passed, equal
    infinities failed and `9007199254740993` equalled `9007199254740992`.
    `Contains` now finds a nil key in a map keyed by an interface or
    pointer type
    ([nil needle](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-a-nil-needle));
    below v1.34 a nil key was never found.
22. **A hook that calls `t.T()` where it is nil is refused** — every hook
    of a suite with a benchmark method, `BeforeAll` and `AfterAll` of one
    with a fuzz method; one error names every such hook in source order
    ([refusal](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-hooks-that-call-tt-where-it-is-nil)).
    Below v1.34 it passed generation and nil-panicked at run time; a call
    whose result is checked for nil is still accepted.
23. **Flags read one way everywhere** — a boolean takes `--x`, `--x=true` or
    `--x=false`, the last one wins, and any other value exits 2; a value
    flag with no value, or one another command owns (`clean --debug`),
    exits 2. Below v1.34 `--ci=true` was silently ignored.
24. **go test flags keep go test's meaning** — `-p P` caps the suite
    processes and compiles, `-exec` wraps every suite binary, `-o` exits 2,
    `-run` takes a `Fuzz<Suite>_<Method>` name, `-parallel M` divides the
    budget instead of multiplying it (below v1.34: 2×GOMAXPROCS processes
    of M each), words after `-args` reach the binary, and `--min` and
    `summary` find `-coverprofile <file>` given as two words.
25. **A bench gate needs `-count=4`** (exit 2 below it) and fails when the
    baseline and the run share no benchmark; `--save` naming the
    `--against` file exits 2. Below v1.34 a gate judged any count and
    could compare a run against itself. Sub-benchmarks are keyed by path.
26. **`Equal` diffs field by field** — under `diff (-expected +actual):`,
    each hunk led by the path of its first change, with no addresses.
    `Regexp` and `Contains` take named string types (below v1.34 `Regexp`
    nil-panicked on one); a first message argument that is not a string
    keeps every argument in the message; helper lines are named under
    `-trimpath` in a module whose path has no dot.
27. **Snapshot names that span lines or spell a section header are
    refused**; a value with a trailing `\r\n` matches its baseline again;
    a panic in an abandoned poll goes to stderr.
28. **An `Each` row that skips ends the method as skipped** — below v1.34
    it failed it; a loop that breaks leaves the method running. A fuzz
    `BeforeEach` that fails or panics gets its `AfterEach`, and a panic is
    reported even when `AfterEach` then fails.
29. **A context the default deadline ended is named** — one stderr line
    (with its test under `-json`) when the 30s default ends a method's,
    `BeforeAll`'s or `AfterAll`'s context in a suite that declares no
    `Timeout` or `SetupTimeout`
    ([default deadline](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-a-context-the-default-deadline-ended));
    it fails nothing.

## v1.35

Rules and sections tagged **v1.35+** need v1.35.0 or newer. What v1.35 changes:

1. **Test methods taking `done func()` are gone** — the generator refuses
   a `Test*` method whose last parameter is `done func()`, naming it; a
   method merely named `…Async` is an ordinary test. Rewrite one: close a
   channel from the callback, then wait for it in the method, asserting on
   the test goroutine:

   ```go
   done := make(chan struct{})
   go func() { defer close(done); /* the work that called done() */ }()
   select {
   case <-done:
   case <-t.Context().Done():
       gotest.Fail(t, "never finished")
   }
   ```

   A harness an older gotest wrote to disk still compiles; its first such
   method panics with the fix, which ends the suite's run, until
   `gotest generate` runs again.

## v1.36

Rules and sections tagged **v1.36+** need v1.36.0 or newer. What v1.36 changes:

1. **`SuiteConfig.ExclusiveGroup`** — a named group of suites run apart
   from every other suite and in parallel among themselves, the default
   group first, then each group by name; `--group` and `--skip-group`
   select groups (`config.md`). An unknown field before v1.36, so a suite
   setting it does not compile against an older runtime.

2. **`GOTEST_TIMEOUT_SCALE`** — set to a number above zero, it multiplies
   every suite and fixture budget, declared or default, deadline and verdict
   alike; set it on a CI runner slower than the machine the budgets were
   written on instead of raising them in code. Earlier versions ignore it.

## v1.36.1

Rules and sections tagged **v1.36.1+** need v1.36.1 or newer. What v1.36.1 changes:

1. **`fuzz promote` takes only the latest session's crashers** — the ones
   the latest `gotest fuzz` session of their target recorded, written with
   their exact values (a `-0` or a NaN payload included); a crasher that
   cannot be written exactly is refused and kept. Before v1.36.1 promote took
   every file in the corpus folder and deleted it, committed seeds included.

2. **`--ci` refuses focused benchmark and fuzz methods** — before v1.36.1 only
   a focused test method or suite failed the focus guard.

3. **`lint -fix` never flips a verdict** — `Nil`/`NotNil`/`Empty`/`NotEmpty`
   on an interface, float orderings and `True(errors.Is(err, target))` are
   reported without a fix, and a concrete error pointer becomes `Zero`/
   `NotZero`, not `NoError`/`Error`.

## v1.37

Rules and sections tagged **v1.37+** need v1.37.0 or newer. What v1.37 changes:

1. **Suites and fixtures are read from their own declarations** — a suite or
   fixture inside a grouped `type ( … )` block, an embedded suite or
   fixture, an embedded type with a method gotest reads, a field of suite
   type, a fixture field by value and two fields of one fixture type are
   each refused where they are written, naming the alternative
   ([declarations](https://github.com/mvrahden/go-test/blob/main/specs/discovery/spec.md#requirement-suite-and-fixture-declarations),
   [fields](https://github.com/mvrahden/go-test/blob/main/specs/discovery/spec.md#requirement-fixture-fields-and-case-names)).
   Before v1.37 an embedded fixture was bound and an embedded type's
   hooks were promoted; give each fixture a named pointer field and
   share tests through a generic contract suite.

2. **Focus is run-wide** — one `F_` suite or method of any kind, in any
   package or test package variant, skips every unfocused suite of the
   run, which then starts no fixture
   ([focus](https://github.com/mvrahden/go-test/blob/main/specs/discovery/spec.md#requirement-focus-across-a-run)).
   Before v1.37 focus held per package and test package variant.

3. **Aliases and generics work everywhere** — an alias of an alias, a
   method on a pointer to an alias, and an alias of a generic suite from
   another package or declared in the external test package all run
   ([other packages](https://github.com/mvrahden/go-test/blob/main/specs/discovery/spec.md#requirement-declarations-from-other-packages)).

4. **A suite declares a case** — a `*TestSuite` type declaring no
   `Test*`, `Benchmark*` or `Fuzz*` method, an excluded `X_` one counting,
   is refused at its declaration with exit 2, and `discover` reports its
   package broken; a testify suite is left to `go test`
   ([suites without a case](https://github.com/mvrahden/go-test/blob/main/specs/discovery/spec.md#requirement-suites-without-a-case)).
   `scaffold` refuses a type without an exported method or a file without
   an exported function, and `migrate` marks a testify suite without a test.
   Before v1.37 such a type was generated without a `Test` function, so it
   and its hooks never ran, and `discover` listed it as a suite without
   methods; name a helper type so it does not end in `TestSuite`.

5. **`migrate` converts base suites** — a testify suite embedding a base
   suite of the same test files migrates with it: the base becomes a helper
   held in a named field, `BaseTestSuite` renamed `BaseSuiteHelper`, and the
   child declares the hooks and tests it had through the base
   ([base suites](https://github.com/mvrahden/go-test/blob/main/specs/migrate/spec.md#requirement-base-suites)).
   Before v1.37 the files declaring both were left under a marker.

6. **`migrate` keeps testify's verdicts or marks why not** — a translation
   that would pass or fail where testify did not, or change what runs when,
   is left under a marker naming the reason and the gotest way
   ([kept verdicts](https://github.com/mvrahden/go-test/blob/main/specs/migrate/spec.md#requirement-kept-verdicts)),
   and the load never writes `go.mod` or `go.sum`, a vendored workspace
   included
   ([module files](https://github.com/mvrahden/go-test/blob/main/specs/migrate/spec.md#requirement-module-files)).
   Before v1.37 such a translation could turn a passing testify suite red,
   or a failing one green, with exit 0.

7. **`b.B()` and `f.F()` escapes are linted** — `t-escape` reports them
   like `t.T()` ones, `suite-lifecycle` reports `Cleanup` through them, and
   the bench and fuzz rules read `for b.B().Loop()` and `f.F().Add` as the
   loop and seed they are. Below v1.37 `t-escape`/`suite-lifecycle` saw
   only `t.T()`; `bench-loop` wrongly reported a `for b.B().Loop()`
   benchmark and `bench-wait`/`fuzz-seed` did not see through the escape.
   `gotest.B` and `gotest.F` gain `Setenv` and `TempDir`, and `gotest.T`
   gains `Name`, so `t-escape` fixes those through every escape too.

## v1.38

Rules and sections tagged **v1.38+** need v1.38.0 or newer. What v1.38 changes:

1. **A signal from outside the runner stops the suite and fails its
   package** — under gotest a SIGINT or SIGTERM that reaches a suite
   process from anyone but the runner, its own tests included, is a first
   stop: the methods not yet started are skipped with the reason
   `run stopping`, `AfterAll` runs and the fixtures are released
   ([stop](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-stopping-a-run)),
   and the package fails, naming the signal:
   `suite stopped by SIGTERM from outside the runner`. It never forces,
   and a signal during a stop changes nothing
   ([signal](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-a-signal-from-outside-the-runner)).
   Before v1.38 gotest left such a signal to the code under test. A test
   that signals its own process must use another signal or a child
   process. Plain `go test` is unchanged.

2. **`goleak` ignores `(*watcher).read`** — the goroutine that waits for a
   stop while a suite runs is now
   `github.com/mvrahden/go-test/pkg/gotestruntime.(*watcher).read`, so a
   `goleak.VerifyNone` inside a suite method passes it
   `goleak.IgnoreAnyFunction("github.com/mvrahden/go-test/pkg/gotestruntime.(*watcher).read")`;
   `goleak.VerifyTestMain` still sees nothing. Before v1.38 it was
   `(*watcher).loop`, and an ignore line naming that now matches nothing.

3. **Shapes that never ran are refused** — the run fails with exit 2 on a
   test-file type that is no suite but carries case methods taking
   `*gotest.T`/`B`/`F` nothing calls, a generic suite in a test file no
   alias instantiates, a method named just `Test`, `Benchmark` or `Fuzz`,
   `Setenv` in a parallel suite's method or per-method hook, a fixture
   `BeforeEach`/`AfterEach` that uses the fixture under a parallel suite
   with two or more methods, and a shared fixture field the state cannot
   carry ([cases no run reaches](https://github.com/mvrahden/go-test/blob/main/specs/discovery/spec.md#requirement-cases-no-run-reaches)).
   Before v1.38 most of these ran nothing in silence, and `Setenv`
   panicked the suite process.

4. **Assertions read their operands strictly** — an ordering assertion on
   a NaN fails, `Empty`/`NotEmpty` on a pointer to a struct or a number
   fail the type guard (it was a nil check), and `JSONEq` reads a named
   string type as JSON text. A check that passed before on these shapes
   may fail now.

5. **What `BeforeAll` takes lasts the suite** — a `TempDir`, a `Setenv`
   and a `t.T().Cleanup` registered in `BeforeAll` last until `AfterAll`
   has returned, and `BeforeAll`'s context loses the `SetupTimeout`
   deadline once it returned. Before v1.38 they ended before `AfterAll`.

6. **`-run '^Test<Suite>$'` replays no fuzz seeds** — each suite process
   gets the pattern narrowed to its own functions; name the
   `Fuzz<Suite>_<Method>` wrapper to replay them. `-c`, `-n`,
   `-overlay`, `-fuzz` and a profile flag over several suite processes
   are refused with exit 2.

## v1.39

What v1.39 changes:

1. **Generated code needs the v1.39 runtime** — the harness calls
   `gotestruntime.EachT`, `BenchB`, `FuzzF`, `FuzzTarget`, `SeedArity` and
   `SeedArg`, and the shared fixture setup program is one call of
   `gotestruntime.RunSharedFixtures`; none of them exists before v1.39, so
   the module must resolve gotest v1.39.0 or newer. A `go get -tool` pin
   resolves both from one version.

2. **What only generated code used is gone from the user API** —
   `pkg/gotest` drops `NewTFromTB`, `NewB`, `SeedArg`, `SeedArity`,
   `FuzzTarget` and `FuzzEach`, and the package `pkg/gotestfuzz` is gone;
   generated code calls the runtime's names instead. A
   harness an older gotest left on disk no longer compiles: remove it with
   `gotest clean ./...`, and run gotest as `go tool gotest`, so the CLI and
   the runtime come from one version. A stdlib `FuzzXxx` wraps its
   `*testing.F` with `gotest.NewF(f)`, without the three `nil`s; a benchmark
   of your own hands its `*testing.B` to assertions as it is.

3. **A vendored module imports nothing extra** — with the CLI declared by
   `go get -tool`, `go mod vendor` copies `pkg/gotestruntime` itself:
   delete the blank imports of `pkg/gotestruntime` and `pkg/gotestfuzz`
   and vendor again. Without the tool directive the build failure of each
   suite package names the `go get -tool` command, and `-mod=mod`.

## v1.40

What v1.40 changes:

1. **A filtered run builds only what it runs** — a package none of whose
   suites the run selects (by `-run`, `-skip`, a group flag or focus) is
   not built and shows as having no tests to run, so a build or vet
   failure there goes unreported. Below v1.40 every suite package was built.
   Run the whole tree before trusting a narrowed green.

2. **`-p N` means N suite processes** — exactly that many run at once,
   above `GOMAXPROCS` too and without the halving under `-race`, and the
   default `--parallel` budget becomes `2 × N`. Below v1.40 `-p` only
   lowered the count, so suites that wait for each other could not all run
   on a small machine.

3. **Stripped binaries** — test binaries lose their symbols and debug
   information, as under `go test`; `-ldflags`, a profile flag or
   `--debug` keeps both. Below v1.40 they kept them.

4. **The `--debug` phases line** — a `--debug` test run ends with
   `DEBUG: phases: discover=… generate=… compile=… run=… report=… total=…`
   on stderr; compile overlaps run and is counted inside it.

5. **No result cache, now stated** — every run executes every suite it
   selects and never prints `(cached)`, as before; to rerun only what a
   change touches, use `gotest watch`.

## v1.41

What v1.41 changes:

1. **A `.gotest.yml` type error reads differently** — a value of the wrong
   type is reported on one line that holds `cannot construct`; below v1.41
   the text was `unmarshal errors:` with an indented `cannot unmarshal`
   line under it. The exit code is the same; only a script that matches
   the text sees it.

## v1.42

**A v1.42 CLI needs gotest v1.42.0 or newer in `go.mod`.** It refuses,
before any test runs and with exit 2, a module that resolves gotest below
v1.42.0, and names the `go get -tool` command that moves the pin; the
VS Code extension refuses a CLI below v1.42.0 with the same command. A
`go get -tool` pin moves the CLI and the runtime together, so only a CLI
from elsewhere meets it: a binary on `PATH`, the Action's `version` input,
the editor. A replaced module is not checked; where its runtime is older,
the run says so in one note and judges it without the census and the
assertion count
([older runtime](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-a-runtime-that-reports-nothing)).

What v1.42 changes. Items 1 to 9 can turn a green suite red on upgrade;
read them first.

1. **CI mode fails a pass without an assertion, and `CI` in the
   environment turns CI mode on** — CI mode is on under `--ci`, under
   `GOTEST_CI` set to a true value and, with `GOTEST_CI` unset, wherever
   the standard `CI` variable is set to anything but a false value. Most
   CI systems set it; `GITHUB_ACTIONS` alone does not count
   ([what turns it on](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-what-turns-ci-mode-on)).
   The arming is as old as CI mode. New is its second gate, item 2: a
   suite that was green in CI below v1.42 fails there with exit 1 when one
   of its tests passes having made no gotest assertion, without `--ci` on
   the command line. `GOTEST_CI=0` turns CI mode off, the focus guard and
   read-only snapshots with it, and loses to an explicit `--ci`.

2. **A pass that asserted nothing is vacuous** — each leaf reports how
   many gotest assertions it made; the spec marks one that passed with
   none, every run names it, and CI mode fails the run on it with exit 1
   ([gate](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-passes-without-an-assertion-under-ci-mode),
   [count](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-counting-assertions)).
   The count sees gotest's own assertions, `MatchSnapshot` and polls, in
   the test, its hooks, its helpers and a `gotest.Go` goroutine. It does
   not see a check made by other code: `t.T().Errorf` or `Fatalf`, a
   `testing.TB` helper or another assertion library given `t.T()`, a
   mock's expectations verified at the end. Such a test declares its means
   with `t.AssertsBy(reason)` (`api.md`, A test asserts, or says how it
   checks). No tool writes the declarations: run `go tool gotest ./...`
   once outside CI mode, whose note names every such test, before CI
   does. Below v1.42 such a pass is green everywhere.

3. **A `nolint` comment needs a reason** — one that can reach a gotest
   rule is written `//nolint:<rule> // <reason>`; without the reason the
   `nolint-reason` rule reports the comment and `gotest lint` exits 3
   ([rule](https://github.com/mvrahden/go-test/blob/main/specs/lint/spec.md#requirement-a-nolint-comment-gives-its-reason)).
   It reports a bare `//nolint` in a file that is no test too, the comment
   cannot silence its own report, and no `lint.skip` or `-skip-` setting
   turns the rule off. Under golangci-lint a bare `//nolint`,
   `//nolint:all` and `//nolint:gotestlint` drop the report with the rest.
   `go tool gotest lint -suppressions` lists every such comment with its
   reason. Below v1.42 the reason was optional.

4. **An `Each` row's failure lets the rows after it run** — a failing
   assertion on a row's `t` fails the row and the method, and the row and
   the rows after it go on
   ([rows](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-each-rows)). Below v1.42
   the first failing assertion in a row ended the method there. A row that
   relied on that to stop before it used a value it had just found missing
   now goes on and panics: the panic is reported as that row's failure,
   its method ends there with a line that says how many rows did not run,
   and the suite's later methods run
   ([panic](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-a-row-that-panics)).
   Guard the lines after with `if t.T().Failed() { continue }` or move
   them into a `t.It`. A row that panics without having failed ends the
   suite, as a panic in any method does.

5. **The text run takes the census** — a suite binary that ran none of
   its tests (a `TestMain` that never calls `m.Run`, an `-exec` that never
   starts it) fails `go tool gotest ./...` with exit 2
   ([census](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-census-in-a-text-run)).
   It counts a suite by what its process reported to the runner, else by
   its result line, so nothing a test prints fails a passing suite
   ([report](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-what-a-suite-process-reports)).
   Below v1.42 the text run exited 0 there; gate on `-json`, `spec` or
   `summary` instead. `-count=0` and `-h` after `-args` no longer fail a
   `-json` run's census.

6. **A `TestMain` that exits 0 over a failed test fails the run** — with
   exit 1, and the run names the suite
   ([exit 0](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-a-failure-a-binary-exits-0-over)).
   Below v1.42, as under `go test`, `m.Run(); os.Exit(0)` was green.
   Exit with `m.Run`'s result.

7. **`GOTEST_CI` and `GOTEST_UPDATE_SNAPSHOTS` take a boolean or nothing**
   — a value that is neither a true nor a false spelling of
   `strconv.ParseBool` ends the run with exit 2, naming the variable and
   the value; without the CLI, `MatchSnapshot` fails with the same message
   ([values](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-switch-values-that-are-no-boolean)).
   Below v1.42 any other value, `off` and `no` included, counted as on.
   The standard `CI` variable keeps its rule: anything but a false
   spelling is on.

8. **`GOFLAGS=-n` and a platform the host cannot run** — `-n` from
   `GOFLAGS` or go's env file is refused with exit 2, as the `-n` argument
   is; use `--debug` to keep a real run's work directory. A run built for
   a platform the host cannot execute exits 2 and names both platforms
   ([flags](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-go-test-flags-gotest-implements)).
   Below v1.42 both could print `ok` from a binary of an earlier run.

9. **`ElementsMatch` and NaN** — a list holding an element that is not
   equal to itself fails the assertion
   ([NaN](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-a-nan-among-list-elements)).
   Below v1.42 two NaNs matched any two values.

10. **Every text run ends on one closing line** — `gotest: PASS`, `FAIL`
    or `EMPTY`, `exit N` and the counts, last on stderr
    ([line](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-closing-line)); a package
    without test files counts as skipped on it. Under an agent (`AI_AGENT`
    set, or `CLAUDECODE=1`) the run prints only what failed and the line
    is last on stdout
    ([agent output](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-agent-output));
    `--agent=false` or `GOTEST_AGENT=0` turns that off. Below v1.42 a text
    run ended on go test's text.

11. **Runs leave records** — each run writes what it ran and how each
    package ended into the gotest cache
    ([kept](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-run-records-kept));
    `go tool gotest clean --cache` removes them. `--failed` reruns only
    what the last run in the directory failed, and exits 1 when a recorded
    failure names a test that is gone
    ([rerun](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-rerunning-what-failed)).
    `--changed` runs only the packages whose inputs changed since a
    recorded pass, and trusts that pass only when the package's tests all
    ran and passed under the same `-short` and a CI mode that covers the
    run's
    ([changed](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-running-what-changed),
    [mode](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-mode-a-verdict-was-taken-under));
    a run narrowed by `-run`, `-skip`, a focus or `--failed` refreshes no
    pass. `gotest runs` lists them. Below v1.42 rerun by `-run` with the
    names the run printed.

12. **The `-json` stream holds events of gotest's own** — it opens and
    closes with events of a package named `gotest run`, marked
    `RunLevel`, that carry the run's manifest and its result, and each
    leaf adds an `attr` event with its assertion count
    ([stream](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-go-test--json-stream)).
    A converter that counts packages, such as gotestsum, sees one package
    more: drop it with `jq -c 'select(.Package != "gotest run")'`. Do not
    filter on `RunLevel`: a failed shared fixture and a failed build are
    marked so too. A package verdict an interrupt cut off carries
    `Interrupted`
    ([mark](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-a-package-an-interrupt-cut-off)).
    `gotest version --json` names the subcommands and the schema of each
    document
    ([schemas](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-every-schema-in-the-version)).
    Below v1.42 the stream held go test's events and the stamped subtest
    names only.

13. **`summary --input` and `spec --input` exit as the run ended** — with
    the code the stream's closing result records, 1, 2 or 130 included,
    and a run that failed with no failed test is headed as failed
    ([replay](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-a-replayed-streams-exit-code)).
    Feed them the stream as gotest wrote it: one with the `gotest run`
    events filtered out has no result and is judged by its verdicts, as
    below v1.42. `--render-only` still exits 0.

14. **Two runs of one module take turns at `Exclusive` suites** — a
    second run waits, and says that it waits
    ([across runs](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-exclusive-across-runs));
    `GOTEST_EXCLUSIVE_LOCK=0` lets a run go on regardless. Below v1.42
    they overlapped.

15. **A failed test writes no snapshot** — `MatchSnapshot` creates no
    baseline and replaces none for a test that has already failed, under
    `--update-snapshots` too
    ([snapshots](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-snapshots-of-a-failed-test)).
    Fix the failure, then update. Below v1.42 a failed test could rewrite
    its baselines.

16. **`gotest lint -fix` leaves three rewrites out** — a `NotNil` before
    `Len`, `NotEmpty` or `Contains` on an interface or type parameter is
    no longer called redundant, `Equal` with an explicit type argument is
    never rewritten, and a `NotEmpty` or `NotNil` before a `Len` of a zero
    written in another base (`0x0`, `00`) is kept. Below v1.42 each fix
    could remove the one assertion that was failing.

17. **`gotest generate` under a focus writes every test** — with an `F_`
    method among the packages it writes each package's harness whole and
    notes that a focus exists
    ([generate](https://github.com/mvrahden/go-test/blob/main/specs/discovery/spec.md#requirement-generating-under-a-focus)).
    Below v1.42 it wrote the focused method alone and removed the other
    harnesses. A gotest run under a focus is unchanged.

18. **`gotest audit` and `gotest scenarios`** are new: the first compares
    a branch's suites with its base and lists what got weaker, a new
    `t.AssertsBy` and a `Skip` call the change adds among it
    ([skip](https://github.com/mvrahden/go-test/blob/main/specs/audit/spec.md#requirement-a-skip-the-head-adds)); the
    second binds a spec's scenarios to `When`/`It` labels (`cli.md`). Both
    fail under their policy when a run they made themselves failed
    ([audit](https://github.com/mvrahden/go-test/blob/main/specs/audit/spec.md#requirement-a-run-of-the-audit-that-fails),
    [scenarios](https://github.com/mvrahden/go-test/blob/main/specs/scenarios/spec.md#requirement-a-run-of-its-own-that-fails)).

19. **Experimental: `audit --mutate` and the in-toto predicate** — a later
    release may change or remove `gotest audit --mutate`,
    `summary --format=intoto-test-result` and the Action's `audit-mutate`
    and `attest` inputs without the notice a breaking change gets. Build
    no gate on them yet.

20. **The Action's audit is off unless asked for** — `audit: auto` audits
    pull requests against their base, `audit: true` other events too; the
    default is `false` (`ci.md`).

21. **The plugin installs hooks** — the Claude Code plugin's hooks run on
    file edits, shell commands and the end of a turn; in a module that
    declares the tool they run that module's own `go tool gotest`, else a
    `gotest` on `PATH`.

22. **The VS Code extension** — the setting `gotest.specView.autoRefresh`
    is `gotest.panel.autoRefresh`, and the "gotest Sessions" view is gone:
    running work shows in the panel's Runs tab.

23. **Fake time: `gotest.Bubble` and `gotest.Settle`** — `gotest.Bubble(t,
    fn)` runs `fn` on `testing/synctest`'s fake clock, on a T of the test,
    and `gotest.Settle(bt)` waits until the bubble's other goroutines are
    durably blocked
    ([bubbles](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-bubbles)).
    `It`, `When`, `Each` and a nested `Bubble` are refused on the bubble's T
    ([refused](https://github.com/mvrahden/go-test/blob/main/specs/assertions/spec.md#requirement-what-a-bubble-refuses));
    see `api.md`, Fake time. Below v1.42 there is neither.

## v1.42.1

What v1.42.1 changes:

1. **Codex is a detected agent** — Codex gives each command it runs
   `CODEX_THREAD_ID` (and `CODEX_CI=1`). From v1.42.1 a run there records
   the agent `codex` and a text run prints agent output, as under Claude
   Code
   ([the agent](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-agent-a-run-is-made-under)).
   On v1.42.0 a Codex run records no agent and no test counts and prints
   go test's text, unless `AI_AGENT` is set. `GOTEST_AGENT=0` keeps go
   test's text.
2. **An older CLI fails every suite** — a v1.42.1 runtime refuses a CLI
   from v1.18 to v1.31 as v1.38 began refusing one from v1.32 to v1.37:
   each suite's tests fail as they start, naming `go tool gotest` (its
   benchmarks and fuzz targets still run)
   ([older CLI](https://github.com/mvrahden/go-test/blob/main/specs/lifecycle/spec.md#requirement-a-suite-under-a-cli-older-than-its-runtime)).
   On v1.42.0 such a binary on `PATH` runs the suites and keeps no run
   record.
3. **`gotest runs --format=json` names `historyDir`**, the directory of
   the run records
   ([listing](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-listing-the-runs));
   the VS Code extension watches it, so a run made in a terminal or by an
   agent shows in its Runs tab without Refresh.

## v1.43

**A v1.43 CLI needs gotest v1.43.0 or newer in `go.mod`.** It refuses,
before any test runs and with exit 2, a module that resolves gotest below
v1.43.0, and names the `go get -tool` command that moves the pin; the
VS Code extension refuses a CLI below v1.43.0 with the same command. A
`go get -tool` pin moves the CLI and the runtime together, so only a CLI
from elsewhere meets it: a binary on `PATH`, the Action's `version` input,
the editor.

What v1.43 changes:

1. **The counts are behaviors** — the closing line's `tests:`, `gotest
   runs` and the VS Code extension count the tests that had no tests of
   their own, and a test that failed while none of its own did
   ([the behaviors a run counts](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-behaviors-a-run-counts)):
   one failing `It` reads as 1 failed, where v1.42 counted its `When`, its
   method and its suite too. A script that compared the number to a fixed
   value sees a smaller one. The `-json` stream's closing `Result.Tests`
   is unchanged; `Result.Behaviors` is new, and `version --json` names
   events schema 2.
2. **A plain text run counts them too** — it records its behaviors and
   ends with the `tests:` segment where each suite process runs a v1.43
   runtime, and leaves both out beside an older one
   ([the behaviors a text run counts](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-behaviors-a-text-run-counts)).
   A subtest started through `t.T().Run` counts there only when it fails;
   a `-json` run counts each.
3. **A fuzz target is one behavior** — by its own verdict, in a text run,
   a `-json` run and the extension alike, however many seeds and corpus
   files replay under it
   ([the behaviors a run counts](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-behaviors-a-run-counts)).
4. **A scenario can be stale** — `gotest scenarios --input=<file>
   --check-fresh` marks `stale` a bound scenario whose behaviors sit in a
   package changed since the stream's run, and `--fail-on=stale` gates on
   it
   ([evidence older than the tree](https://github.com/mvrahden/go-test/blob/main/specs/scenarios/spec.md#requirement-evidence-older-than-the-tree)).
   The scenarios document is schema 2 (`version --json` names it): a
   reader of schema 1 meets a status it does not know. Below v1.43
   `scenarios` refuses `--check-fresh`.
5. **A run keeps its stream** — a `-json`, agent-output, `spec` or
   `summary` run given no `--events-file` keeps its event stream,
   gzip-compressed, beside its run record, and `gotest runs` names it as
   the run's `eventsFile`; only the newest records keep theirs
   ([the kept stream](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-a-runs-stream-kept-beside-its-record)).
   Every reader of a saved stream (`--input`, `--evidence`, `runs
   --import`) takes the gzipped file as it is
   ([reading it](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-reading-a-kept-stream)).
   Below v1.43 only `--events-file` saves a stream, and a gzipped stream
   is not read.
6. **More agents are detected** — a run reads the agents it knows from
   one table: beside Claude Code and Codex it names Gemini CLI, Copilot
   CLI, the Copilot coding agent, opencode, Cursor and Cline, records
   that agent and prints agent output under it
   ([the agent](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-the-agent-a-run-is-made-under)).
   `AI_AGENT` set to a word that says no (`0`, `false`, `no`, `off`) is
   passed over; below v1.43 it named an agent of that name and turned
   agent output on. `GOTEST_AGENT=0` keeps go test's text.

## v1.44

1. **An unbound scenario names the test this build leaves out** —
   `gotest scenarios` looks for it in files behind a build tag, for another
   platform or for a flag such as `-race`, and prints the file and what
   the build lacks. The scenario stays `unbound`, the document keeps schema
   2 and gains `leftOut` on the scenario and `leftOutUnread`
   ([tests this build leaves out](https://github.com/mvrahden/go-test/blob/main/specs/scenarios/spec.md#requirement-tests-this-build-leaves-out)).
   Below v1.44 it reads like a scenario without a test: look for a
   `//go:build` line before writing one.
2. **`gotest discover` takes `-race`** — it lists the suites a run with
   `-race` holds
   ([build constraints](https://github.com/mvrahden/go-test/blob/main/specs/discovery/spec.md#requirement-stale-generated-files-and-build-constraints)).
   Below v1.44 the flag is passed over.
3. **`--changed` sees what tests read** — a package runs again when an
   environment variable its tests read, or a file they read anywhere in the
   module, differs from its last pass, and always when a test starts a
   program, when it binds a shared fixture or under `-exec`
   ([what a run sees](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-what-a-run-sees-its-tests-read)).
   Below v1.44 such a package is left out although its test may now fail.
4. **`--changed` forgets no pass** — verdicts are kept in the cache by
   package and input hash for every checkout, so a run of one package, a
   `-run` run, an edit undone or a second worktree makes nothing run again
   ([kept verdicts](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-verdicts-kept-by-their-inputs)).
   The first `--changed` after the upgrade runs everything once.
5. **Lint follows helpers across the module** — a suite can now get a
   finding for a call made inside a helper in another package. When
   upgrading, follow the call chain to the shared helper before changing
   each caller ([what a helper does](https://github.com/mvrahden/go-test/blob/main/specs/lint/spec.md#requirement-what-a-helper-does)).
6. **A saved pass shows how much ran** — check [suite scope](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-scope-of-a-suite-result)
   and the [local reuse decision](https://github.com/mvrahden/go-test/blob/main/specs/cli/spec.md#requirement-reusing-a-historical-pass-locally)
   in `gotest runs` or with `--check-fresh` in `spec` and `summary`.
   Older streams can lack scope. A matching source tree alone cannot tell
   you whether the package needs another run.
7. **Audit compares two suite runs** — use the [suite review guide](https://github.com/mvrahden/go-test/blob/main/docs/suite-review.md)
   to compare saved evidence from the base and head. The [review summary](https://github.com/mvrahden/go-test/blob/main/specs/audit/spec.md#requirement-review-summary)
   points to edits in shared helpers, cases that executed fewer assertions
   and changes to the rows that ran. These observations are advisory.
   Below v1.44, `--base-evidence` can supply assertion counts for source
   findings but cannot show these runtime comparisons.

## v1.45

**The v1.45 CLI requires gotest v1.45.0 or newer in `go.mod`.** The
v1.45 VS Code extension requires the same CLI minimum. To upgrade both the
tool and runtime together, run
`go get -tool github.com/mvrahden/go-test/cmd/gotest@v1.45.0`.
After upgrading, collect fresh runs on both revisions with the same tool
and flags. Keep the project's pin when reviewing existing evidence.

1. **Audit looks for a matching base run.** After a plain run, try
   `go tool gotest audit --base=origin/main ./...`. Check the selected
   commit and any evidence limits before drawing conclusions. Use
   `--baseline=off` to skip [automatic selection](https://github.com/mvrahden/go-test/blob/main/specs/audit/spec.md#requirement-automatic-baseline-selection).
   On v1.44, compare the two saved streams described above.
2. **A live summary can [export a compact baseline](https://github.com/mvrahden/go-test/blob/main/specs/audit/spec.md#requirement-retaining-review-baselines).**
   Check for `--save-baseline` in `go tool gotest help summary` and
   `--baseline` in `go tool gotest help audit` if the skill and CLI
   come from different revisions. `go tool gotest version --json`
   reports the file format in `schemas.reviewBaseline`.
3. **The Action and VS Code can select baselines.** For pull requests,
   opt in with [`audit-baseline`](https://github.com/mvrahden/go-test/blob/main/docs/github-action.md#comparing-runs).
   In VS Code, check the base in **Change** or use **Choose base run…**
   to supply a trusted file for that folder.
