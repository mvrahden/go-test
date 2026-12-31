package gotestgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/mvrahden/go-test/internal/about"
	"github.com/mvrahden/go-test/internal/genstub"
	"github.com/mvrahden/go-test/internal/gotestast"
	"github.com/mvrahden/go-test/internal/goversion"
	"github.com/mvrahden/go-test/internal/pkgload"
	"github.com/mvrahden/go-test/internal/pkgpattern"
	"golang.org/x/tools/go/packages"
)

type GenerateResults []*GenerateResult
type GenerateResult struct {
	AbsPath                        string              // absolute directory path of the package
	PkgPath                        string              // import path (e.g. "github.com/foo/bar")
	ModulePath                     string              // path of the module the package belongs to, "" for none
	PTest                          []byte              // generated internal test source
	PXTest                         []byte              // generated external test source
	SuiteNames                     []string            // suites with a test run: test methods or fuzz seeds (e.g. "FooTestSuite")
	TestlessSuiteNames             []string            // suites in SuiteNames without a Test<Suite> function: they run for their fuzz seeds alone
	BenchSuiteNames                []string            // suite struct identifiers with >=1 effective benchmark method
	FuzzFuncsBySuite               map[string][]string // suite identifier → generated Fuzz<Suite>_<Method> func names
	FuzzParamsByFunc               map[string][]string // generated fuzz func name → corpus type of each value the engine feeds it
	FuzzDecodedFuncs               map[string]bool     // generated fuzz func names whose input is decoded from the engine's leaves
	SkippedSuiteNames              []string            // identifiers of suites excluded by focus/X_ rules
	ExclusiveSuiteNames            []string            // identifiers of suites with SuiteConfig{Exclusive: true} — dispatched alone, after the parallel bulk
	GroupBySuite                   map[string]string   // suite identifier → SuiteConfig.ExclusiveGroup, for suites in a named group
	SuiteRequiredSharedFixtureKeys map[string][]string // suite identifier → required state keys
	StdlibTestCount                int                 // stdlib func TestX(*testing.T) declarations — reported, never run by gotest
	TestCases                      []string            // "Test<Suite>/<Method>" of every effective test method, in source order
	TwinCases                      []string            // additional external methods for selection only, including Go duplicate suffixes
	FuzzCases                      []string            // generated Fuzz<Suite>_<Method> wrapper names, in source order
	BenchCases                     []string            // "Benchmark<Suite>/<Method>" of every effective benchmark method, in source order
}

// countStdlibTests counts top-level runnable stdlib test functions — Test*,
// Benchmark*, Fuzz* (single *testing.T/B/F param) and Example* — across the
// given package variants, excluding TestMain, non-test files, and generated
// runner files. gotest never runs these; they are counted so the runner can
// report them honestly.
func countStdlibTests(pkgs ...*packages.Package) int {
	n := 0
	for _, pkg := range pkgs {
		if pkg == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			filename := pkg.Fset.Position(file.Pos()).Filename
			if !strings.HasSuffix(filename, "_test.go") || about.PSuiteRegex.MatchString(filepath.Base(filename)) {
				continue
			}
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Recv != nil || fd.Name.Name == "TestMain" {
					continue
				}
				name := fd.Name.Name
				if strings.HasPrefix(name, "Example") {
					n++
					continue
				}
				isPrefixed := strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Benchmark") || strings.HasPrefix(name, "Fuzz")
				if !isPrefixed || !gotestast.IsGoTestName(name) {
					continue
				}
				if fd.Type.Params == nil || len(fd.Type.Params.List) != 1 || len(fd.Type.Params.List[0].Names) > 1 {
					continue
				}
				star, ok := fd.Type.Params.List[0].Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				if sel, ok := star.X.(*ast.SelectorExpr); ok {
					switch sel.Sel.Name {
					case "T", "B", "F":
						n++
					}
				}
			}
		}
	}
	return n
}

// packageLoadMode type-checks single packages from source and reads their
// dependencies from export data, for loads without tests. A dependency's
// source is loaded only where binding needs it, see sourceLoader.
const packageLoadMode = packages.NeedModule | packages.NeedSyntax | packages.NeedName | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedFiles

