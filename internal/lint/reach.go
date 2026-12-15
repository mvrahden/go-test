package lint

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

// reach is what each function of a package does, through its parameters and
// on its own, followed through every call it makes into the package and, by
// the facts the package's dependencies export, into the rest of its module.
// The rules that judge what a suite method does read its calls here.
type reach struct {
	pass   *analysis.Pass
	suites map[string]*suiteInfo
	module string // the module path facts are exchanged within; "" exchanges none
	decls  map[*types.Func]*ast.FuncDecl
	order  []*types.Func // decls in source order
	sums   map[*types.Func]*summary
	edges  map[*types.Func][]edge
	calls  map[*ast.CallExpr]*callee
	shown  map[shownKey]bool
}

// site is a misuse a rule reports: where it stands, or the call through
// which it is reached in another package.
type site struct {
	pos, end token.Pos
	name     string // what is called or read: "time.Now", "Cleanup", a type's qualified name
	via      string // the function of another package the call at pos enters
	where    string // the misuse's "file.go:line" when via is set
	direct   bool   // an escape the direct check reports where it stands
	field    bool   // a hook called on a field reached from the parameter, not on it
}

type sites map[site]bool

func (s *sites) add(x site) bool {
	if *s == nil {
		*s = sites{}
	}
	if (*s)[x] {
		return false
	}
	(*s)[x] = true
	return true
}

func (s *sites) merge(from sites) bool {
	changed := false
	for x := range from {
		changed = s.add(x) || changed
	}
	return changed
}

// sorted returns the sites in source order, then by name.
func (s sites) sorted() []site {
	out := make([]site, 0, len(s))
	for x := range s {
		out = append(out, x)
	}
	slices.SortFunc(out, func(a, b site) int {
		if a.pos != b.pos {
			return int(a.pos) - int(b.pos)
		}
		return strings.Compare(a.name+a.where, b.name+b.where)
	})
	return out
}

// escKey is a stdlib method called on a testing value: wrapper is "T", "B" or
// "F", or "" for the value a testing.TB parameter's caller hands it.
type escKey struct{ wrapper, method string }

// paramEffects is what a function does through one parameter.
type paramEffects struct {
	escapes map[escKey]sites
	hooks   sites           // harness hooks called on what the parameter holds
	fields  map[string]bool // fixture-typed fields read on it
	loops   bool            // names Loop or N on it
	asserts bool            // calls a method on it or hands it to an assertion
	seeds   bool            // names Add on it
}

// What the absence rules look for through a parameter.
func loopsOn(pe *paramEffects) bool   { return pe.loops }
func assertsOn(pe *paramEffects) bool { return pe.asserts }
func seedsOn(pe *paramEffects) bool   { return pe.seeds }

// summary is what a function does: per parameter, -1 its receiver, and on
// its own.
type summary struct {
	params  map[int]*paramEffects
	reads   sites // time.Now, math/rand, os.Getenv
	waits   sites // time.Sleep, Eventually, Consistently
	io      sites // net, os/exec, database/sql, file system
	globals sites // package variables holding a shared fixture
}

func (s *summary) param(i int) *paramEffects {
	if s.params == nil {
		s.params = map[int]*paramEffects{}
	}
	if s.params[i] == nil {
		s.params[i] = &paramEffects{}
	}
	return s.params[i]
}

// flowKind is how a call's argument derives from the caller's parameter.
type flowKind int

const (
	flowSame   flowKind = iota // the parameter or an alias of it
	flowEscape                 // its escape: p.T(), p.B(), p.F()
	flowRooted                 // a field reached from it: p.DB
)

type flow struct {
	param   int
	kind    flowKind
	wrapper string // the escape's wrapper
}

// edge is a call from one function of the package to another.
type edge struct {
	callee *types.Func
	args   map[int]flow // callee parameter → what the caller hands it
	async  bool         // made in a goroutine: its waits and IO are not the caller's
}

