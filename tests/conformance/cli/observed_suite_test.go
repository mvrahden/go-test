package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CLIObservedInputsTestSuite: a record keeps what each package's tests were
// seen to read, and --changed runs a package again when that changed or
// could not all be seen.
type CLIObservedInputsTestSuite struct{}

func (s *CLIObservedInputsTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 2 * time.Minute} // up to four runs of a staged module each
}

// stageInputs stages testdata/inputs with a gotest cache of its own.
func stageInputs(t *gotest.T) freshTree {
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	tr := freshTree{dir: filepath.Join(t.TempDir(), "inputs"), cache: t.TempDir()}
	gotest.NoError(t, testkit.StageModule(root, filepath.Join("..", "testdata", "inputs"), tr.dir))
	return tr
}

// runEnv runs the CLI in the tree with env added.
func (tr freshTree) runEnv(t *gotest.T, env []string, args ...string) testkit.Run {
	run, err := testkit.RunCLIWithEnv(t.Context(), tr.dir, inCache(tr.cache, env...), args...)
	gotest.NoError(t, err)
	return run
}

// observedInputs is a package's Inputs in a record.
type observedInputs struct {
	Blind string
	Env   map[string]string
	Files map[string]string
}

// inputsOf reads each package's Inputs from the one last.json of the tree's
// cache; a package without them maps to nil.
func (tr freshTree) inputsOf(t *gotest.T) (map[string]*observedInputs, string) {
	data, err := os.ReadFile(tr.lastFile(t))
	gotest.NoError(t, err)
	var rec struct {
		Packages []struct {
			Package string
			Inputs  *observedInputs
		}
	}
	gotest.NoError(t, json.Unmarshal(data, &rec))
	out := map[string]*observedInputs{}
	for _, p := range rec.Packages {
		out[p.Package] = p.Inputs
	}
	return out, string(data)
}

const (
	readChanged = " unchanged package(s) run again: what their tests read changed, first "
	cannotSee   = " unchanged package(s) run again: what their tests read cannot all be seen, first because "
)

func (s *CLIObservedInputsTestSuite) TestWhatARecordKeeps(t *gotest.T) {
	tr := stageInputs(t)
	run := tr.runEnv(t, []string{"INPUTS_PROBE=a secret value"}, "./envread/", "./beside/", "./elsewhere/")
	gotest.Equal(t, 0, run.Exit, "stderr: %s", run.Stderr)
	inputs, raw := tr.inputsOf(t)
	env, beside, elsewhere := inputs["inputs/envread"], inputs["inputs/beside"], inputs["inputs/elsewhere"]

	t.When("a run's test reads an environment variable, a file beside it and a file elsewhere in its module", func(w *gotest.T) {
		w.It("its record keeps the variable's name with a digest and never its value", func(it *gotest.T) {
			gotest.NotZero(it, env)
			gotest.Regexp(it, "^[0-9a-f]{32}$", env.Env["INPUTS_PROBE"])
			gotest.Empty(it, env.Blind)
			gotest.NotContains(it, raw, "a secret value")
		})
		w.It("keeps both files by their place in the module and no file outside it", func(it *gotest.T) {
			gotest.NotZero(it, beside)
			gotest.NotZero(it, elsewhere)
			gotest.Empty(it, beside.Blind)
			gotest.Empty(it, elsewhere.Blind)
			gotest.Regexp(it, "^[0-9a-f]{32}$", beside.Files["open beside/schema.sql"])
			gotest.Regexp(it, "^[0-9a-f]{32}$", elsewhere.Files["open shared/data.txt"])
			gotest.Len(it, elsewhere.Files, 1)
		})
	})
}

func (s *CLIObservedInputsTestSuite) TestATestThatStartsAProgram(t *gotest.T) {
	tr := stageInputs(t)
	run := tr.run(t, "./spawns/", "./quiet/")
	gotest.Equal(t, 0, run.Exit, "stderr: %s", run.Stderr)
	inputs, _ := tr.inputsOf(t)

	t.When("a run's test starts a program, as a passing one beside it does not", func(w *gotest.T) {
		w.It("its record names in Blind that a program started, and nothing for the other", func(it *gotest.T) {
			gotest.NotZero(it, inputs["inputs/spawns"])
			gotest.Equal(it, "a program started", inputs["inputs/spawns"].Blind)
			gotest.NotZero(it, inputs["inputs/quiet"])
			gotest.Empty(it, inputs["inputs/quiet"].Blind)
		})
	})
}

