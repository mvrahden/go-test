package lint

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"github.com/mvrahden/go-test/internal/about"
	"github.com/mvrahden/go-test/internal/gotestast"
	"github.com/mvrahden/go-test/internal/protocol"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

// checkFuzzDeterminism flags a fuzz target that reads nondeterministic
// process state (time.Now, math/rand{,/v2}, os.Getenv) itself or through any
// function of its module it calls. A fuzz corpus is meant to be replayable:
// an input that failed yesterday should fail identically today, and coverage
// guidance assumes an input always takes the same paths. A read in this
// package is reported where it stands, one in another package on the call
// that leaves this one. Detection keys on the import path, so an aliased
// "rand" import is still caught.
func checkFuzzDeterminism(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo, r *reach) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || fd.Recv == nil || len(fd.Recv.List) == 0 {
			return
		}

		recvName := receiverTypeName(fd.Recv)
		if _, ok := suites[recvName]; !ok {
			return
		}
		if !isFuzzMethodName(fd.Name.Name) {
			return
		}

		target := recvName + "." + fd.Name.Name
		show := func(s site) {
			r.report(FuzzDeterminism, s,
				"fuzz target %s reads nondeterministic state (%s) — corpus replay and coverage guidance degrade",
				target, s.name)
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if name := nondeterministicName(pass, call); name != "" {
				show(site{pos: call.Pos(), end: call.End(), name: name})
			}
			if eff := r.effects(call); eff != nil {
				for _, s := range eff.reads.sorted() {
					show(s)
				}
			}
			return true
		})
	})
}

// checkFuzzNoOracle flags an f.Fuzz callback that never asserts with its
// *gotest.T: it calls no method on it (t.Errorf, t.FailNow, t.Skipf, ...),
// hands it to no gotest.* function, and hands it, or its escape, to no
// function that asserts on it, through any number of calls. A function lint
// cannot read counts as asserting. Such a callback only catches panics;
// every other input is silently "fine". This is an existence check, not a
// reachability analysis: an error-check-then-return body with zero
// assertions still fires, by design — "no crash" is not a property.
func checkFuzzNoOracle(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo, r *reach) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || fd.Recv == nil || len(fd.Recv.List) == 0 {
			return
		}

		recvName := receiverTypeName(fd.Recv)
		if _, ok := suites[recvName]; !ok {
			return
		}
		if !isFuzzMethodName(fd.Name.Name) {
			return
		}
		target := recvName + "." + fd.Name.Name

		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			tParam, funcLit := fuzzCallback(pass, call)
			if funcLit == nil {
				return true
			}
			if !hasOracleCall(pass, funcLit.Body, tParam) && !r.handsOff(funcLit.Body, newWrapperRecv(funcLit.Body, tParam, "T"), assertsOn) {
				report(pass, FuzzNoOracle, call,
					"fuzz target %s only detects panics — assert a property (round-trip, idempotence, no-crash-plus-invariant)",
					target)
			}
			return true
		})
	})
}

// fuzzCallback reports whether call is an f.Fuzz invocation on a *gotest.F
// and, if so, its callback's *gotest.T parameter name and the callback
// itself. Only a literal callback can be inspected; a method value or named
// function is left to the generator.
func fuzzCallback(pass *analysis.Pass, call *ast.CallExpr) (string, *ast.FuncLit) {
	if !isFFuzzCall(pass, call) {
		return "", nil
	}
	funcLit, ok := call.Args[0].(*ast.FuncLit)
	if !ok || funcLit.Type.Params == nil || len(funcLit.Type.Params.List) == 0 {
		return "", nil
	}
	param := funcLit.Type.Params.List[0]
	if gotestWrapperOf(pass, param) != "T" || len(param.Names) == 0 {
		return "", nil
	}
	return param.Names[0].Name, funcLit
}

// isFFuzzCall reports whether call is (*gotest.F).Fuzz with one argument.
func isFFuzzCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Fuzz" || len(call.Args) != 1 {
		return false
	}
	recv := pass.TypesInfo.TypeOf(sel.X)
	if recv == nil {
		return false
	}
	name := recv.String()
	return strings.HasPrefix(name, "*"+about.Repo) && strings.HasSuffix(name, "/gotest.F")
}