// callee is what a call enters, as the rules read it.
type callee struct {
	known bool     // lint reads what the call does
	sum   *summary // nil: nothing
	via   string   // the function, when it lies in another package
}

// buildReach reads every function of the package, follows the calls between
// them to a fixed point and exports what each does for the module's other
// packages.
func buildReach(pass *analysis.Pass, insp *inspector.Inspector, suites map[string]*suiteInfo) *reach {
	r := &reach{
		pass:   pass,
		suites: suites,
		decls:  map[*types.Func]*ast.FuncDecl{},
		sums:   map[*types.Func]*summary{},
		edges:  map[*types.Func][]edge{},
		calls:  map[*ast.CallExpr]*callee{},
		shown:  map[shownKey]bool{},
	}
	if pass.Module != nil {
		r.module = pass.Module.Path
	}
	insp.Preorder([]ast.Node{(*ast.FuncDecl)(nil)}, func(n ast.Node) {
		fd := n.(*ast.FuncDecl)
		fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
		if !ok || fd.Body == nil {
			return
		}
		r.decls[fn] = fd
		r.order = append(r.order, fn)
		// Allocated before any is read: a caller may precede its callee.
		r.sums[fn] = &summary{}
	})
	for _, fn := range r.order {
		r.scan(fn, r.decls[fn])
	}
	// Marks only grow and are finite, so this ends; its result does not
	// depend on the order the edges are read in.
	for r.propagate() {
	}
	r.export()
	return r
}

// scan records what fd does itself and the calls it hands its parameters to.
func (r *reach) scan(fn *types.Func, fd *ast.FuncDecl) {
	sum := r.sums[fn]
	info := r.pass.TypesInfo
	aliases := map[types.Object]flow{}
	if fd.Recv != nil {
		for _, field := range fd.Recv.List {
			for _, id := range field.Names {
				if obj := info.Defs[id]; obj != nil {
					aliases[obj] = flow{param: -1}
				}
			}
		}
	}
	idx := 0
	for _, field := range fd.Type.Params.List {
		if len(field.Names) == 0 {
			idx++
			continue
		}
		for _, id := range field.Names {
			if obj := info.Defs[id]; obj != nil {
				aliases[obj] = flow{param: idx}
			}
			idx++
		}
	}
	inSuite := false
	if fd.Recv != nil && len(fd.Recv.List) > 0 {
		_, inSuite = r.suites[receiverTypeName(fd.Recv)]
	}
	flowOf := func(e ast.Expr) (flow, bool) { return r.flowOf(e, aliases) }
	// A goroutine the function starts does not wait or do IO for it.
	var goSpans []span
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if g, ok := n.(*ast.GoStmt); ok {
			goSpans = append(goSpans, span{g.Pos(), g.End()})
		}
		return true
	})
	async := func(pos token.Pos) bool {
		return slices.ContainsFunc(goSpans, func(g span) bool { return g.pos <= pos && pos < g.end })
	}

	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			if len(node.Lhs) == len(node.Rhs) {
				for i, rhs := range node.Rhs {
					r.alias(node.Lhs[i], rhs, aliases)
				}
			}
		case *ast.ValueSpec:
			if len(node.Names) == len(node.Values) {
				for i, v := range node.Values {
					r.alias(node.Names[i], v, aliases)
				}
			}
		case *ast.SelectorExpr:
			r.scanSelector(sum, node, flowOf)
		case *ast.Ident:
			if s := sharedFixtureGlobal(info, node); s != "" {
				sum.globals.add(site{pos: node.Pos(), end: node.End(), name: s})
			}
		case *ast.CallExpr:
			r.scanCall(fn, fd, sum, node, flowOf, inSuite, async(node.Pos()))
		}
		return true
	})
}