func CollectFromLoaded(loadResults []*LoadResult) (gotestast.TestSuiteSpecSet, error) {
	var allSuites gotestast.TestSuiteSpecSet
	for _, lr := range loadResults {
		c := collector{sources: lr.sources}
		ptestCollected := c.CollectSuiteSpecs(lr.Ptest)
		if err := collectorError(lr.Ptest, ptestCollected.Errs); err != nil {
			return nil, err
		}
		pxtestCollected := c.CollectSuiteSpecs(lr.Pxtest)
		if err := collectorError(lr.Pxtest, pxtestCollected.Errs); err != nil {
			return nil, err
		}
		allSuites = append(allSuites, ptestCollected.Suites...)
		allSuites = append(allSuites, pxtestCollected.Suites...)
	}
	return allSuites, nil
}

// BrokenPackage identifies a matched package that failed to load. Suite
// discovery requires a successful parse and type-check, so a package that
// fails either cannot be distinguished from one with no suites — it must
// carry a build-failure verdict of its own, never disappear from the result.
type BrokenPackage struct {
	PkgPath string
	Dir     string
	// Errors are the diagnostics as go test prints them: the compiler's
	// report when the build ran, starting with its `# pkg [pkg.test]`
	// header, else one line per load or type error.
	Errors []string

	compilerReport bool
}

// loadErrors returns p's own errors, or, when p is clean itself but an
// import does not compile, that import's: go test fails p's build with them.
func loadErrors(p *packages.Package) []packages.Error {
	if len(p.Errors) > 0 || !p.IllTyped {
		return p.Errors
	}
	return importErrors(p)
}

// importErrors returns the errors of the packages p reaches through its
// imports that have errors of their own, in import path order. A failed
// import whose package carries no error is named, so the result is never empty.
func importErrors(p *packages.Package) []packages.Error {
	var errs []packages.Error
	seen := map[string]bool{}
	var visit func(p *packages.Package)
	visit = func(p *packages.Package) {
		for _, path := range slices.Sorted(maps.Keys(p.Imports)) {
			imp := p.Imports[path]
			if seen[imp.ID] {
				continue
			}
			seen[imp.ID] = true
			if len(imp.Errors) > 0 {
				errs = append(errs, imp.Errors...)
				continue
			}
			visit(imp)
		}
	}
	visit(p)
	if len(errs) == 0 {
		errs = []packages.Error{{Msg: "a package " + p.PkgPath + " imports does not compile"}}
	}
	return errs
}

// LoadResult holds the parsed packages for a given import path,
// split into internal-test (ptest) and external-test (pxtest) packages.
type LoadResult struct {
	PkgDir       string
	PkgPath      string
	Ptest        *packages.Package
	Pxtest       *packages.Package
	hasProdFiles bool
	sources      *sourceLoader
}

func (lr *LoadResult) IsTestOnly() bool {
	return !lr.hasProdFiles
}

// InMainModule reports whether the package belongs to a main module, a
// go.work module included: the only packages generated files are written
// into. A dependency's suites still run, from an overlay.
func (lr *LoadResult) InMainModule() bool {
	for _, p := range []*packages.Package{lr.Ptest, lr.Pxtest} {
		if p != nil && p.Module != nil {
			return p.Module.Main
		}
	}
	return false
}

// ModulePath is the path of the module the package belongs to, "" for none.
func (lr *LoadResult) ModulePath() string {
	for _, p := range []*packages.Package{lr.Ptest, lr.Pxtest} {
		if p != nil && p.Module != nil {
			return p.Module.Path
		}
	}
	return ""
}