// hasOracleCall reports whether body contains a call passing tParam as the
// first argument to a gotest.* function, or a direct method call on
// tParam (t.Errorf, t.FailNow, t.Skipf, ...).
func hasOracleCall(pass *analysis.Pass, body *ast.BlockStmt, tParam string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == tParam {
			found = true
			return false
		}
		if isGotestPkgRef(pass, sel.X) && len(call.Args) > 0 {
			if id, ok := call.Args[0].(*ast.Ident); ok && id.Name == tParam {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// checkFuzzSeed flags a suite Fuzz* method that never calls f.Add, itself or
// through a function it hands f, or its escape, to; a function lint cannot
// read counts as seeding. With no seed corpus, coverage-guided exploration
// starts from nothing (though the table-test seed harvester may still
// backfill one at generate time).
func checkFuzzSeed(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo, r *reach) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || fd.Recv == nil || len(fd.Recv.List) == 0 {
			return
		}

		recvName := receiverTypeName(fd.Recv)
		if _, ok := suites[recvName]; !ok {
			return
		}
		if !isFuzzMethodName(fd.Name.Name) {
			return
		}

		param := fuzzParamName(fd)
		if param == "" || fuzzBodyHasAdd(fd.Body, param) || r.handsOff(fd.Body, newWrapperRecv(fd.Body, param, "F"), seedsOn) {
			return
		}

		report(pass, FuzzSeed, funcHeader(fd),
			"fuzz target %s declares no seeds — coverage-guided exploration starts blind (table-test harvesting may still seed it)",
			recvName+"."+fd.Name.Name)
	})
}

// isFuzzMethodName mirrors gotestast's IS_FUZZ classification: an optional
// X_/F_ marker prefix, then "Fuzz" followed by at least one more character
// that go test's rule accepts (not a lowercase letter).
func isFuzzMethodName(name string) bool {
	stripped := strings.TrimPrefix(strings.TrimPrefix(name, protocol.PrefixFocused), protocol.PrefixExcluded)
	rest, ok := strings.CutPrefix(stripped, protocol.PrefixFuzz)
	return ok && rest != "" && gotestast.IsGoTestName(stripped)
}

// fuzzParamName returns the name of a Fuzz* method's sole parameter (its
// *gotest.F, by convention), or "" if it has none/is unnamed.
func fuzzParamName(fd *ast.FuncDecl) string {
	if fd.Type.Params == nil || len(fd.Type.Params.List) == 0 {
		return ""
	}
	field := fd.Type.Params.List[0]
	if len(field.Names) == 0 {
		return ""
	}
	return field.Names[0].Name
}

// fuzzBodyHasAdd reports whether body references Add on the parameter, its
// escape or an alias anywhere — a plain selector check, matching the shape
// benchBodyUsesLoopOrN uses for the equivalent bench-loop check.
func fuzzBodyHasAdd(body *ast.BlockStmt, param string) bool {
	recv := newWrapperRecv(body, param, "F")
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if !recv.matches(sel.X) {
			return true
		}
		if sel.Sel.Name == "Add" {
			found = true
			return false
		}
		return true
	})
	return found
}

// fuzzArgTypes returns the parameter types after *gotest.T of the callback
// of the first f.Fuzz call in body — the types the target declares, in
// engine-position order — or nil when body binds no callback.
func fuzzArgTypes(pass *analysis.Pass, body *ast.BlockStmt) []types.Type {
	var found []types.Type
	ast.Inspect(body, func(n ast.Node) bool {
		if found != nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok || !isFFuzzCall(pass, call) {
			return true
		}
		sig, ok := types.Unalias(pass.TypesInfo.TypeOf(call.Args[0])).(*types.Signature)
		if !ok || sig.Params().Len() < 1 {
			return true
		}
		args := make([]types.Type, 0, sig.Params().Len()-1)
		for i := 1; i < sig.Params().Len(); i++ {
			args = append(args, sig.Params().At(i).Type())
		}
		found = args
		return false
	})
	return found
}

