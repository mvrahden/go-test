//go:build unix

package skills_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// PluginHooksTestSuite: the plugin's hooks hand each event to gotest hook
// and do nothing where no gotest that knows the command can be found.
type PluginHooksTestSuite struct{}

func (s *PluginHooksTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second}
}

func (s *PluginHooksTestSuite) TestTheHooksFileCallsTheWrapper(t *gotest.T) {
	data, err := os.ReadFile(filepath.Join("hooks", "hooks.json"))
	gotest.NoError(t, err)
	var file struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	gotest.NoError(t, json.Unmarshal(data, &file))
	t.When("the hooks file is read", func(w *gotest.T) {
		w.It("wires each agent event to its gotest hook event through the wrapper", func(it *gotest.T) {
			want := map[string]string{
				"PostToolUse": `sh "${CLAUDE_PLUGIN_ROOT}/hooks/gotest-hook.sh" post-edit`,
				"PreToolUse":  `sh "${CLAUDE_PLUGIN_ROOT}/hooks/gotest-hook.sh" pre-shell`,
				"Stop":        `sh "${CLAUDE_PLUGIN_ROOT}/hooks/gotest-hook.sh" stop`,
			}
			got := map[string]string{}
			for event, groups := range file.Hooks {
				for _, g := range groups {
					for _, h := range g.Hooks {
						gotest.Equal(it, "command", h.Type)
						got[event] = h.Command
					}
				}
			}
			gotest.Equal(it, want, got)
		})
		w.It("runs after file edits and before shell commands", func(it *gotest.T) {
			gotest.Equal(it, "Edit|Write", file.Hooks["PostToolUse"][0].Matcher)
			gotest.Equal(it, "Bash", file.Hooks["PreToolUse"][0].Matcher)
		})
	})
}

// wrapperRun is what one run of the wrapper left behind.
type wrapperRun struct {
	stdout, stderr string
	err            error
}

// runWrapper runs the wrapper in a fresh directory with only the tools it
// needs on PATH, plus the files of extra, each an executable script named by
// its key.
func runWrapper(t *gotest.T, event, input string, extra map[string]string) wrapperRun {
	return runWrapperIn(t, t.TempDir(), false, event, input, extra)
}