// alias records lhs as standing for what rhs derives from a parameter.
func (r *reach) alias(lhs, rhs ast.Expr, aliases map[types.Object]flow) {
	id, ok := lhs.(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	f, ok := r.flowOf(rhs, aliases)
	if !ok || f.kind == flowRooted {
		return
	}
	obj := r.pass.TypesInfo.Defs[id]
	if obj == nil {
		obj = r.pass.TypesInfo.Uses[id]
	}
	if obj != nil {
		aliases[obj] = f
	}
}

// flowOf reports how e derives from a parameter: the parameter or an alias,
// its escape, or a field reached from it.
func (r *reach) flowOf(e ast.Expr, aliases map[types.Object]flow) (flow, bool) {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok {
		f, ok := aliases[r.pass.TypesInfo.Uses[id]]
		return f, ok
	}
	if w, ok := wrapperEscape(r.pass.TypesInfo, e); ok {
		inner := e.(*ast.CallExpr).Fun.(*ast.SelectorExpr).X
		if f, ok := r.flowOf(inner, aliases); ok && f.kind == flowSame {
			return flow{param: f.param, kind: flowEscape, wrapper: w}, true
		}
		return flow{}, false
	}
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if s := r.pass.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.FieldVal {
			if f, ok := r.flowOf(sel.X, aliases); ok && f.kind != flowEscape {
				return flow{param: f.param, kind: flowRooted}, true
			}
		}
	}
	if star, ok := e.(*ast.StarExpr); ok {
		return r.flowOf(star.X, aliases)
	}
	return flow{}, false
}

// scanSelector records the loop, seed and fixture field a selector names on
// a parameter.
func (r *reach) scanSelector(sum *summary, sel *ast.SelectorExpr, flowOf func(ast.Expr) (flow, bool)) {
	f, ok := flowOf(sel.X)
	if !ok {
		return
	}
	t := r.pass.TypesInfo.TypeOf(sel.X)
	switch {
	case f.kind != flowRooted && (sel.Sel.Name == "Loop" || sel.Sel.Name == "N") && isBenchHandle(t):
		sum.param(f.param).loops = true
	case f.kind != flowRooted && sel.Sel.Name == "Add" && isFuzzHandle(t):
		sum.param(f.param).seeds = true
	case f.kind == flowSame:
		if s := r.pass.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.FieldVal && fixtureNamedType(s.Obj().Type()) != nil {
			pe := sum.param(f.param)
			if pe.fields == nil {
				pe.fields = map[string]bool{}
			}
			pe.fields[sel.Sel.Name] = true
		}
	}
}

// scanCall records what call does itself and what it hands on.
func (r *reach) scanCall(fn *types.Func, fd *ast.FuncDecl, sum *summary, call *ast.CallExpr, flowOf func(ast.Expr) (flow, bool), inSuite, async bool) {
	pos := site{pos: call.Pos(), end: call.End()}
	if name := nondeterministicName(r.pass, call); name != "" {
		pos.name = name
		sum.reads.add(pos)
	}
	if name := waitingCallName(r.pass, call); name != "" && !async {
		pos.name = name
		sum.waits.add(pos)
	}
	if name := slowCallName(r.pass, call); name != "" && !async {
		pos.name = name
		sum.io.add(pos)
	}

	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if f, ok := flowOf(sel.X); ok {
			r.scanMethod(sum, call, sel, f, inSuite)
		}
	}

	c := r.callee(call)
	if c == nil {
		return
	}
	calleeFn := r.calleeFunc(call)
	var args map[int]flow
	for i, arg := range call.Args {
		f, ok := flowOf(arg)
		if !ok {
			continue
		}
		pi := paramIndex(calleeFn, i)
		if !c.known {
			// What the rules look for counts as done where lint cannot
			// read: the call may well loop, assert or seed.
			if f.kind != flowRooted {
				pe := sum.param(f.param)
				pe.loops, pe.asserts, pe.seeds = true, true, true
			}
			continue
		}
		if args == nil {
			args = map[int]flow{}
		}
		args[pi] = f
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && c.known {
		if s := r.pass.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
			if f, ok := flowOf(sel.X); ok {
				if args == nil {
					args = map[int]flow{}
				}
				args[-1] = f
			}
		}
	}
	if !c.known || c.sum == nil {
		return
	}
	if _, local := r.decls[calleeFn]; local {
		r.edges[fn] = append(r.edges[fn], edge{callee: calleeFn, args: args, async: async})
		return
	}
	// Another package's function, or gotest's own: what it does is known now.
	r.merge(sum, fd, c.sum, args, async)
}

