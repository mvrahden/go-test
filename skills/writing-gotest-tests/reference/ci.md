# CI integration

**Integrate into the existing flow — never add an isolated workflow.**
Before writing anything, inspect `.github/workflows/` and the repo's build
entrypoints (Makefile, Taskfile, scripts): if a test/quality workflow
already exists, add the gotest steps THERE, in that flow's idiom (if the
workflow drives everything through `make check`, extend the make target,
not the workflow). Create a new workflow file only when the repo has none.

A complete CI run for a project with BOTH kinds of tests needs THREE steps
— the Two Runners plus lint. A workflow running only `go test ./...`
silently drops every suite test from CI, and nobody notices because the
run stays green:

```yaml
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version-file: go.mod
      - name: Stdlib tests
        run: go test ./... -race
      - name: Suites
        uses: mvrahden/go-test@v1
        with:
          packages: "./..."
          race: "true"
      - name: Lint
        run: go tool gotest lint ./...
```

- When the lint step would be red from its first run only because of
  tests not yet migrated (`stdlib-test` and `testify` findings), keep
  the step and make it pass on purpose: a `//nolint:stdlib-test,testify
  // <reason>` trailing the `package` line of each such file (the rules
  stay live for every other file), or those two migration rules in
  `.gotest.yml` `lint.skip`. Say which in your report; never leave the
  lint step out to keep CI green.

- The action's `version` input defaults to `gomod`: the CLI version is
  resolved from the consumer's go.mod — the same skew-free property as the
  tool directive. The action builds that CLI once per job; without a
  declared tool it resolves the CLI's dependencies in a copy of go.mod, so
  the checkout's go.sum stays as committed. Other inputs: `packages`, `race`, `coverage`,
  `min-coverage`, `flags` (`--double-dash` style), `go-test-flags`
  (`-single-dash` style), `badge` (+ `badge-branch`, default `ci/badges`).
  The action adds a failure-focused summary, GitHub annotations, and
  coverage reporting on top of the plain CLI run.
- The action follows its `uses:` ref, not the pinned CLI:
  `mvrahden/go-test@v1` is always the newest action. It splits `packages`,
  `flags` and `go-test-flags` on every line and exits 2 on quotes.
- **Coverage badge:** `badge: true` makes gotest render `coverage.svg` and
  the action commit it to the `badge-branch` of the consumer's own repo —
  from the default branch only, never from a PR — so the job needs
  `permissions: contents: write`. Embed it as
  `https://raw.githubusercontent.com/<owner>/<repo>/ci/badges/coverage.svg`.
  The badge needs no shields.io, gist or token setup — do not add any.
- **v1.29+ bench inputs:** `bench: true` runs `gotest bench --spec --json`
  after the tests. The `flags` input is forwarded to it, which is where a
  `-benchtime=1x` smoke run goes. `gotest bench` accepts only its own
  flags (`--timeout`, `--setup-timeout`, `--no-cache`, `--debug`,
  `--spec`, `--no-color`, `--save`, `--against`, `--gate`, `--json`,
  `--control`), so
  any other gotest flag in `flags` — `--parallel`, `--ci`, `--min`,
  `--update-snapshots`, `--compile-parallel` — breaks this step (exit 2).
  Go test flags (`-benchtime`, `-count`) pass.
  `bench-baseline` compares (`--against`),
  `bench-gate` fails on regressions above the percentage, and `bench-save`
  writes a baseline: a path, or an explicit empty string for
  `bench.baseline` from `.gotest.yml`; the `false` default saves nothing.
  Outputs: `bench-report` (path to the `--json` report file) and
  `bench-breached-keys` (comma-joined gate offenders). README.md's input
  and output tables are canonical and drift-guarded.
- **v1.29+ fuzz inputs:** `fuzz: true` runs `gotest fuzz` over the same
  packages after the tests, for `fuzz-for` (default: the CLI's own
  minute). The session's table lands in the step summary. A new crasher
  fails the step; its corpus file stays in the checkout and is listed in
  the `fuzz-crashers` output, for an upload-artifact step or
  `gotest fuzz promote` in the same job (v1.36.1+: promote takes only the
  crashers the latest session in that job's gotest cache wrote; a
  downloaded crasher is written as a typed `f.Add` seed by hand). Seed replay needs no input, since every ordinary
  run already replays seeds. The step carries Go's fuzz cache between
  runs by default, so sessions compound; `fuzz-cache: false` opts out.
  setup-go's build cache alone would not carry it: that cache is never
  re-saved on a key hit.
- **v1.42+ audit and attestation inputs:** with `audit: auto` the action
  runs `gotest audit` against a pull request's base after the tests (`true`
  also audits a push against `github.event.before`; the default `false`
  never), with the run's stream and coverage as evidence, and appends it to
  the step summary. It only reports unless `audit-fail-on` names classes.
  Experimental, so build no gate on them: `audit-mutate: 5m` adds
  `--mutate` within that budget, and `attest: true` attests the run with
  the in-toto test-result predicate through `actions/attest`; the job must
  grant `id-token: write` and `attestations: write`, or the attestation is
  skipped with a summary line. Do not add a separate audit or attest step.
