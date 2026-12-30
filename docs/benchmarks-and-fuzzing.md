# Benchmarks and fuzz targets

[All guides](README.md) · [Benchmarking](#benchmarking) · [Fuzzing](#fuzzing)

## Benchmarking

Benchmark methods share a suite and its lifecycle with tests. Use `gotest bench` to run them. The [LRU cache example](../examples/benchmarking/README.md) shows how to measure a baseline and check for a slowdown.

### Authoring

```go
type ParserTestSuite struct {
    p *Parser
}

func (s *ParserTestSuite) BeforeEach(t *gotest.T) { s.p = NewParser() }

func (s *ParserTestSuite) BenchmarkParse(b *gotest.B) {
    doc := loadTestdata("large.json")
    for b.Loop() {
        s.p.Parse(doc)
    }
}
```

`Benchmark*` methods take `*gotest.B` (or `*testing.B`) and honor the same `F_`/`X_` focus/exclude prefixes as test methods.
`BeforeEach`/`AfterEach` run once per benchmark method, outside the timing window — the generated wrapper stops the timer before `BeforeEach`, starts and resets it right before your method runs, and stops it again before `AfterEach`, which runs even when the benchmark fails or panics.
Use `b.Loop()` (Go 1.24+) rather than `b.N` — it excludes setup before the loop from timing automatically.

The suite must be named `*TestSuite`, even if it only has benchmarks — a struct without that suffix is no suite, and gotest refuses the run when a test file declares `Benchmark*` methods taking `*gotest.B` on it that no test file calls ([Cases no run reaches](../specs/discovery/spec.md#requirement-cases-no-run-reaches)).
Benchmarks can't coexist with a returning `BeforeEach` (its context type can't thread through `*gotest.B`), and every lifecycle hook on a benchmark suite must take `*gotest.T`, not `*testing.T`.
Fixture-bound suites work — fixtures hydrate before benchmarks run — but a fixture with `BeforeEach`/`AfterEach` bound to a suite that has `Benchmark*` methods is rejected at generation time: per-method fixture hooks aren't supported for benchmarks.

### Running

```bash
gotest bench ./...                                        # all benchmarks
gotest bench ./pkg/parser -run Parser                     # suites whose name matches
gotest bench ./pkg/parser -bench Parser                   # the same, via -bench
gotest bench ./pkg/parser -bench 'ParserTestSuite/Parse'  # one suite's methods matching Parse
```

`gotest ./...` never runs benchmarks — use `gotest bench` explicitly.

Benchmark suites run serially, one suite process at a time.
Running benchmarks concurrently makes their timing numbers meaningless — the runner disables streaming and compiles everything up front so `go test -c` never competes with a running benchmark for CPU.
A fresh process per suite is also a methodological win, not just an implementation detail: GC pressure from one benchmark can't pollute another's numbers.

`-test.benchmem` is on by default — every benchmark line reports `B/op`/`allocs/op` alongside `ns/op`.
`-benchtime` and `-count` are forwarded to `go test` unchanged.
`-coverprofile` works; `--min` (coverage gate) isn't available in bench mode.
`-run` and `-bench` both filter which suites run, both matched against each suite's `Benchmark<SuiteName>` wrapper function by the first slash segment of each alternative, as go test matches a top-level name; `-skip` drops a suite whose wrapper it skips whole, as go test does. A plain `-bench Parse` therefore selects suites, not methods; later segments select the methods inside a suite's wrapper (`-bench 'ParserTestSuite/BenchmarkParse'`).
Given both, a suite must match both to run (AND semantics).
`-run Test<Suite>`-style values match nothing in bench mode — filter by the suite name itself, not the `Test` prefix.

With no matching benchmarks, `gotest bench` prints `no benchmarks found` and exits 0; patterns that match no package at all exit 2, as in every run mode.

### Spec view

```bash
gotest bench --spec ./examples/notification -benchtime=10x
```

```
=== examples/notification ===

BenchmarkNotificationDispatchBench (<1ms)
  ✓ Dispatch  1103 ns/op · 569 B/op · 2 allocs/op

1 suite, 1 benchmark
```

Each line reports `ns/op`, `B/op`, and `allocs/op` — the same numbers `go test -bench` prints, rendered as a spec.

## Fuzzing

Fuzz methods share a suite with tests. Use `gotest fuzz` to run them. Follow the [wire protocol example](../examples/fuzzing/README.md) to turn a crash into a regression test.

### Authoring

```go
type ParserTestSuite struct {
    p *Parser
}

func (s *ParserTestSuite) BeforeEach(t *gotest.T) { s.p = NewParser() }

func (s *ParserTestSuite) FuzzParse(f *gotest.F) {
    f.Add(`{"a":1}`)
    f.Fuzz(func(t *gotest.T, input string) {
        doc, err := s.p.Parse(input)
        if err != nil {
            return // rejecting invalid input is fine
        }
        out, err := doc.Marshal()
        gotest.NoError(t, err)
        gotest.JSONEq(t, input, out)
    })
}
```

A fuzz method takes `*gotest.F` and calls `f.Fuzz` with a callback whose first parameter is `*gotest.T`; any number of fuzzed arguments follow, exactly as with `(*testing.F).Fuzz`.
`f.Add(...)` registers seeds, and the `F_`/`X_` prefixes focus and exclude fuzz methods like tests.
The suite's `BeforeEach` and `AfterEach` run around every single execution, seeds included, not once per target, so each execution starts from fresh state.
They pair as a test method's do: a failing or panicking `BeforeEach` still runs its `AfterEach` ([Execution hooks pair](../specs/fuzz/spec.md#requirement-execution-hooks-pair)).

Because `f.Fuzz` takes `any`, the callback's shape is checked when gotest generates, and the message names the method:

- the callback must take a leading `*gotest.T` and return nothing;
- `f.Fuzz` may be called once per method;
- `*testing.F` is rejected, since the per-execution lifecycle needs `gotest.F`.

The suite-shape rules match benchmarks, with fuzz-specific messages: a returning `BeforeEach` is rejected (move fuzz targets to a dedicated suite), every lifecycle hook must take `*gotest.T`, and a fixture with `BeforeEach`/`AfterEach` cannot bind to a fuzzing suite (per-execution fixture hooks are not supported).

Each `Fuzz*` method becomes one top-level function named `Fuzz<SuiteIdentifier>_<MethodName>`, e.g. `FuzzParserTestSuite_FuzzParse`, because Go's fuzzing engine targets one `FuzzX` symbol per run.

### Running

```bash
gotest fuzz ./...                     # one minute, shared across all targets
gotest fuzz --for=5m ./...            # about five minutes across all targets
gotest fuzz --for=1m --jobs=2 ./...   # two targets at a time
gotest fuzz --target=FuzzParserTestSuite_FuzzParse ./pkg/parser
```

`gotest ./...` replays every seed as an ordinary subtest; `gotest fuzz` searches for new inputs under a time budget and exits 1 when it finds a crasher. Struct arguments, seed harvesting, the session budget, triage and promote, and what plain `go test` does not see are in [docs/fuzzing.md](fuzzing.md).
