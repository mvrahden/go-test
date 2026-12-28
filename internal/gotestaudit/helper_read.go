package gotestaudit

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

// HelperNote marks a record that can be compared for helper edits.
const HelperNote = "test helpers are reached through same-package calls that pass a test handle"

// HelperRecord describes a local function called by tests in its variant.
// Source holds just the declaration, to diff without access to the checkout.
type HelperRecord struct {
	Name     string `json:"name"`
	External bool   `json:"external"`
	Location
	Hash    string         `json:"hash"`
	Source  string         `json:"source"`
	Callers []HelperCaller `json:"callers"`
}

// HelperCaller identifies an enclosing source behavior that may call a helper.
// Descendants says a call inside a dynamic block may run on a child path.
type HelperCaller struct {
	Selector
	Location
	Descendants bool `json:"descendants,omitempty"`
	Excluded    bool `json:"excluded,omitempty"`
	BaseOnly    bool `json:"baseOnly,omitempty"`
}

type helperEdge struct {
	fn          *types.Func
	descendants bool
}

type helperReader struct {
	body     bodyReader
	mod      module
	external bool
	decls    map[*types.Func]*ast.FuncDecl
	edges    map[*types.Func][]helperEdge
	records  map[*types.Func]*HelperRecord
}

func readHelpers(p *packages.Package, m module, external bool) *helperReader {
	r := &helperReader{
		body:     bodyReader{fset: p.Fset, info: p.TypesInfo, src: map[string][]byte{}},
		mod:      m,
		external: external,
		decls:    map[*types.Func]*ast.FuncDecl{},
		edges:    map[*types.Func][]helperEdge{},
		records:  map[*types.Func]*HelperRecord{},
	}
	if p.TypesInfo == nil {
		return r
	}
	for _, file := range p.Syntax {
		for _, d := range file.Decls {
			decl, ok := d.(*ast.FuncDecl)
			if !ok || decl.Body == nil {
				continue
			}
			if fn, ok := p.TypesInfo.Defs[decl.Name].(*types.Func); ok {
				r.decls[fn] = decl
			}
		}
	}
	return r
}

func (r *helperReader) callers(info *types.Info, own *ast.FuncDecl, parts, skips []ast.Node, path []string, caller HelperCaller) {
	if info == nil || info != r.body.info {
		return
	}
	edges := r.calls(parts, skips)
	if len(edges) == 0 {
		return
	}
	fn, _ := info.Defs[own.Name].(*types.Func)
	seen := map[*types.Func]bool{}
	var visit func(edge helperEdge)
	visit = func(edge helperEdge) {
		if edge.fn == fn {
			return
		}
		if descendants, ok := seen[edge.fn]; ok && (descendants || !edge.descendants) {
			return
		}
		seen[edge.fn] = edge.descendants
		children, ok := r.edges[edge.fn]
		if !ok {
			children = r.calls([]ast.Node{r.decls[edge.fn].Body}, nil)
			r.edges[edge.fn] = children
		}
		for _, child := range children {
			child.descendants = child.descendants || edge.descendants
			visit(child)
		}
	}
	for _, edge := range edges {
		visit(edge)
	}
	caller.Selector = selectorOf(path, true)
	for fn, descendants := range seen {
		caller.Descendants = descendants
		record, ok := r.records[fn]
		if !ok {
			decl := r.decls[fn]
			sum := sha256.Sum256([]byte(strings.Join(r.body.tokens(decl, nil), "\x00")))
			_, _, src := r.body.source(decl)
			record = &HelperRecord{
				Name:     helperName(fn),
				External: r.external,
				Location: r.body.location(r.mod, decl.Pos(), decl.End()),
				Hash:     hex.EncodeToString(sum[:16]),
				Source:   strings.ReplaceAll(string(src), "\r\n", "\n") + "\n",
			}
			r.records[fn] = record
		}
		record.Callers = append(record.Callers, caller)
	}
}

func helperName(fn *types.Func) string {
	name := fn.Name()
	if recv := fn.Signature().Recv(); recv != nil {
		if named := namedType(recv.Type()); named != nil {
			return named.Obj().Name() + "." + name
		}
	}
	return name
}

func (r *helperReader) calls(parts, skips []ast.Node) []helperEdge {
	var out []helperEdge
	skip := map[ast.Node]bool{}
	for _, s := range skips {
		skip[s] = true
	}
	for _, part := range parts {
		ast.PreorderStack(part, nil, func(node ast.Node, stack []ast.Node) bool {
			if skip[node] {
				return false
			}
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn := r.body.callee(call.Fun)
			if fn == nil || r.decls[fn.Origin()] == nil {
				return true
			}
			for _, arg := range call.Args {
				if isTestHandle(r.body.info.TypeOf(arg)) {
					out = append(out, helperEdge{fn: fn.Origin(), descendants: r.insideSubtest(stack)})
					break
				}
			}
			return true
		})
	}
	return out
}

func namedType(typ types.Type) *types.Named {
	typ = types.Unalias(typ)
	if ptr, ok := typ.(*types.Pointer); ok {
		typ = types.Unalias(ptr.Elem())
	}
	named, _ := typ.(*types.Named)
	return named
}

func isTestHandle(typ types.Type) bool {
	named := namedType(typ)
	if named == nil || named.Obj().Pkg() == nil {
		return false
	}
	name := named.Obj().Name()
	switch named.Obj().Pkg().Path() {
	case gotestPath:
		return name == "T" || name == "B" || name == "F" || name == "R"
	case "testing":
		return name == "T" || name == "B" || name == "F" || name == "TB"
	}
	return false
}

// A known It, When or Each was already split into its own source path.
// The remaining blocks can execute under runtime names the source cannot give.
func (r *helperReader) insideSubtest(stack []ast.Node) bool {
	for i := 1; i < len(stack); i++ {
		switch node := stack[i-1].(type) {
		case *ast.RangeStmt:
			call, ok := ast.Unparen(node.X).(*ast.CallExpr)
			if ok && stack[i] == node.Body && isGotestCall(r.body.callee(call.Fun), "Each") {
				return true
			}
		case *ast.CallExpr:
			if len(node.Args) < 2 || stack[i] != node.Args[1] {
				continue
			}
			fn := r.body.callee(node.Fun)
			if isGotestCall(fn, "When") || isGotestCall(fn, "It") {
				return true
			}
		}
	}
	return false
}

func isGotestCall(fn *types.Func, name string) bool {
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == gotestPath && fn.Name() == name
}

func (r *helperReader) collect() []HelperRecord {
	ordered := slices.SortedFunc(maps.Values(r.records), func(a, b *HelperRecord) int { return cmp.Compare(a.Name, b.Name) })
	out := make([]HelperRecord, 0, len(ordered))
	for _, record := range ordered {
		slices.SortFunc(record.Callers, compareHelperCaller)
		record.Callers = slices.CompactFunc(record.Callers, func(a, b HelperCaller) bool {
			return a.Test == b.Test && a.Descendants == b.Descendants
		})
		out = append(out, *record)
	}
	return out
}

func compareHelperCaller(a, b HelperCaller) int {
	return cmp.Or(cmp.Compare(a.Test, b.Test), compareBool(a.Descendants, b.Descendants))
}
