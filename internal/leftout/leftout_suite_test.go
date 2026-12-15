package leftout_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/leftout"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// FindTestSuite: every form a build constraint takes is found with the
// nearest settings, and the go command holds the file under them.
type FindTestSuite struct{}

func (s *FindTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 60 * time.Second}
}

// form is one left-out file and what the search should say of it.
type form struct {
	Desc string
	// file is the file's name, x_test.go unless given.
	file string
	head string
	// host is the build's platform, linux/amd64 unless given.
	host string
	tags []string
	race bool
	// flags and env are the settings; needs what the build lacks.
	flags string
	env   string
	needs string
	// none says no settings are found, as for a file the build holds.
	none bool
}

func (s *FindTestSuite) TestForms(t *gotest.T) {
	for it, f := range gotest.Each(t, []form{ //nolint:gocritic // rangeValCopy: intentional
		{Desc: "one tag", head: "//go:build a", flags: "-tags=a", needs: "behind a"},
		{Desc: "a tag with a dot and an underscore", head: "//go:build e2e_v1.x", flags: "-tags=e2e_v1.x", needs: "behind e2e_v1.x"},
		{Desc: "two tags", head: "//go:build a && b", flags: "-tags=a,b", needs: "behind a; behind b"},
		{Desc: "two tags, one given", head: "//go:build a && b", tags: []string{"a"}, flags: "-tags=a,b", needs: "behind b"},
		{Desc: "either tag", head: "//go:build a || b", flags: "-tags=a", needs: "behind a"},
		{Desc: "a tag and not another", head: "//go:build a && !b", flags: "-tags=a", needs: "behind a"},
		{Desc: "a tag and not the one given", head: "//go:build a && !b", tags: []string{"b", "c"}, flags: "-tags=a,c", needs: "behind a; needs b off"},
		{Desc: "not the tag given", head: "//go:build !a", tags: []string{"a"}, flags: "-tags=", needs: "needs a off"},
		{Desc: "one of two tags and not both", head: "//go:build (a && !b) || (b && !a)", flags: "-tags=a", needs: "behind a"},
		{Desc: "one of two tags, both given", head: "//go:build (a && !b) || (b && !a)", tags: []string{"a", "b"}, flags: "-tags=b", needs: "needs a off"},
		{Desc: "the old syntax", head: "// +build a,linux b", flags: "-tags=a", needs: "behind a"},
		{Desc: "two lines of the old syntax", head: "// +build a\n// +build b", flags: "-tags=a,b", needs: "behind a; behind b"},

		{Desc: "a tag on this system", head: "//go:build a && linux", flags: "-tags=a", needs: "behind a"},
		{Desc: "a tag on another system", head: "//go:build a && linux", host: "darwin/arm64", flags: "-tags=a", env: "GOOS=linux GOARCH=arm64 CGO_ENABLED=0", needs: "behind a; Linux only"},
		{Desc: "a tag off this system", head: "//go:build a && !windows", host: "windows/amd64", flags: "-tags=a", env: "GOOS=linux GOARCH=amd64 CGO_ENABLED=0", needs: "behind a; not on Windows"},
		{Desc: "a tag and unix", head: "//go:build a && unix", host: "windows/amd64", flags: "-tags=a", env: "GOOS=linux GOARCH=amd64 CGO_ENABLED=0", needs: "behind a; not on Windows"},
		{Desc: "a tag and another architecture", head: "//go:build a && arm64", flags: "-tags=a", env: "GOOS=linux GOARCH=arm64 CGO_ENABLED=0", needs: "behind a; arm64 only"},
		{Desc: "off this architecture", head: "//go:build !amd64", flags: "-tags=", env: "GOOS=linux GOARCH=arm64 CGO_ENABLED=0", needs: "not on amd64"},
		{Desc: "a tag here, another there", head: "//go:build (a && linux) || (b && windows)", flags: "-tags=a", needs: "behind a"},
		{Desc: "a system in the file name", file: "x_windows_test.go", head: "//go:build a", flags: "-tags=a", env: "GOOS=windows GOARCH=amd64 CGO_ENABLED=0", needs: "behind a; Windows only"},
		{Desc: "a system and an architecture in the file name", file: "x_windows_arm64_test.go", flags: "-tags=", env: "GOOS=windows GOARCH=arm64 CGO_ENABLED=0", needs: "Windows only; arm64 only"},
		{Desc: "a system with one architecture", head: "//go:build js", flags: "-tags=", env: "GOOS=js GOARCH=wasm CGO_ENABLED=0", needs: "js only; wasm only"},
		{Desc: "another system under the race detector", head: "//go:build windows", race: true, flags: "-race=false -tags=", env: "GOOS=windows GOARCH=amd64 CGO_ENABLED=0", needs: "Windows only"},

		{Desc: "the race detector", head: "//go:build a && race", flags: "-race=true -tags=a", needs: "behind a; needs -race"},
		{Desc: "not the race detector", head: "//go:build !race", race: true, flags: "-race=false -tags=", needs: "not with -race"},
		{Desc: "the memory sanitizer", head: "//go:build msan", flags: "-msan=true -tags=", needs: "needs -msan"},
		{Desc: "the address sanitizer", head: "//go:build asan", flags: "-asan=true -tags=", needs: "needs -asan"},
		{Desc: "without cgo", head: "//go:build a && !cgo", flags: "-tags=a", env: "CGO_ENABLED=0", needs: "behind a; needs CGO_ENABLED=0"},
		{Desc: "a newer Go", head: "//go:build a && go1.99", flags: "-tags=a,go1.99", needs: "behind a; needs Go 1.99"},
		{Desc: "an experiment", head: "//go:build goexperiment.arenas", flags: "-tags=", env: "GOEXPERIMENT=arenas", needs: "needs GOEXPERIMENT=arenas"},
		{Desc: "an architecture level", head: "//go:build a && amd64.v3", flags: "-tags=a", env: "GOAMD64=v3", needs: "behind a; needs GOAMD64=v3"},
		{Desc: "a tag nearer than a flag", head: "//go:build race || a", flags: "-tags=a", needs: "behind a"},

		{Desc: "a Go this one is past", head: "//go:build !go1.21", none: true},
		{Desc: "ignore", head: "//go:build ignore", none: true},
		{Desc: "a contradiction", head: "//go:build a && !a", none: true},
		{Desc: "a line go cannot parse", head: "//go:build a &&", none: true},
		{Desc: "a file the build holds", head: "//go:build linux || a", none: true},
		{Desc: "a name that only looks like a platform's", file: "x_unix_test.go", none: true},
		{Desc: "a name go skips", file: "_x_test.go", head: "//go:build a", none: true},
		{Desc: "a line below the package clause", head: "package p\n\n//go:build a", none: true},
	}) {
		dir := it.TempDir()
		write(it, dir, "go.mod", "module m\n\ngo 1.25.0\n")
		write(it, dir, "p.go", "package p\n")
		if f.file == "" {
			f.file = "x_test.go"
		}
		src := f.head + "\n\npackage p\n\n// When\n"
		if strings.HasPrefix(f.head, "package") {
			src = f.head + "\n\n// When\n"
		}
		write(it, dir, f.file, src)
		if f.host == "" {
			f.host = "linux/amd64"
		}
		goos, goarch, _ := strings.Cut(f.host, "/")
		toolTags := []string{goarch + ".v1"}
		if f.race {
			toolTags = append(toolTags, "race")
		}

		got := leftout.ExportContext(goos, goarch, true, f.tags, toolTags).Find([]string{dir}, "When")

		if f.none {
			gotest.Empty(it, got)
			continue
		}
		gotest.Len(it, got, 1)
		gotest.Equal(it, f.flags, strings.Join(got[0].Settings.Flags, " "))
		gotest.Equal(it, f.env, strings.Join(got[0].Settings.Env, " "))
		var needs []string
		for _, n := range got[0].Needs {
			needs = append(needs, n.Text)
		}
		gotest.ElementsMatch(it, strings.Split(f.needs, "; "), needs)

		base := []string{"GOOS=" + goos, "GOARCH=" + goarch, "CGO_ENABLED=1", "GOAMD64=v1", "GOEXPERIMENT=", "GOFLAGS=", "GOWORK=off"}
		baseFlags := []string{"-tags=" + strings.Join(f.tags, ",")}
		if f.race {
			baseFlags = append(baseFlags, "-race")
		}
		gotest.NotContains(it, held(it, dir, baseFlags, base), f.file)
		gotest.Contains(it, held(it, dir, append(baseFlags, got[0].Settings.Flags...), append(base, got[0].Settings.Env...)), f.file)
	}
}

