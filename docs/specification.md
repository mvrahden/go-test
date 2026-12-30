# Specifications and scenarios

[All guides](README.md) · [BDD Vocabulary](#bdd-vocabulary) · [Behavior Specification](#behavior-specification) · [Scenarios from OpenSpec](#scenarios-from-openspec)

Tests are structured as behavioral specifications using BDD vocabulary.
`gotest spec` renders the structure as readable documentation — in the terminal, as markdown, or as structured JSON for CI reports, AI conversations, and documentation pipelines.

## BDD Vocabulary

```go
func (s *Suite) TestCreate(t *gotest.T) {
    t.When("input is valid", func(w *gotest.T) {
        w.It("creates the record", func(it *gotest.T) {
            // ...
        })
    })
}
```

`When` groups context.
`It` specifies behavior.
Both map to `t.Run` under the hood.
Write the condition, not the connective: the spec renders `When("input is valid")` as *when input is valid*, and the ✓ glyph plays the role of "it".

## Behavior Specification

View test suites as a readable behavioral specification:

```bash
gotest spec ./pkg/user -v
```

```
=== pkg/user — 4 passed, 1 skipped ===

UserService — 4 passed, 1 skipped (<1ms)
  Create (<1ms)
    when email is valid
      ✓ creates the user
      ✓ sends a welcome email
    when email already exists
      ✓ returns ErrDuplicate
  Delete (<1ms)
    ✓ soft-deletes the user
    – hard-deletes after 30 days — SKIPPED: needs a clock

1 suite, 5 behaviors: 4 passed, 1 skipped
```

A skipped row carries the reason its skip gave ([Why a row was skipped](../specs/spec/spec.md#requirement-why-a-row-was-skipped)).
Suite and method lines show their duration however short; a behavior or a group shows its own once it reaches a second, and a row without a verdict shows none ([A terminal report a person reads](../specs/spec/spec.md#requirement-a-terminal-report-a-person-reads)). A duration is the wall clock the row occupied, never the sum of the rows beneath it — so a row that exceeds its children is time it held itself, and one that falls short of their total is children that overlapped.
Under `-count` each run of a suite is listed as a suite of its own, marked with its run ([A suite run more than once](../specs/spec/spec.md#requirement-a-suite-run-more-than-once)).

Generate a markdown specification document ([A report a person reads](../specs/spec/spec.md#requirement-a-report-a-person-reads)):

```bash
gotest spec ./... --format=md --output=docs/behavior-spec.md
```

Render the spec view instead of the default output (also works in watch mode):

```bash
gotest ./... -v --spec
```

Read the spec without running it. `--static` builds the tree from the source, so nothing carries a verdict or a duration. Where a method's behaviors depend on runtime values — a `When` behind a condition, an `Each` over a table that is not a literal — the node says so and the detail goes to stderr, because a partial spec that presents itself as whole is worse than none:

```bash
gotest spec ./... --static
gotest spec ./... --static --format=md --output=docs/behavior-spec.md
```

Lay a run's verdicts over that specification with `--declared`, the run's own or, with `--input`, a saved one's: every behavior the source declares is listed, and what the run did not report shows without a verdict and is counted as not run ([The declared specification under a run's verdicts](../specs/spec/spec.md#requirement-the-declared-specification-under-a-runs-verdicts)). `--hide=pass` (or `fail`, `skip`, `none`, comma-separated) leaves rows out of the rendering and none out of the counts ([Hiding rows by status](../specs/spec/spec.md#requirement-hiding-rows-by-status)):

```bash
gotest spec --declared ./...
gotest spec --input=events.json --declared ./...
gotest spec --input=events.json --hide=pass
```

## Scenarios from OpenSpec

A repository that states its behavior as [OpenSpec](https://github.com/Fission-AI/OpenSpec) scenarios binds them to its suites by text: a scenario's WHEN is a `When`'s label and each of its THEN and AND clauses an `It`'s label directly under it, with no marker in the test and no file to commit. `gotest scenarios` reads `specs/` and `openspec/specs/`, reports every scenario no suite states and every clause two tests could claim, and with `--verify` or a saved stream judges each bound scenario verified, failing, not run or vacuous ([Binding by text](../specs/scenarios/spec.md#requirement-binding-by-text), [Ambiguity](../specs/scenarios/spec.md#requirement-ambiguity), [Evidence](../specs/scenarios/spec.md#requirement-evidence)); `--check-fresh` beside a saved stream tells which of those verdicts the tree has moved past since the run ([Evidence older than the tree](../specs/scenarios/spec.md#requirement-evidence-older-than-the-tree)):

A scenario whose test sits behind a build tag, for another platform or for `-race` is named with the file and what the build lacks, without running it ([Tests this build leaves out](../specs/scenarios/spec.md#requirement-tests-this-build-leaves-out)).

```bash
gotest scenarios                          # which scenarios the suites state, read from source
gotest scenarios --verify --format=md     # run what is bound; a table per capability for a pull request
gotest scenarios --input=events.json --fail-on=unbound,failing,ambiguous
gotest scenarios --input=events.json --check-fresh --fail-on=failing,stale
```
