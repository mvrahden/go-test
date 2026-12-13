# Fixtures

> **Rationale.** Every behavioral promise gotest makes is stated once in [`specs/`](../../specs/README.md), where a test binds to each scenario; this document explains the fixture design behind them.

Fixtures replace `TestMain` + package-level singletons with convention-driven setup.
Any struct whose name ends in `Fixture` is a package fixture; any struct ending in `SharedFixture` is a cross-package shared fixture.

## Package Fixture (`*Fixture` suffix)

A package fixture runs `BeforeAll` once per suite process, then injects state into child test suites via named pointer fields.
Each suite is dispatched in its own test process, so suites binding the same package fixture each get a fresh instance — package fixtures share code, not runtime state, across suites.

```go
// fixture_test.go

type E2ESetupFixture struct {
    Pool      *pgxpool.Pool
    ServerURL string
    OrgID     uuid.UUID

    container testcontainers.Container // unexported: teardown handle, not injected state
}

func (f *E2ESetupFixture) BeforeAll(ctx context.Context) error {
    pg, err := testhelper.StartPostgres(ctx)
    if err != nil {
        return err
    }
    f.container = pg.Container
    f.Pool = pg.Pool
    // ... wire API, seed fixtures ...
    return nil
}

func (f *E2ESetupFixture) AfterAll(ctx context.Context) error {
    // Runs whenever BeforeAll was entered: release only what it reached.
    if f.Pool != nil {
        f.Pool.Close()
    }
    if f.container == nil {
        return nil
    }
    return f.container.Terminate(ctx)
}
```

```go
// batch_test.go

type BatchTestSuite struct {
    Fixture *E2ESetupFixture
}

func (s *BatchTestSuite) TestDispatch(t *gotest.T) {
    // s.Fixture.Pool is populated by E2ESetupFixture.BeforeAll
}
```

### Rules

- A package may define multiple fixtures. Suites can reference any combination of them.
- Fixtures can depend on multiple other fixtures, forming a DAG (directed acyclic graph).
  If two fixtures share a common ancestor type, that ancestor is instantiated once (diamond deduplication).
- The fixture struct must have `BeforeAll(ctx context.Context) error`.
  `AfterAll(ctx context.Context) error` is optional. It runs whenever `BeforeAll` was entered — after an attempt that failed, panicked or was cancelled too, and between retry attempts — so it releases what `BeforeAll` reached and guards the fields it may not have set.
- `BeforeEach(ctx context.Context) error` and `AfterEach(ctx context.Context) error` are optional and run around every test case in all child suites.
- Setup runs in topological order (dependencies first; independent fixtures in parallel).
  Teardown runs in reverse topological order.
- TestSuites reference fixtures via named pointer fields (`Fixture *E2ESetupFixture`).
  A suite may have multiple fixture fields.
- Fixtures do not use `TestMain`. User-defined `TestMain` functions coexist with fixtures without conflict.

### Generated test output

Fixture setup runs automatically before each suite that binds the fixture — fixture names do not appear in test paths.
Suites bound to a fixture produce the same test names as standalone suites:

```
TestBatchTestSuite/TestDispatch        PASS
TestKeyTestSuite/TestCreate            PASS
```

Filter with `-run TestBatchTestSuite` to run only batch tests.

## Fixture Dependencies

Fixtures can reference other fixtures via named pointer fields to form a DAG.
Setup runs in topological order (dependencies first; independent fixtures in parallel).
Teardown runs in reverse topological order.

### Single parent (simple chain)

```go
type InfraFixture struct {
    Pool *pgxpool.Pool
}

func (f *InfraFixture) BeforeAll(ctx context.Context) error { /* start containers */ return nil }
func (f *InfraFixture) AfterAll(ctx context.Context) error  { /* terminate containers */ return nil }

type APIFixture struct {
    Infra     *InfraFixture
    ServerURL string
}

func (f *APIFixture) BeforeAll(ctx context.Context) error {
    srv := api.NewServer(":0", api.Dependencies{Pool: f.Infra.Pool})
    f.ServerURL = srv.URL
    return nil
}

type ReconcilerTestSuite struct { Infra *InfraFixture }  // only needs DB
type BatchTestSuite struct { API *APIFixture }            // needs full API
```

### Multiple parents

A fixture can depend on multiple other fixtures:

