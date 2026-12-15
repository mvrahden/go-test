package lint

import (
	"go/ast"
	"go/types"
	"strings"

	"github.com/mvrahden/go-test/internal/gotestast"
	"github.com/mvrahden/go-test/internal/protocol"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

// harnessHooks are the lifecycle hooks the generated harness calls.
var harnessHooks = map[string]bool{
	"BeforeAll": true, "AfterAll": true, "BeforeEach": true, "AfterEach": true,
	"Hydrate": true, "Dehydrate": true,
}

// checkFixtureHookCall reports a suite or fixture method calling a hook of
// its own or of a fixture it holds, itself or through a helper it hands the
// fixture to: the harness calls it too. A fixture the method builds itself is
// not the harness's, so its calls are not reported.
func checkFixtureHookCall(pass *analysis.Pass, insp *inspector.Inspector, r *reach) {
	const msg = "%s is called by the harness; calling it here runs it twice"
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		if fd.Recv == nil || len(fd.Recv.List) != 1 || len(fd.Recv.List[0].Names) != 1 || fd.Body == nil {
			return
		}
		name := receiverTypeName(fd.Recv)
		if !harnessType(name) || isTestifySuite(pass, name) {
			return
		}
		recv := pass.TypesInfo.Defs[fd.Recv.List[0].Names[0]]
		if recv == nil {
			return
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			for _, h := range r.handoffs(call) {
				if h.eff == nil || rootIdent(pass, h.arg) != recv || harnessMethodRecv(pass, call, h) {
					continue
				}
				for _, s := range h.eff.hooks.sorted() {
					if !ownConnectVia(name, fd.Name.Name, s, pass, h.arg, recv) {
						r.report(FixtureHookCall, s, msg, s.name)
					}
				}
			}
			sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
			if !ok || !harnessHooks[sel.Sel.Name] {
				return true
			}
			if s := pass.TypesInfo.Selections[sel]; s == nil || s.Kind() != types.MethodVal || !harnessType(recvNamed(s.Obj())) {
				return true
			}
			if ownConnect(name, fd.Name.Name, sel, pass, recv) {
				return true
			}
			if rootIdent(pass, sel.X) == recv {
				r.report(FixtureHookCall, site{pos: call.Pos(), end: call.End(), name: sel.Sel.Name}, msg, sel.Sel.Name)
			}
			return true
		})
	})
}

// harnessMethodRecv reports whether h is the receiver of a suite or fixture
// method: that method is judged on its own, so what it does through its
// receiver is reported there.
func harnessMethodRecv(pass *analysis.Pass, call *ast.CallExpr, h handoff) bool {
	if h.param != -1 {
		return false
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	s := pass.TypesInfo.Selections[sel]
	return s != nil && harnessType(recvNamed(s.Obj()))
}

// ownConnectVia is ownConnect for a hook reached through a helper the shared
// fixture hands itself to.
func ownConnectVia(recvType, method string, hook site, pass *analysis.Pass, arg ast.Expr, recv types.Object) bool {
	if !strings.HasSuffix(recvType, protocol.SuffixSharedFixture) || (method != "BeforeAll" && method != "AfterAll") {
		return false
	}
	if hook.field || hook.name != "Hydrate" && hook.name != "Dehydrate" {
		return false
	}
	id, ok := ast.Unparen(arg).(*ast.Ident)
	return ok && pass.TypesInfo.Uses[id] == recv
}

// ownConnect reports whether a shared fixture's BeforeAll or AfterAll calls
// its own Hydrate or Dehydrate: the process that owns a shared fixture never
// runs those, so nothing runs twice.
func ownConnect(recvType, method string, sel *ast.SelectorExpr, pass *analysis.Pass, recv types.Object) bool {
	if !strings.HasSuffix(recvType, protocol.SuffixSharedFixture) || (method != "BeforeAll" && method != "AfterAll") {
		return false
	}
	if sel.Sel.Name != "Hydrate" && sel.Sel.Name != "Dehydrate" {
		return false
	}
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	return ok && pass.TypesInfo.Uses[id] == recv
}

// harnessType reports whether name is a suite or fixture type name.
func harnessType(name string) bool {
	return name != "" && (gotestast.IS_TEST_SUITE.MatchString(name) || strings.HasSuffix(name, protocol.SuffixFixture))
}

// recvNamed names the type a method is declared on, or "".
func recvNamed(obj types.Object) string {
	fn, ok := obj.(*types.Func)
	if !ok {
		return ""
	}
	recv := fn.Signature().Recv()
	if recv == nil {
		return ""
	}
	t := types.Unalias(recv.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	if named, ok := t.(*types.Named); ok {
		return named.Obj().Name()
	}
	return ""
}

// rootIdent is the object a selector chain such as s.Store.DB starts at.
func rootIdent(pass *analysis.Pass, e ast.Expr) types.Object {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.SelectorExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.Ident:
			return pass.TypesInfo.Uses[x]
		default:
			return nil
		}
	}
}