// fuzzShapeBoundArgType returns the first argument type of body's fuzz
// target whose corpus entries are bound to the type's own shape — a struct,
// pointer, array, or non-byte slice, fanned out to one corpus value per leaf
// in declaration order — or nil when every position is one the engine feeds
// directly. The predicate comes from gotestast.FuzzCorpusShapeBound, the same
// source the fan emitter uses, so lint and generator can never disagree about
// which targets carry a shape-bound corpus.
func fuzzShapeBoundArgType(pass *analysis.Pass, body *ast.BlockStmt) types.Type {
	for _, arg := range fuzzArgTypes(pass, body) {
		if gotestast.FuzzCorpusShapeBound(arg) {
			return arg
		}
	}
	return nil
}

// stripMarkerPrefixes removes the F_/X_ marker prefixes, mirroring how the
// generated wrapper names its Fuzz<Suite>_<Method> function.
func stripMarkerPrefixes(name string) string {
	return strings.TrimPrefix(strings.TrimPrefix(name, protocol.PrefixFocused), protocol.PrefixExcluded)
}

// shortTypeStr renders t package-name-qualified, for messages.
func shortTypeStr(t types.Type) string {
	return types.TypeString(t, func(p *types.Package) string { return p.Name() })
}

// checkFuzzStructCorpus flags a shape-bound fuzz target whose corpus
// directory (testdata/fuzz/<wrapper>/) holds on-disk entries. A pass-through
// target's corpus files are engine-owned and stable; a fanned target's
// entries are one value per leaf, positional and unlabelled, so they only
// mean what the type's current field order says they mean. Adding or
// removing a field changes the count and the entry is rejected loudly — but
// swapping two same-kind fields keeps it loading and silently turns a kept
// regression input into a different test. The durable form of such a crasher
// is a typed f.Add seed: `gotest fuzz promote` emits it and deletes the file
// for a crasher the latest `gotest fuzz` session wrote; an older entry is
// deleted or written as a seed by hand.
// Integrity tier: a silently reinterpreted corpus makes test outcomes lie;
// the transient state between finding a crasher and promoting it is
// suppressible per line.
func checkFuzzStructCorpus(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || fd.Recv == nil || len(fd.Recv.List) == 0 {
			return
		}
		recvName := receiverTypeName(fd.Recv)
		if _, ok := suites[recvName]; !ok {
			return
		}
		if !isFuzzMethodName(fd.Name.Name) {
			return
		}
		boundArg := fuzzShapeBoundArgType(pass, fd.Body)
		if boundArg == nil {
			return
		}
		wrapper := "Fuzz" + stripMarkerPrefixes(recvName) + "_" + stripMarkerPrefixes(fd.Name.Name)
		dir := filepath.Join(filepath.Dir(pass.Fset.Position(fd.Pos()).Filename), "testdata", "fuzz", wrapper)
		entries, err := os.ReadDir(dir)
		if err != nil {
			return // no corpus directory — nothing recorded for this target
		}
		count := 0
		for _, e := range entries {
			if !e.IsDir() {
				count++
			}
		}
		if count == 0 {
			return
		}
		plural := "ies"
		if count == 1 {
			plural = "y"
		}
		report(pass, FuzzStructCorpus, funcHeader(fd),
			"fuzz target %s keeps %d corpus entr%s under testdata/fuzz/%s/ bound to the declaration order of %s's fields — a same-kind reorder silently reinterprets them and an added or removed field rejects them; delete them, or write their inputs as typed f.Add seeds (gotest fuzz promote does so for the crashers the latest gotest fuzz session wrote)",
			recvName+"."+fd.Name.Name, count, plural, wrapper, shortTypeStr(boundArg))
	})
}

// perExecutionHooks are the lifecycle hooks the generated fuzz wrapper
// replays around every single execution (see pkg/gotest.F.each).
var perExecutionHooks = map[string]bool{"BeforeEach": true, "AfterEach": true}

// slowOSFuncs are os package functions that touch the filesystem.
var slowOSFuncs = map[string]bool{
	"Open": true, "OpenFile": true, "Create": true, "CreateTemp": true,
	"ReadFile": true, "WriteFile": true, "ReadDir": true,
	"Mkdir": true, "MkdirAll": true, "MkdirTemp": true,
	"Remove": true, "RemoveAll": true,
}