```go
type DatabaseFixture struct {
    Pool *pgxpool.Pool
}

func (f *DatabaseFixture) BeforeAll(ctx context.Context) error { /* start postgres */ return nil }
func (f *DatabaseFixture) AfterAll(ctx context.Context) error  { /* terminate postgres */ return nil }

type CacheFixture struct {
    Client *redis.Client
}

func (f *CacheFixture) BeforeAll(ctx context.Context) error { /* start redis */ return nil }
func (f *CacheFixture) AfterAll(ctx context.Context) error  { /* terminate redis */ return nil }

type ServiceFixture struct {
    DB        *DatabaseFixture
    Cache     *CacheFixture
    ServerURL string
}

func (f *ServiceFixture) BeforeAll(ctx context.Context) error {
    // f.DB.Pool and f.Cache.Client are already initialized
    srv := service.New(f.DB.Pool, f.Cache.Client)
    f.ServerURL = srv.URL
    return nil
}
```

Setup order: `DatabaseFixture` and `CacheFixture` run in parallel, then `ServiceFixture`.

### Diamond deduplication

When two fixtures share a common ancestor, the ancestor is instantiated once:

```go
type InfraFixture struct { Pool *pgxpool.Pool }

type APIFixture struct {
    Infra     *InfraFixture
    ServerURL string
}

type WorkerFixture struct {
    Infra    *InfraFixture
    QueueURL string
}

type IntegrationTestSuite struct {
    API    *APIFixture
    Worker *WorkerFixture
}
```

Both `APIFixture` and `WorkerFixture` depend on `InfraFixture`.
The framework creates one `InfraFixture` instance and injects it into both.

### Suites with multiple fixtures

A suite can reference multiple fixtures directly:

```go
type OrderTestSuite struct {
    API   *APIFixture
    Cache *CacheFixture
}
```

### Generated test output

```
TestReconcilerTestSuite/TestOrphan  PASS
TestBatchTestSuite/TestDispatch     PASS
```

Filter with `-run TestReconcilerTestSuite` to run only reconciler tests.

## Shared Fixtures (`*SharedFixture` suffix)

Shared fixtures run in a subprocess managed by the `gotest` CLI.
They start once per CLI invocation and are shared across all packages.
State crosses the process boundary via JSON serialization, with `Hydrate` handling reconstruction of non-serializable resources.

```go
// tests/fixtures/postgres.go

type PostgresSharedFixture struct {
    ConnStr string
    Port    int
    Pool    *pgxpool.Pool
}

func (f *PostgresSharedFixture) BeforeAll(ctx context.Context) error {
    c, err := postgres.Run(ctx, "postgres:16")
    if err != nil {
        return err
    }
    f.ConnStr = c.MustConnectionString(ctx)
    f.Port = c.MappedPort(ctx, "5432").Int()
    return f.connect(ctx)
}

func (f *PostgresSharedFixture) AfterAll(ctx context.Context) error {
    if f.Pool != nil { // nil when the setup failed before connecting
        f.Pool.Close()
    }
    return nil
}

func (f *PostgresSharedFixture) Hydrate(ctx context.Context) error {
    return f.connect(ctx)
}

func (f *PostgresSharedFixture) Dehydrate(ctx context.Context) error {
    if f.Pool != nil { // nil when the setup failed before connecting
        f.Pool.Close()
    }
    return nil
}

func (f *PostgresSharedFixture) connect(ctx context.Context) error {
    var err error
    f.Pool, err = pgxpool.New(ctx, f.ConnStr)
    return err
}
```

### Rules

- Shared fixture types must live in a **non-internal** package (not under `internal/`).
  The setup subprocess compiles outside the module tree and cannot import `internal/` paths.
  Shared fixtures may freely import and depend on `internal/` packages — only the fixture type's own package path is restricted.
