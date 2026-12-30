# Assertions and test helpers

[All guides](README.md) · [Type-Safe Assertions](#type-safe-assertions) · [Data-Driven Tests](#data-driven-tests) · [Testing a Callback](#testing-a-callback) · [Async Assertions](#async-assertions) · [Fake Time](#fake-time) · [Snapshot Testing](#snapshot-testing)

## Type-Safe Assertions

Functional API with compile-time type safety:

```go
// Equality
gotest.Equal(t, expected, actual)            // [V any] — deep equality; cross-type = compile error
gotest.NotEqual(t, expected, actual)         // [V any] — deep inequality
gotest.Same(t, expected, actual)             // [V any] on *V — pointer identity
gotest.NotSame(t, expected, actual)          // [V any] on *V — distinct pointers

// Boolean
gotest.True(t, condition)
gotest.False(t, condition)

// Zero / nil
gotest.Zero(t, value)                        // [V comparable] — value == zero value for type
gotest.NotZero(t, value)                     // [V comparable] — also covers pointer/interface nil
gotest.Nil(t, object)                        // non-comparable nilables (slices, maps, funcs); type-guarded
gotest.NotNil(t, object)

// Errors
gotest.NoError(t, err)
gotest.Error(t, err)                         // err != nil
gotest.ErrorIs(t, err, target)
gotest.ErrorAs[*MyError](t, err)             // returns the matched error
gotest.ErrorContains(t, err, "not found")

// Collections
gotest.Empty(t, object)                      // nil, or len == 0; a pointer is followed; any other type fails the type guard
gotest.NotEmpty(t, object)
gotest.Len(t, collection, 3)
gotest.Contains(t, haystack, needle)         // substring, element, or map key
gotest.NotContains(t, haystack, needle)
gotest.ElementsMatch(t, a, b)               // [V comparable] — same elements, any order
gotest.Subset(t, list, subset)              // [V comparable] — all subset elements in list

// Ordering
gotest.Greater(t, a, b)                      // [V cmp.Ordered]
gotest.GreaterOrEqual(t, a, b)               // [V cmp.Ordered]
gotest.Less(t, a, b)                         // [V cmp.Ordered]
gotest.LessOrEqual(t, a, b)                  // [V cmp.Ordered]

// Numeric
gotest.InDelta(t, 3.14, pi, 0.01)

// Strings & patterns
gotest.Regexp(t, `^start`, str)

// JSON
gotest.JSONEq(t, expected, actual)           // string, []byte, io.Reader, or any marshalable value

// Time
gotest.TimeWithin(t, expected, actual, tol)  // times within tolerance
gotest.TimeIsNow(t, ts, tolerance)           // timestamp ≈ now

// Panics
gotest.Panics(t, func() { ... })             // returns recovered value

// Snapshots
gotest.MatchSnapshot(t, value)               // compares with testdata/__snapshots__/<TestName>.snap

// Failure
gotest.Fail(t, "unreachable")                // immediate unconditional failure

// Async polling
gotest.Eventually(t, 5*time.Second, 100*time.Millisecond, func(poll *gotest.R) { ... })
gotest.Consistently(t, 500*time.Millisecond, 50*time.Millisecond, func(poll *gotest.R) { ... })

// Panic-safe goroutines
wait := gotest.Go(t, func() { ... })         // captures a goroutine panic and re-raises it on the test's goroutine

// Fake time
gotest.Bubble(t, func(bt *gotest.T) { ... }) // runs on testing/synctest's fake clock: an hour of backoff takes no real time
gotest.Settle(bt)                            // waits until every other goroutine in the bubble is blocked
```

Unwrap `(T, error)` or `(T, bool)` pairs in test setup:

```go
conn := gotest.Must(db.Connect(ctx))
val  := gotest.Must(cache.Get(key))
```

All assertions work with `*gotest.T` (suites), `*testing.T` (standalone tests), `*gotest.B` and `*gotest.F` (benchmarks and fuzz targets), and `*gotest.R` (polling callbacks).

A test that passes having made no assertion proves nothing. Every leaf counts its assertions ([Counting assertions](../specs/assertions/spec.md#requirement-counting-assertions)): the spec marks one that passed with none as vacuous ([A pass that asserted nothing](../specs/spec/spec.md#requirement-a-pass-that-asserted-nothing)), the run names it, and `--ci` fails the run ([Passes without an assertion under CI mode](../specs/cli/spec.md#requirement-passes-without-an-assertion-under-ci-mode)). A test that checks by other means says so, and the reason shows beside it ([Declaring how a test asserts](../specs/assertions/spec.md#requirement-declaring-how-a-test-asserts)):

```go
t.AssertsBy("gomock's controller, given t.T(), fails the test")
```

Assertion failures automatically trace back to the test call site — no `t.Helper()` calls needed in helper functions. The failure is located at the line that failed, a helper's included, and the message names the test's call site after it.

## Data-Driven Tests

Iterator API with compile-time type safety (recommended):

```go
func (s *Suite) TestParsing(t *gotest.T) {
    for it, tc := range gotest.Each(t, []struct {
        Desc  string
        Input string
        Want  int
    }{
        {Desc: "single digit", Input: "5", Want: 5},
        {Desc: "negative",     Input: "-3", Want: -3},
    }) {
        gotest.Equal(it, tc.Want, parse(tc.Input))
    }
}
```

Each entry becomes a subtest with its own verdict. A failing assertion on a row's `t` fails the row and the method, and the row and the rows after it still run, so one run reports every failing row. A row that calls `FailNow` or skips ends the method there ([Each rows](../specs/lifecycle/spec.md#requirement-each-rows)); a row that panics after it failed ends its method too, and the suite goes on ([A row that panics](../specs/lifecycle/spec.md#requirement-a-row-that-panics)); a row to pass over uses `continue`. Over a literal table, `gotest spec --declared` lists the rows a stopped row left unrun, as not run.
Uses `Desc` or `Name` field for the test name, falls back to `#0`, `#1`, etc.

## Testing a Callback

For an API that reports through a callback, close a channel from the callback and wait for it in the method, asserting on the test goroutine:

```go
func (s *BusTestSuite) TestDelivery(t *gotest.T) {
    got := make(chan Event, 1)
    s.bus.Subscribe(func(evt Event) { got <- evt })
    s.bus.Publish(Event{Kind: "created"})
    select {
    case evt := <-got:
        gotest.Equal(t, "created", evt.Kind)
    case <-t.Context().Done():
        gotest.Fail(t, "no event delivered")
    }
}
```

For a condition that is polled rather than signalled, use `Eventually`.

## Async Assertions

```go
// Poll until condition is met (or timeout)
gotest.Eventually(t, 5*time.Second, 100*time.Millisecond, func(poll *gotest.R) {
    gotest.Equal(poll, "ready", getStatus())
})

// Assert condition holds for the full duration
gotest.Consistently(t, 500*time.Millisecond, 50*time.Millisecond, func(poll *gotest.R) {
    gotest.True(poll, cache.IsValid())
})
```

Poll callbacks receive a `*gotest.R` — an assertion recorder that captures failures without propagating them to the test runner.
The full assertion library works with `*R` just as it does with `*T` or `*testing.T`.
Failures are collected until the timeout; only the final outcome is reported.

## Fake Time

Code whose verdict depends on the clock (a backoff, a ticker, a TTL, a debounce, a context deadline) runs in a `gotest.Bubble`, on [testing/synctest](https://pkg.go.dev/testing/synctest)'s fake clock: time moves only when every goroutine in the bubble is blocked, so an hour of retries passes at once and the same under any load.

```go
gotest.Bubble(t, func(bt *gotest.T) {
    ctx, cancel := context.WithTimeout(bt.Context(), time.Hour)
    defer cancel()
    go worker.Run(ctx)
    time.Sleep(time.Hour)
    gotest.Settle(bt)                        // the worker has seen the deadline and stopped
    gotest.True(bt, worker.Stopped())
})
```

Assert on `bt`, the callback's T: its assertions count and fail where a method's do, `Eventually` given it polls on the fake clock, and `Settle` makes what other goroutines wrote safe to read. What cannot run in a bubble fails at the call: an `It`, `When` or `Each` inside it, `bt.T().Parallel()`, the method's own `t` ([Bubbles](../specs/assertions/spec.md#requirement-bubbles), [What a bubble refuses](../specs/assertions/spec.md#requirement-what-a-bubble-refuses)). The suite's `Timeout` bounds the real time a bubble takes, never its fake time ([A bubble and the Timeout](../specs/assertions/spec.md#requirement-a-bubble-and-the-timeout)). A child process, real network I/O or a shared fixture cannot be bubbled: their time is the wall clock's.

## Snapshot Testing

```go
func (s *Suite) TestRender(t *gotest.T) {
    gotest.MatchSnapshot(t, render(input))            // auto-named from test
    gotest.MatchSnapshot(t, render(other), "variant") // custom snapshot name
}
```

Snapshots are stored in `testdata/__snapshots__/`.
On first run, the snapshot is created.
On subsequent runs, the output is compared.
Snapshot entries are written in deterministic order and are thread-safe — parallel test methods can use `MatchSnapshot` without coordination.
Update all snapshots with:

```bash
gotest --update-snapshots ./...
```

For snapshots taken in plain `func Test*` tests, which run under `go test`:

```bash
GOTEST_UPDATE_SNAPSHOTS=1 go test ./...
```

Without the generated harness this command finds no suites, so it leaves their snapshots as they are.