// loadPackages is the shared core for all package-loading variants. Matched
// packages that fail to load are returned as BrokenPackage entries: every
// package a pattern matches must end in exactly one verdict, and a load
// failure is a verdict, not an absence. Matched packages without test files
// are named in noTestFiles, for the same reason. matched names every package
// the patterns matched, in load order.
//
// graph is what go listed: every matched package, its test variants and
// test main, with their dependencies reachable.
func loadPackages(targetPkgs []string, buildFlags []string) (loaded []*LoadResult, broken []BrokenPackage, noTestFiles, matched []string, graph []*packages.Package, err error) {
	cfg := &pkgload.Config{
		Tests:     true,
		Fset:      token.NewFileSet(),
		ParseFile: about.ParseStubbingGenerated,
		Graph:     func(roots []*packages.Package) { graph = roots },
	}
	// A broken package is built for its report, from disk, so the go
	// command takes the stubs too.
	loadFlags, unstub, err := genstub.LoadFlags("", targetPkgs, buildFlags)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	defer unstub()
	if len(loadFlags) > 0 {
		cfg.BuildFlags = loadFlags
	}
	totalFoundPkgs, err := pkgload.Load(cfg, targetPkgs...)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	if err := goversion.Check(totalFoundPkgs); err != nil {
		return nil, nil, nil, nil, nil, err
	}
	seen := map[string]bool{}
	for _, p := range totalFoundPkgs {
		pkgPath := strings.TrimSuffix(p.PkgPath, "_test")
		if pkgPath == "" {
			pkgPath = p.ID
		}
		if !strings.HasSuffix(p.ID, ".test") && !seen[pkgPath] {
			seen[pkgPath] = true
			matched = append(matched, pkgPath)
		}
	}

	brokenByPath := map[string]*BrokenPackage{}
	brokenMsgSeen := map[string]map[string]bool{}
	var loadedTestPkgs []*packages.Package
	for _, p := range totalFoundPkgs {
		if errs := loadErrors(p); len(errs) > 0 {
			pkgPath := strings.TrimSuffix(p.PkgPath, "_test")
			if pkgPath == "" {
				pkgPath = p.ID
			}
			if strings.HasSuffix(pkgPath, ".test") {
				// Synthesized test-main package: its errors duplicate the
				// diagnostics of the variants it links.
				continue
			}
			bp := brokenByPath[pkgPath]
			if bp == nil {
				bp = &BrokenPackage{PkgPath: pkgPath, Dir: DeterminePkgDir(p)}
				brokenByPath[pkgPath] = bp
				brokenMsgSeen[pkgPath] = map[string]bool{}
			}
			// Package variants (ptest, pxtest) repeat the same diagnostics;
			// each distinct message is reported once per package. The
			// compiler's own report (`# pkg [pkg.test]` and its lines, which
			// go list relays position-less) is the one go test prints, so it
			// is kept whole and the type errors restating it are dropped.
			for _, e := range errs {
				if e.Kind == packages.ListError && strings.HasPrefix(e.Msg, "# ") {
					if !bp.compilerReport {
						bp.compilerReport = true
						bp.Errors = []string{strings.TrimRight(e.Msg, "\n")}
					}
					continue
				}
				if bp.compilerReport {
					continue
				}
				msg := e.Error()
				if e.Pos == "" {
					// go test prints a position-less error bare, not as "-: msg".
					msg = e.Msg
				}
				if !brokenMsgSeen[pkgPath][msg] {
					brokenMsgSeen[pkgPath][msg] = true
					bp.Errors = append(bp.Errors, msg)
				}
			}
			if hint := missingGotestHint(bp.Errors); hint != "" && !brokenMsgSeen[pkgPath][hint] {
				brokenMsgSeen[pkgPath][hint] = true
				bp.Errors = append(bp.Errors, hint)
			}
			continue
		}
		// Packages outside any module (std, GOPATH) hold no suites,
		// but go test gives them a verdict, so they get one too.
		loadedTestPkgs = append(loadedTestPkgs, p)
	}
	broken = make([]BrokenPackage, 0, len(brokenByPath))
	for _, bp := range brokenByPath {
		broken = append(broken, *bp)
	}
	sort.Slice(broken, func(i, j int) bool { return broken[i].PkgPath < broken[j].PkgPath })
	// A package with test files has a test main, "<id>.test".
	ids := make(map[string]bool, len(totalFoundPkgs))
	for _, p := range totalFoundPkgs {
		ids[p.ID] = true
	}
	for _, p := range loadedTestPkgs {
		if p.ID == p.PkgPath && !ids[p.ID+".test"] && !strings.HasSuffix(p.ID, ".test") {
			noTestFiles = append(noTestFiles, p.PkgPath)
		}
	}
	if len(loadedTestPkgs) == 0 {
		return nil, broken, noTestFiles, matched, graph, nil
	}

	prodPkgs := make(map[string]bool)
	for _, p := range loadedTestPkgs {
		if strings.Contains(p.ID, "[") || strings.HasSuffix(p.ID, ".test") {
			continue
		}
		for _, f := range p.GoFiles {
			if !strings.HasSuffix(f, "_test.go") {
				prodPkgs[p.PkgPath] = true
				break
			}
		}
	}

	var testVariants []*packages.Package
	for _, item := range loadedTestPkgs {
		if strings.HasSuffix(item.ID, ".test]") {
			testVariants = append(testVariants, item)
		}
	}
	loadedTestPkgs = testVariants
	pkgOrder := map[string]int{}
	for i, p := range totalFoundPkgs {
		path := strings.TrimSuffix(p.PkgPath, "_test")
		if _, exists := pkgOrder[path]; !exists {
			pkgOrder[path] = i
		}
	}

	sources := newSourceLoader(buildFlags, cfg.Fset)
	testPkgMap := map[string]*LoadResult{}
	var res []*LoadResult
	for _, p := range loadedTestPkgs {
		isPxTest := strings.HasSuffix(p.Name, "_test")
		pkgPath := p.PkgPath
		if isPxTest {
			pkgPath = strings.TrimSuffix(pkgPath, "_test")
		}
		lr, ok := testPkgMap[pkgPath]
		if !ok {
			lr = &LoadResult{PkgPath: pkgPath, PkgDir: DeterminePkgDir(p), hasProdFiles: prodPkgs[pkgPath], sources: sources}
			testPkgMap[pkgPath] = lr
			res = append(res, lr)
		}
		if !isPxTest {
			lr.Ptest = p
		} else {
			lr.Pxtest = p
		}
	}
	// A package broken in one variant must not run its intact variants: the
	// test build for that package fails as a whole, so the verdict is the
	// broken entry, not a partial run.
	var intact []*LoadResult
	for _, lr := range res {
		if brokenByPath[lr.PkgPath] == nil {
			intact = append(intact, lr)
		}
	}
	res = intact
	sort.SliceStable(res, func(i, j int) bool {
		return pkgOrder[res[i].PkgPath] < pkgOrder[res[j].PkgPath]
	})
	return res, broken, noTestFiles, matched, graph, nil
}