// scanMethod records a method called on what a parameter holds: an escape to
// the testing value, an assertion, a harness hook.
func (r *reach) scanMethod(sum *summary, call *ast.CallExpr, sel *ast.SelectorExpr, f flow, inSuite bool) {
	info := r.pass.TypesInfo
	method := sel.Sel.Name
	at := site{pos: call.Pos(), end: call.End(), name: method}
	if f.kind != flowRooted {
		sum.param(f.param).asserts = true
	}
	switch f.kind {
	case flowEscape:
		if esc, ok := escapeConfigs[f.wrapper][method]; ok && !esc.directOnly {
			at.direct = !esc.suiteOnly || inSuite
			addEscape(sum.param(f.param), escKey{f.wrapper, method}, at)
		}
	case flowSame:
		if w, ok := testingWrapper(info.TypeOf(sel.X)); ok && escapable(w, method) {
			addEscape(sum.param(f.param), escKey{w, method}, at)
		}
	}
	if harnessHooks[method] && f.kind != flowEscape {
		if s := info.Selections[sel]; s != nil && s.Kind() == types.MethodVal && harnessType(recvNamed(s.Obj())) {
			at.field = f.kind == flowRooted
			sum.param(f.param).hooks.add(at)
		}
	}
}

func addEscape(pe *paramEffects, k escKey, at site) {
	if pe.escapes == nil {
		pe.escapes = map[escKey]sites{}
	}
	s := pe.escapes[k]
	s.add(at)
	pe.escapes[k] = s
}

// escapable reports whether the rules follow method on the testing value of
// wrapper beyond a direct call; "" asks whether any wrapper's would.
func escapable(wrapper, method string) bool {
	for _, w := range []string{"T", "B", "F"} {
		if wrapper != "" && w != wrapper {
			continue
		}
		if esc, ok := escapeConfigs[w][method]; ok && !esc.directOnly {
			return true
		}
	}
	return false
}

// testingWrapper names the testing value t is: "T", "B" or "F" for a
// *testing.T, B or F, "" for a testing.TB. A type the checker could not
// resolve counts as a *testing.T.
func testingWrapper(t types.Type) (string, bool) {
	if t == nil || t == types.Typ[types.Invalid] {
		return "T", true
	}
	for _, w := range []string{"T", "B", "F"} {
		if namedPtrType(t, "testing", w) {
			return w, true
		}
	}
	if namedType(t, "testing", "TB") {
		return "", true
	}
	return "", false
}

