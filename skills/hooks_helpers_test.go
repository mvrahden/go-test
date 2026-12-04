package skills_test

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/mvrahden/go-test/pkg/gotest"
)

const preShellEvent = `{"tool_input":{"command":"go test ./..."}}`

// checkout is a git checkout with one committed Go file and README.
func checkout(t *gotest.T) string {
	dir := t.TempDir()
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o600))
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, "README"), []byte("a\n"), 0o600))
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "-A"},
		{"-c", "user.name=gotest", "-c", "user.email=gotest@example.com", "commit", "-q", "-m", "base"},
	} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(dir), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		gotest.NoError(t, err, "git %v: %s", args, out)
	}
	return dir
}