- **[Automatic suite review](https://github.com/mvrahden/go-test/blob/main/docs/github-action.md#comparing-runs)**
  is opt-in. Check that the selected Action declares `audit-baseline` and
  the pinned CLI supports both export and discovery (see `versions.md`).
  Enable it only if repository readers may see package and test names.
  Run the same workflow on default-branch pushes and pull requests. Add
  these inputs to the existing suite step for a Linux race job.

  ```yaml
  with:
    audit: auto
    audit-baseline: linux-race
    race: true
  ```

  Give each matrix combination a stable, distinct key (1–64 letters,
  digits, dots, underscores or hyphens). Match toolchains, flags and
  packages across events. Grant the job `contents: read` and `actions: read`
  and ensure `gh` is available. The Action saves a compact file for 14 days
  and looks up a successful push of the exact PR base SHA in this workflow.
  It reuses the PR's test stream. A missing or incompatible artifact,
  insufficient permissions or mutation testing leaves automatic comparison
  unavailable. Check the step summary before drawing conclusions.

  If the workflow already downloads a trusted full event stream for that
  base, supply its path via `audit-base-evidence`. This overrides lookup.
  Keep the comparison advisory and avoid a second suite run.
- **v1.43+ scenarios input:** `scenarios: true` runs `gotest scenarios`
  over the same packages after the tests, judged by the run's stream, and
  appends its table per capability to the step summary. It only reports
  unless `scenarios-fail-on` names statuses (e.g. `unbound,failing`); a
  module without a spec file is skipped with a summary line. Do not add a
  separate scenarios step.
- CI environments auto-arm `--ci` (`CI` set to anything but a false spelling, or `GOTEST_CI` set to a true one; v1.42+ refuses a `GOTEST_CI` that is neither with exit 2):
  committed `F_` focus prefixes FAIL the run, a test that passed without
  an assertion fails it (v1.42+, in every output mode), and a missing
  snapshot baseline fails
  instead of being created. `--update-snapshots` still
  rewrites baselines there, so never pass it in CI. Opt out with
  `GOTEST_CI=0`.
- **Coexisting with golangci-lint:** there is NO golangci-lint plugin for
  gotest's rules — do not attempt to build or wire one. Run
  `go tool gotest lint` as its own step next to the project's existing
  linter; configure gotest rule skips in `.gotest.yml` (`lint:` /
  `skip: [rule-ids]`), never in `.golangci.yml`.
- Inside GitHub Actions the lint step auto-arms `--github`
  (`GITHUB_ACTIONS=true`): findings surface as inline PR annotations
  (`::error` lines) and a step-summary table INSTEAD of the plain output.
  `-json` runs ignore it (and `-fix` runs below v1.33). No workflow changes needed; exit
  codes are unchanged.
- **v1.27+:** `Exclusive` suites run as a serial tail after the parallel
  bulk, so CI wall-clock time grows by the SUM of exclusive suite
  durations — keep the exclusive set small and its suites short. Under
  `-race`/`-msan`/`-asan` the dispatch and compile concurrency defaults
  are additionally auto-halved (instrumented code costs ≥2× CPU per
  instruction stream); an explicit width always wins — set
  `parallel:` in `.gotest.yml` when a CI runner's shape is known and the
  halved default wastes it (the action's `flags` input also reaches
  `gotest bench`, which rejects `--parallel`; `gotest bench` ignores the
  `.gotest.yml` width and always runs serially).
- **v1.36+:** suites in an `ExclusiveGroup` run after the rest of the run,
  apart from it. Split them into a CI job of their own with
  `--group=<name>` there and `--skip-group=<name>` in the main job
  (`config.md`); a name no suite declares exits 2.
- **Stops:** on Linux and macOS runners a cancelled or timed-out job stops
  the v1.37+ action's run as Ctrl-C does: the suites tear down, the summary
  and events file are written. Elsewhere no shell may hold the signal back:
  `exec go tool gotest ...` in a container entrypoint or a bash/sh CI step
  (`go run` passes no signal on), `docker run --init` with no shell after
  the init, `command:` as an argument list in Kubernetes. A custom step
  also sets `--timeout` below the job's limit and uploads its
  `--events-file` from a step with `if: always()`. v1.37+ also stops on
  SIGHUP (not under `nohup`) and, on Windows, on the console closing.

## gotest-exclusive projects: drop the stdlib step

If `go tool gotest ./...` prints NO "note: … stdlib test(s) … not run"
lines, the project runs exclusively on gotest suites — the `go test ./...`
step tests nothing and should be omitted: CI is the action + lint steps
only. On v1.26.0+ it is safe because both remaining steps prove the
tree: a package that fails to compile fails the run AND fails lint (which
refuses to lint what it cannot analyze), and the `stdlib-test` rule fails
the build if someone later adds a stdlib `TestXxx`. It does not flag a
stdlib `Benchmark`, `Fuzz` or `Example` function: one of those added
later shows only in that runner note, so the change that adds one must
bring back the `go test ./...` step. From v1.29.1 the census adds a third
proof: a green `summary`, `spec` or `-json` run exits 2 when a declared method produced no verdict,
so a harness that drops a test cannot pass either. gotest's own repository
runs this way. On **v1.25.x it is NOT safe**: there a compile-broken package
can pass both the run (exit 0, streaming) and lint (analysis silently
skipped) — keep the `go test ./...` step on v1.25.x, it is the only
compile gate. Two corollaries:

- Do not ADD stdlib tests to a gotest-exclusive project to satisfy the
  three-step shape — the shape follows the tests, not the other way round.
- If stdlib tests later become intentional (marked
  `//nolint:stdlib-test // <reason>`), reintroduce the `go test ./...` step in the
  same change.
