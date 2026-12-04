package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CLIPluginHooksFileTestSuite: the plugin's hooks file runs the PowerShell
// wrapper on Windows.
type CLIPluginHooksFileTestSuite struct{}

func (s *CLIPluginHooksFileTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 10 * time.Second}
}

func (s *CLIPluginHooksFileTestSuite) TestTheHooksFile(t *gotest.T) {
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	data, err := os.ReadFile(filepath.Join(root, "skills", "hooks", "hooks.json")) //nolint:gosec // G304: the plugin's hooks file
	gotest.NoError(t, err)
	var file struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command        string `json:"command"`
				CommandWindows string `json:"commandWindows"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	gotest.NoError(t, json.Unmarshal(data, &file))

	t.When("the plugin's hooks file is read", func(w *gotest.T) {
		w.It("each hook runs the PowerShell wrapper with its own event on Windows", func(it *gotest.T) {
			events := map[string]string{"PostToolUse": "post-edit", "PreToolUse": "pre-shell", "Stop": "stop"}
			gotest.Len(it, file.Hooks, len(events))
			for name, groups := range file.Hooks {
				gotest.NotEmpty(it, groups, name)
				for _, g := range groups {
					gotest.NotEmpty(it, g.Hooks, name)
					for _, h := range g.Hooks {
						event := events[name]
						gotest.Equal(it, `sh "${CLAUDE_PLUGIN_ROOT}/hooks/gotest-hook.sh" `+event, h.Command)
						gotest.Equal(it, `powershell -NoProfile -ExecutionPolicy Bypass -File "${CLAUDE_PLUGIN_ROOT}/hooks/gotest-hook.ps1" `+event, h.CommandWindows)
					}
				}
			}
		})
	})
}