// LoadPackages loads and groups test packages for the given target patterns.
// Broken packages are returned separately; the caller decides whether they
// abort the command or become failed-package verdicts.
func LoadPackages(targetPkgs []string, buildFlags []string) ([]*LoadResult, []BrokenPackage, error) {
	res, broken, _, _, _, err := loadPackages(targetPkgs, buildFlags)
	return res, broken, err
}

// LoadPackagesMatching is LoadPackages that also reports whether the
// patterns matched any package at all.
func LoadPackagesMatching(targetPkgs []string, buildFlags []string) (loaded []*LoadResult, broken []BrokenPackage, matched bool, err error) {
	loaded, broken, _, all, _, err := loadPackages(targetPkgs, buildFlags)
	return loaded, broken, len(all) > 0, err
}

// RunPackages is what a run loads: every matched package, each owed a verdict.
type RunPackages struct {
	Loaded []*LoadResult
	Broken []BrokenPackage
	// NoTestFiles are the matched packages without test files.
	NoTestFiles []string
	// Unmatched are the patterns that matched no package while others did.
	Unmatched []string
	// Order is every matched package in the order go test reports them.
	Order []string
	// Graph is every matched package, its test variants and test main, as
	// go listed them, with what they import.
	Graph []*packages.Package
}

// NoPackagesError is a run whose patterns matched no package: it would verify
// nothing, so it cannot pass.
type NoPackagesError struct {
	Patterns []string
}

func (e *NoPackagesError) Error() string {
	quoted := make([]string, len(e.Patterns))
	for i, p := range e.Patterns {
		quoted[i] = strconv.Quote(p)
	}
	return strings.Join(quoted, ", ") + " matched no packages"
}

// LoadRunPackages is LoadPackages for a run, which owes every matched package
// a verdict: it also names those without test files, and fails with a
// *NoPackagesError when the patterns match no package at all.
func LoadRunPackages(targetPkgs []string, buildFlags []string) (RunPackages, error) {
	loaded, broken, noTestFiles, matched, graph, err := loadPackages(targetPkgs, buildFlags)
	if err != nil {
		return RunPackages{}, err
	}
	if len(matched) == 0 {
		return RunPackages{}, &NoPackagesError{Patterns: targetPkgs}
	}
	listed, unmatched := listPatterns("", targetPkgs, buildFlags)
	return RunPackages{
		Loaded:      loaded,
		Broken:      broken,
		NoTestFiles: noTestFiles,
		Unmatched:   unmatched,
		Order:       reportOrder(matched, listed),
		Graph:       graph,
	}, nil
}

