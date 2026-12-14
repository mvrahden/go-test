---
title: "Go Tests as Living Documentation: The Spec View"
date: 2026-07-18
description: "Read a Go suite as a behavior report. Export the results in Markdown or JSON and share the revision that produced them."
tags: ["Workflow"]
keywords: ["tests as documentation", "go living documentation", "go test markdown output", "gotest spec"]
cta_text: "Generate your first spec from your existing tests."
---

Documentation drifts. A README written six months ago describes code that no longer exists. An architecture doc from last quarter names services that have been renamed. Wiki pages go stale the moment they are published.

A run records what passed at one revision. Even a passing test can have an outdated name or a missing assertion.

A useful report names the behavior and identifies the run it came from. Keep that context when you paste a [behavior tree]({{< ref "/blog/readable-tests-with-bdd" >}}) into a pull request.

## From test output to specification

The same tests, two views. First, the standard verbose stream from `gotest ./... -v` (suites run through the `gotest` runner, which emits regular `go test` output):

{{< gotest-output title="gotest ./... -v" >}}
=== RUN   TestCartTestSuite
=== RUN   TestCartTestSuite/TestAddItem
=== RUN   TestCartTestSuite/TestAddItem/the_cart_is_empty
=== RUN   TestCartTestSuite/TestAddItem/the_cart_is_empty/adds_the_item
--- PASS: TestCartTestSuite/TestAddItem/the_cart_is_empty/adds_the_item (0.00s)
=== RUN   TestCartTestSuite/TestAddItem/the_cart_is_empty/sets_quantity_to_1
--- PASS: TestCartTestSuite/TestAddItem/the_cart_is_empty/sets_quantity_to_1 (0.00s)
=== RUN   TestCartTestSuite/TestAddItem/the_item_already_exists
=== RUN   TestCartTestSuite/TestAddItem/the_item_already_exists/increments_the_quantity
--- PASS: TestCartTestSuite/TestAddItem/the_item_already_exists/increments_the_quantity (0.00s)
{{< /gotest-output >}}

Now the same results through `gotest spec`:

{{< spec title="gotest spec ./..." >}}
Cart — 3 passed <span class="t-time">(2ms)</span>
  AddItem <span class="t-time">(2ms)</span>
    when the cart is empty
      <span class="t-pass">✓</span> adds the item
      <span class="t-pass">✓</span> sets quantity to 1
    when the item already exists
      <span class="t-pass">✓</span> increments the quantity
{{< /spec >}}

The second version is something a product manager can read. It describes what the Cart does, under what conditions, with what outcomes. It is not a test report. It is a behavioral specification, generated from tests that the build enforces. To be fair, tools like gotestsum and Ginkgo's reporters already improve the formatting of `go test` output; the spec view differs in that it renders the behavioral hierarchy itself — suite, method, `When`, `It` — rather than a better-formatted stream of test names.

## Three output formats

`gotest spec` supports three output formats, each serving a different purpose.

### Terminal (default)

A color tree with pass/fail/skip icons. This is what you see in the dev loop:

```sh
gotest spec ./...
```

The terminal format is designed for quick visual scanning during development. It answers "what does this package do?" at a glance.

### Markdown

An outline of headings and list items. This is for documentation:

```sh
gotest spec ./... --format=md --output=docs/behavior-spec.md
```

The markdown output is a self-contained document: a header with the counts and where they come from, the rows that need attention, then a heading per module, package and suite over the behaviors:

```md {title="docs/behavior-spec.md"}
# Behavior Specification

4 suites, 28 behaviors: 28 passed.

Runs from 2026-11-09 18:02 to 18:03 UTC · main @ c94f5cd5

## example.com/shop

### cart — 28 passed

#### Cart — 3 passed (2ms)

- **AddItem** (2ms)
  - when the cart is empty
    - PASS adds the item
    - PASS sets quantity to 1
  - when the item already exists
    - PASS increments the quantity
```

This is a file you can commit to your repository, link from your README, or publish to a documentation site. It stays accurate because it is generated from tests that the CI pipeline enforces.

### JSON

Structured data for tooling:

```sh
gotest spec ./... --format=json
```

The JSON output includes full metadata: package names, node kinds (suite, method, block, test), status, duration, focused/excluded flags, and the complete child hierarchy. This is the machine-readable format for building custom reports, dashboards, or integrations.

## A spec without a run: `--static`

Everything above renders results. Since v1.27, `gotest spec --static` renders the same tree straight from source — no run, no event stream:

```sh
gotest spec --static ./...
```

The static view lists suites, methods, and `When`/`It` blocks with no status icons and no durations, because nothing has executed. It answers "what do these tests promise?" where a regular `spec` answers "what did they do?" — useful for reviewing a package's behavioral surface before running anything.