func (s *FindTestSuite) TestWhatIsRead(t *gotest.T) {
	c := leftout.ExportContext("linux", "amd64", true, nil, nil)
	t.It("leaves a file without the word and gotest's generated ones alone", func(it *gotest.T) {
		dir := it.TempDir()
		write(it, dir, "plain_test.go", "//go:build a\n\npackage p\n")
		write(it, dir, "gotest_psuite_test.go", "//go:build a\n\npackage p // When\n")
		write(it, dir, "stated.go", "//go:build a\n\npackage p // When\n")
		gotest.Empty(it, c.Find([]string{dir, filepath.Join(dir, "missing")}, "When"))
	})
}

func (s *FindTestSuite) TestReadContext(t *gotest.T) {
	t.It("reads the tags of the flags, and finds the file they leave out", func(it *gotest.T) {
		c, err := leftout.ReadContext(it.Context(), []string{"-tags=a,b"})
		gotest.NoError(it, err)
		dir := it.TempDir()
		write(it, dir, "x_test.go", "//go:build a && b\n\npackage p // When\n")
		write(it, dir, "y_test.go", "//go:build a && !b\n\npackage p // When\n")
		got := c.Find([]string{dir}, "When")
		gotest.Len(it, got, 1)
		gotest.Equal(it, filepath.Join(dir, "y_test.go"), got[0].Path())
		gotest.Equal(it, []string{"-tags=a"}, got[0].Settings.Flags)
	})
	t.It("reports go's refusal of a flag", func(it *gotest.T) {
		_, err := leftout.ReadContext(it.Context(), []string{"-nosuchflag"})
		gotest.ErrorContains(it, err, "nosuchflag")
	})
}

func write(t *gotest.T, dir, name, src string) {
	gotest.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600))
}

// held are the test files go lists for dir's package.
func held(t *gotest.T, dir string, flags, env []string) []string {
	cmd := exec.CommandContext(t.Context(), "go", append(append([]string{"list", "-json=TestGoFiles"}, flags...), ".")...) //nolint:gosec // G204: the go tool with the suite's own flags
	cmd.Dir = dir
	cmd.Env = append(slices.Clone(os.Environ()), env...)
	out, err := cmd.Output()
	gotest.NoError(t, err, "go list %v under %v", flags, env)
	var p struct{ TestGoFiles []string }
	gotest.NoError(t, json.Unmarshal(out, &p))
	return p.TestGoFiles
}