// paramIndex is the callee's parameter argument i fills: a variadic tail
// fills the last.
func paramIndex(fn *types.Func, i int) int {
	if fn == nil {
		return i
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Variadic() && i >= sig.Params().Len()-1 {
		return sig.Params().Len() - 1
	}
	return i
}

// propagate merges each callee's summary into its callers once; it reports
// whether anything grew.
func (r *reach) propagate() bool {
	changed := false
	for _, fn := range r.order {
		for _, e := range r.edges[fn] {
			changed = r.merge(r.sums[fn], r.decls[fn], r.sums[e.callee], e.args, e.async) || changed
		}
	}
	return changed
}

// merge adds to the caller what the callee does: on its own always, through
// a parameter as far as what the caller hands it carries.
func (r *reach) merge(to *summary, toDecl *ast.FuncDecl, from *summary, args map[int]flow, async bool) bool {
	changed := to.reads.merge(from.reads)
	if !async {
		changed = to.waits.merge(from.waits) || changed
		changed = to.io.merge(from.io) || changed
	}
	changed = to.globals.merge(from.globals) || changed
	for i, f := range args {
		pe := from.params[i]
		if pe == nil {
			continue
		}
		target := to.param(f.param)
		if f.kind == flowRooted {
			for x := range pe.hooks {
				x.field = true
				changed = target.hooks.add(x) || changed
			}
			continue
		}
		for k, s := range pe.escapes {
			if k.wrapper == "" {
				k.wrapper = r.handedWrapper(f, toDecl)
			}
			ts := target.escapes[k]
			if ts.merge(s) {
				if target.escapes == nil {
					target.escapes = map[escKey]sites{}
				}
				target.escapes[k] = ts
				changed = true
			}
		}
		if f.kind == flowSame {
			changed = target.hooks.merge(pe.hooks) || changed
			for name := range pe.fields {
				if !target.fields[name] {
					if target.fields == nil {
						target.fields = map[string]bool{}
					}
					target.fields[name] = true
					changed = true
				}
			}
		}
		for _, b := range []struct {
			to   *bool
			from bool
		}{
			{&target.loops, pe.loops}, {&target.asserts, pe.asserts}, {&target.seeds, pe.seeds},
		} {
			if b.from && !*b.to {
				*b.to = true
				changed = true
			}
		}
	}
	return changed
}

// handedWrapper is the testing value a caller hands a testing.TB parameter:
// the escape's wrapper, or what the caller's own parameter is.
func (r *reach) handedWrapper(f flow, caller *ast.FuncDecl) string {
	if f.kind == flowEscape {
		return f.wrapper
	}
	if w, ok := testingWrapper(paramType(r.pass.TypesInfo, caller, f.param)); ok {
		return w
	}
	return ""
}

// paramType is the type of fd's parameter i, -1 its receiver.
func paramType(info *types.Info, fd *ast.FuncDecl, i int) types.Type {
	if fd == nil {
		return nil
	}
	list := fd.Type.Params
	if i < 0 {
		list, i = fd.Recv, 0
	}
	if list == nil {
		return nil
	}
	for _, field := range list.List {
		n := max(len(field.Names), 1)
		if i < n {
			return info.TypeOf(field.Type)
		}
		i -= n
	}
	return nil
}

// calleeFunc is the declared function or method call enters, nil when it
// enters none: a function value, a conversion, a builtin.
func (r *reach) calleeFunc(call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		id = fun.Sel
	case *ast.IndexExpr:
		id = calleeIdent(fun.X)
	case *ast.IndexListExpr:
		id = calleeIdent(fun.X)
	}
	if id == nil {
		return nil
	}
	fn, ok := r.pass.TypesInfo.Uses[id].(*types.Func)
	if !ok {
		return nil
	}
	return fn.Origin()
}

// callee reads what call enters; nil for a conversion or a builtin, which
// do nothing a rule follows.
func (r *reach) callee(call *ast.CallExpr) *callee {
	if c, ok := r.calls[call]; ok {
		return c
	}
	c := r.resolve(call)
	r.calls[call] = c
	return c
}

func (r *reach) resolve(call *ast.CallExpr) *callee {
	if tv, ok := r.pass.TypesInfo.Types[call.Fun]; ok && (tv.IsType() || tv.IsBuiltin()) {
		return nil
	}
	fn := r.calleeFunc(call)
	if fn == nil {
		return &callee{} // a function value
	}
	if _, ok := r.decls[fn]; ok {
		return &callee{known: true, sum: r.sums[fn]}
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		if _, iface := sig.Recv().Type().Underlying().(*types.Interface); iface {
			return &callee{} // an interface method
		}
	}
	if fn.Pkg() == nil {
		return &callee{}
	}
	if isGotestOwn(fn.Pkg().Path()) {
		return &callee{known: true, sum: gotestSummary(fn)}
	}
	if fn.Pkg() == r.pass.Pkg {
		return &callee{} // declared without a body
	}
	return r.foreign(fn, call)
}

