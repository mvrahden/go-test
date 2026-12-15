package lint

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestast"
	"github.com/mvrahden/go-test/internal/protocol"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

// checkBenchLoop flags a suite Benchmark* method that never touches b.Loop()
// or b.N, itself or through the helpers it hands b to, so nothing is
// measured. A helper lint cannot read counts as looping. Only
// pointer-receiver methods on a discovered suite are considered; a
// non-pointer-receiver suite method is already flagged by the Receiver rule.
func checkBenchLoop(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo, r *reach) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || !isPointerReceiver(fd.Recv) {
			return
		}

		recvName := receiverTypeName(fd.Recv)
		if _, ok := suites[recvName]; !ok {
			return
		}

		methodName := fd.Name.Name
		if !isBenchmarkMethodName(methodName) {
			return
		}

		param := benchParamName(fd)
		if param == "" || benchBodyUsesLoopOrN(fd.Body, param) || r.handsOff(fd.Body, newWrapperRecv(fd.Body, param, "B"), loopsOn) {
			return
		}

		r.report(BenchLoop, headerSite(fd),
			"benchmark %s never calls b.Loop() — nothing is measured", recvName+"."+methodName)
	})
}

// checkBenchFixtureIO flags a suite Benchmark* method that reads a
// fixture-typed field from inside its measured loop, itself or through a
// call it hands the receiver to. gotest's generated
// wrapper fences the timer around BeforeEach/AfterEach (b.StopTimer() ...
// BeforeEach ... b.StartTimer(); b.ResetTimer(); method), so fixture setup
// itself is never measured — that structural guarantee is what the docs
// promise. What it cannot save you from is the benchmark method's own body
// reading fixture-backed state *inside* the loop: if the fixture is backed
// by a database or a network service, that read times whatever backs the
// fixture, not the code under test.
func checkBenchFixtureIO(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo, r *reach) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || !isPointerReceiver(fd.Recv) {
			return
		}

		recvName := receiverTypeName(fd.Recv)
		suite, ok := suites[recvName]
		if !ok || len(suite.fixtureFields) == 0 {
			return
		}

		methodName := fd.Name.Name
		if !isBenchmarkMethodName(methodName) {
			return
		}

		recvIdent := receiverIdentName(fd.Recv)
		if recvIdent == "" || recvIdent == "_" {
			return
		}

		param := benchParamName(fd)
		if param == "" || param == "_" {
			return
		}

		region := benchMeasuredRegion(fd.Body, param)
		if region == nil {
			// No b.Loop()/b.N loop found — the bench-loop rule already
			// covers that case; nothing to report here.
			return
		}

		field := findFixtureRead(region, recvIdent, suite.fixtureFields)
		if field == "" {
			field = handedFixtureRead(r, region, recvIdent, suite.fixtureFields)
		}
		if field == "" {
			return
		}

		r.report(BenchFixtureIO, headerSite(fd),
			"benchmark %s reads fixture-backed state %s inside the measured loop — hoist the read above the loop, or you are timing whatever backs the fixture",
			recvName+"."+methodName, recvIdent+"."+field)
	})
}

// checkBenchWait flags waiting primitives inside the measured loop of a
// Benchmark* suite method, called there or by a function called there:
// time.Sleep and gotest's Eventually/Consistently pollers. The loop then times the wait, not the code — a result that says
// nothing about the operation being benchmarked. Settling belongs above
// the loop; a property that needs polling belongs in a test, not a
// benchmark.
func checkBenchWait(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo, r *reach) {
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Body == nil || !isPointerReceiver(fd.Recv) {
			return
		}

		recvName := receiverTypeName(fd.Recv)
		if _, ok := suites[recvName]; !ok {
			return
		}

		methodName := fd.Name.Name
		if !isBenchmarkMethodName(methodName) {
			return
		}

		param := benchParamName(fd)
		if param == "" {
			return
		}
		region := benchMeasuredRegion(fd.Body, param)
		if region == nil {
			return
		}

		ast.Inspect(region, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			const msg = "benchmark %s calls %s inside the measured loop — this times the wait, not the code; move it outside the loop"
			if name := waitingCallName(pass, call); name != "" {
				r.report(BenchWait, site{pos: call.Pos(), end: call.End(), name: name}, msg, recvName+"."+methodName, name)
			}
			if eff := r.effects(call); eff != nil {
				for _, w := range eff.waits.sorted() {
					// A wait in the code under test is what the benchmark
					// measures; only one its test files hold is the benchmark's.
					if w.via == "" && strings.HasSuffix(pass.Fset.Position(w.pos).Filename, "_test.go") {
						r.report(BenchWait, w, msg, recvName+"."+methodName, w.name)
					}
				}
			}
			return true
		})
	})
}