// listPatterns expands several patterns as go test does: the packages in its
// order, and the patterns that match none, as go list warns about them. A
// lone pattern needs neither: what loaded is what it matched. Best effort,
// the result only orders and warns.
//
// dir is where go runs, "" the current directory.
func listPatterns(dir string, patterns, buildFlags []string) (listed, unmatched []string) {
	if len(patterns) < 2 {
		return nil, nil
	}
	patterns = pkgpattern.Clean(patterns)
	args := append([]string{"list", "-e", "-find", "-f", "{{.ImportPath}}"}, buildFlags...)
	cmd := exec.Command("go", append(args, patterns...)...) //nolint:gosec // G204: the go tool with the run's own patterns
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	return strings.Fields(stdout.String()), unmatchedWarnings(stderr.String())
}

// unmatchedWarnings names the patterns go list warned matched no packages.
func unmatchedWarnings(stderr string) (unmatched []string) {
	for line := range strings.Lines(stderr) {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "go: warning: ")
		if !ok {
			continue
		}
		quoted, ok := strings.CutSuffix(rest, " matched no packages")
		if !ok {
			continue
		}
		if p, err := strconv.Unquote(quoted); err == nil {
			unmatched = append(unmatched, p)
		}
	}
	return unmatched
}

// UnmatchedPatterns names the patterns that match no package while others
// do, as go list warns about them; dir is where go runs, "" the current
// directory. Best effort: the result only warns.
func UnmatchedPatterns(dir string, patterns, buildFlags []string) []string {
	_, unmatched := listPatterns(dir, patterns, buildFlags)
	return unmatched
}

// PackageDir is a package a pattern matched, listed without loading it.
type PackageDir struct {
	ImportPath string
	Dir        string // "" when Err says why there is none
	Main       bool   // in a main module, see LoadResult.InMainModule
	Err        string
}

// ListPackageDirs expands patterns as go list does, without loading the
// packages: one that does not compile, e.g. under a stale generated file, is
// listed all the same. unmatched names the patterns that matched nothing.
// dir is where go runs, "" the current directory.
func ListPackageDirs(dir string, patterns, buildFlags []string) (pkgs []PackageDir, unmatched []string, err error) {
	args := append([]string{"list", "-e", "-find", "-json=ImportPath,Dir,Module,Error"}, buildFlags...)
	cmd := exec.Command("go", append(args, pkgpattern.Clean(patterns)...)...) //nolint:gosec // G204: the go tool with the command's own patterns
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	dec := json.NewDecoder(&stdout)
	for dec.More() {
		var p struct {
			ImportPath string
			Dir        string
			Module     *struct{ Main bool }
			Error      *struct{ Err string }
		}
		if err := dec.Decode(&p); err != nil {
			return nil, nil, fmt.Errorf("go list: %w", err)
		}
		pd := PackageDir{ImportPath: p.ImportPath, Dir: p.Dir, Main: p.Module != nil && p.Module.Main}
		if p.Error != nil {
			pd.Err = p.Error.Err
		}
		pkgs = append(pkgs, pd)
	}
	return pkgs, unmatchedWarnings(stderr.String()), nil
}

// reportOrder orders the matched packages as go test reports them: as go
// list expanded several patterns, else as it walks a single one, path
// segment by segment.
func reportOrder(matched, listed []string) []string {
	rest := map[string]bool{}
	for _, p := range matched {
		rest[p] = true
	}
	order := make([]string, 0, len(matched))
	for _, p := range listed {
		if rest[p] {
			order = append(order, p)
			delete(rest, p)
		}
	}
	var tail []string
	for _, p := range matched {
		if rest[p] {
			tail = append(tail, p)
		}
	}
	// "/" sorts first, as a segment ending before its sibling does.
	segments := func(p string) string { return strings.ReplaceAll(p, "/", "\x00") }
	sort.SliceStable(tail, func(i, j int) bool { return segments(tail[i]) < segments(tail[j]) })
	return append(order, tail...)
}

func GenerateFromLoaded(loadResults []*LoadResult) (GenerateResults, []SharedFixtureInfo, error) {
	return generateFromLoaded(loadResults, true, false)
}

