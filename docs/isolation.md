# Suite processes and fixtures

[All guides](README.md) · [Isolation](#isolation) · [Parallelism](#parallelism)

## Isolation

Each suite runs in its own process with zero shared state.
Each test method gets fresh state through lifecycle hooks.
Resources live as suite fields, managed through `BeforeEach`/`AfterEach` — never scattered across test methods with `defer` or `t.Cleanup`.

### Lifecycle Hooks

Suite hooks accept either `*gotest.T` or `*testing.T` — you choose per method:

```go
func (s *MySuite) BeforeAll(t *gotest.T)  {} // once before all tests
func (s *MySuite) AfterAll(t *gotest.T)   {} // once after all tests
func (s *MySuite) BeforeEach(t *gotest.T) {} // before each test method
func (s *MySuite) AfterEach(t *gotest.T)  {} // after each test method
```

`*gotest.T` exposes `t.Context()` (mirrors Go 1.24's `testing.T.Context()`), plus the BDD vocabulary (`t.It()`, `t.When()`).
Use `*testing.T` for plain stdlib tests — the functional assertions (`gotest.Equal(t, ...)`) still work with either type.

You can mix freely within a single suite:

```go
func (s *MySuite) BeforeEach(t *testing.T) {} // stdlib is fine here
func (s *MySuite) TestPlain(t *testing.T)  {} // no gotest import needed
func (s *MySuite) TestRich(t *gotest.T)    {} // full DSL available
```

All hooks are optional.
`AfterAll` runs via `t.Cleanup` (LIFO).
`AfterEach` is deferred, so it runs even on `t.Fatal()`.

**Resource management through suite fields.**
Resources that need setup and teardown (database pools, caches, services) should be stored as suite fields and managed through `BeforeEach`/`AfterEach`.
Avoid using `defer` or `t.T().Cleanup()` in test methods — these bypass the suite lifecycle and scatter resource management across test code:

```go
type AuthServiceTestSuite struct {
    Postgres *fixtures.PostgresSharedFixture
    pool     *pgxpool.Pool
    cache    *OrgConfigCache
    svc      *AuthService
}

func (s *AuthServiceTestSuite) BeforeEach(t *gotest.T) {
    s.pool = s.Postgres.NewPool(t)
    s.cache = NewOrgConfigCache(s.pool, 5*time.Minute)
    s.svc = NewAuthService(s.pool, s.cache)
}

func (s *AuthServiceTestSuite) AfterEach(t *gotest.T) {
    s.cache.Shutdown()
}

func (s *AuthServiceTestSuite) TestPermissions(t *gotest.T) {
    t.When("user has admin role", func(w *gotest.T) {
        w.It("allows write access", func(it *gotest.T) {
            // s.pool and s.svc are ready — no setup/cleanup here
            allowed, err := s.svc.Check(ctx, orgID, "write")
            gotest.NoError(it, err)
            gotest.True(it, allowed)
        })
    })
}
```

When different test methods need fundamentally different service configurations, split them into separate suites — each with its own `BeforeEach`/`AfterEach`.
This keeps resource management declarative and predictable.

### Fixtures

In the [ledger example](../examples/sharedfixture/README.md), two packages share one server. Each suite has its own process and client. The server’s data is shared.

Fixtures replace `TestMain` + package-level singletons with convention-driven setup.
Any struct ending in `Fixture` is a package fixture; ending in `SharedFixture` is a cross-package shared fixture.
A package fixture lives as long as the suite that binds it: set up before the suite's `BeforeAll`, torn down after its `AfterAll`.
Suites that bind the same package fixture each get their own; setup that must happen once per run belongs in a shared fixture.
A suite sets up only the fixtures it binds and their dependencies, so a fixture it does not use never delays or fails it.

```go
// fixture_test.go

type E2ESetupFixture struct {
    Pool      *pgxpool.Pool
    ServerURL string
}

func (f *E2ESetupFixture) BeforeAll(ctx context.Context) error {
    pg, err := testhelper.StartPostgres(ctx)
    if err != nil {
        return fmt.Errorf("start postgres: %w", err)
    }
    f.Pool = pg.Pool
    return nil
}

func (f *E2ESetupFixture) AfterAll(ctx context.Context) error {
    if f.Pool != nil { // AfterAll also runs after a BeforeAll that failed
        f.Pool.Close()
    }
    return nil
}
```

Fixture hooks receive `context.Context` and return `error` — the generated wrapper reports failures with automatic attribution (e.g., `E2ESetupFixture.BeforeAll: start postgres: connection refused`).

`BeforeAll`/`AfterAll` receive `context.Background()` bounded by the fixture's configured timeout.
`BeforeEach` receives the test's `t.Context()`; `AfterEach` receives a context that a stop does not end and that ends only at a `Timeout` the suite declares, so cleanup still runs after the test's own context is cancelled ([The context a fixture's AfterEach gets](../specs/fixtures/spec.md#requirement-the-context-a-fixtures-aftereach-gets)).

Test suites reference fixtures via named pointer fields — one or more:

```go
type BatchTestSuite struct {
    Setup *E2ESetupFixture
    Cache *CacheFixture
}

func (s *BatchTestSuite) TestDispatch(t *gotest.T) {
    // s.Setup.Pool and s.Cache.Client are populated by their respective BeforeAll hooks
}
```

Fixtures support the same lifecycle hook names as suites — with `(ctx context.Context) error` signatures instead of `*gotest.T`.
`BeforeAll`/`AfterAll` run once for each suite that binds the fixture, around that suite's own `BeforeAll` and `AfterAll`.
`BeforeEach`/`AfterEach` wrap every individual test case, running outside the suite's own hooks:

```
Fixture.BeforeEach
  Suite.BeforeEach
    TestCase
  Suite.AfterEach
Fixture.AfterEach
```

`BeforeAll` is required; the other three hooks are optional.

Fixtures compose naturally — each fixture can depend on multiple others via pointer fields.
Dependencies are set up before dependents, independent fixtures set up in parallel, and everything tears down in reverse.
If two fixtures share a common dependency, it's created once:

```go
type InfraFixture struct { Pool *pgxpool.Pool }
type CacheFixture struct { Client *redis.Client }

type APIFixture struct {
    Infra *InfraFixture   // depends on infra
    Cache *CacheFixture   // and cache — both set up before APIFixture
}
```

```
InfraFixture.BeforeEach  ─┐
CacheFixture.BeforeEach  ─┤
                          └─ APIFixture.BeforeEach
                               └─ Suite.BeforeEach → TestCase → Suite.AfterEach
                          ┌─ APIFixture.AfterEach
InfraFixture.AfterEach  ──┤
CacheFixture.AfterEach  ──┘
```

**Failure reporting.**
Fixture hook failures are reported with automatic attribution.
`BeforeEach`/`AfterEach` failures appear in test output — attributed to the fixture and the failing hook, and located at the hook's declaration:

```
--- FAIL: TestBatchTestSuite/TestDispatch
    fixture.go:23: E2ESetupFixture.BeforeEach failed: connection refused
```

A fixture's `AfterEach` runs only when every fixture `BeforeEach` up to its own in dependency order returned without an error.
A `BeforeEach` that returns an error gets no `AfterEach`, so it releases what it acquired before returning.

`BeforeAll`/`AfterAll` failures are fatal — they fail all fixture-bound tests, located at the hook's declaration as well:

```
--- FAIL: TestBatchTestSuite (0.01s)
    fixture.go:12: fixture setup: E2ESetupFixture.BeforeAll: start postgres: connection refused
E2ESetupFixture.BeforeAll attempt 1/2 failed: start postgres: connection refused
FAIL: E2ESetupFixture.BeforeAll failed after 2 attempt(s): start postgres: connection refused
```

For cross-package shared state (e.g. a database container shared across integration test packages), use `*SharedFixture` suffix.
SharedFixtures can depend on other SharedFixtures via pointer fields — `BeforeAll` runs in dependency order, and suites start as soon as their specific dependencies are ready:

```go
type SchemaSharedFixture struct {
    Postgres *PostgresSharedFixture   // dependency — Postgres starts first
    Version  string
}
```

See [docs/design/fixtures.md](design/fixtures.md) for the full reference.

## Parallelism

Isolation makes parallelism safe.
Parallelism makes tests fast.
`gotest` gives you both.

**Suite-level parallelism** is automatic — the `gotest` runner executes each suite's test binary as a separate subprocess, giving full process isolation with zero shared state between suites.

**Method-level parallelism** is opt-in via `SuiteConfig{Parallel: true}`.
When enabled, each test method runs concurrently.
Because the suite struct is shared, parallel methods can't safely mutate it — instead, `BeforeEach` returns a per-test context struct that each method receives as a second argument:

```go
type MethodParallelCtx struct {
    Value int64
}

type MyTestSuite struct{}

func (s *MyTestSuite) SuiteConfig() gotest.SuiteConfig {
    cfg := gotest.DefaultSuiteConfig()
    cfg.Parallel = true
    return cfg
}

func (s *MyTestSuite) BeforeEach(t *gotest.T) *MethodParallelCtx {
    return &MethodParallelCtx{Value: time.Now().UnixNano()}
}

func (s *MyTestSuite) TestOne(t *gotest.T, ctx *MethodParallelCtx) {
    gotest.NotZero(t, ctx.Value)
}

func (s *MyTestSuite) TestTwo(t *gotest.T, ctx *MethodParallelCtx) {
    gotest.NotZero(t, ctx.Value)
}
```

The returning `BeforeEach` pattern ensures each parallel method operates on its own isolated state.

### Concurrency control

These two dimensions — suite processes and method goroutines — multiply.
Left unchecked, that product grows quadratically with CPU count and saturates the machine.
`gotest` manages this automatically with a linear concurrency budget.

By default the budget is `2 × GOMAXPROCS`.
The runner starts `GOMAXPROCS` suite processes at once (one per core) and distributes the remaining budget as `-test.parallel` to each subprocess; `-p N` sets the number, above `GOMAXPROCS` too, for suites that wait rather than compute ([Suite processes at once](../specs/cli/spec.md#requirement-suite-processes-at-once)).
On a 4-core machine with 10 suites this means 4 concurrent processes, each running 2 test methods at a time — 8 total, not 32.

Override with `--parallel`:

```bash
gotest ./... --parallel 16          # total budget of 16
gotest ./... --parallel 12 -parallel 4  # 4 per suite, 3 processes (12/4)
gotest ./... -parallel 8            # explicit per-suite, no budget management
```

| Flags | Suite processes | Methods per suite | Total |
|:------|:---------------:|:-----------------:|:-----:|
| *(none)* | `min(S, GOMAXPROCS)` | `budget / inter` | `2 × GOMAXPROCS` |
| `--parallel N` | `min(S, GOMAXPROCS, N)` | `N / inter` | `N` |
| `-parallel M` | `min(S, GOMAXPROCS, 2 × GOMAXPROCS / M)` | `M` | `≤ 2 × GOMAXPROCS` |
| `--parallel N -parallel M` | `min(S, GOMAXPROCS, N/M)` | `M` | `~N` |
| `-p P` | `min(S, P)` | `budget / inter` | `2 × P` |

Where *S* is the number of suites and *inter* is the computed process count; beside `--parallel` or `-parallel`, `P` takes the place of `GOMAXPROCS` in the rows above.
`-p P` keeps the meaning it has for go test, the number of programs run at once: it sets the suite processes, without the halving under a sanitizer, and caps the compile parallelism. `-exec <cmd>` runs every suite binary under the command, as go test does.
Under `-race`/`-msan`/`-asan` the default budget halves (as does compile concurrency) — instrumentation at least doubles the CPU cost per instruction stream, and keeping the uninstrumented defaults would oversubscribe the machine. An explicit `--parallel`/`--compile-parallel` always wins over this heuristic.