// waitingCallName resolves call to a known waiting primitive — time.Sleep
// (matched by import path, so aliased imports stay covered) or gotest's
// Eventually/Consistently — and returns its display name, or "".
func waitingCallName(pass *analysis.Pass, call *ast.CallExpr) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if id, ok := sel.X.(*ast.Ident); ok && sel.Sel.Name == "Sleep" {
		if pkgName, ok := pass.TypesInfo.Uses[id].(*types.PkgName); ok && pkgName.Imported().Path() == "time" {
			return "time.Sleep"
		}
	}
	if fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == gotestImportPath {
		if fn.Name() == "Eventually" || fn.Name() == "Consistently" {
			return "gotest." + fn.Name()
		}
	}
	return ""
}

// receiverIdentName returns the receiver's identifier name (e.g. "s" in
// "func (s *Suite) Method()"), or "" if the receiver has no name.
func receiverIdentName(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 || len(recv.List[0].Names) == 0 {
		return ""
	}
	return recv.List[0].Names[0].Name
}

// benchMeasuredRegion returns the body of the benchmark method's timed
// loop: either `for <param>.Loop() { ... }` or the classic
// `for i := 0; i < <param>.N; i++ { ... }` form. It searches the whole
// method body (not just its top level), and returns nil if no such loop is
// found — the bench-loop rule already flags that shape.
//
// Only the first such loop is returned. A benchmark with two of them is not
// merely unusual: a second b.Loop() panics at run time with "B.Loop called
// with timer stopped", so the shape cannot survive execution long enough for
// a missed diagnostic to matter.
func benchMeasuredRegion(body *ast.BlockStmt, param string) *ast.BlockStmt {
	recv := newWrapperRecv(body, param, "B")
	var region *ast.BlockStmt
	ast.Inspect(body, func(n ast.Node) bool {
		if region != nil {
			return false
		}
		forStmt, ok := n.(*ast.ForStmt)
		if !ok {
			return true
		}
		if isBenchLoopCond(forStmt.Cond, recv) || isBenchNCond(forStmt.Cond, recv) {
			region = forStmt.Body
			return false
		}
		return true
	})
	return region
}

// isBenchLoopCond reports whether cond is a call to Loop() on the parameter,
// its escape or an alias of it: b.Loop(), b.B().Loop(), tb.Loop().
func isBenchLoopCond(cond ast.Expr, recv wrapperRecv) bool {
	call, ok := cond.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return recv.matches(sel.X) && sel.Sel.Name == "Loop"
}

// isBenchNCond reports whether cond is the classic `i < <param>.N` form, on
// the parameter, its escape or an alias of it.
func isBenchNCond(cond ast.Expr, recv wrapperRecv) bool {
	bin, ok := cond.(*ast.BinaryExpr)
	if !ok || bin.Op != token.LSS {
		return false
	}
	sel, ok := bin.Y.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return recv.matches(sel.X) && sel.Sel.Name == "N"
}

// wrapperRecv matches what stands for a wrapper parameter in a method body:
// the parameter, its escape <param>.<wrapper>() — b.B() or f.F() — or a name
// assigned from that escape. Syntactic: a shadowed name is not told apart.
type wrapperRecv struct {
	param, wrapper string
	aliases        map[string]bool
}

// newWrapperRecv scans body once for names assigned from the escape:
// x := b.B(), x = b.B(), var x = b.B().
func newWrapperRecv(body *ast.BlockStmt, param, wrapper string) wrapperRecv {
	recv := wrapperRecv{param: param, wrapper: wrapper, aliases: map[string]bool{}}
	alias := func(names, values []ast.Expr) {
		if len(names) != len(values) {
			return
		}
		for i, v := range values {
			if id, ok := names[i].(*ast.Ident); ok && id.Name != "_" && recv.isEscape(v) {
				recv.aliases[id.Name] = true
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			alias(n.Lhs, n.Rhs)
		case *ast.ValueSpec:
			names := make([]ast.Expr, len(n.Names))
			for i, id := range n.Names {
				names[i] = id
			}
			alias(names, n.Values)
		}
		return true
	})
	return recv
}