// isGotestOwn reports whether path is gotest's own package or the runtime
// its harness calls: they hold the lifecycle the rules guard, so lint does
// not judge them as a suite's helpers.
func isGotestOwn(path string) bool {
	return path == gotestImportPath || path == gotestImportPath+"runtime"
}

// gotestSummary is what one of gotest's own functions does: an assertion
// asserts on the test it is handed; nothing loops, seeds or escapes.
func gotestSummary(fn *types.Func) *summary {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || fn.Pkg().Path() != gotestImportPath || sig.Recv() != nil || sig.Params().Len() == 0 {
		return nil
	}
	s := &summary{}
	s.param(0).asserts = true
	return s
}

// foreign reads what fn, of another package, does from the facts its
// package exported, anchoring each misuse on call. A package of another
// module, or one lint did not read, is unread.
func (r *reach) foreign(fn *types.Func, call *ast.CallExpr) *callee {
	var pf pkgReachFact
	if r.module == "" || !r.pass.ImportPackageFact(fn.Pkg(), &pf) || pf.Module != r.module {
		return &callee{}
	}
	via := fn.Pkg().Name() + "." + fn.Name()
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		if named := recvNamed(fn); named != "" {
			via = fn.Pkg().Name() + "." + named + "." + fn.Name()
		}
	}
	c := &callee{known: true, via: via}
	var f reachFact
	if !r.pass.ImportObjectFact(fn, &f) {
		return c
	}
	// One finding per misuse the call reaches, at its first place.
	anchor := func(fs []factSite) sites {
		var out sites
		seen := map[string]bool{}
		for _, x := range fs {
			if !seen[x.Name] {
				seen[x.Name] = true
				out.add(site{pos: call.Pos(), end: call.End(), name: x.Name, via: via, where: x.Where, field: x.Field})
			}
		}
		return out
	}
	s := &summary{reads: anchor(f.Reads), waits: anchor(f.Waits), io: anchor(f.IO), globals: anchor(f.Globals)}
	for _, p := range f.Params {
		pe := s.param(p.Index)
		pe.loops, pe.asserts, pe.seeds = p.Loops, p.Asserts, p.Seeds
		pe.hooks = anchor(p.Hooks)
		for _, e := range p.Escapes {
			if pe.escapes == nil {
				pe.escapes = map[escKey]sites{}
			}
			pe.escapes[escKey{e.Wrapper, e.Method}] = anchor(e.Sites)
		}
	}
	c.sum = s
	return c
}

// --- what rules read ---

// handoff is an argument, or the receiver, of a call and what the callee
// does through the parameter it fills.
type handoff struct {
	param int           // the callee's parameter, -1 its receiver
	arg   ast.Expr      // what the call hands it
	eff   *paramEffects // nil: nothing
	known bool
}

// does reports whether the callee does what pred looks for through the
// handoff; an argument handed to a call lint cannot read counts as done.
func (h handoff) does(pred func(*paramEffects) bool) bool {
	if !h.known {
		return h.param >= 0
	}
	return h.eff != nil && pred(h.eff)
}

// handoffs lists what call hands its callee, arguments and receiver; none
// for a conversion or a builtin.
func (r *reach) handoffs(call *ast.CallExpr) []handoff {
	c := r.callee(call)
	if c == nil {
		return nil
	}
	fn := r.calleeFunc(call)
	var out []handoff
	at := func(i int, arg ast.Expr) {
		h := handoff{param: i, arg: arg, known: c.known}
		if c.sum != nil {
			h.eff = c.sum.params[i]
		}
		out = append(out, h)
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if s := r.pass.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
			at(-1, sel.X)
		}
	}
	for i, arg := range call.Args {
		at(paramIndex(fn, i), arg)
	}
	return out
}