- `BeforeAll(ctx context.Context) error` and `AfterAll(ctx context.Context) error` — runs in the subprocess.
- `Hydrate(ctx context.Context) error` and `Dehydrate(ctx context.Context) error` — runs in the test process, optional. `Dehydrate` runs whenever `Hydrate` was entered, however it came out ([A failed Hydrate is dehydrated](../../specs/fixtures/spec.md#requirement-a-failed-hydrate-is-dehydrated)), so it guards what `Hydrate` may not have set.
- `BeforeEach`/`AfterEach` are not allowed on shared fixtures: the generator refuses one that declares them, its own or promoted, at the hook ([A shared fixture with per-test hooks](../../specs/cli/spec.md#requirement-a-shared-fixture-with-per-test-hooks)). Per-test work goes in a package fixture that binds the shared one, or in the suite's hooks.
- Exported fields are serialized as JSON and transferred to the test process via a state file (`GOTEST_SHARED_STATE_FILE`). Only named fields are transferred, so an embedded type whose fields would cross is refused unless `Hydrate` assigns it, and so is a transfer field whose type holds an interface with methods, which JSON cannot rebuild; assign such a field in `Hydrate`, or unexport a handle only `BeforeAll` and `AfterAll` use ([Shared fixture fields the state cannot carry](../../specs/discovery/spec.md#requirement-shared-fixture-fields-the-state-cannot-carry)).
- Fields assigned in `Hydrate` (directly, or in receiver methods called from `Hydrate`, one level deep) are **local** — excluded from serialization and reconstructed by `Hydrate`.
- The fixture process is built with the run's build flags, `-race` and `-tags` included, so a data race in fixture code ends it as it would end a test ([A shared fixture is built with the run's build flags](../../specs/fixtures/spec.md#requirement-a-shared-fixture-is-built-with-the-runs-build-flags)).

Without `--setup-timeout`, the wait for the whole setup is what the fixtures declare: each reports `Timeout × (Retries+1) + RetryDelay × Retries`, plus `Timeout × Retries` for the releases between attempts when it has an `AfterAll`, as its setup starts and the deadline moves to the latest, 30s until the first report; a fixture without a `Timeout` lifts it. The same budget bounds a fixture started later for the exclusive tail or a bench slot, and a `--timeout` that expires ends that wait too ([A stopped run ends the wait for a late fixture](../../specs/fixtures/spec.md#requirement-a-stopped-run-ends-the-wait-for-a-late-fixture)) ([A shared fixture's declared setup budget](../../specs/fixtures/spec.md#requirement-a-shared-fixtures-declared-setup-budget)).

The protocol is read whole, line by line, and nothing a fixture prints is part of it ([Shared fixture state reaches its suites](../../specs/fixtures/spec.md#requirement-shared-fixture-state-reaches-its-suites)).

### State transfer

In the example above, `ConnStr` and `Port` are transferable (not assigned in `Hydrate`'s call chain).
`Pool` is local (assigned in `connect()`, which is called from `Hydrate`).

Convention: in `Hydrate`, assign to local fields.
Read transferred fields but do not reassign them — use local variables for any transformation.

### Using shared fixtures in test suites

Shared fixtures work with both standalone suites (no package fixture) and fixture-bound suites.

**Standalone suites** reference shared fixtures via named pointer fields — `Pool` is available after `Hydrate` runs:

```go
type UserTestSuite struct {
    Postgres *fixtures.PostgresSharedFixture
}

func (s *UserTestSuite) TestCreate(t *gotest.T) {
    // s.Postgres.Pool is a real, local *pgxpool.Pool — created by Hydrate
}
```

A standalone suite can reference multiple shared fixtures.
Suites without any shared fixture fields coexist in the same package without issue.

**Fixture-bound suites** wire shared fixtures through a package fixture to add package-specific resources:

```go
type E2ESetupFixture struct {
    Postgres  *fixtures.PostgresSharedFixture
    ServerURL string
}

func (f *E2ESetupFixture) BeforeAll(ctx context.Context) error {
    srv := api.NewServer(":0", api.Dependencies{Pool: f.Postgres.Pool})
    f.ServerURL = srv.URL
    return nil
}
```

### SharedFixture Dependencies

SharedFixtures can depend on other SharedFixtures via pointer fields — the same pattern used by package fixtures:

```go
type PostgresSharedFixture struct {
    ConnStr string
    Pool    *pgxpool.Pool
}

func (f *PostgresSharedFixture) BeforeAll(ctx context.Context) error {
    c, err := postgres.Run(ctx, "postgres:16")
    if err != nil {
        return err
    }
    f.ConnStr = c.MustConnectionString(ctx)
    return f.connect(ctx)
}

func (f *PostgresSharedFixture) Hydrate(ctx context.Context) error { return f.connect(ctx) }

func (f *PostgresSharedFixture) Dehydrate(ctx context.Context) error {
    if f.Pool != nil { // nil when the setup failed before connecting
        f.Pool.Close()
    }
    return nil
}

type SchemaSharedFixture struct {
    Postgres *PostgresSharedFixture   // dependency — Postgres starts first
    Version  string
}

func (f *SchemaSharedFixture) BeforeAll(ctx context.Context) error {
    // f.Postgres.ConnStr is available — Postgres.BeforeAll already completed
    return migrate(f.Postgres.ConnStr)
}
```

#### Rules

- Dependencies are expressed via `*XSharedFixture` pointer fields on the struct.
- `BeforeAll` runs in dependency order: parents before children, independent fixtures in parallel.
- Cyclic dependencies are rejected at generation time.
- SharedFixtures cannot depend on PackageFixtures (they run in different processes) — a package-fixture pointer field on a shared fixture is a generation error.
- A shared fixture without `BeforeAll`, or with only one of `Hydrate`/`Dehydrate`, is a generation error — including fixtures reached transitively from other packages.

#### Per-suite dispatch

Each shared fixture's state is emitted immediately after its `BeforeAll` completes (streaming protocol).
Suites are dispatched as soon as their specific shared fixture dependencies are ready — they do not wait for all shared fixtures to finish.

If a suite needs `SchemaSharedFixture`, and `SchemaSharedFixture` depends on `PostgresSharedFixture`, both are included automatically (transitive dependencies).
Per-suite state files contain only the entries that suite needs.

### CLI flow

```
gotest ./tests/e2e ./tests/integration -v
```

1. Load target packages, collect test suites and fixtures from AST
2. Resolve fixtures demand-driven: walk the type graph from targeted suites to discover all required package and shared fixtures (including cross-package)
3. If shared fixtures are needed, generate and start a setup subprocess (calls `BeforeAll`, serializes transferable fields as JSON lines on a protocol descriptor of its own — fd 3; on Windows its stdout, which the process takes away from fixture code before any runs, so what a fixture prints lands on stderr)
4. Generate test code for each package
5. Run `go test` — test harness deserializes fixture state, calls `Hydrate` if present
6. Send `stop` on the setup subprocess's stdin (calls `AfterAll` in reverse order)

## Execution Model

### Never speculative

Shared fixtures are never speculative: a shared fixture is resident exactly while a scheduled suite needs it.
Before anything starts, the runner computes the set of suites the run will dispatch — after `-run` filtering and config-level skips — and starts only the shared fixtures some scheduled suite requires, closed over the dependency DAG.
A fixture nothing scheduled needs is never started, and can therefore never fail the run.
When fixtures are skipped this way, the runner emits one debug line to stderr: `gotest: N shared fixture(s) not started (no scheduled suite requires them)`.

### Window scheduling

A run dispatches in two phases: the parallel bulk, then the serial tail of `Exclusive` suites, one slot at a time.
Each phase has an alive set — `Alive(phase)` is the DAG-closure of the union of the shared fixture keys the phase's suites require — and a shared fixture is resident only while a planned suite still needs it ([A shared fixture released at its last use](../../specs/fixtures/spec.md#requirement-a-shared-fixture-released-at-its-last-use)):

- Fixtures in neither alive set never start.
- `Alive(bulk)` starts up-front, concurrent with package compilation.
- Before each exclusive suite, the runner starts the fixtures it needs that are not up yet, under the same per-fixture retry and budget policy as the up-front phase; a start that fails gives up that slot's suite. A fixture started there with a dependency only the tail needs comes up after it and is released before it ([A late fixture's dependencies](../../specs/fixtures/spec.md#requirement-a-late-fixtures-dependencies)).
- A ledger counts, for each fixture, the planned suites whose DAG-closed needs contain it. A suite counts down once its process group is gone, or as soon as it is known never to run (its package failed to build, or it produced no target); a fixture at zero is released, concurrently with its fellows and each after its dependents ([Releasing shared fixtures](../../specs/fixtures/spec.md#requirement-releasing-shared-fixtures)), by one releaser that sends one command at a time and never blocks dispatch.
- Run-end teardown releases whatever is still resident. A fixture released earlier is skipped there: every fixture's teardown has exactly one owner.

Slot starts and releases speak two verbs to the setup subprocess over its stdin — start and teardown, each naming a set of state keys — acknowledged on the protocol stream after any late state lines.
A fixture whose only exclusive suite failed to compile is never started.
On cancellation no further slot starts, and run-end teardown owns everything still resident.
Window scheduling is always on; there is no configuration.

### Lifetime: one hold per top-level function

Fixture setup does not run at package init.
Each generated top-level function that binds fixtures — a suite's `Test` function, each of its `Fuzz` seed-replay wrappers, its `Benchmark` wrapper — holds them for itself (`gotestruntime.HoldFixtures`): `OpenSuite` sets the DAG up right after the suite's `SuiteGuard`, before its config and `BeforeAll`, and the hold tears it down in its own cleanup, after the suite's `AfterAll`.
A suite its guard skips sets up none of its package fixtures and hydrates none of its shared ones; the runner still starts those shared fixtures, since it cannot evaluate the guard ([A guard does not hold back a shared fixture](../../specs/fixtures/spec.md#requirement-a-guard-does-not-hold-back-a-shared-fixture)).

A run whose `-run`/`-skip` selects no fixture-bound function never pays setup, and `-count`, `-shuffle` or any other selection flag cannot tear a fixture down under a test that still uses it: nothing counts tests.

A hold covers the suite's part of the DAG only: the package fixtures the suite binds, their parents, and the shared fixtures any of those or the suite name.
A fixture the suite does not reach is never set up for it, so it neither costs the suite time nor fails it; its config method is not even called.
All generated top-level functions of a suite hold the same nodes and wire the same fields, because all three open the suite through one template define.

A package fixture is therefore set up once per function that binds it, not once per package.
Under the runner this changes nothing for tests — each suite runs in a process of its own — but a fixture-bound suite with fuzz methods sets its fixtures up once more for each `Fuzz` wrapper, whose seeds replay in a function of their own; the suite's own `BeforeAll` already runs per wrapper the same way.
Under plain `go test`, every suite of the package sets the fixtures up for itself.
A resource too expensive for that belongs in a shared fixture, which comes up once per run.
A shared fixture's state is written by the runner alone, so a suite that binds one is not plain `go test`'s to run ([Shared fixtures need the gotest runner](../../specs/fixtures/spec.md#requirement-shared-fixtures-need-the-gotest-runner)).

**A panic.** The testing package runs the cleanups of the panicking test and of every test above it before it ends the process, so a panic anywhere below a holding function — a method, `It`/`When`/`Each`, `BeforeAll`/`AfterAll`, a fuzz body, a parallel or raw subtest, a cleanup — releases the fixtures. A benchmark is the exception: a panicking sub-benchmark runs only its own cleanups, and the testing package can lose a benchmark's panic altogether, printing PASS and exiting 0. So gotest recovers a panic anywhere on the benchmark path — a benchmark method, its `BeforeEach`/`AfterEach`, the suite's `BeforeAll` or `AfterAll` — prints it with its stack, and fails the benchmark (exit 1); every generated `b.Run` defers `gotestruntime.ReleaseOnPanic` for this. The remaining benchmarks, the suite's `AfterAll` and the fixture teardown then run as after any failure. Under `GODEBUG=panicnil=1` nothing is recovered, since recovering would swallow `panic(nil)`.

**A stop.** Ctrl-C, gotest's `--timeout`, a cancelled run: while a suite runs, a watcher takes the stop. The contexts of test methods and of fixture setup end first, so a test blocked on a resource returns it; the methods not yet started are skipped with the reason `run stopping`; setup in flight is waited for (a cancelled setup tears down what it brought up); `AfterAll` runs and the held fixtures are released. A method body, benchmark body or `BeforeAll` that has not returned five seconds after its context ended — counted from its own start when it began after the stop — ignores it, and nothing but ending the process can stop it: it is cut short — the fixtures are torn down without `AfterAll` and the process ends by the signal, so the runner books it as cut short. The five seconds bound only those: `AfterEach` gets a context the stop does not end, held only to the method's `Timeout`, so it runs to its end, then `AfterAll`, then the release ([The grace a stopped method gets](../../specs/lifecycle/spec.md#requirement-the-grace-a-stopped-method-gets)). Benchmarks and fuzz seeds not started are skipped with the reason `run stopping` ([Stopping benchmarks and fuzz seeds](../../specs/lifecycle/spec.md#requirement-stopping-benchmarks-and-fuzz-seeds)). A run still going when only the fixtures' teardown time (their longest `Timeout` path) is left of the release bound is forced the same way, and the release keeps that time; a second stop forces it at once — under plain `go test` a second Ctrl-C, after which a third has the signal's default action ([A forced stop](../../specs/lifecycle/spec.md#requirement-a-forced-stop)); under gotest the CLI takes the second Ctrl-C itself: on every OS it sends each suite process `force` on its channel and the shared fixture process `force` on its stdin, which ends the contexts its releases run under, kills what still runs two seconds later, or at a third Ctrl-C, and lets the run end on its own path with its stream complete, exiting 130 itself only when the run has not ended two seconds after its processes are gone ([A second Ctrl-C to gotest](../../specs/lifecycle/spec.md#requirement-a-second-ctrl-c-to-gotest), [A shared fixture process asked to stop](../../specs/fixtures/spec.md#requirement-a-shared-fixture-process-asked-to-stop)). Otherwise, under the runner the process ends with the tests' own status, so the stream carries every verdict, the runner books the stop into it as a failed run naming the suites it cut short, and exits 130; under plain `go test` it ends by the signal once the suite has torn down, since nothing else there would mark the run interrupted, and the suites after it never run ([Stopping a run](../../specs/lifecycle/spec.md#requirement-stopping-a-run)). A setup that would start after the stop is refused. Releasing is bounded by the teardown budget the process gave the runner; past it the process says what it could not release and ends anyway. The process gives that budget as its fixtures' setup begins, so a stop during the setup is bounded by it too ([A suite's teardown budget comes before its fixtures](../../specs/lifecycle/spec.md#requirement-a-suites-teardown-budget-comes-before-its-fixtures)). A hold already tearing down when the stop arrives finishes first.
Under the runner the stop arrives as a line on the suite's control channel, which the runner creates for each suite process and names in `GOTEST_CONTROL`: a socket pair on Unix, passed as descriptor 3, and two inherited pipe handles, one per direction on Windows. The runtime's init moves the Unix descriptor to 1000 or above and unsets the variable, so processes the tests start inherit neither. `stop` is the first stop and `force` the second; the teardown budget goes up the same way, as a line once the fixtures are set up. Nothing is polled and no file is written ([A stop reaches the suite on its channel](../../specs/lifecycle/spec.md#requirement-a-stop-reaches-the-suite-on-its-channel)). A stop sent while the process runs its `TestMain` waits on the channel and is read when the first suite opens, which skips every suite with the reason `run stopping` and sets up no fixture ([A stop before the first suite opens](../../specs/lifecycle/spec.md#requirement-a-stop-before-the-first-suite-opens)). The runner sends the suite no signal, so the `-json` converter beside it, a filter on its output, relays the stream to its end; only when the suite has not answered on the channel within 3s of its start, as under a wrapper that does not pass the descriptor on, or the line cannot be written, does the runner interrupt the suite's process group with SIGINT (CTRL_BREAK on its console on Windows), which the converter is outside of ([A suite under a wrapper that drops the channel](../../specs/lifecycle/spec.md#requirement-a-suite-under-a-wrapper-that-drops-the-channel)). The channel's end is the runner's death, on every OS: the suite stops by itself, and on Unix, once released, sends SIGTERM to its own process group and SIGKILL 2s later, so what its tests started ends too ([A suite whose runner is gone](../../specs/lifecycle/spec.md#requirement-a-suite-whose-runner-is-gone)). A SIGINT or SIGTERM from outside the runner, the code under test signalling its own process included, is a first stop: the suite says so on its channel and the runner fails its package, naming the signal. No signal forces a stop under the runner, and one that arrives during a stop is dropped ([A signal from outside the runner](../../specs/lifecycle/spec.md#requirement-a-signal-from-outside-the-runner)). Once the suite process has ended, what is left of its tree — a process a test started — is interrupted and, past the teardown budget, killed on Unix, and killed at once on Windows ([A stop ends what the tests started](../../specs/lifecycle/spec.md#requirement-a-stop-ends-what-the-tests-started)). Under plain `go test` only Ctrl-C (SIGINT) counts, so a test that sends SIGINT to its own process while a suite runs ends the run; use SIGTERM there, and under gotest, where both stop the suite, another signal or a child process. A signal ignored when the process started stays ignored. Between suites no watcher runs and a signal has Go's default action: nothing is held.
Fuzzing is left to Go once its engine has the selected target: it stops on Ctrl-C by itself — stopping the workers, saving what it found — and the target returns, so its fixtures tear down after it. `gotest fuzz` stops its fuzzing processes with the same Ctrl-C. A fuzz worker gets about a second from Go's coordinator to exit before it is killed, so a package fixture whose teardown takes longer is cut in the workers; fuzzing against external resources belongs in a shared fixture, which workers only hydrate.

**What is not released.** A panic on a goroutine the test started outside `gotest.Go`, a process killed outright, `os.Exit` or `log.Fatal` in the code under test, a fatal runtime error, and `go test`'s own `-timeout`, whose alarm ends the process without cleanups. A resource that must never leak belongs in a shared fixture or behind a reaper of its own.

The watcher is a goroutine and a signal handler that live exactly as long as the suite runs; under the runner the goroutine reads the channel, and the read's deadline ends it when the suite closes. `goleak.VerifyNone` inside a test sees them unless told to ignore them with `goleak.IgnoreAnyFunction` for `github.com/mvrahden/go-test/pkg/gotestruntime.(*watcher).loop`, `github.com/mvrahden/go-test/pkg/gotestruntime.(*watcher).read` and, under the runner, `github.com/mvrahden/go-test/internal/control.(*Endpoint).read.func1` (the read's deadline helper, alive while the read waits); `goleak.VerifyTestMain` sees none of them. Go delivers a signal only to a channel, so something must wait on that channel for as long as a stop can arrive.

### Shared-fixture dispatch

A run streams: each shared fixture's state is emitted as its `BeforeAll` completes, and suites are dispatched as soon as *their* transitive dependencies are ready, with per-suite state files.

A shared fixture starts for the suites the run dispatches, and for no other; `-skip` decides that as `-run` does ([Selection decides which shared fixtures start](../../specs/fixtures/spec.md#requirement-selection-decides-which-shared-fixtures-start)).

`spec`, `summary` and `watch` run the same way.
A `bench` run waits for its first window of shared fixtures instead, and for every package to compile, before it dispatches: benchmarks run one at a time, each reading its own state file of exactly the fixtures it declares.

`fuzz`, `fuzz triage` and `fuzz promote` start the shared fixtures the suites of their targets bind before any target runs, hold them for the whole session and tear them down after the last ([Fuzzing with shared fixtures](../../specs/fuzz/spec.md#requirement-fuzzing-with-shared-fixtures)). Each target reads a state file of its own, which its fuzz workers inherit, so every worker hydrates. The `--for` deadline stops the targets, never the fixtures; a target whose fixture did not come up never runs, and says so.

### Failure semantics

- A panic inside a fixture *setup* hook is recovered and converted to an error — it fails setup, it does not crash the process.
  Teardown-side panics are contained the same way: a panicking `AfterAll` is recovered and reported as `<fixture>.AfterAll panicked`, a panicking `Dehydrate` as `dehydrate panicked` — both become teardown failures, and teardown of the remaining fixtures continues.
- Shared-fixture setup failure fails the suites that read the fixture, and the run with exit code 1. Each of those suites is booked into the event stream as failed with `<suite> never ran: shared fixture <fixture> did not come up`; the failure itself is booked as the failed package `shared fixtures`, carrying what the fixture reported (`<fixture>.BeforeAll failed after N attempt(s): …`). Nothing else is affected: fixtures that came up stay up, the suites that read only those run, and so does every suite that reads none. A `bench` run gives up the benchmarks that read the failed fixture the same way — whether it failed in the up-front window or when a later slot asked for it — and runs the rest. `prepare` exits 2: bringing the fixtures up is all it does.
  A package fixture's `BeforeAll` or `AfterAll` that fails fails the suite's test (exit 1), naming the fixture, the hook and the error at the hook's declaration ([What a failed fixture BeforeAll or AfterAll says](../../specs/fixtures/spec.md#requirement-what-a-failed-fixture-beforeall-or-afterall-says)).
- A retried setup releases each failed attempt with `AfterAll` before the next ([A failed release between attempts](../../specs/fixtures/spec.md#requirement-a-failed-release-between-attempts)). That release runs as the final teardown does: under the fixture's `Timeout`, held to a declared one by verdict, and not cut short by a stop; a stop that arrives meanwhile ends the setup once the release returns, with no further attempt and no second `AfterAll` ([A stop during the release between attempts](../../specs/fixtures/spec.md#requirement-a-stop-during-the-release-between-attempts)). An `AfterAll` that never returns is bounded by `--setup-timeout` or `go test -timeout`, not by its `Timeout`.
- Fixture teardown failure flips an otherwise passing run to a failure. For a shared fixture it is booked as the failed package `shared fixtures`, carrying the `<fixture>.AfterAll failed: …` lines. For a package fixture it fails the function that held it (`fixture teardown failed: <fixture>.AfterAll: …`).
- An early release or a slot start that fails fails the run through the same aggregation as run-end teardown failures; the terminal teardown still runs and owns the remainder.

A per-method hook's error is the method's failure, located at the hook's declaration ([Where a fixture hook failure is reported](../../specs/fixtures/spec.md#requirement-where-a-fixture-hook-failure-is-reported)). The fixtures take their turns in dependency order, a turn coming only once every `BeforeEach` before it returned without an error inside the `Timeout`; a fixture's `AfterEach` runs exactly when its turn came and its own `BeforeEach`, if it has one, returned without an error ([Fixture per-method hooks in dependency order](../../specs/fixtures/spec.md#requirement-fixture-per-method-hooks-in-dependency-order)). A `BeforeEach` that returns an error or panics gets no `AfterEach`, so it releases what it acquired before returning.

### Config markers

- Config marker methods are invoked on a zero-value instance (`(&MyFixture{}).FixtureConfig()`) — the config cannot depend on fixture state.
- The marker must match the fixture kind: `FixtureConfig()` on a shared fixture (or `SharedFixtureConfig()` on a package fixture) is a generation error.

### Generic fixtures

Generic fixture types instantiated with type arguments are supported; the generator mangles type arguments into the fixture identifier so each instantiation is an independent DAG node.

## Migrating from TestMain

### Before

```go
var suite *testhelper.Suite

func TestMain(m *testing.M) {
    // ... 200 lines of setup with os.Exit(1) error handling ...
    suite = &testhelper.Suite{ /* ... */ }
    code := m.Run()
    os.Exit(code)
}

type BatchTestSuite struct{}

func (s *BatchTestSuite) TestDispatch(t *gotest.T) {
    suite.POST(t.T(), "/v1/batch", nil) // package global
}
```

### After

```go
type E2ESetupFixture struct {
    testhelper.Suite
}

func (s *E2ESetupFixture) BeforeAll(ctx context.Context) error {
    // Same setup, but errors are returned and cleanup is automatic
    return nil
}

type BatchTestSuite struct {
    Fixture *E2ESetupFixture
}

func (s *BatchTestSuite) TestDispatch(t *gotest.T) {
    resp := s.Fixture.POST(t.T(), "/v1/batch", payload, s.Fixture.SKKeyFull)
    _ = resp
}
```

Key improvements:
- `BeforeAll` returns `error` — no `os.Exit` needed
- `AfterAll` handles teardown (no manual defer chains)
- No package-level singletons
- Type-safe field access via named fields

One difference in cost: `TestMain` ran its setup once per package, the fixture runs it once per suite that binds it.
When the setup must stay once per run, make it a shared fixture.

## Resource Management

Test resources that need setup and teardown (database connections, caches, services) should be stored as suite fields and managed through lifecycle hooks.
Avoid using `defer` or `t.T().Cleanup()` in test methods — these bypass the suite lifecycle.

```go
type OrderTestSuite struct {
    Fixture *E2ESetupFixture
    cache   *OrderCache
    svc     *OrderService
}

func (s *OrderTestSuite) BeforeEach(t *gotest.T) {
    s.cache = NewOrderCache(s.Fixture.Pool, 5*time.Minute)
    s.svc = NewOrderService(s.Fixture.Pool, s.cache)
}

func (s *OrderTestSuite) AfterEach(t *gotest.T) {
    s.cache.Shutdown()
}

func (s *OrderTestSuite) TestCreate(t *gotest.T) {
    t.When("valid order data", func(w *gotest.T) {
        w.It("persists the order", func(it *gotest.T) {
            // s.svc and s.cache are ready — no setup/cleanup in test code
            err := s.svc.Create(context.Background(), order)
            gotest.NoError(it, err)
        })
    })
}
```

When different test methods need fundamentally different service configurations, split them into separate suites — each with its own `BeforeEach`/`AfterEach`.
This keeps resource management declarative and co-located.
