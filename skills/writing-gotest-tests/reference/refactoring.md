# Restructuring ladder (the blue phase)

Safety invariants live in SKILL.md and are non-negotiable. Order the work
so structure settles before names (renaming first means renaming twice):

1. **Cohesion & consolidation** — split suites whose name needs "And" or
   that mix subjects (a suite per production unit reads best in the spec
   view); merge trivial one-test suites orbiting one subject. Same
   assertions over different data → `gotest.Each` table with `Desc` fields,
   OR `t.When`/`t.It` blocks when each variant deserves its own clause
   (both render well). Divergent per-row assertion logic → separate tests.
2. **Lifecycle hoisting** — repeated setup → `BeforeEach`; teardown out of
   `defer` into `AfterEach` (also verifies the teardown's own error);
   expensive read-only state → write-once `BeforeAll`. Goroutine-owning
   resources belong in suite fields (the returned context in a parallel
   suite) so `AfterEach` stops them even when an
   assertion aborts the test mid-way.
3. **Fixture extraction** — near-identical `BeforeAll`s across suites → a
   `*Fixture`, which removes the duplicated code but still sets up once
   per suite; setup that must run once for several suites or packages → a
   shared fixture; split god-fixtures (see `fixtures.md`).
4. **Parallelization** — the payoff of 2+3, and part of EVERY improvement
   pass (observed: agents skip it unprompted). Recipe and preconditions in
   SKILL.md rule 4; residue that cannot isolate (Setenv, shared writes)
   moves to a small sequential sibling suite.
5. **Spec-language pass** — subject-named suites; behavior-shaped method
   names; one behavior per `It` clause. The renderer strips
   `Test`/`TestSuite` affixes and shows the rest verbatim (no camel-case
   splitting) — sentence-level prose lives in `It`/`When`/`Desc` strings.
   `When` strings are bare conditions (the spec prefixes "when"), `It`
   strings bare behaviors (the glyph plays "it") — SKILL.md rule 8.
   Judge the result by rendering `gotest spec` ONCE at the end (it runs the
   full pipeline) or replay the invariant capture via `spec --input`.
6. **Hygiene** — delete default-restating `SuiteConfig` markers, including
   a bare `return gotest.DefaultSuiteConfig()`, unless a test there must be
   failed at 30s even when it ignores its context (deleting drops that
   verdict, not the context bound — see `config.md`); sized
   timeouts (`IntegrationSuiteConfig` for integration suites); no
   `F_`/`X_` survivors; sleep+assert → `Eventually`; assert behavior, not
   unexported internals.

Smells → moves: setup×2 → BeforeEach · defer teardown → AfterEach · twin
BeforeAlls → Fixture · setup that must run once → shared fixture · same
asserts/diff data → Each or When/It · numbered names (Test1/Test2) →
behavior names · isolated sequential suite → Parallel · sleep+assert →
Eventually · "And"-named suite → split · per-implementation suite copies →
contract suite via scaffold · default-restating config → delete marker.

## Review the cases that ran

Use the two captures from SKILL.md. Record `base=$(git rev-parse HEAD)`
before editing a clean checkout. Use the same gotest and Go versions,
platform, packages, build flags and `-short` setting on both sides.
Use complete passing runs without filters, repetitions or `--changed`.

If `go tool gotest help audit` lists `--baseline`, start with
`go tool gotest audit --base="$base" -race ./...`. It checks this
checkout's history for the exact base and the latest applicable head.
For a base exported elsewhere, add `--baseline="$runs/base.baseline"`.
If discovery is unavailable or the history expired, verify the streams'
revisions and scope. On v1.44+ compare the saved gotest runs directly.

```sh
go tool gotest audit --base="$base" -race ./... \
  --base-evidence="$runs/before.jsonl" --evidence="$runs/after.jsonl"
```

Read the [review](https://github.com/mvrahden/go-test/blob/main/docs/suite-review.md)
before running anything else. If evidence is stale or incomplete, say
which side is missing and keep the source findings. Only collect fresh
evidence if the decision needs it. Replay the head with
`go tool gotest spec --input="$runs/after.jsonl"` to check the wording.

- For a missing case, check planned renames, moves and data changes.
  Find the assertion that still protects the same behavior.
- For a helper edit, inspect the arguments at its possible callers. Even
  equal counts can hide a weaker check. A measured drop can come from
  different inputs or a different branch. Trace the affected case.
- These observations are advisory. Report the behavior at risk and the
  evidence for it. A count alone cannot establish a regression.

### Reviewing in VS Code

With a compatible extension and CLI, select the head run in **Runs** and
check the base revision in **Change**. Open **Full audit** for the CLI's
JSON if a comparison is missing. **Choose base run…** overrides discovery
with a trusted event stream or compact `.baseline` file. **Remove base run**
restores automatic selection. **Disable automatic baseline** and **Use
automatic baseline** apply to this folder for the current session.
