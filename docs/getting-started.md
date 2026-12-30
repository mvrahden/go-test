# Your first gotest project

[All guides](README.md) · [How It Works](#how-it-works) · [What It Costs](#what-it-costs) · [Install](#install) · [Getting Started](#getting-started)

## How It Works

The [behavioral specifications](../specs/README.md) link the runner’s requirements to the tests that check them.

```
you write:          gotest generates:              gotest runs:
                    (in a build overlay)

MySuite struct      gotest_psuite_test.go          one process per suite:
  BeforeAll()   →     func TestMySuite(t)      →     BeforeAll()
  TestFoo()             OpenSuite(hooks)             t.Run("TestFoo", ...)
  AfterAll()            RunMethods(methods)          AfterAll()
```

The generated file is short: a wrapper type and one call each to `gotestruntime.OpenSuite` and `gotestruntime.RunMethods`, with your hooks and methods passed as plain function values. `gotest generate ./...` writes it to disk when you want to read it.
Suites are found by reading the source, and the generated code calls your methods directly: no reflection finds or dispatches a test. Assertions such as `Equal` use `reflect` to compare values.

## What It Costs

| Decision | What changes |
|---|---|
| Local runs and CI | Use [both commands](#install) while both kinds of tests exist. Each writes its own coverage profile. |
| Repeated runs | Go caches builds and gotest caches binaries. [Selected suites execute every time](../specs/cli/spec.md#requirement-every-run-executes-its-tests). Try [watch mode](cli.md#watch-mode) while editing. |
| Setup | Each suite starts its own process, including package initialization and `TestMain`. Use a [shared fixture](isolation.md#fixtures) for a service that should start only once. |
| Editor | Use the [VS Code extension](../vscode-gotest/README.md) for suite discovery. For Delve elsewhere, run `gotest generate ./...`, then `dlv test`, then `gotest clean ./...`. |
| Dependencies | The tool requires Go 1.26+ and adds indirect dependencies to `go.mod`. Test binaries link the gotest runtime and its standard library dependencies. |
| Leaving | Commit what `gotest generate ./...` writes, and `go test` runs the suites without the tool. Keep the library, replace shared fixtures, and update the harness when you add a test: `go test` does not notice one it lacks. |

## Install

For a new module on Go 1.26+, add the CLI as a Go tool. This pins the CLI and runtime together in `go.mod`.

```bash
go get -tool github.com/mvrahden/go-test/cmd/gotest@latest
```

[Write a suite](#step-2-write-a-suite), then run `go tool gotest ./...`. The VS Code extension and GitHub Action can use the same pin.

### Compatibility and upgrades

For an existing module, check its pin with `go list -m github.com/mvrahden/go-test`. Use that version in place of `@latest` when adding the tool. A global CLI can drift from your runtime.

The v1.45 CLI requires the gotest runtime at v1.45.0 or newer. The v1.45 VS Code extension requires the same CLI minimum. To upgrade the CLI and runtime together, run `go get -tool github.com/mvrahden/go-test/cmd/gotest@v1.45.0`.

Review [release notes](https://github.com/mvrahden/go-test/releases) and [version differences](../skills/writing-gotest-tests/reference/versions.md) before upgrading. Minor releases can introduce stricter checks or change reported counts. Check scripts that consume results as well as tests.

`@latest` can raise your module's Go version. Check a candidate with `go list -m -f '{{.GoVersion}}' github.com/mvrahden/go-test@<version>`. Try the upgrade on a branch, run both commands below and review the module diff before merging. See [runtime compatibility](../specs/lifecycle/spec.md#requirement-a-suite-under-a-cli-older-than-its-runtime) if versions disagree.

The examples below write `gotest` for brevity; with the tool directive, read `go tool gotest`. The VS Code extension and the GitHub action run the same CLI your `go.mod` selects.

Run both commands in a mixed module.

```sh
go test ./...
go tool gotest ./...
```

Without the generated harness, `go test` finds no suites: it can report `[no tests to run]` and exit successfully. gotest reports the ordinary tests it passed over on stderr. Check CI, editor tasks and pre-commit hooks for missing commands.

## Getting Started

Start with the library for ordinary tests, or [skip to a suite](#step-2-write-a-suite) for lifecycle hooks and process isolation.

### Step 1: Use the Library in the Tests You Have

`pkg/gotest` is an ordinary library. In a plain `func Test*`, under plain `go test`, it gives you the assertions, `When`/`It` nesting, table rows, polling and snapshots:

```go
// price_test.go
package price

import (
    "testing"

    "github.com/mvrahden/go-test/pkg/gotest"
)

func TestTotal(t *testing.T) {
    gt := gotest.NewT(t)

    gt.When("the cart is empty", func(w *gotest.T) {
        w.It("totals zero", func(it *gotest.T) {
            gotest.Equal(it, 0, Total(nil))
        })
    })

    for it, tc := range gotest.Each(gt, []struct {
        Desc  string
        Items []int
        Want  int
    }{
        {Desc: "one item", Items: []int{5}, Want: 5},
        {Desc: "two items", Items: []int{5, 7}, Want: 12},
    }) {
        gotest.Equal(it, tc.Want, Total(tc.Items))
    }
}
```

```bash
go get github.com/mvrahden/go-test
go test ./...
```

Assertions take the `*testing.T` directly as well (`gotest.Equal(t, want, got)`), and a failure inside a helper names the helper's line and the test's without `t.Helper()`. The same tests render as a specification from their event stream, once the CLI is declared as a tool ([Install](#install)): `go test -json ./... | go tool gotest spec --input=-`.

This step changes nothing about how your tests run. Take the next one when you want lifecycle hooks, fixtures or a process per suite.

### Step 2: Write a Suite

A suite is a struct whose name ends in `TestSuite`. `go tool gotest` ([Install](#install)) generates the `func Test*` that runs it. Without that harness `go test` does not see the suite.

```go
// user_service_suite_test.go
package user

import "github.com/mvrahden/go-test/pkg/gotest"

type UserServiceTestSuite struct {
    svc *UserService
}

func (s *UserServiceTestSuite) BeforeEach(t *gotest.T) {
    s.svc = NewUserService()
}

func (s *UserServiceTestSuite) TestCreate(t *gotest.T) {
    t.It("creates a user with valid input", func(it *gotest.T) {
        err := s.svc.Create("alice@example.com")
        gotest.NoError(it, err)
    })

    t.When("email already exists", func(w *gotest.T) {
        err := s.svc.Create("bob@example.com")
        gotest.NoError(w, err)

        w.It("returns ErrDuplicate", func(it *gotest.T) {
            err := s.svc.Create("bob@example.com")
            gotest.ErrorIs(it, err, ErrDuplicate)
        })
    })
}
```

```go
// user.go
package user

import "errors"

// ErrDuplicate reports an email that is already registered.
var ErrDuplicate = errors.New("duplicate user")

// UserService registers users by email.
type UserService struct{ users map[string]bool }

// NewUserService returns an empty service.
func NewUserService() *UserService { return &UserService{users: map[string]bool{}} }

// Create registers an email once.
func (u *UserService) Create(email string) error {
    if u.users[email] {
        return ErrDuplicate
    }
    u.users[email] = true
    return nil
}
```

Run:

```bash
gotest ./... -v
```

Standard `go test` output:

```
=== RUN   TestUserServiceTestSuite
=== RUN   TestUserServiceTestSuite/TestCreate
=== RUN   TestUserServiceTestSuite/TestCreate/creates_a_user_with_valid_input
=== RUN   TestUserServiceTestSuite/TestCreate/email_already_exists
=== RUN   TestUserServiceTestSuite/TestCreate/email_already_exists/returns_ErrDuplicate
--- PASS: TestUserServiceTestSuite (0.00s)
    --- PASS: TestUserServiceTestSuite/TestCreate (0.00s)
        --- PASS: TestUserServiceTestSuite/TestCreate/creates_a_user_with_valid_input (0.00s)
        --- PASS: TestUserServiceTestSuite/TestCreate/email_already_exists (0.00s)
            --- PASS: TestUserServiceTestSuite/TestCreate/email_already_exists/returns_ErrDuplicate (0.00s)
PASS
```

The same suites render as a behavioral specification:

```bash
gotest spec ./pkg/user
```

```
=== pkg/user — 2 passed ===

UserService — 2 passed (1ms)
  Create (<1ms)
    ✓ creates a user with valid input
    when email already exists
      ✓ returns ErrDuplicate
Suite scope complete

1 suite, 2 behaviors: 2 passed
```

No generated code leaks into your workflow.
`gotest` creates it before tests run - invisible to the project's filetree.

### Step 3: Share Setup With a Fixture

Setup that several suites need goes into a fixture: a struct ending in `Fixture` for one suite at a time, `SharedFixture` for one instance across packages. [Fixtures](isolation.md#fixtures) describes both, and [`examples/sharedfixture`](../examples/sharedfixture) is a shared fixture two packages bind, runnable as it stands.