// GenerateFromLoadedOpts is GenerateFromLoaded with an explicit harvestSeeds
// switch — when false, no gotest.Each/literal-call scanning happens and
// generated fuzz wrappers get no harvested f.Add(...) seed lines.
func GenerateFromLoadedOpts(loadResults []*LoadResult, harvestSeeds bool) (GenerateResults, []SharedFixtureInfo, error) {
	return generateFromLoaded(loadResults, harvestSeeds, false)
}

// GenerateHarness is GenerateFromLoaded for files that are kept: each
// package's harness holds every suite and method it declares, a focused
// one beside the others. Only a run narrows by focus.
func GenerateHarness(loadResults []*LoadResult) (GenerateResults, []SharedFixtureInfo, error) {
	return generateFromLoaded(loadResults, true, true)
}

func generateFromLoaded(loadResults []*LoadResult, harvestSeeds, whole bool) (GenerateResults, []SharedFixtureInfo, error) {
	if err := CheckRuntimeVersion(loadResults); err != nil {
		return nil, nil, err
	}
	sharedSeen := map[string]bool{}
	var allSharedFixtures []SharedFixtureInfo

	// Focus is a property of the whole run: collect every package first.
	type collected struct{ ptest, pxtest CollectorResult }
	all := make([]collected, len(loadResults))
	focusRun := false
	for i, lr := range loadResults {
		c := collector{sources: lr.sources}
		all[i].ptest = c.CollectSuiteSpecs(lr.Ptest)
		if err := collectorError(lr.Ptest, all[i].ptest.Errs); err != nil {
			return nil, nil, err
		}
		all[i].pxtest = c.CollectSuiteSpecs(lr.Pxtest)
		if err := collectorError(lr.Pxtest, all[i].pxtest.Errs); err != nil {
			return nil, nil, err
		}
		if whole {
			all[i].ptest.Suites.IgnoreFocus()
			all[i].pxtest.Suites.IgnoreFocus()
		}
		if err := orphanError(lr); err != nil {
			return nil, nil, err
		}
		focusRun = focusRun || all[i].ptest.Suites.Focuses() || all[i].pxtest.Suites.Focuses()
	}

	generateOne := func(lr *LoadResult, i int) (*GenerateResult, error) {
		c := collector{sources: lr.sources}
		ptestCollected, pxtestCollected := all[i].ptest, all[i].pxtest

		ptestSpec, err := c.applyInRun(ptestCollected, focusRun)
		if err != nil {
			return nil, err
		}
		pxtestSpec, err := c.applyInRun(pxtestCollected, focusRun)
		if err != nil {
			return nil, err
		}

		fuzzParams := map[string][]string{}
		fuzzDecoded := map[string]bool{}
		ptestBuf, ptestReqKeys, err := generateForPkg(lr.Ptest, lr.sources, ptestSpec, ptestCollected, sharedSeen, &allSharedFixtures, harvestSeeds, fuzzParams, fuzzDecoded)
		if err != nil {
			return nil, locate(lr.Ptest, err)
		}
		pxtestBuf, pxtestReqKeys, err := generateForPkg(lr.Pxtest, lr.sources, pxtestSpec, pxtestCollected, sharedSeen, &allSharedFixtures, harvestSeeds, fuzzParams, fuzzDecoded)
		if err != nil {
			return nil, locate(lr.Pxtest, err)
		}

		seen := map[string]bool{}
		var suiteNames []string
		var exclusiveNames []string
		var testlessNames []string
		var caselessSkipped []string
		exclusiveSeen := map[string]bool{}
		var groupBySuite map[string]string
		for _, effective := range []gotestast.TestSuiteSpecSet{ptestSpec.EffectiveTestSuites, pxtestSpec.EffectiveTestSuites} {
			for _, s := range effective {
				id := s.Identifier()
				if seen[id] {
					continue
				}
				seen[id] = true
				// A suite runs in a test run for its test methods or its fuzz
				// seeds. Benchmark-only suites have no test run at all.
				if len(s.TestCases()) == 0 && len(s.Fuzzers()) == 0 {
					if s.DeclaresTests() {
						caselessSkipped = append(caselessSkipped, id)
					}
					continue
				}
				suiteNames = append(suiteNames, id)
				if len(s.TestCases()) == 0 && !s.DeclaresTests() {
					testlessNames = append(testlessNames, id)
				}
				if s.IsExclusive() && !exclusiveSeen[id] {
					exclusiveSeen[id] = true
					exclusiveNames = append(exclusiveNames, id)
				}
				if g := s.ExclusiveGroup(); g != "" {
					if groupBySuite == nil {
						groupBySuite = map[string]string{}
					}
					groupBySuite[id] = g
				}
			}
		}

		benchSeen := map[string]bool{}
		var benchNames []string
		for _, s := range ptestSpec.EffectiveTestSuites {
			if len(s.Benchmarks()) == 0 {
				continue
			}
			id := s.Identifier()
			if !benchSeen[id] {
				benchSeen[id] = true
				benchNames = append(benchNames, id)
			}
		}
		for _, s := range pxtestSpec.EffectiveTestSuites {
			if len(s.Benchmarks()) == 0 {
				continue
			}
			id := s.Identifier()
			if !benchSeen[id] {
				benchSeen[id] = true
				benchNames = append(benchNames, id)
			}
		}

		fuzzFuncsBySuite := map[string][]string{}
		seenFuzzFuncs := map[string]bool{}
		var fuzzCases []string
		for _, effective := range []gotestast.TestSuiteSpecSet{ptestSpec.EffectiveTestSuites, pxtestSpec.EffectiveTestSuites} {
			for _, s := range effective {
				for _, fz := range s.Fuzzers() {
					id := s.Identifier()
					name := fmt.Sprintf("Fuzz%s_%s", id, fz.Identifier())
					if seenFuzzFuncs[name] {
						continue
					}
					seenFuzzFuncs[name] = true
					fuzzFuncsBySuite[id] = append(fuzzFuncsBySuite[id], name)
					fuzzCases = append(fuzzCases, name)
				}
			}
		}

		var testCases, benchCases []string
		caseSeen := map[string]bool{}
		for _, effective := range []gotestast.TestSuiteSpecSet{ptestSpec.EffectiveTestSuites, pxtestSpec.EffectiveTestSuites} {
			for _, s := range effective {
				id := s.Identifier()
				if caseSeen[id] {
					continue
				}
				caseSeen[id] = true
				for _, m := range s.TestCases() {
					testCases = append(testCases, "Test"+id+"/"+m.Identifier())
				}
				for _, m := range s.Benchmarks() {
					benchCases = append(benchCases, "Benchmark"+id+"/"+m.Identifier())
				}
			}
		}

		skippedNames := caselessSkipped
		for _, s := range ptestSpec.SkippedTestSuites {
			id := s.Identifier()
			if !seen[id] {
				seen[id] = true
				skippedNames = append(skippedNames, id)
			}
		}
		for _, s := range pxtestSpec.SkippedTestSuites {
			id := s.Identifier()
			if !seen[id] {
				seen[id] = true
				skippedNames = append(skippedNames, id)
			}
		}

		// Merge per-suite required shared fixture keys from both test suffixes.
		var mergedReqKeys map[string][]string
		if len(ptestReqKeys) > 0 || len(pxtestReqKeys) > 0 {
			mergedReqKeys = make(map[string][]string, len(ptestReqKeys)+len(pxtestReqKeys))
			maps.Copy(mergedReqKeys, ptestReqKeys)
			maps.Copy(mergedReqKeys, pxtestReqKeys)
		}

		var fuzzFuncsBySuiteResult map[string][]string
		if len(fuzzFuncsBySuite) > 0 {
			fuzzFuncsBySuiteResult = fuzzFuncsBySuite
		}
		var fuzzParamsResult map[string][]string
		if len(fuzzParams) > 0 {
			fuzzParamsResult = fuzzParams
		}
		var fuzzDecodedResult map[string]bool
		if len(fuzzDecoded) > 0 {
			fuzzDecodedResult = fuzzDecoded
		}

		return &GenerateResult{
			AbsPath:                        lr.PkgDir,
			PkgPath:                        lr.PkgPath,
			ModulePath:                     lr.ModulePath(),
			PTest:                          ptestBuf,
			PXTest:                         pxtestBuf,
			SuiteNames:                     suiteNames,
			TestlessSuiteNames:             testlessNames,
			BenchSuiteNames:                benchNames,
			FuzzFuncsBySuite:               fuzzFuncsBySuiteResult,
			FuzzParamsByFunc:               fuzzParamsResult,
			FuzzDecodedFuncs:               fuzzDecodedResult,
			SkippedSuiteNames:              skippedNames,
			ExclusiveSuiteNames:            exclusiveNames,
			GroupBySuite:                   groupBySuite,
			SuiteRequiredSharedFixtureKeys: mergedReqKeys,
			StdlibTestCount:                countStdlibTests(lr.Ptest, lr.Pxtest),
			TestCases:                      testCases,
			TwinCases:                      twinCases(ptestSpec.EffectiveTestSuites, pxtestSpec.EffectiveTestSuites),
			FuzzCases:                      fuzzCases,
			BenchCases:                     benchCases,
		}, nil
	}
	results := make([]*GenerateResult, len(loadResults))
	for i, lr := range loadResults {
		var err error
		if results[i], err = generateOne(lr, i); err != nil {
			return nil, nil, err
		}
	}
	sort.Slice(allSharedFixtures, func(i, j int) bool {
		if allSharedFixtures[i].PkgPath != allSharedFixtures[j].PkgPath {
			return allSharedFixtures[i].PkgPath < allSharedFixtures[j].PkgPath
		}
		return allSharedFixtures[i].Identifier < allSharedFixtures[j].Identifier
	})
	return results, allSharedFixtures, nil
}

