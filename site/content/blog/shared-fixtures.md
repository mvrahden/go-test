---
title: "Sharing test fixtures across Go packages"
date: 2026-07-19
description: "Trace a ledger server across two Go packages. Share the server process, keep suite clients independent and separate the accounts they change."
desk: "Guides"
topic: "Setup and isolation"
floor: 3
short: "One server or container for suites in many packages."
tags: ["Deep Dive"]
keywords: ["share database across go test packages", "go testmain fixture", "go shared test fixtures", "go test process boundary"]
---

The accounts package opens an account with 500 units. The transfers package moves 200 units from one account to another. Both suites need a working ledger. Should each start a server?

## Run one ledger across two packages

From a [gotest checkout](https://github.com/mvrahden/go-test) with Go 1.26+, run

```sh
go run ./cmd/gotest spec ./examples/sharedfixture/...
```

The example needs only a loopback port. Look for these lines in the report.

```text
TheLedgerIsShared
  ✓ runs in the fixture process, not in this suite's
…
2 suites, 5 behaviors: 5 passed
```

Here is the useful part of [the fixture](https://github.com/mvrahden/go-test/blob/main/examples/sharedfixture/ledger/fixture.go).

```go
type LedgerSharedFixture struct {
    URL    string
    PID    int
    Client *Client

    srv *Server
}
```

The fixture process starts the server in `BeforeAll`. Its URL and process ID cross the process boundary as JSON. Each suite constructs a fresh client in `Hydrate` and closes it in `Dehydrate`. The unexported server stays with the process that owns it. That process closes it in `AfterAll`.

## Where isolation ends

Check the IDs in [accounts](https://github.com/mvrahden/go-test/blob/main/examples/sharedfixture/accounts/suite_test.go) and [transfers](https://github.com/mvrahden/go-test/blob/main/examples/sharedfixture/transfers/suite_test.go). One starts with `accounts/`, the other with `transfers/`. Both include the test name. This matters more than which package starts first. If two clients wrote to the same account, a passing test in one process could change the balance in another.

If your tests require a completely empty database, prefer one instance per suite or allocate separate schemas. If the expensive part is starting a process and the data can be separated, try sharing the process.

## Shared fixtures: the model

gotest's answer is **shared fixtures**: structs whose name ends in `SharedFixture`. Shared fixtures run in a dedicated setup subprocess — one subprocess for all of them, separate from every test process — once for the entire test run. Their state is serialized as JSON and transferred to every test package that needs it.

The lifecycle looks like this:

```diagram
1. gotest starts a fixture subprocess
2. SharedFixture.BeforeAll runs (start container, run migrations)
3. Exported fields are serialized to JSON (the "transfer state")
4. For each suite process that needs this fixture (each suite runs in its own process):
   a. Transfer state is deserialized into a new instance
   b. SharedFixture.Hydrate runs (open connections from transfer state)
   c. Tests run
   d. SharedFixture.Dehydrate runs (close connections)
5. All suite processes finish
6. SharedFixture.AfterAll runs (stop container, cleanup)
```

The key insight is the split between what can cross a process boundary (data) and what cannot (connections, file handles, goroutines). The fixture's **transfer fields** — exported fields that `Hydrate` leaves alone — get serialized to JSON and sent to each test process. Its **local fields** — anything `Hydrate` assigns, plus all unexported fields — hold resources that are reconstructed by `Hydrate` in each process.

## A concrete example

Consider a Postgres container that multiple packages need:

```go {title="testinfra/fixtures.go"}
package testinfra

import (
    "context"
    "database/sql"

    "github.com/mvrahden/go-test/pkg/gotest"
)

type PostgresSharedFixture struct {
    DSN string // transfer: serialized to JSON, sent to test packages

    container *postgresContainer // local: only lives in the fixture subprocess
    conn      *sql.DB            // local: created by Hydrate in each test process
}

func (f *PostgresSharedFixture) SharedFixtureConfig() gotest.FixtureConfig {
    return gotest.ContainerFixtureConfig()  // 5m timeout, 1 retry, 5s delay
}

func (f *PostgresSharedFixture) BeforeAll(ctx context.Context) error {
    // Start a container, run migrations, seed data.
    // This runs once for the entire test run.
    container, err := startPostgresContainer(ctx)
    if err != nil {
        return err
    }
    f.container = container
    f.DSN = container.DSN()

    f.conn, err = sql.Open("postgres", f.DSN)
    if err != nil {
        return err
    }
    _, err = f.conn.ExecContext(ctx, "CREATE TABLE users (id TEXT PRIMARY KEY, email TEXT)")
    return err
}

func (f *PostgresSharedFixture) AfterAll(ctx context.Context) error {
    if f.conn != nil {
        f.conn.Close()
    }
    return f.container.Terminate(ctx)
}

func (f *PostgresSharedFixture) Hydrate(ctx context.Context) error {
    // Called in each test package's process.
    // f.DSN is already populated from the JSON transfer.
    var err error
    f.conn, err = sql.Open("postgres", f.DSN)
    return err
}

func (f *PostgresSharedFixture) Dehydrate(ctx context.Context) error {
    // Called when a test package's process is done.
    if f.conn != nil {
        return f.conn.Close()
    }
    return nil
}

// Conn returns the database connection for test code to use.
func (f *PostgresSharedFixture) Conn() *sql.DB {
    return f.conn
}
```

The lifecycle methods map to distinct moments:

- **`BeforeAll`** runs once, in the fixture subprocess. Start the container, run migrations, set the DSN. The expensive work happens here, exactly once.
- **`Hydrate`** runs in each suite's process (a package with two consuming suites hydrates twice), after the exported fields (`DSN`) have been deserialized from JSON. It reconstructs the local resources: opens a database connection from the DSN. This is cheap — the container is already running.
- **`Dehydrate`** runs when a suite's process finishes. It cleans up local resources: closes the connection. The container stays running for the next suite.
- **`AfterAll`** runs once, after all consuming suites are done. Stop the container, delete temp files, release any remaining resources.

For the ordering and cleanup guarantees behind hooks like these — what runs when, and what still runs after a failure — see [Go Test Lifecycle]({{< ref "/blog/go-test-lifecycle" >}}).

## Consuming shared fixtures from test suites

A suite declares its dependency on a shared fixture the same way it declares any fixture dependency: a pointer field.

```go {title="pkg/user/suite_test.go"}
package user

import (
    "github.com/mvrahden/go-test/pkg/gotest"
    "yourproject/testinfra"
)

type UserRepositoryTestSuite struct {
    Postgres *testinfra.PostgresSharedFixture
    repo     *userRepository
}

func (s *UserRepositoryTestSuite) BeforeEach(t *gotest.T) {
    s.repo = newUserRepository(s.Postgres.Conn())
}

func (s *UserRepositoryTestSuite) TestCreateUser(t *gotest.T) {
    t.When("the input is valid", func(w *gotest.T) {
        err := s.repo.Create(User{ID: "1", Email: "alice@example.com"})

        w.It("succeeds", func(it *gotest.T) {
            gotest.NoError(it, err)
        })
    })
}
```

```go {title="pkg/order/suite_test.go"}
package order

import (
    "github.com/mvrahden/go-test/pkg/gotest"
    "yourproject/testinfra"
)

type OrderRepositoryTestSuite struct {
    Postgres *testinfra.PostgresSharedFixture
    repo     *orderRepository
}

func (s *OrderRepositoryTestSuite) BeforeEach(t *gotest.T) {
    s.repo = newOrderRepository(s.Postgres.Conn())
}

func (s *OrderRepositoryTestSuite) TestPlaceOrder(t *gotest.T) {
    // Uses the same Postgres container as UserRepositoryTestSuite
    // but in a different OS process
}
```

Both suites reference `*testinfra.PostgresSharedFixture`. gotest sees the pointer to a `SharedFixture`-suffixed type and wires it up. The container starts once. Both packages get their own database connection, hydrated from the same DSN. When both packages are done, the container stops.

## Transfer fields vs. local fields

The distinction between transfer fields and local fields is the core of the shared fixture model. It maps directly to what can and cannot cross a process boundary:

- **Transfer fields** (`DSN string`, `Port int`, `Token string`) are exported fields that `Hydrate` does not assign. They are serialized to JSON, so they must be JSON-marshalable. These are the connection coordinates: the information another process needs to reach the same resource.
- **Local fields** (`conn *sql.DB`, `handle *os.File`) are local to each process. They are assigned by `Hydrate`, cleaned up by `Dehydrate`. They represent the live connection, not the address.

The classification goes by assignment, not just by export rules: the generator analyzes the `Hydrate` body (following one level of receiver method calls, so a `f.connect()` helper counts too), and any field assigned there is treated as local and excluded from the snapshot — even an exported one, such as a `Pool *pgxpool.Pool` that `Hydrate` populates. Unexported fields never cross the boundary regardless, because `encoding/json` ignores them.

> Not every shared fixture needs `Hydrate` and `Dehydrate`. If the fixture's exported fields are sufficient for test code to work with (a port number, a URL, a token), you can skip them. `Hydrate`/`Dehydrate` are for resources that need to be opened and closed in each process — and they come as a pair: defining only one of the two is a generation error.

## Shared fixture dependencies

Shared fixtures can depend on other shared fixtures, forming a DAG just like package fixtures. A schema migration fixture that depends on a Postgres container:

```go {title="testinfra/fixtures.go"}
type SchemaSharedFixture struct {
    Postgres *PostgresSharedFixture  // depends on Postgres being up
    Version  string
}

func (f *SchemaSharedFixture) BeforeAll(ctx context.Context) error {
    // f.Postgres.conn is live (Postgres.BeforeAll already ran)
    _, err := f.Postgres.Conn().ExecContext(ctx,
        "CREATE TABLE IF NOT EXISTS orders (id TEXT, user_id TEXT, total NUMERIC)")
    if err != nil {
        return err
    }
    f.Version = "v2"
    return nil
}

func (f *SchemaSharedFixture) AfterAll(_ context.Context) error {
    return nil
}
```

gotest resolves these dependencies in topological order. `PostgresSharedFixture.BeforeAll` runs first. When it completes, `SchemaSharedFixture.BeforeAll` runs. Independent fixtures (no dependency between them) set up concurrently. Teardown runs in reverse order. Cyclic dependencies are rejected at resolution time with a clear error message.

Suites that depend on `SchemaSharedFixture` automatically get `PostgresSharedFixture` too — transitive dependencies are included. A suite doesn't need to list every fixture in the chain; the pointer to the leaf fixture is enough. For more composition patterns — referencing rather than embedding, and binding shared fixtures to package-local resources — see [Advanced Go Test Fixtures]({{< ref "/blog/advanced-fixture-patterns" >}}).

## Dispatch timing

Suites are dispatched as soon as their specific shared fixture dependencies are ready. They do not wait for unrelated fixtures. If suite A needs Postgres and suite B needs Redis, A starts running as soon as Postgres is ready, even if Redis is still starting.

```diagram
PostgresSharedFixture.BeforeAll ─── ready ──> pkg/user tests start
                                                    pkg/order tests start
RedisSharedFixture.BeforeAll ────── ready ──> pkg/cache tests start
```

Independent startups can overlap. A dependency between fixtures, limited CPU or a busy container runtime can still put setup on the critical path. Measure time to first test and total run time separately.

## Configuration and timeouts

Shared fixtures support the same configuration pattern as package fixtures, through a `SharedFixtureConfig()` marker method:

```go
func (f *PostgresSharedFixture) SharedFixtureConfig() gotest.FixtureConfig {
    return gotest.ContainerFixtureConfig()  // 5m timeout, 1 retry, 5s delay
}
```

`ContainerFixtureConfig()` is a preset that gives a 5-minute timeout with one retry and a 5-second retry delay — appropriate for infrastructure that might need time to pull an image or start a process. You can also specify values directly:

```go
func (f *PostgresSharedFixture) SharedFixtureConfig() gotest.FixtureConfig {
    return gotest.FixtureConfig{
        Timeout: 2 * time.Minute,
        Retries: 2,
    }
}
```

There is also a project-level timeout, `--setup-timeout`, which sets a wall-clock budget for the entire shared fixture setup phase. The two timeouts run concurrently: the per-fixture timeout governs individual fixtures, and the project-level timeout governs the total. Whichever fires first wins.

## When to use shared fixtures vs. package fixtures

The decision is about scope and cost:

- **Package fixtures** (`*Fixture` suffix) are scoped to the suite that binds them: each suite sets up its own instance. They are simpler: no JSON serialization, no `Hydrate`/`Dehydrate`, no subprocess. Use them when the setup cost is low enough that paying it once per suite is acceptable.
- **Shared fixtures** (`*SharedFixture` suffix) are scoped to the entire test run. Use them when the fixture is expensive (containers, external services, large seed datasets) and needed by more than one suite, in one package or across many.

If in doubt, start with package fixtures. Promote to shared fixtures when the per-suite setup time becomes a problem. The struct pattern is similar enough that the migration is mechanical: rename the suffix, add `Hydrate`/`Dehydrate` for non-serializable fields, and move the struct to a shared package.

## Further reading

For the single-package fundamentals this model builds on, start with [Test Fixtures in Go]({{< ref "/blog/test-fixtures-in-go" >}}). For composition patterns, container-backed fixtures, and per-test isolation, continue with [Advanced Go Test Fixtures]({{< ref "/blog/advanced-fixture-patterns" >}}). And for the exact ordering and cleanup guarantees of every hook, see [Go Test Lifecycle]({{< ref "/blog/go-test-lifecycle" >}}).