// runWrapperIn is runWrapper in dir, with git on PATH when withGit is set.
func runWrapperIn(t *gotest.T, dir string, withGit bool, event, input string, extra map[string]string) wrapperRun {
	bin := t.TempDir()
	tools := []string{"cat", "grep", "dirname"}
	if withGit {
		tools = append(tools, "git")
	}
	for _, tool := range tools {
		path, err := exec.LookPath(tool)
		gotest.NoError(t, err)
		gotest.NoError(t, os.Symlink(path, filepath.Join(bin, tool)))
	}
	for name, body := range extra {
		gotest.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte(body), 0o700)) //nolint:gosec // G306: a stub the wrapper runs
	}
	sh, err := exec.LookPath("sh")
	gotest.NoError(t, err)
	script, err := filepath.Abs(filepath.Join("hooks", "gotest-hook.sh"))
	gotest.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), sh, script, event) //nolint:gosec // G204: the plugin's own wrapper
	cmd.Dir = dir
	// No checkout above dir counts, and no user's git configuration.
	cmd.Env = []string{"PATH=" + bin, "HOME=" + dir, "GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir), "GIT_CONFIG_NOSYSTEM=1"}
	cmd.Stdin = bytes.NewBufferString(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	return wrapperRun{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

func (s *PluginHooksTestSuite) TestTheWrapperFindsGotest(t *gotest.T) {
	t.When("neither go nor gotest is on PATH", func(w *gotest.T) {
		run := runWrapper(w, "pre-shell", preShellEvent, nil)
		w.It("exits 0 and writes nothing", func(it *gotest.T) {
			gotest.NoError(it, run.err)
			gotest.Empty(it, run.stdout)
			gotest.Empty(it, run.stderr)
		})
	})
	t.When("the gotest on PATH does not know the hook command", func(w *gotest.T) {
		calls := filepath.Join(w.TempDir(), "calls")
		run := runWrapper(w, "pre-shell", preShellEvent, map[string]string{
			"gotest": "#!/bin/sh\necho \"$*\" >> " + calls + "\necho 'gotest — test suite runner for Go'\n",
		})
		w.It("asks only for its help, exits 0 and writes nothing", func(it *gotest.T) {
			gotest.NoError(it, run.err)
			gotest.Empty(it, run.stdout)
			gotest.Empty(it, run.stderr)
			got, err := os.ReadFile(calls) //nolint:gosec // G304: the stub's own log
			gotest.NoError(it, err)
			gotest.Equal(it, "help hook\n", string(got))
		})
	})
	t.When("the gotest on PATH knows the hook command", func(w *gotest.T) {
		run := runWrapper(w, "pre-shell", preShellEvent, map[string]string{
			"gotest": "#!/bin/sh\nif [ \"$1\" = help ]; then echo 'gotest hook — answer'; exit 0; fi\necho \"answer to $1 $2: $(cat)\"\n",
		})
		w.It("hands it the event and its input, and passes its answer on", func(it *gotest.T) {
			gotest.NoError(it, run.err)
			gotest.Equal(it, "answer to hook pre-shell: "+preShellEvent+"\n", run.stdout)
			gotest.Empty(it, run.stderr)
		})
	})
	t.When("the event is a shell command that is not go test", func(w *gotest.T) {
		calls := filepath.Join(w.TempDir(), "calls")
		run := runWrapper(w, "pre-shell", `{"tool_input":{"command":"ls -la"}}`, map[string]string{
			"gotest": "#!/bin/sh\necho \"$*\" >> " + calls + "\n",
		})
		w.It("starts no gotest", func(it *gotest.T) {
			gotest.NoError(it, run.err)
			gotest.Empty(it, run.stdout)
			_, err := os.Stat(calls)
			gotest.ErrorIs(it, err, os.ErrNotExist)
		})
	})
}

func (s *PluginHooksTestSuite) TestABareGotest(t *gotest.T) {
	t.When("a shell command runs a bare gotest in a module that declares the tool", func(w *gotest.T) {
		w.It("answers with the note in the shape gotest hook answers in", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc, command string
			}{
				{Desc: "alone", command: "gotest ./..."},
				{Desc: "after a cd and an assignment", command: `cd a && FOO=1 gotest -v`},
				{Desc: "on a line of its own", command: `ls\ngotest`},
			}) {
				run := runWrapperIn(sub, toolModule(sub, true), false, "pre-shell", `{"tool_input":{"command":"`+row.command+`"}}`, nil)
				gotest.NoError(sub, run.err, "stderr: %s", run.stderr)
				gotest.Equal(sub, bareGotestNote, hookContext(sub, run.stdout))
			}
		})
		w.It("joins the note to gotest hook's own note", func(it *gotest.T) {
			run := runWrapperIn(it, toolModule(it, true), false, "pre-shell", `{"tool_input":{"command":"gotest ./... && go test ./..."}}`, map[string]string{
				"gotest": "#!/bin/sh\nif [ \"$1\" = help ]; then echo 'gotest hook — answer'; exit 0; fi\necho '{\"hookSpecificOutput\":{\"hookEventName\":\"PreToolUse\",\"additionalContext\":\"the CLI'\\''s note\"}}'\n",
			})
			gotest.NoError(it, run.err, "stderr: %s", run.stderr)
			gotest.Equal(it, bareGotestNote+"\n\nthe CLI's note", hookContext(it, run.stdout))
		})
	})
	t.When("a shell command runs gotest otherwise, or outside a module that declares the tool", func(w *gotest.T) {
		w.It("adds no note", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc, command string
				tool          bool
			}{
				{Desc: "go tool gotest", command: "go tool gotest ./...", tool: true},
				{Desc: "a gotest by its path", command: "./gotest ./...", tool: true},
				{Desc: "a word that only holds gotest", command: "echo gotest", tool: true},
				{Desc: "a module without the tool line", command: "gotest ./..."},
			}) {
				run := runWrapperIn(sub, toolModule(sub, row.tool), false, "pre-shell", `{"tool_input":{"command":"`+row.command+`"}}`, nil)
				gotest.NoError(sub, run.err, "stderr: %s", run.stderr)
				gotest.Empty(sub, run.stdout)
			}
		})
	})
}

