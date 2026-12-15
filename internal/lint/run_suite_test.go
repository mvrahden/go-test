package lint_test

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/mvrahden/go-test/internal/lint"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// RunTestSuite covers the programmatic analysis driver behind `gotest lint`,
// which needs findings as data instead of text on stderr.
// Sequential: Setenv(GOWORK) is incompatible with parallel subtests.
type RunTestSuite struct{}

// writeProbeModule materializes a one-file module whose stdlib-style test
// triggers the migration-tier stdlib-test rule without importing gotest.
func writeProbeModule(t *gotest.T, dir, testSource string) {
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module lintprobe\n\ngo 1.25\n"), 0o600))
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "probe_test.go"), []byte(testSource), 0o600))
}

func (s *RunTestSuite) TestRun(t *gotest.T) {
	t.When("a package violates a rule", func(w *gotest.T) {
		w.Setenv("GOWORK", "off")
		dir := w.TempDir()
		writeProbeModule(w, dir, "package lintprobe\n\nimport \"testing\"\n\nfunc TestProbe(t *testing.T) {\n\tt.Log(\"probe\")\n}\n")
		findings, err := lint.Run(dir, []string{"./..."})

		w.It("returns the finding once despite test-variant package loads", func(it *gotest.T) {
			gotest.NoError(it, err)
			gotest.Len(it, findings, 1)
		})

		w.It("carries rule, position, and message", func(it *gotest.T) {
			gotest.NoError(it, err)
			gotest.Len(it, findings, 1)
			f := findings[0]
			gotest.Equal(it, string(lint.StdlibTest), f.Rule)
			gotest.True(it, strings.HasSuffix(f.File, "probe_test.go"), "file should be the probe test file, got %q", f.File)
			gotest.Greater(it, f.Line, 0)
			gotest.Greater(it, f.Col, 0)
			gotest.NotEmpty(it, f.Message)
		})
	})

	t.When("a package is clean", func(w *gotest.T) {
		w.Setenv("GOWORK", "off")
		dir := w.TempDir()
		gotest.NoError(w, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module lintprobe\n\ngo 1.25\n"), 0o600))
		gotest.NoError(w, os.WriteFile(filepath.Join(dir, "probe.go"), []byte("package lintprobe\n\nvar x = 1\n"), 0o600))
		findings, err := lint.Run(dir, []string{"./..."})

		w.It("returns no findings", func(it *gotest.T) {
			gotest.NoError(it, err)
			gotest.Empty(it, findings)
		})
	})
}

func (s *RunTestSuite) TestLoadInAWorkspace(t *gotest.T) {
	ws := t.TempDir()
	for file, source := range map[string]string{
		"go.work":          "go 1.25\n\nuse (\n\t./app\n\t./other\n)\n",
		"app/go.mod":       "module lintapp\n\ngo 1.25\n",
		"app/root/root.go": "package root\n\nimport \"lintother/lib\"\n\nvar X = lib.Value()\n",
		"other/go.mod":     "module lintother\n\ngo 1.25\n",
		"other/lib/lib.go": "package lib\n\nfunc Value() int { return 1 }\n",
	} {
		gotest.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(ws, file)), 0o700))
		gotest.NoError(t, os.WriteFile(filepath.Join(ws, file), []byte(source), 0o600))
	}
	t.Setenv("GOWORK", filepath.Join(ws, "go.work"))

	t.It("leaves a dependency in another module of the workspace unparsed", func(it *gotest.T) {
		pkgs, err := lint.ExportLoad(filepath.Join(ws, "app"), []string{"./root"}, true)
		gotest.NoError(it, err)
		gotest.Len(it, pkgs, 1)
		gotest.NotEmpty(it, pkgs[0].Syntax)
		gotest.NotZero(it, pkgs[0].Imports["lintother/lib"])
		gotest.Empty(it, pkgs[0].Imports["lintother/lib"].Syntax)
	})
}

func (s *RunTestSuite) TestLoad(t *gotest.T) {
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module lintprobe\n\ngo 1.25\n"), 0o600))
	for pkg, source := range map[string]string{
		"dep":  "package dep\n\nfunc Value() int { return 1 }\n",
		"root": "package root\n\nimport (\n\t\"strings\"\n\n\t\"lintprobe/dep\"\n)\n\nvar X = dep.Value() + len(strings.TrimSpace(\"\"))\n",
	} {
		gotest.NoError(t, os.Mkdir(filepath.Join(dir, pkg), 0o700))
		gotest.NoError(t, os.WriteFile(filepath.Join(dir, pkg, pkg+".go"), []byte(source), 0o600))
	}

	t.It("type-checks the targets and their dependencies of the module from source and leaves the others unparsed", func(it *gotest.T) {
		pkgs, err := lint.ExportLoad(dir, []string{"./root"}, true)
		gotest.NoError(it, err)
		gotest.Len(it, pkgs, 1)
		gotest.NotEmpty(it, pkgs[0].Syntax)
		gotest.NotZero(it, pkgs[0].Imports["lintprobe/dep"])
		gotest.NotEmpty(it, pkgs[0].Imports["lintprobe/dep"].Syntax)
		gotest.NotZero(it, pkgs[0].Imports["strings"])
		gotest.Empty(it, pkgs[0].Imports["strings"].Syntax)
	})

	t.It("fails on every package that does not compile", func(it *gotest.T) {
		broken := t.TempDir()
		gotest.NoError(it, os.WriteFile(filepath.Join(broken, "go.mod"), []byte("module lintprobe\n\ngo 1.25\n"), 0o600))
		for _, pkg := range []string{"one", "two"} {
			gotest.NoError(it, os.Mkdir(filepath.Join(broken, pkg), 0o700))
			gotest.NoError(it, os.WriteFile(filepath.Join(broken, pkg, "probe.go"), []byte("package "+pkg+"\n\nvar x int = \"nope\"\n"), 0o600))
		}
		_, err := lint.Run(broken, []string{"./..."})
		gotest.ErrorContains(it, err, "cannot lint uncompilable packages")
		gotest.ErrorContains(it, err, "lintprobe/one\n")
		gotest.ErrorContains(it, err, "lintprobe/two\n")
	})

	t.It("names a dependency that does not compile once, relative to the module", func(it *gotest.T) {
		broken := t.TempDir()
		gotest.NoError(it, os.WriteFile(filepath.Join(broken, "go.mod"), []byte("module lintprobe\n\ngo 1.25\n"), 0o600))
		for pkg, source := range map[string]string{
			"dep":  "package dep\n\nfunc Value() int { return \"nope\" }\n",
			"root": "package root\n\nimport \"lintprobe/dep\"\n\nvar X = dep.Value()\n",
		} {
			gotest.NoError(it, os.Mkdir(filepath.Join(broken, pkg), 0o700))
			gotest.NoError(it, os.WriteFile(filepath.Join(broken, pkg, pkg+".go"), []byte(source), 0o600))
		}
		_, err := lint.Run(broken, []string{"./root"})
		gotest.Error(it, err)
		const msg = "dep/dep.go:3:27: cannot use \"nope\" (untyped string constant) as int value in return statement"
		gotest.Equal(it, 1, strings.Count(err.Error(), msg), err.Error())
		gotest.ErrorContains(it, err, "lintprobe/dep\n\t"+msg)
		gotest.NotContains(it, err.Error(), broken)
	})
}
