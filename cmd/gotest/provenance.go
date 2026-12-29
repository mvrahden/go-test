package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/mvrahden/go-test/internal/about"
	"github.com/mvrahden/go-test/internal/agentenv"
	"github.com/mvrahden/go-test/internal/gotestspec"
	"github.com/mvrahden/go-test/internal/protocol"
)

// readProvenance is the checkout dir is in: its branch, its commit and
// whether it has uncommitted changes. Outside a checkout, or without git,
// it is the zero value.
func readProvenance(dir string) gotestspec.Provenance {
	return checkoutProvenance(dir, false)
}

func checkoutProvenance(dir string, full bool) gotestspec.Provenance {
	branch, err := git(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return gotestspec.Provenance{}
	}
	args := []string{"rev-parse", "HEAD"}
	if !full {
		args = []string{"rev-parse", "--short", "HEAD"}
	}
	commit, err := git(dir, args...)
	if err != nil {
		return gotestspec.Provenance{}
	}
	status, err := git(dir, "status", "--porcelain")
	if err != nil {
		return gotestspec.Provenance{}
	}
	return gotestspec.Provenance{Branch: branch, Commit: commit, Dirty: status != ""}
}

// runManifest is what a -json run opens its stream with: this CLI, the Go
// the go command runs, the run's arguments, the checkout it was made in and
// the agent it runs under. A fact it cannot learn is left out.
func runManifest() *protocol.Manifest {
	m := &protocol.Manifest{Version: about.ResolvedVersion(), Args: append([]string{}, os.Args[1:]...), Agent: agentenv.Name()}
	cwd, err := os.Getwd()
	if err != nil {
		return m
	}
	var wg sync.WaitGroup
	var p gotestspec.Provenance
	wg.Go(func() { p = checkoutProvenance(cwd, true) })
	wg.Go(func() { m.GoVersion, m.BuildContext = buildContext(cwd) })
	wg.Wait()
	if p.Commit != "" {
		dirty := p.Dirty
		m.Commit, m.Dirty = p.Commit, &dirty
	}
	return m
}

// buildContext reads the Go version and hashes the toolchain's build
// environment without exposing settings inherited from a checkout or CI.
func buildContext(dir string) (version, fingerprint string) {
	cmd := exec.Command("go", "env", "-json", "GOVERSION", "GOOS", "GOARCH", "CGO_ENABLED", "GOEXPERIMENT", "GOFLAGS",
		"GO386", "GOAMD64", "GOARM", "GOARM64", "GOMIPS", "GOMIPS64", "GOPPC64", "GORISCV64", "GOWASM",
		"CC", "CXX", "CGO_CFLAGS", "CGO_CPPFLAGS", "CGO_CXXFLAGS", "CGO_FFLAGS", "CGO_LDFLAGS")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", ""
	}
	var settings map[string]string
	if json.Unmarshal(out, &settings) != nil {
		return "", ""
	}
	version = settings["GOVERSION"]
	if settings["GOOS"] == "" || settings["GOARCH"] == "" {
		return version, ""
	}
	delete(settings, "GOVERSION")
	encoded, _ := json.Marshal(settings)
	digest := sha256.Sum256(encoded)
	return version, hex.EncodeToString(digest[:])
}

// git runs git in dir and returns its trimmed output.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...) //nolint:gosec // G204: git with fixed arguments
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// modulePath is the path of the module enclosing dir, "" outside one.
func modulePath(dir string) string {
	for root := dir; ; {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			return gotestspec.ReadModulePath(root)
		}
		parent := filepath.Dir(root)
		if parent == root {
			return ""
		}
		root = parent
	}
}

// Whether a report is of a run made here or of a saved stream, which says
// nothing of the checkout it was made in.
const (
	liveRun     = true
	savedStream = false
)

// reportOptions are the module and, for a live run, the checkout a report
// names.
func reportOptions(live bool) []gotestspec.RenderOption {
	cwd, err := os.Getwd()
	if err != nil {
		return nil
	}
	opts := []gotestspec.RenderOption{gotestspec.WithModule(modulePath(cwd))}
	if live {
		opts = append(opts, gotestspec.WithProvenance(readProvenance(cwd)))
	}
	return opts
}

// terminalOptions are what the terminal spec adds to a view: the module, the
// checkout and the width it wraps at. A spec written to a file is not wrapped,
// whatever stdout is.
func terminalOptions(w io.Writer, live bool) []gotestspec.RenderOption {
	width := terminalWidth()
	if f, ok := w.(*os.File); ok && f != os.Stdout {
		width = 0
	}
	return append(reportOptions(live), gotestspec.WithWidth(width))
}