// knowingGotest is a gotest that knows the hook command and logs each
// event it is handed.
func knowingGotest(calls string) string {
	return "#!/bin/sh\nif [ \"$1\" = help ]; then echo 'gotest hook — answer'; exit 0; fi\necho \"$*\" >> " + calls + "\n"
}

// PluginHookStopTestSuite: the wrapper starts gotest at the end of a turn
// only in a checkout with a changed or untracked Go file.
type PluginHookStopTestSuite struct{}

func (s *PluginHookStopTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second}
}

func (s *PluginHookStopTestSuite) SuiteGuard() string {
	if _, err := exec.LookPath("git"); err != nil {
		return "git not found"
	}
	return ""
}

func (s *PluginHookStopTestSuite) TestTheEndOfATurn(t *gotest.T) {
	const stopEvent = `{"hook_event_name":"Stop"}`
	t.When("the turn ends in a checkout with a changed or untracked Go file", func(w *gotest.T) {
		w.It("hands gotest the stop event", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc   string
				change func(dir string) error
			}{
				{Desc: "a changed file", change: func(dir string) error {
					return os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nvar x = 1\n"), 0o600)
				}},
				{Desc: "a test file in a new directory", change: func(dir string) error {
					if err := os.MkdirAll(filepath.Join(dir, "b"), 0o750); err != nil {
						return err
					}
					return os.WriteFile(filepath.Join(dir, "b", "b_test.go"), []byte("package b\n"), 0o600)
				}},
			}) {
				dir := checkout(sub)
				gotest.NoError(sub, row.change(dir))
				calls := filepath.Join(sub.TempDir(), "calls")
				run := runWrapperIn(sub, dir, true, "stop", stopEvent, map[string]string{"gotest": knowingGotest(calls)})
				gotest.NoError(sub, run.err)
				got, err := os.ReadFile(calls) //nolint:gosec // G304: the stub's own log
				gotest.NoError(sub, err)
				gotest.Equal(sub, "hook stop\n", string(got))
			}
		})
	})
	t.When("the turn ends outside a checkout, without git, or with no Go file changed", func(w *gotest.T) {
		w.It("starts no gotest", func(it *gotest.T) {
			for sub, row := range gotest.Each(it, []struct {
				Desc    string
				dir     func(*gotest.T) string
				withGit bool
			}{
				{Desc: "outside a checkout", dir: func(t *gotest.T) string { return t.TempDir() }, withGit: true},
				{Desc: "without git", dir: func(t *gotest.T) string {
					dir := checkout(t)
					gotest.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nvar x = 1\n"), 0o600))
					return dir
				}},
				{Desc: "only a file that is not Go changed", dir: func(t *gotest.T) string {
					dir := checkout(t)
					gotest.NoError(t, os.WriteFile(filepath.Join(dir, "README"), []byte("b\n"), 0o600))
					gotest.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("go\n"), 0o600))
					return dir
				}, withGit: true},
			}) {
				calls := filepath.Join(sub.TempDir(), "calls")
				run := runWrapperIn(sub, row.dir(sub), row.withGit, "stop", stopEvent, map[string]string{"gotest": knowingGotest(calls)})
				gotest.NoError(sub, run.err)
				gotest.Empty(sub, run.stdout)
				_, err := os.Stat(calls)
				gotest.ErrorIs(sub, err, os.ErrNotExist)
			}
		})
	})
}