// handsOff reports whether a call in body hands what recv matches to a
// callee that does what pred looks for through it.
func (r *reach) handsOff(body *ast.BlockStmt, recv wrapperRecv, pred func(*paramEffects) bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		for _, h := range r.handoffs(call) {
			if recv.matches(ast.Unparen(h.arg)) && h.does(pred) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// effects is what call's callee does on its own, through every call it
// makes; nil when nothing or unread.
func (r *reach) effects(call *ast.CallExpr) *summary {
	if c := r.callee(call); c != nil {
		return c.sum
	}
	return nil
}

type shownKey struct {
	rule Rule
	pos  token.Pos
	msg  string
}

// report reports rule's finding on s: where it stands, or on the call that
// leaves the package, naming the function and the misuse's place. A site
// reached twice is reported once.
func (r *reach) report(rule Rule, s site, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if s.via != "" {
		msg += "; reached through " + s.via + " at " + s.where
	}
	k := shownKey{rule, s.pos, msg}
	if r.shown[k] {
		return
	}
	r.shown[k] = true
	report(r.pass, rule, span{s.pos, s.end}, "%s", msg)
}

// --- what a call reads or waits on ---

// nondeterministicName names a call reading the clock, math/rand or the
// environment, or "".
func nondeterministicName(pass *analysis.Pass, call *ast.CallExpr) string {
	id, sel, path := pkgFuncCall(pass, call)
	if id == nil {
		return ""
	}
	if (path == "time" && sel == "Now") || path == "math/rand" || path == "math/rand/v2" || (path == "os" && sel == "Getenv") {
		return id.Name + "." + sel
	}
	return ""
}

// slowCallName names a call doing IO: anything of net, os/exec or
// database/sql, time.Sleep, and the os functions touching the file system.
func slowCallName(pass *analysis.Pass, call *ast.CallExpr) string {
	id, sel, path := pkgFuncCall(pass, call)
	if id == nil {
		return ""
	}
	if path == "net" || strings.HasPrefix(path, "net/") || path == "os/exec" || path == "database/sql" ||
		(path == "time" && sel == "Sleep") || (path == "os" && slowOSFuncs[sel]) {
		return id.Name + "." + sel
	}
	return ""
}

// pkgFuncCall splits a call of a package's function, pkg.Sel(...), into the
// package's identifier, the function's name and the package's path.
func pkgFuncCall(pass *analysis.Pass, call *ast.CallExpr) (*ast.Ident, string, string) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, "", ""
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil, "", ""
	}
	pkgName, ok := pass.TypesInfo.Uses[id].(*types.PkgName)
	if !ok {
		return nil, "", ""
	}
	return id, sel.Sel.Name, pkgName.Imported().Path()
}

// sharedFixtureGlobal names, qualified, the shared fixture type of a package
// variable id reads, or "".
func sharedFixtureGlobal(info *types.Info, id *ast.Ident) string {
	v, ok := info.Uses[id].(*types.Var)
	if !ok || v.IsField() || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() {
		return ""
	}
	named := fixtureNamedType(v.Type())
	if named == nil || !strings.HasSuffix(named.Obj().Name(), "SharedFixture") {
		return ""
	}
	return qualifiedTypeName(named.Obj())
}

func qualifiedTypeName(tn *types.TypeName) string {
	if tn.Pkg() == nil {
		return tn.Name()
	}
	return tn.Pkg().Path() + "." + tn.Name()
}

// isFuzzHandle reports whether t is *gotest.F or *testing.F.
func isFuzzHandle(t types.Type) bool {
	return namedPtrType(t, gotestImportPath, "F") || namedPtrType(t, "testing", "F")
}

// --- facts ---

// pkgReachFact marks a package lint read: a function of it without a
// reachFact does nothing a rule follows.
type pkgReachFact struct{ Module string }