// matches reports whether expr is the parameter, its escape or an alias.
func (w wrapperRecv) matches(expr ast.Expr) bool {
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name == w.param || w.aliases[id.Name]
	}
	return w.isEscape(expr)
}

// isEscape reports whether expr is the zero-argument call <param>.<wrapper>().
func (w wrapperRecv) isEscape(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != w.wrapper {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == w.param
}

// findFixtureRead walks region — including nested loops and closures —
// for the first selector expression of the form <recv>.<field> where field
// is a known fixture-typed field, returning that field's name ("" if none
// is found).
func findFixtureRead(region *ast.BlockStmt, recv string, fields map[string]bool) string {
	found := ""
	ast.Inspect(region, func(n ast.Node) bool {
		if found != "" {
			return false
		}
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || id.Name != recv {
			return true
		}
		if fields[sel.Sel.Name] {
			found = sel.Sel.Name
			return false
		}
		return true
	})
	return found
}

// isBenchmarkMethodName mirrors gotestast's IS_BENCHMARK classification: an
// optional X_/F_ marker prefix, then "Benchmark" followed by at least one
// more character that go test's rule accepts (not a lowercase letter).
func isBenchmarkMethodName(name string) bool {
	stripped := strings.TrimPrefix(strings.TrimPrefix(name, protocol.PrefixFocused), protocol.PrefixExcluded)
	rest, ok := strings.CutPrefix(stripped, protocol.PrefixBenchmark)
	return ok && rest != "" && gotestast.IsGoTestName(stripped)
}

// benchParamName returns the name of a benchmark method's sole parameter
// (its *gotest.B, by convention), or "" if it has none/is unnamed.
func benchParamName(fd *ast.FuncDecl) string {
	if fd.Type.Params == nil || len(fd.Type.Params.List) == 0 {
		return ""
	}
	field := fd.Type.Params.List[0]
	if len(field.Names) == 0 {
		return ""
	}
	return field.Names[0].Name
}

// benchBodyUsesLoopOrN reports whether body references Loop or N on the
// parameter, its escape or an alias anywhere — a plain selector check, not
// requiring Loop to actually be called, matching the shape used elsewhere
// in this package for similar heuristics (e.g. wrapperEscape).
func benchBodyUsesLoopOrN(body *ast.BlockStmt, param string) bool {
	recv := newWrapperRecv(body, param, "B")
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
		if sel.Sel.Name == "Loop" || sel.Sel.Name == "N" {
			found = true
			return false
		}
		return true
	})
	return found
}

// handedFixtureRead is the smallest fixture field a call in region reads on
// the receiver recv it is handed, as argument or as its own receiver; "" if
// none does.
func handedFixtureRead(r *reach, region *ast.BlockStmt, recv string, fields map[string]bool) string {
	found := ""
	ast.Inspect(region, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		for _, h := range r.handoffs(call) {
			id, ok := ast.Unparen(h.arg).(*ast.Ident)
			if !ok || id.Name != recv || h.eff == nil {
				continue
			}
			for name := range h.eff.fields {
				if fields[name] && (found == "" || name < found) {
					found = name
				}
			}
		}
		return true
	})
	return found
}

// headerSite is fd's header as a reported site.
func headerSite(fd *ast.FuncDecl) site {
	h := funcHeader(fd)
	return site{pos: h.Pos(), end: h.End(), name: fd.Name.Name}
}

func calleeIdent(e ast.Expr) *ast.Ident {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		return e
	case *ast.SelectorExpr:
		return e.Sel
	}
	return nil
}

// isBenchHandle reports whether t is *gotest.B or *testing.B.
func isBenchHandle(t types.Type) bool {
	return namedPtrType(t, gotestImportPath, "B") || namedPtrType(t, "testing", "B")
}

// Fixture-typed field discovery lives in fixturefields.go, shared with the
// shared-fixture-undeclared rule: discoverSuites feeds suiteInfo.fixtureFields
// through structFixtureFieldNames there.
