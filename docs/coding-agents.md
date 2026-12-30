# Coding agents

[All guides](README.md) · [Install the skill](#install-the-skill) · [Agent output](#agent-output) · [Agents gotest recognises](#agents-gotest-recognises)

## Install the skill

The repository ships a skill that teaches a coding agent to write suites the way gotest expects: lifecycle hooks instead of `defer`, polling instead of `time.Sleep`, the parallel recipe, condition-only `When` labels, and the version differences between releases.
It is written in the open [Agent Skills](https://agentskills.io) format, which Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot and [many other agents](https://agentskills.io/clients) load on demand.
The surest install is the CLI itself (v1.35.0+), because it writes the skill shipped with the gotest version your `go.mod` pins:

```bash
go tool gotest skill install                         # .agents/skills: Copilot, Codex, Cursor, Gemini CLI, Antigravity, ...
go tool gotest skill install --dir=.claude/skills    # Claude Code
```

Rerun it after upgrading gotest; it replaces the older copy.
The directory is relative to where you run it: where the Go module sits in a subdirectory of the repository, point `--dir` at the repository root's skills directory, which is where agents look.
Agents with a plugin system can install it as a plugin instead. A plugin carries the newest skill rather than the one for your pin: plugins install from the repository's main branch, and the VS Code extension bundles the skill of its release.

| Agent | Install |
|---|---|
| Claude Code | `/plugin marketplace add mvrahden/go-test`, then `/plugin install gotest@go-test` |
| Codex | `codex plugin marketplace add mvrahden/go-test`, then `codex plugin add gotest@go-test` |
| GitHub Copilot CLI | `copilot plugin marketplace add mvrahden/go-test`, then `copilot plugin install gotest@go-test` |
| VS Code with Copilot Chat | included in the [gotest extension](../vscode-gotest) |
| Any other agent | `npx skills add mvrahden/go-test` |

The plugin also carries hooks that call `gotest hook`, which Claude Code and Codex both run ([An agent's hook events](../specs/cli/spec.md#requirement-an-agents-hook-events)). Installing the plugin installs them: they run on file edits, shell commands and the end of a turn, and in a module that declares the tool they run that module's own `go tool gotest`, else a `gotest` on `PATH`.
After the agent edits `_test.go` files, by a file edit or a Codex patch, it hands the agent in one note what `gotest lint` reports for their packages ([Lint findings after an agent's edit](../specs/cli/spec.md#requirement-lint-findings-after-an-agents-edit)).
Before the agent runs `go test` over suites, which `go test` cannot see without the generated harness, it names the gotest command line that does ([A note before go test skips the suites](../specs/cli/spec.md#requirement-a-note-before-go-test-skips-the-suites)); the command still runs.
When the agent is about to end its turn in a git checkout, it audits the working tree against the merge base with `origin`'s default branch, without running a test, and hands back what the change weakened, removed or excluded tests, a guard, a raised budget, a new suppression and the like: the agent goes on to undo each or say so in its final message ([Weakenings at the end of an agent's turn](../specs/cli/spec.md#requirement-weakenings-at-the-end-of-an-agents-turn)). Each weakening is handed back once per checkout, the state kept in gotest's cache; the wrapper starts no CLI in a checkout with no changed or untracked `.go` file, so a weakening only committed since the last turn waits for the next changed one.
The hooks use `go tool gotest` where `go.mod` declares the tool and the `gotest` on `PATH` otherwise, download nothing, and do nothing where neither knows the `hook` command.
Before the agent runs a bare `gotest` in a module whose `go.mod` declares the tool, the wrapper notes that this runs the `gotest` on `PATH`, not the version `go.mod` pins, and names `go tool gotest`; the note comes from the plugin, so it reaches a module whatever gotest it pins ([A note before a bare gotest](../specs/cli/spec.md#requirement-a-note-before-a-bare-gotest)).
They need `sh`, which Claude Code on Windows has through Git Bash. Codex on Windows runs each hook's `commandWindows` instead, a PowerShell twin of the wrapper that Windows PowerShell 5.1 and PowerShell 7 run ([The plugin's hooks on Windows](../specs/cli/spec.md#requirement-the-plugins-hooks-on-windows)).

In Codex, install the plugin and trust its hooks with `/hooks`; Codex asks again after each plugin update, and runs no hook of the plugin until you do. A module that pins gotest below v1.43 gets no lint note after a Codex patch: its CLI reads only a file edit.
Hooks wired by hand in `.codex/hooks.json` or `~/.codex/hooks.json` for `gotest hook` must go once the plugin is installed: Codex runs every matching hook, so each event would run twice.
Cursor's shell hook must return a permission decision, so it is not wired.

An agent without skill support can still be pointed at the installed `SKILL.md` from its instructions file, such as `AGENTS.md`. The skill source lives in [`skills/writing-gotest-tests`](../skills/writing-gotest-tests).

An agent loads a skill only when it judges the task to need it, and a request as short as "run gotest ./..." can pass without it: the agent then runs whatever `gotest` is first on `PATH`, at whatever version it was installed. The instructions file is read every time, so one line there covers every request:

```markdown
Run tests with `go tool gotest ./...` (suites) and `go test ./...` (stdlib tests), never a `gotest` on `PATH`; read the writing-gotest-tests skill before running, writing or changing tests.
```

## Agent output

To check a patch an agent wrote, [compare the suite before and after the edit](suite-review.md). The [cart demo](../examples/cart/README.md) shows how a test can still pass after losing a check.

Under an agent a run prints for it. Where a variable of the [agent table](#agents-gotest-recognises) names the agent ([The agent a run is made under](../specs/cli/spec.md#requirement-the-agent-a-run-is-made-under)), a text run prints only what failed, whole, and ends stdout with one line that holds the verdict, the exit code, the counts and the command that reruns the failures, so `tail -1` cannot lose it ([Agent output](../specs/cli/spec.md#requirement-agent-output), [The closing line](../specs/cli/spec.md#requirement-the-closing-line)); `--agent=false` or `GOTEST_AGENT=0` turns it off, and `--agent` turns it on anywhere.
The tests a closing line counts are behaviors, the tests with no tests of their own, so one failing `It` counts once, and a fuzz target once, however many seeds it replays; a `-json` run's closing `Result` holds them as `Behaviors` beside `Tests`, every test verdict ([The behaviors a run counts](../specs/cli/spec.md#requirement-the-behaviors-a-run-counts)), and a plain text run counts them from what its suite processes report ([The behaviors a text run counts](../specs/cli/spec.md#requirement-the-behaviors-a-text-run-counts)).
An agent gotest does not recognise names itself once, with `AI_AGENT=<name>` in the environment its settings give the commands it runs, never on each command: the run then records the agent and its test counts, which the extension's Runs view shows.
Outside agent output the same line closes stderr, after go test's text on stdout.
A suite binary that ran none of its tests, as under a `TestMain` that never calls `m.Run`, fails a text run as it fails `-json` ([The census in a text run](../specs/cli/spec.md#requirement-the-census-in-a-text-run)).
Every run leaves a record of what it failed in the gotest cache, and `gotest --failed` reruns only that, by method, a pass without an assertion that failed a `--ci` run included, in a text or `-json` run, `spec` or `summary` ([Rerunning what failed](../specs/cli/spec.md#requirement-rerunning-what-failed)).
Each package's verdict carries an input hash of the source it judged ([A package's input hash](../specs/cli/spec.md#requirement-a-packages-input-hash)), so `gotest --changed` runs only the packages whose hash moved since the last run, or that failed in it, and from v1.44 judges each by every verdict kept in the cache for its hash, in any checkout of the module, so a run of one package, a `-run` run, an edit undone or a second worktree makes nothing run again, and no pass outranks a later failure of the same source ([Verdicts kept by their inputs](../specs/cli/spec.md#requirement-verdicts-kept-by-their-inputs), [A kept verdict that stands](../specs/cli/spec.md#requirement-a-kept-verdict-that-stands)); says on its closing line how many it left out and names in its `-json` manifest the packages it runs ([Running what changed](../specs/cli/spec.md#requirement-running-what-changed)); a verdict of another `-short` or `--ci`, or of a run that selected among a package's tests, does not count ([The mode a verdict was taken under](../specs/cli/spec.md#requirement-the-mode-a-verdict-was-taken-under), [A verdict of a part of a package's tests](../specs/cli/spec.md#requirement-a-verdict-of-a-part-of-a-packages-tests)); a hash cannot see the environment or files read outside `testdata` ([What an input hash cannot see](../specs/cli/spec.md#requirement-what-an-input-hash-cannot-see)), so from v1.44 each suite process also writes the test log go test uses for its cache, and the record keeps what it names: the variables a test read, as digests and never their values, and the files and directories it read in the module. `--changed` runs a package again when one of those differs, and every time its test starts a program, binds a shared fixture or runs under `-exec`, as it cannot see what those read ([What a run sees its tests read](../specs/cli/spec.md#requirement-what-a-run-sees-its-tests-read)). It still cannot see a database, the network, the clock, files outside the module, variables read as one list with `os.Environ`, or what package init and a `TestMain` read before `m.Run`, so a final check runs everything. `gotest runs` lists the runs kept for the directory with the packages each judged and how many of them are still current ([Listing the runs](../specs/cli/spec.md#requirement-listing-the-runs)), and `spec --input=<file> --check-fresh` marks the stale packages of a saved stream ([Checking a stream against the tree](../specs/cli/spec.md#requirement-checking-a-stream-against-the-tree)).

## Agents gotest recognises

A run reads these variables in this order, and the first one set as its row says names the agent; the run records that name, which `gotest runs` and the extension's Runs view show.
`AI_AGENT` set to a word that says no, such as `AI_AGENT=0`, is passed over, and the rows below it are still read.
A shell a person opens inside an agent's terminal inherits its variables, so a run there prints for the agent too; `--agent=false` or `GOTEST_AGENT=0` gives go test's text back.

| Variable | Value | Agent |
|---|---|---|
| `AI_AGENT` | any but `0`, `false`, `no` or `off` | the value |
| `CLAUDECODE` | `1` | `claude-code` |
| `CODEX_CI` | `1` | `codex` |
| `CODEX_THREAD_ID` | any | `codex` |
| `GEMINI_CLI` | `1` | `gemini-cli` |
| `COPILOT_CLI` | `1` | `copilot-cli` |
| `COPILOT_AGENT` | `1` | `copilot` |
| `OPENCODE` | `1` | `opencode` |
| `CURSOR_AGENT` | any | `cursor` |
| `CLINE_ACTIVE` | `true` | `cline` |

Two commands give an agent the specification without the source. `gotest spec --static ./...` prints what a package promises before anything runs, and `gotest discover ./...` emits the same tree as JSON with a `behaviorsComplete` flag per method, so an agent never presents a partial list as the whole specification.