// checkFuzzHookIO flags IO-shaped calls in the BeforeEach/AfterEach hooks
// of suites that declare fuzz targets. Those hooks replay around EVERY fuzz
// execution — a fuzzer that does 100k execs/sec against in-memory code does
// 10/sec against a hook that dials or reads disk, silently, with no signal
// beyond a low execs/sec number scrolling past. Detection follows the
// fuzz-determinism recipe: import-path based, through any function of the
// module the hook calls. Heuristic (a cheap os.Open of a tiny file may be
// fine), so expressiveness tier — skippable, suppressible.
func checkFuzzHookIO(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo, r *reach) {
	fuzzSuites := map[string]bool{}
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Recv == nil || len(fd.Recv.List) == 0 {
			return
		}
		recvName := receiverTypeName(fd.Recv)
		if _, ok := suites[recvName]; ok && isFuzzMethodName(fd.Name.Name) {
			fuzzSuites[recvName] = true
		}
	})
	if len(fuzzSuites) == 0 {
		return
	}

	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || fd.Recv == nil || len(fd.Recv.List) == 0 {
			return
		}
		recvName := receiverTypeName(fd.Recv)
		if !fuzzSuites[recvName] || !perExecutionHooks[fd.Name.Name] {
			return
		}
		hook := recvName + "." + fd.Name.Name
		show := func(s site) {
			r.report(FuzzHookIO, s,
				"%s replays around every fuzz execution of this suite — %s here throttles the fuzzer to IO speed; move it to BeforeAll/AfterAll or a shared fixture",
				hook, s.name)
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if name := slowCallName(pass, call); name != "" {
				show(site{pos: call.Pos(), end: call.End(), name: name})
			}
			if eff := r.effects(call); eff != nil {
				for _, s := range eff.io.sorted() {
					show(s)
				}
			}
			return true
		})
	})
}

// checkFuzzRawSeed flags a raw []byte seed handed to a fuzz position that
// does not take []byte — the habit left over from the days when a
// non-native target was rerouted to a []byte signature and its seeds were
// encoded blobs. Seeds are target-directed now: f.Fuzz rejects one of
// another type outright, so the []byte is not a subtly-decoded value, it is
// a run that never starts. Expressiveness tier: the fix is mechanical and
// the failure is loud either way.
func checkFuzzRawSeed(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || fd.Recv == nil || len(fd.Recv.List) == 0 {
			return
		}
		recvName := receiverTypeName(fd.Recv)
		if _, ok := suites[recvName]; !ok {
			return
		}
		if !isFuzzMethodName(fd.Name.Name) {
			return
		}
		declared := fuzzArgTypes(pass, fd.Body)
		param := fuzzParamName(fd)
		if len(declared) == 0 || param == "" {
			return
		}
		target := recvName + "." + fd.Name.Name
		recv := newWrapperRecv(fd.Body, param, "F")

		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Add" {
				return true
			}
			if !recv.matches(sel.X) {
				return true
			}
			// A seed of the wrong arity is its own error at run time; with
			// no position to compare against, there is nothing to say here.
			if len(call.Args) != len(declared) {
				return true
			}
			for i, arg := range call.Args {
				want := declared[i]
				if isUnnamedByteSlice(want) || !isUnnamedByteSlice(pass.TypesInfo.Types[arg].Type) {
					continue
				}
				report(pass, FuzzRawSeed, arg,
					"raw []byte seed on fuzz target %s — the target takes %s and f.Fuzz rejects a seed of another type; write a typed %s literal instead (gotest fuzz promote emits one)",
					target, shortTypeStr(want), shortTypeStr(want))
			}
			return true
		})
	})
}

// isUnnamedByteSlice reports whether t is literally []byte (not a named
// type over it — a named byte-slice target has its own codec and the seed
// mismatch guard already covers it).
func isUnnamedByteSlice(t types.Type) bool {
	if t == nil {
		return false
	}
	if _, named := t.(*types.Named); named {
		return false
	}
	sl, ok := types.Unalias(t).(*types.Slice)
	if !ok {
		return false
	}
	eb, ok := types.Unalias(sl.Elem()).(*types.Basic)
	return ok && eb.Kind() == types.Uint8
}

// isGotestPkgRef reports whether expr is an identifier referring to the
// imported gotest package. The fuzz rules key on the literal gotest.Fuzz*
// adapter calls, so a package-name check is the right discriminator here —
// unlike the assertion surface, which is derived from type information.
func isGotestPkgRef(pass *analysis.Pass, expr ast.Expr) bool {
	return isPkgRef(pass, expr, gotestImportPath)
}