func (*pkgReachFact) AFact()           {}
func (f *pkgReachFact) String() string { return "reach(" + f.Module + ")" }

// reachFact is a function's summary as another package of the module reads
// it. A misuse a nolint comment suppresses, or one its package reports where
// it stands, is left out.
type reachFact struct {
	Params                    []factParam
	Reads, Waits, IO, Globals []factSite
}

type factParam struct {
	Index                 int
	Escapes               []factEscape
	Hooks                 []factSite
	Loops, Asserts, Seeds bool
}

type factEscape struct {
	Wrapper, Method string
	Sites           []factSite
}

type factSite struct {
	Name, Where string
	Field       bool
}

func (*reachFact) AFact() {}
func (f *reachFact) String() string {
	return fmt.Sprintf("reach(%d params, %d reads, %d waits, %d io, %d globals)", len(f.Params), len(f.Reads), len(f.Waits), len(f.IO), len(f.Globals))
}

// export hands the module's other packages what each function does.
func (r *reach) export() {
	if r.module == "" {
		return
	}
	r.pass.ExportPackageFact(&pkgReachFact{Module: r.module})
	for _, fn := range r.order {
		if f := r.fact(r.sums[fn]); f != nil {
			r.pass.ExportObjectFact(fn, f)
		}
	}
}

func (r *reach) fact(s *summary) *reachFact {
	f := &reachFact{
		Reads:   r.factSites(s.reads, FuzzDeterminism),
		Waits:   r.factSites(s.waits, BenchWait),
		IO:      r.factSites(s.io, FuzzHookIO),
		Globals: r.factSites(s.globals, SharedFixtureUndeclared),
	}
	idx := make([]int, 0, len(s.params))
	for i := range s.params {
		idx = append(idx, i)
	}
	slices.Sort(idx)
	for _, i := range idx {
		pe := s.params[i]
		p := factParam{Index: i, Loops: pe.loops, Asserts: pe.asserts, Seeds: pe.seeds, Hooks: r.factSites(pe.hooks, FixtureHookCall)}
		keys := make([]escKey, 0, len(pe.escapes))
		for k := range pe.escapes {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b escKey) int { return strings.Compare(a.wrapper+"."+a.method, b.wrapper+"."+b.method) })
		for _, k := range keys {
			var kept sites
			for x := range pe.escapes[k] {
				if !x.direct {
					kept.add(x)
				}
			}
			if ss := r.factSites(kept, escapeRule(k.method)); len(ss) > 0 {
				p.Escapes = append(p.Escapes, factEscape{Wrapper: k.wrapper, Method: k.method, Sites: ss})
			}
		}
		if p.Loops || p.Asserts || p.Seeds || len(p.Hooks) > 0 || len(p.Escapes) > 0 {
			f.Params = append(f.Params, p)
		}
	}
	if len(f.Params)+len(f.Reads)+len(f.Waits)+len(f.IO)+len(f.Globals) == 0 {
		return nil
	}
	return f
}

// factSites are the sites as another package names them, less those a nolint
// comment for rule suppresses here.
func (r *reach) factSites(s sites, rule Rule) []factSite {
	var out []factSite
	for _, x := range s.sorted() {
		if !cfg.disableNolint {
			if by := suppressors(r.pass.Fset, r.pass.Files, x.pos, rule); len(by) > 0 {
				noteUsed(r.pass, by)
				continue
			}
		}
		where := x.where
		if x.via == "" {
			p := r.pass.Fset.Position(x.pos)
			where = filepath.Base(p.Filename) + ":" + strconv.Itoa(p.Line)
		}
		out = append(out, factSite{Name: x.name, Where: where, Field: x.field})
	}
	return out
}

// escapeRule is the rule an escape of method reports under.
func escapeRule(method string) Rule {
	for _, w := range []string{"T", "B", "F"} {
		if esc, ok := escapeConfigs[w][method]; ok {
			return esc.rule
		}
	}
	return TEscape
}