// generateForPkg renders one package variant. fuzzParams and fuzzDecoded are
// filled in place with the corpus shape of every fuzz target the variant
// declares and the targets that decode their input, so the internal and
// external variants of the same package accumulate into one map.
func generateForPkg(pkg *packages.Package, sources *sourceLoader, spec SpecOutcome, collected CollectorResult, sharedSeen map[string]bool, allShared *[]SharedFixtureInfo, harvestSeeds bool, fuzzParams map[string][]string, fuzzDecoded map[string]bool) ([]byte, map[string][]string, error) { //nolint:gocritic // hugeParam: stable API
	if pkg == nil || len(spec.EffectiveTestSuites) == 0 {
		return nil, nil, nil
	}

	resolved, err := bind(pkg, sources, spec.EffectiveTestSuites, collected.Fixtures)
	if err != nil {
		return nil, nil, err
	}

	for i := range resolved.RequiredSharedFixtures {
		key := resolved.RequiredSharedFixtures[i].PkgPath + "." + resolved.RequiredSharedFixtures[i].Identifier
		if !sharedSeen[key] {
			sharedSeen[key] = true
			*allShared = append(*allShared, resolved.RequiredSharedFixtures[i])
		}
	}

	var suiteReqKeys map[string][]string
	if len(resolved.SuiteRequiredSharedFixtureKeys) > 0 {
		suiteReqKeys = resolved.SuiteRequiredSharedFixtureKeys
	}

	r := renderer{}
	if sources != nil {
		r.tags = tagsFromBuildFlags(sources.buildFlags)
	}
	buf, fans, err := r.RenderTestSuiteSpec(pkg, spec, resolved, harvestSeeds)
	if fans != nil {
		maps.Copy(fuzzParams, fans.ParamsByFunc)
		maps.Copy(fuzzDecoded, fans.DecodedFuncs)
	}
	return buf, suiteReqKeys, err
}