## Post-processing with `--input`

You also don't have to render the spec on the machine that ran the tests. The `--input` flag reads a saved test event stream in `go test -json` format — which `gotest ./... -json` emits for your suites:

```sh
# Save test output in CI
gotest ./... -json > test-output.json

# Generate spec from saved output (on any machine, later)
gotest spec --input=test-output.json --format=md --output=spec.md
```

Or pipe directly:

```sh
gotest ./... -json | gotest spec --input=- --format=md
```

The stream carries a verdict for every package the pattern matched, including those without suites, so even a run with nothing to run renders and exits 0. Patterns that match no package at all are another matter: that run verified nothing, so it exits 2 and writes no stream. The exit code is the stream's: 1 when it carries failures, 2 when a package failed to build or the stream is empty or cut short, which keeps a truncated artifact from rendering as green.

This separation is powerful: run tests on one machine, generate documentation on another. Save test output as a CI artifact, then render specs from it in a post-processing step. The spec generation is fast because it doesn't compile or execute any code — it just transforms JSON into a structured view.

## Embedding specs in project documentation

Once you can generate a markdown spec, you can embed it anywhere.

### In your README

```makefile {title="Makefile"}
spec:
	gotest spec ./... --format=md --output=docs/BEHAVIOR.md
```

Add this to a Makefile or pre-commit hook. The spec file stays in sync with the tests automatically.

### In CI as a build artifact

```yaml {title=".github/workflows/ci.yml"}
- name: Generate behavior spec
  run: gotest spec ./... --format=md --output=behavior-spec.md
- uses: actions/upload-artifact@v4
  with:
    name: behavior-spec
    path: behavior-spec.md
```

Every CI run produces a behavior spec as a downloadable artifact. When a build breaks, the spec shows which behaviors failed — not just which test functions.

### In pull request descriptions

```sh
# Diff the spec to show what behaviors changed
gotest spec ./... --format=md --output=new-spec.md
diff old-spec.md new-spec.md
```

When a PR adds or changes tests, the spec diff shows exactly which behaviors were added, modified, or removed — in plain English. "Added: UserService / Create / email is duplicate / returns ErrDuplicate" is a more useful PR description than a list of changed files.

## The specification as a contract

When tests follow the BDD structure — suite as subject, method as capability, `When` as context, `It` as behavior — the spec output is more than a report. It is a behavioral contract. ([BDD in Go]({{< ref "/blog/what-bdd-means-in-go" >}}) explores why this structure maps so naturally onto Go's type system.)

- **For developers:** the spec lists every behavior the system promises. Adding a feature means adding a behavior. Changing a behavior is visible in the spec diff.
- **For reviewers:** the spec in a PR shows what changed at the behavior level, not just the code level. "Added: UserService / Create / email is duplicate / returns ErrDuplicate" is easier to review than reading test code.
- **For product:** the markdown spec is a living requirements document. If a requirement isn't in the spec, it isn't tested. If it's tested, it's in the spec.

The report uses the labels in the tests. Check those labels against the assertions whenever the requirement changes.

## Structured output for language models

The JSON format from `gotest spec --format=json` contains the full behavioral tree of your project. Feeding this to an LLM gives it a structured understanding of what the system does — not how it's implemented, but what it promises. "UserService / Create / email is valid / creates the user" communicates the system's contract without requiring the model to parse implementation details. This is more compact and more reliable than feeding raw source code.

## Tests that don't document themselves

Not all tests are good documentation. A test named `TestFoo` with no `When`/`It` blocks produces a spec line that says nothing:

{{< spec title="gotest spec" >}}
Foo — 1 passed <span class="t-time">(<1ms)</span>
  <span class="t-pass">✓</span> Foo <span class="t-time">(<1ms)</span>
{{< /spec >}}

The spec view rewards structure. When you invest in clear naming — descriptive suite names, verb-based method names, specific `When`/`It` descriptions — the spec output becomes genuinely useful documentation. When you don't, it reflects that too. The tool is honest.

This creates a feedback loop. Once you see the spec output for the first time, you start writing tests differently. Not because a linter tells you to, but because you can see the result. A vague test name produces a vague spec line. A specific test name produces a specification that someone else can read and understand.

## Keep the revision with the report

Generate Markdown with `go tool gotest spec --format=md` and attach it to the change it describes. Regenerate it after edits. When a behavior disappears, [review the test diff]({{< ref "/blog/review-a-passing-change" >}}) before accepting the new report.

For the development workflow that keeps the spec view in front of you while you code, see [The Inner Loop]({{< ref "/blog/the-inner-loop" >}}). For the full CLI reference, see the [reference docs]({{< ref "/reference" >}}).