func (s *CLIObservedInputsTestSuite) TestWhatATestReadChanged(t *gotest.T) {
	pkgs := []string{"./envread/", "./beside/", "./elsewhere/", "./quiet/"}
	// Each change in its own tree: a variable given to the run, or a file
	// rewritten after the first run.
	runs := map[string]testkit.Run{}
	for desc, change := range map[string]struct{ env, file string }{
		"a variable":       {env: "INPUTS_PROBE=bad"},
		"a file beside":    {file: "beside/schema.sql"},
		"a file elsewhere": {file: "shared/data.txt"},
	} {
		tr := stageInputs(t)
		gotest.Equal(t, 0, tr.run(t, pkgs...).Exit)
		var env []string
		if change.env != "" {
			env = []string{change.env}
		}
		if change.file != "" {
			gotest.NoError(t, os.WriteFile(filepath.Join(tr.dir, filepath.FromSlash(change.file)), []byte("DROP\n"), 0o600))
		}
		runs[desc] = tr.runEnv(t, env, append([]string{"--changed"}, pkgs...)...)
	}

	t.When("--changed follows a passing run, after an environment variable, a file beside a test or a file elsewhere in the module that one test read changed", func(w *gotest.T) {
		w.It("runs that test's package again and exits 1, leaving the others out", func(it *gotest.T) {
			for sub, r := range gotest.Each(it, []struct{ Desc, ran string }{
				{"a variable", "inputs/envread"},
				{"a file beside", "inputs/beside"},
				{"a file elsewhere", "inputs/elsewhere"},
			}) {
				run := runs[r.Desc]
				gotest.Equal(sub, 1, run.Exit, "stderr: %s", run.Stderr)
				gotest.Equal(sub, []string{r.ran}, ranOf(run.Stdout, "inputs/envread", "inputs/beside", "inputs/elsewhere", "inputs/quiet"), "stdout: %s", run.Stdout)
				gotest.Contains(sub, lastLine(run.Stderr), "| changed only: 1 ran, 3 unchanged")
			}
		})
		w.It("says on stderr that 1 unchanged package runs again for what its tests read, naming the variable or the file", func(it *gotest.T) {
			for sub, r := range gotest.Each(it, []struct{ Desc, names string }{
				{"a variable", "$INPUTS_PROBE"},
				{"a file beside", "beside/schema.sql"},
				{"a file elsewhere", "shared/data.txt"},
			}) {
				gotest.Contains(sub, runs[r.Desc].Stderr, "gotest: --changed: 1"+readChanged+r.names+"\n")
			}
		})
	})
}

func (s *CLIObservedInputsTestSuite) TestAChangeUndone(t *gotest.T) {
	tr := stageInputs(t)
	gotest.Equal(t, 0, tr.run(t, "./beside/").Exit)
	undo := tr.edit(t, "beside/schema.sql", "-- edited\n")
	undo()
	changed := tr.run(t, "--changed", "./beside/")

	t.When("--changed follows a run, after a file a test read was changed and changed back", func(w *gotest.T) {
		w.It("leaves the package out", func(it *gotest.T) {
			gotest.Equal(it, 0, changed.Exit, "stderr: %s", changed.Stderr)
			gotest.Equal(it, emptyOf1, lastLine(changed.Stderr))
		})
	})
}

func (s *CLIObservedInputsTestSuite) TestInputsThatCannotAllBeSeen(t *gotest.T) {
	t.When("--changed follows a passing run of a package whose test starts a program, or one given a test log after -args", func(w *gotest.T) {
		w.It("runs the package again, saying on stderr that what its tests read cannot all be seen and why", func(it *gotest.T) {
			for sub, r := range gotest.Each(it, []struct {
				Desc string
				args []string
				pkg  string
				why  string
			}{
				{"a program started", []string{"./spawns/"}, "inputs/spawns", "a program started"},
				{"a test log of the user's", []string{"./quiet/", "-args", "-test.testlogfile=" + filepath.Join(it.TempDir(), "log")}, "inputs/quiet", "-test.testlogfile was given"},
			}) {
				tr := stageInputs(sub)
				gotest.Equal(sub, 0, tr.run(sub, r.args...).Exit)
				changed := tr.run(sub, append([]string{"--changed"}, r.args...)...)
				gotest.Equal(sub, 0, changed.Exit, "stderr: %s", changed.Stderr)
				gotest.Equal(sub, []string{r.pkg}, ranOf(changed.Stdout, r.pkg), "stdout: %s", changed.Stdout)
				gotest.Contains(sub, changed.Stderr, "gotest: --changed: 1"+cannotSee+r.why+"\n")
			}
		})
	})
}