// missingGotestHint names the fix when a package fails because its module
// does not require gotest: the import error alone reads like a typo.
func missingGotestHint(errs []string) string {
	for _, e := range errs {
		if strings.Contains(e, "could not import github.com/mvrahden/go-test/") {
			return "this module does not require github.com/mvrahden/go-test; run: go get -tool github.com/mvrahden/go-test/cmd/gotest@latest"
		}
	}
	return ""
}

// twinCases keeps the census unchanged. In a shared process Go runs the
// internal wrapper first and suffixes only repeated method names.
func twinCases(internal, external gotestast.TestSuiteSpecSet) []string {
	if len(internal) == 0 || len(external) == 0 {
		return nil
	}
	byName := make(map[string]*gotestast.TestSuiteSpec)
	for _, s := range internal {
		byName[s.Identifier()] = s
	}
	var paths []string
	for _, s := range external {
		twin := byName[s.Identifier()]
		if twin == nil {
			continue
		}
		seen := map[string]bool{}
		for _, m := range twin.TestCases() {
			seen[m.Identifier()] = true
		}
		for _, m := range s.TestCases() {
			name := m.Identifier()
			if seen[name] {
				name += "#01"
			}
			paths = append(paths, "Test"+s.Identifier()+"/"+name)
		}
	}
	return paths
}
