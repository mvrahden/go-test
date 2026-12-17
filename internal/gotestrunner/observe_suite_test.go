package gotestrunner_test

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/internal/protocol"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ObserveTestSuite: what a suite process's test log is read as.
type ObserveTestSuite struct{}

func (s *ObserveTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

// observedModule is a module in a temp dir: go.mod, pkg/data.txt and
// pkg/sub/, its files dated an hour back.
func observedModule(t *gotest.T) (root, pkg string) {
	root = t.TempDir()
	pkg = filepath.Join(root, "pkg")
	gotest.NoError(t, os.MkdirAll(filepath.Join(pkg, "sub"), 0o755))
	gotest.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module m\n"), 0o600))
	gotest.NoError(t, os.WriteFile(filepath.Join(pkg, "data.txt"), []byte("one\n"), 0o600))
	past := time.Now().Add(-time.Hour)
	for _, p := range []string{filepath.Join(pkg, "data.txt"), filepath.Join(pkg, "sub"), pkg} {
		gotest.NoError(t, os.Chtimes(p, past, past))
	}
	return root, pkg
}

var observeKey = []byte("0123456789abcdef0123456789abcdef")

func (s *ObserveTestSuite) TestALogThatIsNotWhole(t *gotest.T) {
	_, pkg := observedModule(t)
	for sub, r := range gotest.Each(t, []struct {
		Desc string
		log  string
	}{
		{"empty", ""},
		{"no header", "open data.txt\n"},
		{"cut off mid-line", "# test log\nopen data.txt\nope"},
		{"an unknown verb", "# test log\nexec /bin/true\n"},
		{"a line without a name", "# test log\nopen\n"},
	}) {
		_, whole := gotestrunner.ExportDigestTestLog(observeKey, r.log, pkg, nil, time.Now())
		gotest.False(sub, whole)
	}
}

func (s *ObserveTestSuite) TestWhatALogNames(t *gotest.T) {
	root, pkg := observedModule(t)
	outside := filepath.Join(t.TempDir(), "x")
	log := "# test log\n" +
		"getenv APP_MODE\ngetenv PWD\ngetenv GOTEST_CONTROL\ngetenv GOTEST_CI\n" +
		"open data.txt\nstat sub\nopen " + outside + "\n" +
		"open " + os.DevNull + "\nstat " + os.DevNull + "\n" +
		"chdir " + filepath.Join(pkg, "sub") + "\nopen ../data.txt\n" +
		"chdir " + filepath.Dir(root) + "\nopen data.txt\n"
	in, whole := gotestrunner.ExportDigestTestLog(observeKey, log, pkg, []string{"APP_MODE=secret"}, time.Now())

	t.When("a whole log names variables, files in and outside the module, the null device and changes of directory", func(w *gotest.T) {
		w.It("keeps the variables but those gotest sets, PWD and GOTEST_CI, beside the runtime's own", func(it *gotest.T) {
			gotest.True(it, whole)
			gotest.Empty(it, in.Blind)
			gotest.Equal(it, []string{"APP_MODE", "GODEBUG", "GOGC", "GOMAXPROCS", "GOMEMLIMIT", "GORACE", "GOTRACEBACK"}, sortedKeys(in.Env))
			gotest.NotEqual(it, "secret", in.Env["APP_MODE"])
		})
		w.It("keeps the files in the module by their place in it, resolved against the directory changed into", func(it *gotest.T) {
			gotest.Equal(it, []string{"chdir pkg/sub", "open pkg/data.txt", "stat pkg/sub"}, sortedKeys(in.Files))
		})
	})
}

func sortedKeys(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }

func (s *ObserveTestSuite) TestAFileChangedWhileItRan(t *gotest.T) {
	_, pkg := observedModule(t)
	started := time.Now().Add(-time.Minute)
	gotest.NoError(t, os.WriteFile(filepath.Join(pkg, "late.txt"), []byte("x"), 0o600))
	in, whole := gotestrunner.ExportDigestTestLog(observeKey, "# test log\nopen data.txt\nopen late.txt\n", pkg, nil, started)
	gotest.True(t, whole)
	gotest.Equal(t, "a file changed while it ran: pkg/late.txt", in.Blind)
}

func (s *ObserveTestSuite) TestTwoProcessesOfAPackage(t *gotest.T) {
	a := &protocol.ObservedInputs{Env: map[string]string{"A": "1"}, Files: map[string]string{"open f": "x"}}
	b := &protocol.ObservedInputs{Env: map[string]string{"B": "2"}, Files: map[string]string{"open g": "y"}}
	other := &protocol.ObservedInputs{Files: map[string]string{"open f": "z"}}
	blind := &protocol.ObservedInputs{Blind: "a program started"}

	t.When("the inputs of two processes of one package are united", func(w *gotest.T) {
		w.It("keeps what either read", func(it *gotest.T) {
			u := gotestrunner.ExportUnite(a, b)
			gotest.Equal(it, map[string]string{"A": "1", "B": "2"}, u.Env)
			gotest.Equal(it, map[string]string{"open f": "x", "open g": "y"}, u.Files)
		})
		w.It("is blind when either is", func(it *gotest.T) {
			gotest.Equal(it, "a program started", gotestrunner.ExportUnite(a, blind).Blind)
			gotest.Equal(it, "a program started", gotestrunner.ExportUnite(blind, a).Blind)
		})
		w.It("is blind when one file was read as two contents", func(it *gotest.T) {
			gotest.Equal(it, "a file changed while it ran: f", gotestrunner.ExportUnite(a, other).Blind)
		})
	})
}

func (s *ObserveTestSuite) TestWhatDiffersNow(t *gotest.T) {
	_, pkg := observedModule(t)
	in, _ := gotestrunner.ExportDigestTestLog(observeKey, "# test log\ngetenv APP_MODE\nopen data.txt\nopen sub\n", pkg, []string{"APP_MODE=a"}, time.Now())
	same := gotestrunner.ExportInputsChanged(observeKey, in, pkg, []string{"APP_MODE=a"})
	variable := gotestrunner.ExportInputsChanged(observeKey, in, pkg, []string{"APP_MODE=b"})
	unset := gotestrunner.ExportInputsChanged(observeKey, in, pkg, nil)
	gotest.NoError(t, os.WriteFile(filepath.Join(pkg, "data.txt"), []byte("two\n"), 0o600))
	edited := gotestrunner.ExportInputsChanged(observeKey, in, pkg, []string{"APP_MODE=a"})
	gotest.NoError(t, os.WriteFile(filepath.Join(pkg, "data.txt"), []byte("one\n"), 0o600))
	reverted := gotestrunner.ExportInputsChanged(observeKey, in, pkg, []string{"APP_MODE=a"})
	gotest.NoError(t, os.WriteFile(filepath.Join(pkg, "sub", "new.txt"), nil, 0o600))
	listed := gotestrunner.ExportInputsChanged(observeKey, in, pkg, []string{"APP_MODE=a"})

	t.When("kept inputs are compared with the tree and the environment now", func(w *gotest.T) {
		w.It("names nothing when all match, a file edited and reverted included", func(it *gotest.T) {
			gotest.Empty(it, same)
			gotest.Empty(it, reverted)
		})
		w.It("names a variable set to another value or unset", func(it *gotest.T) {
			gotest.Equal(it, "$APP_MODE", variable)
			gotest.Equal(it, "$APP_MODE", unset)
		})
		w.It("names a file whose bytes differ and a directory listed whose entries differ", func(it *gotest.T) {
			gotest.Equal(it, "pkg/data.txt", edited)
			gotest.Equal(it, "pkg/sub", listed)
		})
	})
}

func (s *ObserveTestSuite) TestTheKey(t *gotest.T) {
	cache := t.TempDir()
	_, err := gotestrunner.ExportInputsKeyIn(cache, false)
	gotest.Error(t, err)
	first, err := gotestrunner.ExportInputsKeyIn(cache, true)
	gotest.NoError(t, err)
	again, err := gotestrunner.ExportInputsKeyIn(cache, true)
	gotest.NoError(t, err)
	gotest.Len(t, first, 32)
	gotest.Equal(t, first, again)
	info, err := os.Stat(filepath.Join(cache, "inputs.key"))
	gotest.NoError(t, err)
	if runtime.GOOS != "windows" { // its files have no such mode
		gotest.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func (s *ObserveTestSuite) TestWhatIsNeverObserved(t *gotest.T) {
	for sub, r := range gotest.Each(t, []struct { //nolint:gocritic // rangeValCopy: a table row
		Desc   string
		target gotestrunner.SuiteTarget
		env    []string
		want   string
	}{
		{"a user's test log", gotestrunner.SuiteTarget{RunFlags: []string{"-test.v", "--test.testlogfile", "x"}}, nil, "-test.testlogfile was given"},
		{"a benchmark", gotestrunner.SuiteTarget{Bench: true}, nil, "it ran benchmarks"},
		{"an -exec command", gotestrunner.SuiteTarget{Exec: []string{"wrap"}}, nil, "it ran under -exec"},
		{"a shared fixture", gotestrunner.SuiteTarget{}, []string{"GOTEST_SHARED_STATE_FILE=/tmp/s"}, "it binds a shared fixture"},
		{"a plain suite", gotestrunner.SuiteTarget{RunFlags: []string{"-test.v"}}, nil, ""},
	}) {
		gotest.Equal(sub, r.want, gotestrunner.ExportBlindBefore(&r.target, r.env))
	}
}
