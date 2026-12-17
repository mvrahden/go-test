# cart — Shopping Cart Operations

## Review a passing change

From the repository root, run `sh examples/cart/review.sh` with Go 1.26+, Git and a POSIX shell. The script clones your local HEAD into a temporary directory, runs the CLI from that tree and removes the clone on exit. Uncommitted edits stay out of the demo. The script disables automatic CI and agent output in the clone so you can see the passing run and its warning. Go may need to download build dependencies.

1. Find **sums the total across items** in the specification. An apple costs $1.50 and bread costs $3.
2. Read the diff. One edit deletes the $4.50 check. Another replaces an exact $3 line total with a check that accepts zero.
3. Compare the passing run with the audit. **Vacuous** marks the behavior that made no assertion. **Changed** includes the looser check, whose assertion count stayed at one.
4. Read the exit status separately. The default audit reports findings and can still pass. Use `--fail-on` to choose which audit findings block a change. A suite run with `--ci` rejects the empty check.

For your own gotest suites, run `go tool gotest audit --base=HEAD --run` before committing. For committed work choose the branch point instead of HEAD.

## Structure

- **cart.go** — Cart with catalog pricing, quantity tracking, and discount logic
- **suite_test.go** — `ShoppingCartTestSuite` (parallel, returning `BeforeEach`) with 9 test methods
- **suite_ext_test.go** — `ShoppingCartTestSuite` (external package variant, same shape)

## Features

`Equal` · `Contains` · `Empty` · `InDelta` · `GreaterOrEqual` · `ErrorIs` · `NoError` · `Len` · `SuiteConfig` with `Parallel` · returning `BeforeEach`
